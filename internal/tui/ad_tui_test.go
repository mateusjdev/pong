package tui

import (
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"mateusjdev/pong/internal/ad"
	"mateusjdev/pong/internal/config"
)

func TestSubmenuAddOpensADConnect(t *testing.T) {
	m := makeTestModel(100, 30, nil, nil)
	m.cfg.Domains = [2]string{"nonexistent-domain-1.invalid", "nonexistent-domain-2.invalid"}

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	m = updated.(Model)
	if m.submenu != submenuAdd {
		t.Fatalf("expected submenuAdd, got %v", m.submenu)
	}
	if !strings.Contains(m.viewFooter(), "d:Import AD") {
		t.Fatalf("footer missing d:Import AD: %q", m.viewFooter())
	}

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	m = updated.(Model)
	if m.mode != modeADConnect {
		t.Fatalf("expected modeADConnect, got %v", m.mode)
	}

	// Switch protocol to LDAP -> skipTLS (focus 3) should disappear from focusable list.
	m.adConnectFocus = 2
	updated, _ = m.updateADConnectMode(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{' '}})
	m = updated.(Model)
	if m.adProtocol != ad.ProtocolLDAP {
		t.Fatalf("expected ProtocolLDAP, got %v", m.adProtocol)
	}
	for _, f := range m.adConnectFocusable() {
		if f == 3 {
			t.Fatal("skipTLS must not be focusable on plain LDAP")
		}
	}
}

func TestMergeImportedHostsPreservesExisting(t *testing.T) {
	existing := []config.HostEntry{
		{Hostname: "PC-01", Domain: "corp.local", Note: "Manual Note", PingOnly: true},
	}
	incoming := []config.HostEntry{
		{Hostname: "pc-01", Domain: "CORP.LOCAL", Note: "OU/FromAD"},
		{Hostname: "PC-02", Domain: "corp.local", Note: "Matriz/Financeiro"},
		{Hostname: "PC-02", Domain: "corp.local", Note: "DuplicateInBatch"},
	}

	merged, added, skipped := mergeImportedHosts(existing, incoming)
	if skipped != 2 {
		t.Fatalf("skipped = %d, want 2", skipped)
	}
	if len(added) != 1 || added[0].Hostname != "PC-02" {
		t.Fatalf("added = %+v", added)
	}
	if len(merged) != 2 {
		t.Fatalf("merged len = %d, want 2", len(merged))
	}
	if merged[0].Note != "Manual Note" || !merged[0].PingOnly {
		t.Fatalf("existing entry was modified: %+v", merged[0])
	}
}

