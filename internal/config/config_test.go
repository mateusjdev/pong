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
