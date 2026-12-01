//go:build windows

package netcheck

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	credTypeGeneric        uint32 = 1
	credTypeDomainPassword uint32 = 2
	logonNetCredentials    uint32 = 0x00000002
)

var (
	advapi32                = windows.NewLazySystemDLL("advapi32.dll")
	procCredReadW           = advapi32.NewProc("CredReadW")
	procCredFree            = advapi32.NewProc("CredFree")
	procCreateProcessLogonW = advapi32.NewProc("CreateProcessWithLogonW")
)

type credentialW struct {
	Flags              uint32
	Type               uint32
	TargetName         *uint16
	Comment            *uint16
	LastWritten        windows.Filetime
	CredentialBlobSize uint32
	CredentialBlob     *byte
	Persist            uint32
	AttributeCount     uint32
	Attributes         uintptr
	TargetAlias        *uint16
	UserName           *uint16
}

// WinCredential holds a username, optional domain, and password retrieved from Windows Credential Manager.
type WinCredential struct {
	Target   string
	Domain   string
	Username string
	Password string
}

// SplitDomainUser splits "DOMAIN\\user" into ("DOMAIN", "user").
// If no backslash is present (e.g. "user@domain.local" or "user"), Domain is "".
func SplitDomainUser(raw string) (domain, user string) {
	raw = strings.TrimSpace(raw)
	if idx := strings.Index(raw, `\`); idx != -1 {
		return raw[:idx], raw[idx+1:]
	}
	return "", raw
}

// ResolveCredential looks up credentials in Windows Credential Manager.
// If explicitTarget is non-empty, only that target is checked and an error is returned if missing.
// If explicitTarget is empty and domain is non-empty, it checks <domain> and *.<domain>,
// returning (nil, nil) if no matching entry exists (meaning use current Windows user).
func ResolveCredential(explicitTarget, domain string) (*WinCredential, error) {
	explicitTarget = strings.TrimSpace(explicitTarget)
	domain = strings.TrimSpace(domain)

	if explicitTarget != "" {
		cred, err := readCredManager(explicitTarget)
		if err != nil {
			return nil, fmt.Errorf("credential %q not found in Credential Manager: %w", explicitTarget, err)
		}
		return cred, nil
	}

	if domain == "" {
		return nil, nil
	}

	for _, candidate := range []string{domain, "*." + domain} {
		if cred, err := readCredManager(candidate); err == nil {
			return cred, nil
		}
	}
	return nil, nil
}

func readCredManager(target string) (*WinCredential, error) {
	targetPtr, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return nil, err
	}

	for _, credType := range []uint32{credTypeDomainPassword, credTypeGeneric} {
		var credPtr *credentialW
		r1, _, callErr := procCredReadW.Call(
			uintptr(unsafe.Pointer(targetPtr)),
			uintptr(credType),
			0,
			uintptr(unsafe.Pointer(&credPtr)),
		)
		if r1 == 0 {
			if callErr == windows.ERROR_NOT_FOUND {
				continue
			}
			continue
		}

		cred := credPtr
		rawUser := ""
		if cred.UserName != nil {
			rawUser = windows.UTF16PtrToString(cred.UserName)
		}
		password := decodeCredBlob(cred.CredentialBlob, cred.CredentialBlobSize)
		procCredFree.Call(uintptr(unsafe.Pointer(credPtr)))

		dom, usr := SplitDomainUser(rawUser)
		return &WinCredential{
			Target:   target,
			Domain:   dom,
			Username: usr,
			Password: password,
		}, nil
	}

	return nil, windows.ERROR_NOT_FOUND
}

func decodeCredBlob(blob *byte, size uint32) string {
	if blob == nil || size == 0 {
		return ""
	}
	raw := unsafe.Slice(blob, size)
	if len(raw)%2 == 0 {
		u16 := make([]uint16, len(raw)/2)
		for i := range u16 {
			u16[i] = uint16(raw[2*i]) | uint16(raw[2*i+1])<<8
		}
		return string(utf16.Decode(u16))
	}
	return string(raw)
}

func runQueryUserWithCred(ctx context.Context, target string, cred *WinCredential) ([]byte, error) {
	queryPath, err := exec.LookPath("query")
	if err != nil {
		queryPath = `C:\Windows\System32\query.exe`
	}

	cmdLine := fmt.Sprintf(`"%s" user /server:%s`, queryPath, target)

	userPtr, err := windows.UTF16PtrFromString(cred.Username)
	if err != nil {
		return nil, err
	}
	var domPtr *uint16
	if cred.Domain != "" {
		domPtr, err = windows.UTF16PtrFromString(cred.Domain)
		if err != nil {
			return nil, err
		}
	}
	passPtr, err := windows.UTF16PtrFromString(cred.Password)
	if err != nil {
		return nil, err
	}
	appPtr, err := windows.UTF16PtrFromString(queryPath)
	if err != nil {
		return nil, err
	}
	cmdPtr, err := windows.UTF16PtrFromString(cmdLine)
	if err != nil {
		return nil, err
	}

	var sa windows.SecurityAttributes
	sa.Length = uint32(unsafe.Sizeof(sa))
	sa.InheritHandle = 1

	var readPipe, writePipe windows.Handle
	if err := windows.CreatePipe(&readPipe, &writePipe, &sa, 0); err != nil {
		return nil, err
	}
	defer windows.CloseHandle(readPipe)

	if err := windows.SetHandleInformation(readPipe, windows.HANDLE_FLAG_INHERIT, 0); err != nil {
		windows.CloseHandle(writePipe)
		return nil, err
	}

	var si windows.StartupInfo
	si.Cb = uint32(unsafe.Sizeof(si))
	si.Flags = windows.STARTF_USESTDHANDLES | windows.STARTF_USESHOWWINDOW
	si.ShowWindow = windows.SW_HIDE
	si.StdOutput = writePipe
	si.StdErr = writePipe

	var pi windows.ProcessInformation

	r1, _, callErr := procCreateProcessLogonW.Call(
		uintptr(unsafe.Pointer(userPtr)),
		uintptr(unsafe.Pointer(domPtr)),
		uintptr(unsafe.Pointer(passPtr)),
		uintptr(logonNetCredentials),
		uintptr(unsafe.Pointer(appPtr)),
		uintptr(unsafe.Pointer(cmdPtr)),
		uintptr(windows.CREATE_NO_WINDOW|windows.CREATE_UNICODE_ENVIRONMENT),
		0,
		0,
		uintptr(unsafe.Pointer(&si)),
		uintptr(unsafe.Pointer(&pi)),
	)
	// Close write end in parent so EOF is signaled when child exits.
	windows.CloseHandle(writePipe)

	if r1 == 0 {
		return nil, fmt.Errorf("CreateProcessWithLogonW failed: %w", callErr)
	}
	defer windows.CloseHandle(pi.Process)
	defer windows.CloseHandle(pi.Thread)

	// Read stdout/stderr pipe concurrently.
	type readResult struct {
		data []byte
		err  error
	}
	readCh := make(chan readResult, 1)
	go func() {
		f := os.NewFile(uintptr(readPipe), "pipe")
		var buf bytes.Buffer
		_, rErr := io.Copy(&buf, f)
		readCh <- readResult{data: buf.Bytes(), err: rErr}
	}()

	waitCh := make(chan error, 1)
	go func() {
		_, wErr := windows.WaitForSingleObject(pi.Process, windows.INFINITE)
		waitCh <- wErr
	}()

	select {
	case <-ctx.Done():
		_ = windows.TerminateProcess(pi.Process, 1)
		<-waitCh
		res := <-readCh
		return res.data, ctx.Err()
	case wErr := <-waitCh:
		res := <-readCh
		if wErr != nil {
			return res.data, wErr
		}
		var exitCode uint32
		if err := windows.GetExitCodeProcess(pi.Process, &exitCode); err != nil {
			return res.data, err
		}
		if exitCode != 0 {
			return res.data, errors.New(syscall.Errno(exitCode).Error())
		}
		return res.data, nil
	}
}