func TestADTreeNavigationFilterAndImport(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	cfg := config.DefaultConfig()
	cfg.Domains = [2]string{"corp.local", "other.local"}
	cfg.Hosts = []config.HostEntry{
		{Hostname: "PC-FIN-02", Domain: "corp.local", Note: "KeepMe", PingOnly: true},
	}

	records := []ad.ComputerRecord{
		{DN: "CN=PC-FIN-01,OU=Financeiro,OU=Matriz,DC=corp,DC=local", CN: "PC-FIN-01"},
		{DN: "CN=PC-FIN-02,OU=Financeiro,OU=Matriz,DC=corp,DC=local", CN: "PC-FIN-02"},
		{DN: "CN=PC-TI-01,OU=TI,DC=corp,DC=local", CN: "PC-TI-01"},
	}
	existing := map[string]bool{"pc-fin-02.corp.local": true}

	m := NewModel(cfgPath, cfg)
	m.width = 100
	m.height = 30
	m.mode = modeADTree
	m.adTree = ad.BuildTree("corp.local", "DC=corp,DC=local", records, existing)
	m.adTreeDomain = "corp.local"
	m.adTreeDC = "dc01.corp.local"
	m.adTreeBaseDN = "DC=corp,DC=local"

	// Move down to Matriz (index 1), expand (right), move to Financeiro (index 2), toggle (space).
	for _, key := range []tea.KeyMsg{
		{Type: tea.KeyDown},
		{Type: tea.KeyRight},
		{Type: tea.KeyDown},
		{Type: tea.KeyRunes, Runes: []rune{' '}},
	} {
		updated, _ := m.updateADTreeMode(key)
		m = updated.(Model)
	}
	if ad.SelectedCount(m.adTree) != 1 {
		t.Fatalf("expected 1 selected computer, got %d", ad.SelectedCount(m.adTree))
	}

	// Confirm import ('i') -> adds only PC-FIN-01 with OU path Note, preserves PC-FIN-02, schedules check for 1 new host.
	updated, cmd := m.updateADTreeMode(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'i'}})
	m = updated.(Model)
	if m.mode != modeList {
		t.Fatalf("expected modeList after import, got %v", m.mode)
	}
	if cmd == nil {
		t.Fatal("expected non-nil command to check newly imported hosts")
	}
	if m.checkingImported != 1 {
		t.Fatalf("checkingImported = %d, want 1", m.checkingImported)
	}
	if len(m.cfg.Hosts) != 2 {
		t.Fatalf("hosts len = %d, want 2", len(m.cfg.Hosts))
	}
	if m.cfg.Hosts[0].Note != "KeepMe" || !m.cfg.Hosts[0].PingOnly {
		t.Fatalf("existing host changed: %+v", m.cfg.Hosts[0])
	}
	if m.cfg.Hosts[1].Hostname != "PC-FIN-01" || m.cfg.Hosts[1].Note != "Matriz/Financeiro" {
		t.Fatalf("imported host = %+v", m.cfg.Hosts[1])
	}
	if !strings.Contains(m.toastMsg, "Imported 1 new host(s), skipped 1 existing") {
		t.Fatalf("unexpected toast: %q", m.toastMsg)
	}

	loaded, err := config.Load(cfgPath)
	if err != nil || len(loaded.Hosts) != 2 {
		t.Fatalf("persisted config load = (%+v, %v)", loaded.Hosts, err)
	}
}

func TestADViewsFitDimensions(t *testing.T) {
	records := []ad.ComputerRecord{
		{DN: "CN=VERY-LONG-WORKSTATION-NAME-01,OU=Very Long Department Name Here,DC=corp,DC=local", CN: "VERY-LONG-WORKSTATION-NAME-01"},
		{DN: "CN=PC-EXISTING-01,OU=Very Long Department Name Here,DC=corp,DC=local", CN: "PC-EXISTING-01"},
	}
	existing := map[string]bool{"pc-existing-01.corp.local": true}

	for _, sz := range [][2]int{{60, 20}, {80, 24}, {100, 30}} {
		w, h := sz[0], sz[1]
		m := makeTestModel(w, h, nil, nil)
		m.cfg.Domains = [2]string{"corp.local", "other.local"}
		m.mode = modeADConnect
		m.adCredErr = strings.Repeat("credential error detail ", 5)
		m.modalError = strings.Repeat("connection failure detail ", 5)

		connView := m.viewADConnectModal()
		connLines := strings.Split(connView, "\n")
		if len(connLines) > h {
			t.Errorf("%dx%d connect modal height %d > %d", w, h, len(connLines), h)
		}

		m.mode = modeADTree
		m.adTree = ad.BuildTree("corp.local", "DC=corp,DC=local", records, existing)
		m.adTree.Children[0].Expanded = true
		m.adTreeDomain = "corp.local"
		m.adTreeDC = "dc01.corp.local"
		m.adTreeBaseDN = "DC=corp,DC=local"
		m.adTreeFilterMode = true
		m.toastMsg = strings.Repeat("long toast message ", 5)

		treeView := m.View()
		treeLines := strings.Split(treeView, "\n")
		if len(treeLines) != h {
			t.Errorf("%dx%d tree view height %d != %d", w, h, len(treeLines), h)
		}
		for i, line := range treeLines {
			if lw := lipgloss.Width(line); lw > w-1 {
				t.Errorf("%dx%d tree line %d width %d > %d: %q", w, h, i, lw, w-1, line)
			}
		}
	}
}
