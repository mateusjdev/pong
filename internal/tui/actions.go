package tui

import (
	"bufio"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"strings"

	"github.com/atotto/clipboard"

	"mateusjdev/pong/internal/config"
	"mateusjdev/pong/internal/netcheck"
)

// formatRDPTarget formats a target host or IP for mstsc /v:<target>.
// Bare IPv6 literals (including link-local zone IDs) are wrapped in brackets.
func formatRDPTarget(target string) string {
	target = strings.TrimSpace(target)
	if target == "" {
		return ""
	}
	if strings.HasPrefix(target, "[") && strings.HasSuffix(target, "]") {
		return target
	}
	if addr, err := netip.ParseAddr(target); err == nil && addr.Is6() {
		return "[" + target + "]"
	}
	return target
}

// rdpTargetForHost returns the resolved IP when the host was resolved via custom
// domain DNS, otherwise it returns the host's FQDN.
func rdpTargetForHost(host config.HostEntry, st netcheck.HostState) string {
	if st.ResolvedByCustomDNS && st.Ping.IP != "" {
		return st.Ping.IP
	}
	return host.FQDN()
}

// launchRDP starts mstsc.exe for the given target host.
func launchRDP(target string) error {
	target = formatRDPTarget(target)
	if target == "" {
		return fmt.Errorf("empty target")
	}
	cmd := exec.Command("mstsc", "/v:"+target)
	return cmd.Start()
}

// copyText copies text to the system clipboard.
func copyText(text string) error {
	if strings.TrimSpace(text) == "" {
		return fmt.Errorf("nothing to copy")
	}
	return clipboard.WriteAll(text)
}

// importHostsFromFile reads hostnames from a txt or csv file.
// Supported line formats:
//   - hostname
//   - hostname,domain
//   - hostname,domain,note
//   - semicolon-separated variants of the above
func importHostsFromFile(path string, defaultDomain string) ([]config.HostEntry, error) {
	f, err := os.Open(strings.TrimSpace(path))
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var entries []config.HostEntry
	scanner := bufio.NewScanner(f)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		// Skip common CSV header row when it appears before any entries
		lower := strings.ToLower(line)
		if len(entries) == 0 && (strings.HasPrefix(lower, "hostname,") || strings.HasPrefix(lower, "hostname;") || lower == "hostname") {
			continue
		}

		sep := ","
		if !strings.Contains(line, ",") && strings.Contains(line, ";") {
			sep = ";"
		}

		parts := strings.Split(line, sep)
		host := strings.TrimSpace(parts[0])
		if host == "" {
			continue
		}
		if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
			inner := host[1 : len(host)-1]
			if config.IsIPv6Literal(inner) {
				host = inner
			}
		}

		domain := defaultDomain
		if len(parts) > 1 && strings.TrimSpace(parts[1]) != "" {
			domain = strings.TrimSpace(parts[1])
		} else if strings.Contains(host, ".") || config.IsIPv6Literal(host) {
			// If FQDN or IPv6 literal was provided without a domain column, keep domain empty so FQDN() uses it directly
			domain = ""
		}

		note := ""
		if len(parts) > 2 {
			note = strings.TrimSpace(parts[2])
		}

		entries = append(entries, config.HostEntry{
			Hostname: host,
			Domain:   domain,
			Note:     note,
		})
	}

	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return entries, nil
}
