package config

import (
	"path/filepath"
	"testing"
)

func TestHostEntryFQDN(t *testing.T) {
	tests := []struct {
		entry HostEntry
		want  string
	}{
		{HostEntry{Hostname: "pc01", Domain: "corp.local"}, "pc01.corp.local"},
		{HostEntry{Hostname: "pc01.other.local", Domain: "corp.local"}, "pc01.other.local"},
		{HostEntry{Hostname: "pc01", Domain: ""}, "pc01"},
		{HostEntry{Hostname: "  pc02  ", Domain: " ad2.local "}, "pc02.ad2.local"},
		{HostEntry{Hostname: "::1", Domain: "corp.local"}, "::1"},
		{HostEntry{Hostname: "2001:db8::1", Domain: "corp.local"}, "2001:db8::1"},
		{HostEntry{Hostname: "[2001:db8::1]", Domain: "corp.local"}, "2001:db8::1"},
		{HostEntry{Hostname: "fe80::1%12", Domain: "corp.local"}, "fe80::1%12"},
	}

	for _, tc := range tests {
		if got := tc.entry.FQDN(); got != tc.want {
			t.Errorf("FQDN(%+v) = %q, want %q", tc.entry, got, tc.want)
		}
	}
}

func TestSaveAndLoad(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sub", "config.json")

	cfg := DefaultConfig()
	cfg.Domains = [2]string{"alpha.local", "beta.local"}
	cfg.DomainCreds = [2]string{"", "pong-beta"}
	cfg.DomainDNS = [2]string{"10.1.0.1", "10.2.0.1, 10.2.0.2"}
	cfg.Settings.RefreshIntervalSec = 45
	cfg.Settings.IdleThresholdMin = 10
	cfg.Settings.SortBy = "domain"
	cfg.Settings.SortDesc = true
	cfg.Hosts = []HostEntry{
		{Hostname: "ws-01", Domain: "alpha.local", Note: "Finance"},
		{Hostname: "ws-02", Domain: "beta.local"},
	}

	if err := Save(path, cfg); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	if loaded.Domains != cfg.Domains {
		t.Errorf("Domains = %v, want %v", loaded.Domains, cfg.Domains)
	}
	if loaded.DomainCreds != cfg.DomainCreds {
		t.Errorf("DomainCreds = %v, want %v", loaded.DomainCreds, cfg.DomainCreds)
	}
	if loaded.DomainDNS != cfg.DomainDNS {
		t.Errorf("DomainDNS = %v, want %v", loaded.DomainDNS, cfg.DomainDNS)
	}
	if servers, err := loaded.DNSServers(HostEntry{Hostname: "ws-02", Domain: "BETA.LOCAL"}); err != nil || len(servers) != 2 || servers[0] != "10.2.0.1" || servers[1] != "10.2.0.2" {
		t.Errorf("DNSServers(beta) = (%v, %v), want ([10.2.0.1 10.2.0.2], nil)", servers, err)
	}
	if servers, err := loaded.DNSServers(HostEntry{Hostname: "ws-03", Domain: "other.local"}); err != nil || len(servers) != 0 {
		t.Errorf("DNSServers(other) = (%v, %v), want ([], nil)", servers, err)
	}
	if got := loaded.ExplicitCredTarget(HostEntry{Hostname: "ws-02", Domain: "beta.local"}); got != "pong-beta" {
		t.Errorf("ExplicitCredTarget = %q, want pong-beta", got)
	}
	if got := loaded.ExplicitCredTarget(HostEntry{Hostname: "ws-01", Domain: "alpha.local"}); got != "" {
		t.Errorf("ExplicitCredTarget = %q, want empty", got)
	}
	if loaded.Settings.RefreshIntervalSec != 45 || loaded.Settings.IdleThresholdMin != 10 {
		t.Errorf("Settings = %+v, want %+v", loaded.Settings, cfg.Settings)
	}
	if loaded.Settings.SortBy != "domain" || !loaded.Settings.SortDesc {
		t.Errorf("Sort settings = (%q, %v), want (\"domain\", true)", loaded.Settings.SortBy, loaded.Settings.SortDesc)
	}
	if len(loaded.Hosts) != 2 || loaded.Hosts[0].FQDN() != "ws-01.alpha.local" {
		t.Errorf("Hosts = %+v, want 2 hosts", loaded.Hosts)
	}
}

func TestLoadSanitizesInvalidSortBy(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")

	cfg := DefaultConfig()
	cfg.Settings.SortBy = "invalid_col"
	cfg.Settings.SortDesc = true
	if err := Save(path, cfg); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if loaded.Settings.SortBy != "" || loaded.Settings.SortDesc {
		t.Errorf("Sort settings = (%q, %v), want (\"\", false)", loaded.Settings.SortBy, loaded.Settings.SortDesc)
	}
}

func TestIsIPLiteral(t *testing.T) {
	tests := []struct {
		in   string
		want bool
	}{
		{"10.20.30.40", true},
		{"::1", true},
		{"[2001:db8::1]", true},
		{"fe80::1%12", true},
		{"[10.20.30.40]", false},
		{"pc01.corp.local", false},
		{"pc01", false},
		{"", false},
	}
	for _, tc := range tests {
		if got := IsIPLiteral(tc.in); got != tc.want {
			t.Errorf("IsIPLiteral(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestParseDNSServers(t *testing.T) {
	valid := []struct {
		raw  string
		want []string
	}{
		{"", nil},
		{"   ", nil},
		{"10.10.0.1", []string{"10.10.0.1"}},
		{" 10.10.0.1 , fd00::01 ", []string{"10.10.0.1", "fd00::1"}},
		{"fe80::1%12, 192.168.1.1", []string{"fe80::1%12", "192.168.1.1"}},
	}
	for _, tc := range valid {
		got, err := ParseDNSServers(tc.raw)
		if err != nil {
			t.Errorf("ParseDNSServers(%q) unexpected error: %v", tc.raw, err)
			continue
		}
		if len(got) != len(tc.want) {
			t.Errorf("ParseDNSServers(%q) = %v, want %v", tc.raw, got, tc.want)
			continue
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Errorf("ParseDNSServers(%q)[%d] = %q, want %q", tc.raw, i, got[i], tc.want[i])
			}
		}
	}

	invalid := []string{
		"dns.corp.local",
		"10.10.0.1:53",
		"10.10.0.1, ",
		"10.10.0.1,,10.10.0.2",
		",10.10.0.1",
		"999.0.0.1",
	}
	for _, raw := range invalid {
		if got, err := ParseDNSServers(raw); err == nil {
			t.Errorf("ParseDNSServers(%q) = %v, want error", raw, got)
		}
	}
}
