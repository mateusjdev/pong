//go:build windows

package netcheck

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

const cpOEMCP = 1

var (
	kernel32                = windows.NewLazySystemDLL("kernel32.dll")
	procMultiByteToWideChar = kernel32.NewProc("MultiByteToWideChar")
)

// decodeOEM converts bytes encoded in the active Windows OEM code page into UTF-8.
func decodeOEM(b []byte) string {
	if len(b) == 0 {
		return ""
	}

	n, _, _ := procMultiByteToWideChar.Call(
		uintptr(cpOEMCP),
		0,
		uintptr(unsafe.Pointer(&b[0])),
		uintptr(len(b)),
		0,
		0,
	)
	if n == 0 {
		return string(b)
	}

	buf := make([]uint16, n)
	n2, _, _ := procMultiByteToWideChar.Call(
		uintptr(cpOEMCP),
		0,
		uintptr(unsafe.Pointer(&b[0])),
		uintptr(len(b)),
		uintptr(unsafe.Pointer(&buf[0])),
		n,
	)
	if n2 == 0 {
		return string(b)
	}

	return windows.UTF16ToString(buf[:n2])
}
