package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"mateusjdev/pong/internal/config"
	"mateusjdev/pong/internal/netcheck"
)

func TestImportHostsFromFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "hosts.csv")
	content := `# comment line
hostname,domain,note
pc01
pc02,domain2.local,Accounting
pc03.custom.local
pc04;domain1.local;Reception
::1
2001:db8::1
[fe80::1%12]
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write temp file: %v", err)
	}

	entries, err := importHostsFromFile(path, "domain1.local")
	if err != nil {
		t.Fatalf("importHostsFromFile failed: %v", err)
	}
	if len(entries) != 7 {
		t.Fatalf("got %d entries, want 7", len(entries))
	}
	if entries[0].FQDN() != "pc01.domain1.local" {
		t.Errorf("entry 0 = %+v", entries[0])
	}
	if entries[1].FQDN() != "pc02.domain2.local" || entries[1].Note != "Accounting" {
		t.Errorf("entry 1 = %+v", entries[1])
	}
	if entries[2].FQDN() != "pc03.custom.local" {
		t.Errorf("entry 2 = %+v", entries[2])
	}
	if entries[3].FQDN() != "pc04.domain1.local" || entries[3].Note != "Reception" {
		t.Errorf("entry 3 = %+v", entries[3])
	}
	if entries[4].Hostname != "::1" || entries[4].Domain != "" || entries[4].FQDN() != "::1" {
		t.Errorf("entry 4 = %+v", entries[4])
	}
	if entries[5].Hostname != "2001:db8::1" || entries[5].Domain != "" || entries[5].FQDN() != "2001:db8::1" {
		t.Errorf("entry 5 = %+v", entries[5])
	}
	if entries[6].Hostname != "fe80::1%12" || entries[6].Domain != "" || entries[6].FQDN() != "fe80::1%12" {
		t.Errorf("entry 6 = %+v", entries[6])
	}
}

func TestFormatRDPTarget(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"pc01.corp.local", "pc01.corp.local"},
		{"10.20.30.40", "10.20.30.40"},
		{"::1", "[::1]"},
		{"2001:db8::1", "[2001:db8::1]"},
		{"[2001:db8::1]", "[2001:db8::1]"},
		{"fe80::1%12", "[fe80::1%12]"},
		{"[fe80::1%12]", "[fe80::1%12]"},
		{"  ", ""},
	}
	for _, tc := range tests {
		if got := formatRDPTarget(tc.in); got != tc.want {
			t.Errorf("formatRDPTarget(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestRDPTargetForHost(t *testing.T) {
	host := config.HostEntry{Hostname: "pc01", Domain: "domain2.local"}
	cases := []struct {
		name string
		st   netcheck.HostState
		want string
	}{
		{
			name: "custom_dns_with_ip",
			st:   netcheck.HostState{ResolvedByCustomDNS: true, Ping: netcheck.PingResult{IP: "10.20.30.40"}},
			want: "10.20.30.40",
		},
		{
			name: "system_dns_with_ip",
			st:   netcheck.HostState{ResolvedByCustomDNS: false, Ping: netcheck.PingResult{IP: "10.20.30.40"}},
			want: "pc01.domain2.local",
		},
		{
			name: "custom_dns_without_ip",
			st:   netcheck.HostState{ResolvedByCustomDNS: true},
			want: "pc01.domain2.local",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := rdpTargetForHost(host, tc.st); got != tc.want {
				t.Errorf("rdpTargetForHost() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestUpdateSettingsModeDNSValidationAndSave(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	cfg := config.DefaultConfig()
	m := NewModel(cfgPath, cfg)
	m.openSettingsModal()

	// Reject hostname in DNS field.
	m.dom1DNSInput.SetValue("dc01.domain1.local")
	updated, _ := m.updateSettingsMode(tea.KeyMsg{Type: tea.KeyEnter})
	um := updated.(Model)
	if um.mode != modeSettings || !strings.Contains(um.modalError, "Domain 1 DNS:") {
		t.Fatalf("expected settings error for invalid DNS hostname, got mode=%v err=%q", um.mode, um.modalError)
	}

	// Reject explicit port in DNS field.
	um.dom1DNSInput.SetValue("10.10.0.1:53")
	updated, _ = um.updateSettingsMode(tea.KeyMsg{Type: tea.KeyEnter})
	um = updated.(Model)
	if um.mode != modeSettings || !strings.Contains(um.modalError, "Domain 1 DNS:") {
		t.Fatalf("expected settings error for DNS with port, got mode=%v err=%q", um.mode, um.modalError)
	}

	// Accept valid comma-separated IPv4/IPv6 addresses and normalize formatting.
	um.dom1DNSInput.SetValue(" 10.10.0.1 ,  10.10.0.2 ")
	um.dom2DNSInput.SetValue("fd00::01")
	updated, _ = um.updateSettingsMode(tea.KeyMsg{Type: tea.KeyEnter})
	um = updated.(Model)
	if um.mode != modeList || um.modalError != "" {
		t.Fatalf("expected settings save to succeed, got mode=%v err=%q", um.mode, um.modalError)
	}
	if um.cfg.DomainDNS[0] != "10.10.0.1, 10.10.0.2" || um.cfg.DomainDNS[1] != "fd00::1" {
		t.Fatalf("DomainDNS = %v, want [\"10.10.0.1, 10.10.0.2\" \"fd00::1\"]", um.cfg.DomainDNS)
	}

	loaded, err := config.Load(cfgPath)
	if err != nil {
		t.Fatalf("Load saved config: %v", err)
	}
	if loaded.DomainDNS != um.cfg.DomainDNS {
		t.Fatalf("persisted DomainDNS = %v, want %v", loaded.DomainDNS, um.cfg.DomainDNS)
	}
}
