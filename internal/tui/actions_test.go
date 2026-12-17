package tui

import (
	"os"
	"path/filepath"
	"testing"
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
