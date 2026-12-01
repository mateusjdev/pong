package tui

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/atotto/clipboard"

	"mateusjdev/pong/internal/config"
)

// launchRDP starts mstsc.exe for the given target host.
func launchRDP(target string) error {
	if strings.TrimSpace(target) == "" {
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

		domain := defaultDomain
		if len(parts) > 1 && strings.TrimSpace(parts[1]) != "" {
			domain = strings.TrimSpace(parts[1])
		} else if strings.Contains(host, ".") {
			// If FQDN was provided without a domain column, keep domain empty so FQDN() uses it directly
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
