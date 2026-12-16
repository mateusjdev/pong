package netcheck

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// UserSession represents a single Windows terminal/console session from query user.
type UserSession struct {
	Username     string
	SessionName  string
	ID           int
	State        string
	IsActive     bool
	IsDisc       bool
	IdleTimeRaw  string
	IdleDuration time.Duration
	LogonTime    string
}

// QueryUser executes `query user /server:<target>` and parses the returned sessions.
// If cred is non-nil, it executes using CreateProcessWithLogonW (LOGON_NETCREDENTIALS_ONLY).
func QueryUser(ctx context.Context, target string, cred *WinCredential) ([]UserSession, error) {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()

	var outBytes []byte
	var err error
	if cred != nil {
		outBytes, err = runQueryUserWithCred(ctx, target, cred)
	} else {
		cmd := exec.CommandContext(ctx, "query", "user", "/server:"+target)
		outBytes, err = cmd.CombinedOutput()
	}
	out := strings.TrimSpace(decodeOEM(outBytes))

	if isNoUserMessage(out) {
		return nil, nil
	}

	// query.exe frequently exits with code 1 even on success; parse output first.
	if out != "" {
		sessions, parseErr := ParseQUserOutput(out)
		if parseErr == nil && len(sessions) > 0 {
			return sessions, nil
		}
		if err != nil {
			return nil, errors.New(compactError(out))
		}
		return sessions, parseErr
	}

	if err != nil {
		return nil, err
	}
	return nil, nil
}

// ParseQUserOutput parses the text output of `query user` across English and localized Windows locales.
func ParseQUserOutput(out string) ([]UserSession, error) {
	out = strings.TrimSpace(out)
	if out == "" || isNoUserMessage(out) {
		return nil, nil
	}

	lines := strings.Split(out, "\n")
	var sessions []UserSession
	headerSkipped := false

	for _, rawLine := range lines {
		line := strings.TrimRight(rawLine, "\r\n")
		if strings.TrimSpace(line) == "" {
			continue
		}

		if !headerSkipped {
			// Skip the column header line (e.g., USERNAME ... or NOME DE USUÁRIO ...)
			headerSkipped = true
			continue
		}

		sess, ok := parseQUserLine(line)
		if ok {
			sessions = append(sessions, sess)
		}
	}

	return sessions, nil
}

func parseQUserLine(line string) (UserSession, bool) {
	fields := strings.Fields(line)
	if len(fields) < 4 {
		return UserSession{}, false
	}

	// Find the numeric session ID token; columns before it are USERNAME and optional SESSIONNAME.
	idIdx := -1
	var idVal int
	for i := 1; i < len(fields)-2; i++ {
		if v, err := strconv.Atoi(fields[i]); err == nil {
			idIdx = i
			idVal = v
			break
		}
	}
	if idIdx == -1 || idIdx+2 >= len(fields) {
		return UserSession{}, false
	}

	username := strings.TrimPrefix(fields[0], ">")
	sessionName := ""
	if idIdx > 1 {
		sessionName = strings.Join(fields[1:idIdx], " ")
	}

	state := fields[idIdx+1]
	idleRaw := fields[idIdx+2]
	logonTime := ""
	if idIdx+3 < len(fields) {
		logonTime = strings.Join(fields[idIdx+3:], " ")
	}

	active, disc := classifySessionState(state)

	return UserSession{
		Username:     username,
		SessionName:  sessionName,
		ID:           idVal,
		State:        state,
		IsActive:     active,
		IsDisc:       disc,
		IdleTimeRaw:  idleRaw,
		IdleDuration: ParseIdleTime(idleRaw),
		LogonTime:    logonTime,
	}, true
}

func classifySessionState(state string) (active bool, disc bool) {
	s := strings.ToLower(strings.TrimSpace(state))
	switch {
	case strings.HasPrefix(s, "act"), strings.HasPrefix(s, "ativ"):
		return true, false
	case strings.HasPrefix(s, "disc"), strings.HasPrefix(s, "descon"):
		return false, true
	default:
		return false, false
	}
}

// ParseIdleTime converts `query user` idle time strings (`.`, `none`, `5`, `1:23`, `2+03:04`) into a time.Duration.
func ParseIdleTime(raw string) time.Duration {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" || s == "." || s == "none" || s == "nenhum" {
		return 0
	}

	var days int
	if plusIdx := strings.Index(s, "+"); plusIdx != -1 {
		if d, err := strconv.Atoi(s[:plusIdx]); err == nil {
			days = d
		}
		s = s[plusIdx+1:]
	}

	if colonIdx := strings.Index(s, ":"); colonIdx != -1 {
		h, errH := strconv.Atoi(s[:colonIdx])
		m, errM := strconv.Atoi(s[colonIdx+1:])
		if errH == nil && errM == nil {
			return time.Duration(days)*24*time.Hour + time.Duration(h)*time.Hour + time.Duration(m)*time.Minute
		}
	}

	if mins, err := strconv.Atoi(s); err == nil {
		return time.Duration(days)*24*time.Hour + time.Duration(mins)*time.Minute
	}

	return 0
}

func isNoUserMessage(out string) bool {
	lower := strings.ToLower(out)
	return strings.Contains(lower, "no user exists") ||
		strings.Contains(lower, "não existe nenhum usuário") ||
		strings.Contains(lower, "nao existe nenhum usuario")
}

func compactError(out string) string {
	lines := strings.Split(out, "\n")
	var kept []string
	for _, l := range lines {
		t := strings.TrimSpace(l)
		if t != "" {
			kept = append(kept, t)
		}
	}
	if len(kept) == 0 {
		return "query user failed"
	}
	return fmt.Sprintf("%s", strings.Join(kept, " | "))
}
