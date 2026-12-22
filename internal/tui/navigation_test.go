package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"mateusjdev/pong/internal/config"
	"mateusjdev/pong/internal/version"
)

func makeHosts(n int) []config.HostEntry {
	hosts := make([]config.HostEntry, n)
	for i := range n {
		hosts[i] = config.HostEntry{
			Hostname: fmt.Sprintf("pc-%02d", i+1),
			Domain:   "corp.local",
		}
	}
	return hosts
}

func runeKey(r rune) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}
}

func TestListTopBottomNavigation(t *testing.T) {
	// height=20 -> tableVisibleRows() = 4; use 10 hosts so scrolling is exercised.
	m := makeTestModel(100, 20, makeHosts(10), nil)
	m.cfg.Settings.SortBy = sortHostname
	m.cfg.Settings.SortDesc = false
	maxRows := m.tableVisibleRows()
	if maxRows >= 10 {
		t.Fatalf("expected scrollable list, got tableVisibleRows()=%d", maxRows)
	}

	// Single 'g' sets pendingG, returns tick cmd, does not move cursor.
	m.cursor = 3
	m.scrollOffset = 1
	updated, cmd := m.Update(runeKey('g'))
	m = updated.(Model)
	if !m.pendingG || cmd == nil || m.cursor != 3 || m.scrollOffset != 1 {
		t.Fatalf("after first g: pendingG=%v cmdNil=%v cursor=%d scroll=%d", m.pendingG, cmd == nil, m.cursor, m.scrollOffset)
	}

	// Second 'g' jumps to top and clears pendingG.
	updated, _ = m.Update(runeKey('g'))
	m = updated.(Model)
	if m.pendingG || m.cursor != 0 || m.scrollOffset != 0 {
		t.Fatalf("after gg: pendingG=%v cursor=%d scroll=%d, want false/0/0", m.pendingG, m.cursor, m.scrollOffset)
	}

	// 'G' jumps to bottom and scrolls so the last row is visible.
	updated, _ = m.Update(runeKey('G'))
	m = updated.(Model)
	wantScroll := 10 - maxRows
	if m.cursor != 9 || m.scrollOffset != wantScroll {
		t.Fatalf("after G: cursor=%d scroll=%d, want 9/%d", m.cursor, m.scrollOffset, wantScroll)
	}

	// Home jumps to top; End jumps to bottom.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyHome})
	m = updated.(Model)
	if m.cursor != 0 || m.scrollOffset != 0 {
		t.Fatalf("after Home: cursor=%d scroll=%d, want 0/0", m.cursor, m.scrollOffset)
	}

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnd})
	m = updated.(Model)
	if m.cursor != 9 || m.scrollOffset != wantScroll {
		t.Fatalf("after End: cursor=%d scroll=%d, want 9/%d", m.cursor, m.scrollOffset, wantScroll)
	}
}

func TestListPendingGCancelAndTimeout(t *testing.T) {
	m := makeTestModel(100, 20, makeHosts(10), nil)

	// 'g' followed by 'j' cancels pendingG immediately and still moves down.
	m.cursor = 2
	updated, _ := m.Update(runeKey('g'))
	m = updated.(Model)
	seq1 := m.pendingGSeq

	updated, _ = m.Update(runeKey('j'))
	m = updated.(Model)
	if m.pendingG || m.cursor != 3 {
		t.Fatalf("after g then j: pendingG=%v cursor=%d, want false/3", m.pendingG, m.cursor)
	}

	// New 'g' must not be canceled by stale clearPendingGMsg from seq1.
	updated, _ = m.Update(runeKey('g'))
	m = updated.(Model)
	seq2 := m.pendingGSeq
	updated, _ = m.Update(clearPendingGMsg{seq: seq1})
	m = updated.(Model)
	if !m.pendingG {
		t.Fatalf("stale clearPendingGMsg(seq=%d) cleared newer pendingG(seq=%d)", seq1, seq2)
	}

	// Matching clearPendingGMsg clears pendingG, so the next 'g' starts a fresh sequence.
	updated, _ = m.Update(clearPendingGMsg{seq: seq2})
	m = updated.(Model)
	if m.pendingG {
		t.Fatal("expected matching clearPendingGMsg to clear pendingG")
	}
	updated, cmd := m.Update(runeKey('g'))
	m = updated.(Model)
	if !m.pendingG || cmd == nil || m.cursor != 3 {
		t.Fatalf("after timeout then g: pendingG=%v cmdNil=%v cursor=%d", m.pendingG, cmd == nil, m.cursor)
	}

	// 'g' followed by 'G' clears pendingG and jumps to bottom.
	updated, _ = m.Update(runeKey('G'))
	m = updated.(Model)
	if m.pendingG || m.cursor != 9 {
		t.Fatalf("after g then G: pendingG=%v cursor=%d, want false/9", m.pendingG, m.cursor)
	}

	// 'g' followed by 'a' clears pendingG and opens submenuAdd.
	updated, _ = m.Update(runeKey('g'))
	m = updated.(Model)
	updated, _ = m.Update(runeKey('a'))
	m = updated.(Model)
	if m.pendingG || m.submenu != submenuAdd {
		t.Fatalf("after g then a: pendingG=%v submenu=%v, want false/submenuAdd", m.pendingG, m.submenu)
	}
}

