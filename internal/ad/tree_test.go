package ad

import (
	"testing"
)

func TestDomainToBaseDN(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"corp.local", "DC=corp,DC=local"},
		{"  sub.example.com. ", "DC=sub,DC=example,DC=com"},
		{"", ""},
	}
	for _, tc := range tests {
		if got := DomainToBaseDN(tc.in); got != tc.want {
			t.Errorf("DomainToBaseDN(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestExtractHostname(t *testing.T) {
	cases := []struct {
		name   string
		rec    ComputerRecord
		domain string
		want   string
	}{
		{
			name:   "dns_matches_domain_long_name",
			rec:    ComputerRecord{CN: "VERY-LONG-HOSTN", DNSHostName: "very-long-hostname-01.corp.local"},
			domain: "corp.local",
			want:   "very-long-hostname-01",
		},
		{
			name:   "dns_different_domain_falls_back_to_cn",
			rec:    ComputerRecord{CN: "PC-01", DNSHostName: "pc-01.other.local"},
			domain: "corp.local",
			want:   "PC-01",
		},
		{
			name:   "fallback_to_name",
			rec:    ComputerRecord{Name: "PC-02", SAMAccountName: "PC-02$"},
			domain: "corp.local",
			want:   "PC-02",
		},
		{
			name:   "fallback_to_sam_without_dollar",
			rec:    ComputerRecord{SAMAccountName: "PC-03$"},
			domain: "corp.local",
			want:   "PC-03",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ExtractHostname(tc.rec, tc.domain); got != tc.want {
				t.Errorf("ExtractHostname() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestParseContainerPath(t *testing.T) {
	segs, rel, err := ParseContainerPath(`CN=PC-01,OU=Sales\, West,OU=Matriz,DC=corp,DC=local`, "dc=corp,dc=local")
	if err != nil {
		t.Fatalf("ParseContainerPath failed: %v", err)
	}
	if rel != "Matriz/Sales, West" {
		t.Fatalf("rel = %q, want %q", rel, "Matriz/Sales, West")
	}
	if len(segs) != 2 || segs[0].Label != "Matriz" || segs[1].Label != "Sales, West" {
		t.Fatalf("segs = %+v", segs)
	}

	segs, rel, err = ParseContainerPath("CN=PC-02,CN=Computers,DC=corp,DC=local", "DC=corp,DC=local")
	if err != nil || rel != "Computers" || len(segs) != 1 {
		t.Fatalf("Computers container = (%+v, %q, %v)", segs, rel, err)
	}

	segs, rel, err = ParseContainerPath("CN=PC-ROOT,DC=corp,DC=local", "DC=corp,DC=local")
	if err != nil || rel != "" || len(segs) != 0 {
		t.Fatalf("root computer = (%+v, %q, %v)", segs, rel, err)
	}

	if _, _, err := ParseContainerPath("CN=PC-01,DC=other,DC=local", "DC=corp,DC=local"); err == nil {
		t.Error("expected error when DN is outside baseDN")
	}
}

func TestBuildTreeSelectionFilterAndSkipped(t *testing.T) {
	records := []ComputerRecord{
		{DN: "CN=PC-FIN-01,OU=Financeiro,OU=Matriz,DC=corp,DC=local", CN: "PC-FIN-01"},
		{DN: "CN=PC-FIN-02,OU=Financeiro,OU=Matriz,DC=corp,DC=local", CN: "PC-FIN-02"},
		{DN: "CN=PC-FIN-03,OU=Financeiro,OU=Matriz,DC=corp,DC=local", CN: "PC-FIN-03"},
		{DN: "CN=PC-FIN-01,OU=Financeiro,OU=Matriz,DC=corp,DC=local", CN: "PC-FIN-01"}, // duplicate
		{DN: "CN=PC-HR-01,OU=RH,OU=Matriz,DC=corp,DC=local", CN: "PC-HR-01"},
		{DN: "CN=PC-COMP-01,CN=Computers,DC=corp,DC=local", CN: "PC-COMP-01"},
	}
	existing := map[string]bool{
		"pc-fin-02.corp.local": true,
		"pc-hr-01.corp.local":  true,
	}

	root := BuildTree("corp.local", "DC=corp,DC=local", records, existing)
	if !root.Expanded {
		t.Fatal("root should start expanded")
	}
	if root.NewCount != 3 || root.ExistingCount != 2 {
		t.Fatalf("root counts = (%d new, %d existing), want (3, 2)", root.NewCount, root.ExistingCount)
	}
	// Containers sorted alphabetically: Computers, Matriz
	if len(root.Children) != 2 || root.Children[0].Label != "Computers" || root.Children[1].Label != "Matriz" {
		t.Fatalf("unexpected root children: %+v", root.Children)
	}
	if root.Children[0].Expanded || root.Children[1].Expanded {
		t.Fatal("child containers should start collapsed")
	}

	matriz := root.Children[1]
	fin := matriz.Children[0] // Financeiro
	hr := matriz.Children[1]  // RH
	if fin.NewCount != 2 || fin.ExistingCount != 1 {
		t.Fatalf("Financeiro counts = (%d, %d), want (2, 1)", fin.NewCount, fin.ExistingCount)
	}
	if hr.NewCount != 0 || hr.ExistingCount != 1 {
		t.Fatalf("RH counts = (%d, %d), want (0, 1)", hr.NewCount, hr.ExistingCount)
	}

	// Initially collapsed: only root, Computers, Matriz
	rows := VisibleRows(root, "")
	if len(rows) != 3 {
		t.Fatalf("initial visible rows = %d, want 3", len(rows))
	}

	// Select Financeiro -> selects PC-FIN-01 and PC-FIN-03, ignores PC-FIN-02 [exists]
	ToggleNode(fin)
	if NodeCheckState(fin) != CheckAll {
		t.Fatalf("Financeiro state = %v, want CheckAll", NodeCheckState(fin))
	}
	if NodeCheckState(root) != CheckPartial {
		t.Fatalf("root state = %v, want CheckPartial", NodeCheckState(root))
	}
	if got := SkippedExistingCount(root); got != 1 {
		t.Fatalf("SkippedExistingCount = %d, want 1", got)
	}

	// Uncheck PC-FIN-03 -> Financeiro becomes CheckPartial, SkippedExistingCount becomes 0
	ToggleNode(fin.Children[2])
	if NodeCheckState(fin) != CheckPartial {
		t.Fatalf("Financeiro state after uncheck = %v, want CheckPartial", NodeCheckState(fin))
	}
	if got := SkippedExistingCount(root); got != 0 {
		t.Fatalf("SkippedExistingCount after partial = %d, want 0", got)
	}

	// Attempting to toggle existing node PC-FIN-02 does nothing
	ToggleNode(fin.Children[1])
	if fin.Children[1].Selected {
		t.Fatal("existing computer must not be selectable")
	}

	// SelectedEntries carries relative OU path as Note
	entries := SelectedEntries(root)
	if len(entries) != 1 || entries[0].Hostname != "PC-FIN-01" || entries[0].Domain != "corp.local" || entries[0].Note != "Matriz/Financeiro" {
		t.Fatalf("SelectedEntries = %+v", entries)
	}

	// Filter keeps ancestors visible even when collapsed
	filtered := VisibleRows(root, "fin-03")
	if len(filtered) != 4 { // root -> Matriz -> Financeiro -> PC-FIN-03
		t.Fatalf("filtered rows = %d, want 4", len(filtered))
	}
	if filtered[3].Node.Hostname != "PC-FIN-03" || !filtered[3].Matched {
		t.Fatalf("last filtered row = %+v", filtered[3])
	}

	// ToggleAllVisible on filtered rows selects PC-FIN-03 (making Financeiro CheckAll)
	ToggleAllVisible(filtered)
	if !fin.Children[2].Selected {
		t.Fatal("ToggleAllVisible should select visible non-existing PC-FIN-03")
	}
	if NodeCheckState(fin) != CheckAll {
		t.Fatalf("Financeiro state = %v, want CheckAll", NodeCheckState(fin))
	}
}
