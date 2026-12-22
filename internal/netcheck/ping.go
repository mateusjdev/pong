package netcheck

import (
	"context"
	"net/netip"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// PingResult holds the outcome of a ping check.
type PingResult struct {
	Alive        bool
	HostNotFound bool
	IP           string
	Latency      time.Duration
	Error        string
}

var (
	ipBracketRe = regexp.MustCompile(`\[([0-9a-fA-F.:]+(?:%[^\]]+)?)\]`)
	ipReplyRe   = regexp.MustCompile(`(?i)(?:from|de)\s+([0-9a-fA-F.:]+?(?:%[^\s:]+)?)(?::\s|\s)`)
	timeRe      = regexp.MustCompile(`(?i)(?:time|tempo)\s*([=<])\s*(\d+)\s*ms`)
	ttlRe       = regexp.MustCompile(`(?i)ttl=\d+`)
)

// PingHost runs a single-packet ping against target using Windows ping.exe.
func PingHost(ctx context.Context, target string) PingResult {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	target = strings.TrimSpace(target)
	if strings.HasPrefix(target, "[") && strings.HasSuffix(target, "]") {
		inner := target[1 : len(target)-1]
		if addr, err := netip.ParseAddr(inner); err == nil && addr.Is6() {
			target = inner
		}
	}

	cmd := exec.CommandContext(ctx, "ping", "-n", "1", "-w", "1500", target)
	outBytes, err := cmd.CombinedOutput()
	out := decodeOEM(outBytes)

	res := ParsePingOutput(out)
	if err != nil && !res.Alive {
		if res.Error == "" {
			res.Error = strings.TrimSpace(err.Error())
		}
	}
	return res
}

// ParsePingOutput extracts alive status, IP address, and latency from ping.exe output.
func ParsePingOutput(out string) PingResult {
	var res PingResult

	if m := ipBracketRe.FindStringSubmatch(out); len(m) > 1 {
		res.IP = m[1]
	} else if m := ipReplyRe.FindStringSubmatch(out); len(m) > 1 {
		res.IP = m[1]
	}

	timeMatch := timeRe.FindStringSubmatch(out)
	if ttlRe.MatchString(out) || len(timeMatch) > 2 {
		res.Alive = true
		if len(timeMatch) > 2 {
			ms, err := strconv.Atoi(timeMatch[2])
			if err == nil {
				if timeMatch[1] == "<" && ms <= 1 {
					res.Latency = time.Millisecond
				} else {
					res.Latency = time.Duration(ms) * time.Millisecond
				}
			}
		}
		return res
	}

	lower := strings.ToLower(out)
	if strings.Contains(lower, "could not find host") || strings.Contains(lower, "encontrar o host") {
		res.HostNotFound = true
		res.Error = compactError(out)
	}

	return res
}