func TestListTopBottomEmptyAndFiltered(t *testing.T) {
	empty := makeTestModel(100, 20, nil, nil)
	for _, msg := range []tea.KeyMsg{
		runeKey('g'), runeKey('g'),
		runeKey('G'),
		{Type: tea.KeyHome},
		{Type: tea.KeyEnd},
	} {
		updated, _ := empty.Update(msg)
		empty = updated.(Model)
		if empty.cursor != 0 || empty.scrollOffset != 0 {
			t.Fatalf("empty list key %q: cursor=%d scroll=%d, want 0/0", msg.String(), empty.cursor, empty.scrollOffset)
		}
	}

	hosts := []config.HostEntry{
		{Hostname: "web-01", Domain: "corp.local"},
		{Hostname: "db-01", Domain: "corp.local"},
		{Hostname: "web-02", Domain: "corp.local"},
		{Hostname: "app-01", Domain: "corp.local"},
		{Hostname: "web-03", Domain: "corp.local"},
	}
	m := makeTestModel(100, 20, hosts, nil)
	m.filterInput.SetValue("web-")
	if got := len(m.filteredHosts()); got != 3 {
		t.Fatalf("filtered count = %d, want 3", got)
	}

	updated, _ := m.Update(runeKey('G'))
	m = updated.(Model)
	if m.cursor != 2 {
		t.Fatalf("filtered G: cursor=%d, want 2", m.cursor)
	}

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyHome})
	m = updated.(Model)
	if m.cursor != 0 {
		t.Fatalf("filtered Home: cursor=%d, want 0", m.cursor)
	}

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnd})
	m = updated.(Model)
	if m.cursor != 2 {
		t.Fatalf("filtered End: cursor=%d, want 2", m.cursor)
	}
}

func TestHelpModalAndFooterNavigationHints(t *testing.T) {
	m := makeTestModel(100, 30, nil, nil)
	help := m.viewHelpModal()
	if !strings.Contains(help, "Home/End, gg/G  Jump to top / bottom") {
		t.Fatalf("help modal missing gg/G entry:\n%s", help)
	}
	if !strings.Contains(help, version.Version) {
		t.Fatalf("help modal missing version %q:\n%s", version.Version, help)
	}

	lines := strings.Split(help, "\n")
	// 17 content lines + 2 vertical padding lines + 2 border lines = 21.
	if len(lines) != 21 {
		t.Fatalf("help modal wrapped or changed height: got %d lines, want 21:\n%s", len(lines), help)
	}
	for i, line := range lines {
		if w := lipgloss.Width(line); w > 88 {
			t.Errorf("help modal line %d width %d > 88: %q", i, w, line)
		}
	}

	footer := m.viewFooter()
	for _, forbidden := range []string{"gg", "Home", "End"} {
		if strings.Contains(footer, forbidden) {
			t.Errorf("main footer must not mention %q: %q", forbidden, footer)
		}
	}
}
