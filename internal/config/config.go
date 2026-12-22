package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
)

// IsIPv6Literal reports whether s is a valid IPv6 address literal
// (with optional surrounding brackets and/or link-local zone ID).
func IsIPv6Literal(s string) bool {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
		s = s[1 : len(s)-1]
	}
	addr, err := netip.ParseAddr(s)
	return err == nil && addr.Is6()
}

// IsIPLiteral reports whether s is a valid IPv4 or IPv6 address literal
// (with optional surrounding brackets for IPv6 and/or link-local zone ID).
func IsIPLiteral(s string) bool {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
		inner := s[1 : len(s)-1]
		addr, err := netip.ParseAddr(inner)
		return err == nil && addr.Is6()
	}
	_, err := netip.ParseAddr(s)
	return err == nil
}

// ParseDNSServers parses a comma-separated list of IPv4/IPv6 DNS server addresses.
// Ports and hostnames are rejected because DNS queries always use port 53.
func ParseDNSServers(raw string) ([]string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}

	parts := strings.Split(raw, ",")
	servers := make([]string, 0, len(parts))
	for _, part := range parts {
		tok := strings.TrimSpace(part)
		if tok == "" {
			return nil, errors.New("empty DNS server entry")
		}
		addr, err := netip.ParseAddr(tok)
		if err != nil {
			return nil, fmt.Errorf("invalid DNS server IP %q", tok)
		}
		servers = append(servers, addr.String())
	}
	return servers, nil
}

// HostEntry represents a managed computer in Active Directory.
type HostEntry struct {
	Hostname string `json:"hostname"`
	Domain   string `json:"domain"`
	Note     string `json:"note,omitempty"`
	PingOnly bool   `json:"ping_only,omitempty"`
}

// FQDN returns the fully qualified domain name for the host.
// If Hostname is an IPv6 literal, already contains a dot/colon, or Domain is empty,
// Hostname is returned without appending Domain (with outer IPv6 brackets unwrapped).
func (h HostEntry) FQDN() string {
	host := strings.TrimSpace(h.Hostname)
	dom := strings.TrimSpace(h.Domain)
	if host == "" {
		return ""
	}
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		inner := host[1 : len(host)-1]
		if IsIPv6Literal(inner) {
			return inner
		}
	}
	if IsIPv6Literal(host) || strings.ContainsAny(host, ".:") || dom == "" {
		return host
	}
	return host + "." + dom
}

// Settings holds user-configurable application settings.
type Settings struct {
	RefreshIntervalSec int    `json:"refresh_interval_sec"`
	IdleThresholdMin   int    `json:"idle_threshold_min"`
	AutoRefresh        bool   `json:"auto_refresh"`
	AutoPingOnStartup  bool   `json:"auto_ping_on_startup"`
	SortBy             string `json:"sort_by,omitempty"`
	SortDesc           bool   `json:"sort_desc,omitempty"`
}

// Config is the root persisted configuration.
type Config struct {
	Domains     [2]string   `json:"domains"`
	DomainCreds [2]string   `json:"domain_creds,omitempty"`
	DomainDNS   [2]string   `json:"domain_dns,omitempty"`
	Settings    Settings    `json:"settings"`
	Hosts       []HostEntry `json:"hosts"`
}

// ExplicitCredTarget returns the configured Windows Credential Manager target
// for the host's domain, or "" if none is explicitly configured.
func (c Config) ExplicitCredTarget(h HostEntry) string {
	dom := strings.TrimSpace(h.Domain)
	if dom == "" {
		return ""
	}
	for i, d := range c.Domains {
		if strings.EqualFold(strings.TrimSpace(d), dom) {
			return strings.TrimSpace(c.DomainCreds[i])
		}
	}
	return ""
}

// RawDomainDNS returns the raw comma-separated DNS string configured for the host's domain.
func (c Config) RawDomainDNS(h HostEntry) string {
	dom := strings.TrimSpace(h.Domain)
	if dom == "" {
		return ""
	}
	for i, d := range c.Domains {
		if strings.EqualFold(strings.TrimSpace(d), dom) {
			return strings.TrimSpace(c.DomainDNS[i])
		}
	}
	return ""
}

// DNSServers parses and returns the configured DNS server IPs for the host's domain.
func (c Config) DNSServers(h HostEntry) ([]string, error) {
	return ParseDNSServers(c.RawDomainDNS(h))
}

// DefaultConfig returns a Config with sensible defaults.
func DefaultConfig() Config {
	return Config{
		Domains: [2]string{"domain1.local", "domain2.local"},
		Settings: Settings{
			RefreshIntervalSec: 30,
			IdleThresholdMin:   5,
			AutoRefresh:        true,
			AutoPingOnStartup:  true,
		},
		Hosts: []HostEntry{},
	}
}

// DefaultPath resolves the configuration file path.
// If ./config.json exists in the current working directory, it is used;
// otherwise %APPDATA%\pong\config.json (or os.UserConfigDir) is used.
func DefaultPath() (string, error) {
	if _, err := os.Stat("config.json"); err == nil {
		abs, err := filepath.Abs("config.json")
		if err == nil {
			return abs, nil
		}
		return "config.json", nil
	}

	dir, err := os.UserConfigDir()
	if err != nil {
		return "config.json", nil
	}
	return filepath.Join(dir, "pong", "config.json"), nil
}

// Load reads the configuration from path, returning DefaultConfig if the file does not exist.
func Load(path string) (Config, error) {
	cfg := DefaultConfig()
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, nil
		}
		return cfg, err
	}

	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, err
	}

	if cfg.Settings.RefreshIntervalSec <= 0 {
		cfg.Settings.RefreshIntervalSec = 30
	}
	if cfg.Settings.IdleThresholdMin <= 0 {
		cfg.Settings.IdleThresholdMin = 5
	}
	switch strings.ToLower(strings.TrimSpace(cfg.Settings.SortBy)) {
	case "hostname", "domain", "status", "ping", "user":
		cfg.Settings.SortBy = strings.ToLower(strings.TrimSpace(cfg.Settings.SortBy))
	default:
		cfg.Settings.SortBy = ""
		cfg.Settings.SortDesc = false
	}
	if cfg.Hosts == nil {
		cfg.Hosts = []HostEntry{}
	}
	return cfg, nil
}

// Save writes the configuration to path, creating parent directories if needed.
func Save(path string, cfg Config) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}

	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}
