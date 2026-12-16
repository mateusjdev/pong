package tui

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"mateusjdev/pong/internal/config"
	"mateusjdev/pong/internal/netcheck"
)

func makeTestItem(idx int, host, domain string, status netcheck.HostStatus, alive bool, latency time.Duration, user string) filteredItem {
	var sess *netcheck.UserSession
	if user != "" {
		sess = &netcheck.UserSession{Username: user}
	}
	return filteredItem{
		configIdx: idx,
		state: netcheck.HostState{
			Host:           config.HostEntry{Hostname: host, Domain: domain},
			Status:         status,
			Ping:           netcheck.PingResult{Alive: alive, Latency: latency},
			PrimarySession: sess,
		},
	}
}

func hostnamesOf(items []filteredItem) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.state.Host.Hostname
	}
	return out
}

func assertOrder(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("len = %d (%v), want %d (%v)", len(got), got, len(want), want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got order %v, want %v", got, want)
		}
	}
}

func TestSortByHostname(t *testing.T) {
	base := []filteredItem{
		makeTestItem(0, "pc-c", "a.local", netcheck.StatusFree, true, 5*time.Millisecond, ""),
		makeTestItem(1, "PC-a", "b.local", netcheck.StatusFree, true, 5*time.Millisecond, ""),
		makeTestItem(2, "pc-b", "a.local", netcheck.StatusFree, true, 5*time.Millisecond, ""),
	}

	asc := append([]filteredItem(nil), base...)
	sortItems(asc, sortHostname, false)
	assertOrder(t, hostnamesOf(asc), []string{"PC-a", "pc-b", "pc-c"})

	desc := append([]filteredItem(nil), base...)
	sortItems(desc, sortHostname, true)
	assertOrder(t, hostnamesOf(desc), []string{"pc-c", "pc-b", "PC-a"})

	none := append([]filteredItem(nil), base...)
	sortItems(none, sortNone, false)
	assertOrder(t, hostnamesOf(none), []string{"pc-c", "PC-a", "pc-b"})
}

func TestSortByDomainAndHostname(t *testing.T) {
	base := []filteredItem{
		makeTestItem(0, "pc-02", "beta.local", netcheck.StatusFree, true, 5*time.Millisecond, ""),
		makeTestItem(1, "pc-02", "alpha.local", netcheck.StatusFree, true, 5*time.Millisecond, ""),
		makeTestItem(2, "pc-01", "beta.local", netcheck.StatusFree, true, 5*time.Millisecond, ""),
		makeTestItem(3, "pc-01", "alpha.local", netcheck.StatusFree, true, 5*time.Millisecond, ""),
	}

	asc := append([]filteredItem(nil), base...)
	sortItems(asc, sortDomain, false)
	wantAsc := []string{"pc-01", "pc-02", "pc-01", "pc-02"}
	assertOrder(t, hostnamesOf(asc), wantAsc)
	if asc[0].state.Host.Domain != "alpha.local" || asc[2].state.Host.Domain != "beta.local" {
		t.Fatalf("unexpected domain order in asc: %+v", asc)
	}

	// When domain is descending, hostname remains ascending within each domain.
	desc := append([]filteredItem(nil), base...)
	sortItems(desc, sortDomain, true)
	wantDesc := []string{"pc-01", "pc-02", "pc-01", "pc-02"}
	assertOrder(t, hostnamesOf(desc), wantDesc)
	if desc[0].state.Host.Domain != "beta.local" || desc[2].state.Host.Domain != "alpha.local" {
		t.Fatalf("unexpected domain order in desc: %+v", desc)
	}
}

func TestSortByStatusAvailabilityPriority(t *testing.T) {
	base := []filteredItem{
		makeTestItem(0, "h-unk", "d", netcheck.StatusUnknown, false, 0, ""),
		makeTestItem(1, "h-chk", "d", netcheck.StatusChecking, false, 0, ""),
		makeTestItem(2, "h-err", "d", netcheck.StatusError, true, 2*time.Millisecond, ""),
		makeTestItem(3, "h-off", "d", netcheck.StatusOffline, false, 0, ""),
		makeTestItem(4, "h-disc", "d", netcheck.StatusDisconnected, true, 2*time.Millisecond, "u1"),
		makeTestItem(5, "h-use", "d", netcheck.StatusUsing, true, 2*time.Millisecond, "u2"),
		makeTestItem(6, "h-idle", "d", netcheck.StatusIdle, true, 2*time.Millisecond, "u3"),
		makeTestItem(7, "h-on", "d", netcheck.StatusOnline, true, 2*time.Millisecond, ""),
		makeTestItem(8, "h-free", "d", netcheck.StatusFree, true, 2*time.Millisecond, ""),
	}

	asc := append([]filteredItem(nil), base...)
	sortItems(asc, sortStatus, false)
	assertOrder(t, hostnamesOf(asc), []string{
		"h-free", "h-on", "h-idle", "h-use", "h-disc", "h-off", "h-err", "h-chk", "h-unk",
	})

	desc := append([]filteredItem(nil), base...)
	sortItems(desc, sortStatus, true)
	assertOrder(t, hostnamesOf(desc), []string{
		"h-unk", "h-chk", "h-err", "h-off", "h-disc", "h-use", "h-idle", "h-on", "h-free",
	})
}

func TestSortByPingMissingAlwaysBottom(t *testing.T) {
	base := []filteredItem{
		makeTestItem(0, "pc-off-b", "d", netcheck.StatusOffline, false, 0, ""),
		makeTestItem(1, "pc-slow", "d", netcheck.StatusFree, true, 50*time.Millisecond, ""),
		makeTestItem(2, "pc-chk", "d", netcheck.StatusChecking, true, 1*time.Millisecond, ""),
		makeTestItem(3, "pc-fast", "d", netcheck.StatusFree, true, 2*time.Millisecond, ""),
		makeTestItem(4, "pc-off-a", "d", netcheck.StatusOffline, false, 0, ""),
	}

	asc := append([]filteredItem(nil), base...)
	sortItems(asc, sortPing, false)
	assertOrder(t, hostnamesOf(asc), []string{"pc-fast", "pc-slow", "pc-chk", "pc-off-a", "pc-off-b"})

	desc := append([]filteredItem(nil), base...)
	sortItems(desc, sortPing, true)
	assertOrder(t, hostnamesOf(desc), []string{"pc-slow", "pc-fast", "pc-chk", "pc-off-a", "pc-off-b"})
}

func TestSortByUserMissingAlwaysBottom(t *testing.T) {
	base := []filteredItem{
		makeTestItem(0, "pc-empty-b", "d", netcheck.StatusFree, true, 5*time.Millisecond, ""),
		makeTestItem(1, "pc-zoe", "d", netcheck.StatusUsing, true, 5*time.Millisecond, "zoe"),
		makeTestItem(2, "pc-alice", "d", netcheck.StatusUsing, true, 5*time.Millisecond, "Alice"),
		makeTestItem(3, "pc-empty-a", "d", netcheck.StatusOffline, false, 0, ""),
	}

	asc := append([]filteredItem(nil), base...)
	sortItems(asc, sortUser, false)
	assertOrder(t, hostnamesOf(asc), []string{"pc-alice", "pc-zoe", "pc-empty-a", "pc-empty-b"})

	desc := append([]filteredItem(nil), base...)
	sortItems(desc, sortUser, true)
	assertOrder(t, hostnamesOf(desc), []string{"pc-zoe", "pc-alice", "pc-empty-a", "pc-empty-b"})
}

func TestColumnHeaderIndicators(t *testing.T) {
	m := NewModel("", config.DefaultConfig())

	if got := m.columnHeader("HOSTNAME", sortHostname); got != "HOSTNAME" {
		t.Fatalf("unsorted header = %q, want HOSTNAME", got)
	}

	m.cfg.Settings.SortBy = sortPing
	m.cfg.Settings.SortDesc = false
	if got := m.columnHeader("PING", sortPing); got != "PING ▲" {
		t.Fatalf("ping asc header = %q, want PING ▲", got)
	}
	if got := m.columnHeader("HOSTNAME", sortHostname); got != "HOSTNAME" {
		t.Fatalf("non-active hostname header = %q, want HOSTNAME", got)
	}

	m.cfg.Settings.SortBy = sortDomain
	m.cfg.Settings.SortDesc = true
	if got := m.columnHeader("DOMAIN", sortDomain); got != "DOMAIN ▼" {
		t.Fatalf("domain desc header = %q, want DOMAIN ▼", got)
	}
	if got := m.columnHeader("HOSTNAME", sortHostname); got != "HOSTNAME ▲" {
		t.Fatalf("domain secondary hostname header = %q, want HOSTNAME ▲", got)
	}
}

func TestOrderSubmenuToggleResetAndPersist(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	cfg := config.DefaultConfig()
	cfg.Hosts = []config.HostEntry{
		{Hostname: "pc-b", Domain: "beta.local"},
		{Hostname: "pc-a", Domain: "alpha.local"},
	}
	m := NewModel(cfgPath, cfg)
	m.cursor = 1

	sendKey := func(k string) {
		updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)})
		m = updated.(Model)
	}

	// Open order menu
	sendKey("o")
	if m.submenu != submenuOrder {
		t.Fatalf("submenu = %v, want submenuOrder", m.submenu)
	}
	if !strings.Contains(m.viewFooter(), "Order >") {
		t.Fatalf("footer = %q, expected Order submenu prompt", m.viewFooter())
	}

	// Select hostname asc -> resets cursor to 0
	sendKey("h")
	if m.cfg.Settings.SortBy != sortHostname || m.cfg.Settings.SortDesc {
		t.Fatalf("sort = (%q, %v), want (hostname, false)", m.cfg.Settings.SortBy, m.cfg.Settings.SortDesc)
	}
	if m.cursor != 0 {
		t.Fatalf("cursor = %d, want 0 after manual sort change", m.cursor)
	}

	// Select hostname again -> toggles to desc
	sendKey("o")
	sendKey("h")
	if m.cfg.Settings.SortBy != sortHostname || !m.cfg.Settings.SortDesc {
		t.Fatalf("sort = (%q, %v), want (hostname, true)", m.cfg.Settings.SortBy, m.cfg.Settings.SortDesc)
	}

	// Verify persisted to config file
	loaded, err := config.Load(cfgPath)
	if err != nil {
		t.Fatalf("config.Load failed: %v", err)
	}
	if loaded.Settings.SortBy != sortHostname || !loaded.Settings.SortDesc {
		t.Fatalf("persisted sort = (%q, %v), want (hostname, true)", loaded.Settings.SortBy, loaded.Settings.SortDesc)
	}

	// Reset via x
	sendKey("o")
	sendKey("x")
	if m.cfg.Settings.SortBy != sortNone || m.cfg.Settings.SortDesc {
		t.Fatalf("sort after reset = (%q, %v), want (\"\", false)", m.cfg.Settings.SortBy, m.cfg.Settings.SortDesc)
	}
}

func TestLiveUpdatePreservesSelectedHost(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Settings.SortBy = sortPing
	cfg.Hosts = []config.HostEntry{
		{Hostname: "pc-1", Domain: "d.local"},
		{Hostname: "pc-2", Domain: "d.local"},
		{Hostname: "pc-3", Domain: "d.local"},
	}
	m := NewModel("", cfg)
	m.states[hostKey(cfg.Hosts[0])] = netcheck.HostState{Host: cfg.Hosts[0], Status: netcheck.StatusFree, Ping: netcheck.PingResult{Alive: true, Latency: 10 * time.Millisecond}}
	m.states[hostKey(cfg.Hosts[1])] = netcheck.HostState{Host: cfg.Hosts[1], Status: netcheck.StatusFree, Ping: netcheck.PingResult{Alive: true, Latency: 20 * time.Millisecond}}
	m.states[hostKey(cfg.Hosts[2])] = netcheck.HostState{Host: cfg.Hosts[2], Status: netcheck.StatusFree, Ping: netcheck.PingResult{Alive: true, Latency: 30 * time.Millisecond}}

	// Cursor selects pc-2 (index 1: 10ms, 20ms, 30ms)
	m.cursor = 1
	if got := m.selectedHostKey(); got != hostKey(cfg.Hosts[1]) {
		t.Fatalf("initial selectedHostKey = %q, want %q", got, hostKey(cfg.Hosts[1]))
	}

	// Live update makes pc-2 slowest (50ms), moving it to index 2.
	updated, _ := m.Update(hostCheckedMsg{
		result: netcheck.HostState{
			Host:   cfg.Hosts[1],
			Status: netcheck.StatusFree,
			Ping:   netcheck.PingResult{Alive: true, Latency: 50 * time.Millisecond},
		},
	})
	m = updated.(Model)

	if m.cursor != 2 {
		t.Fatalf("cursor = %d, want 2 (following pc-2)", m.cursor)
	}
	if got := m.selectedHostKey(); got != hostKey(cfg.Hosts[1]) {
		t.Fatalf("selectedHostKey after update = %q, want %q", got, hostKey(cfg.Hosts[1]))
	}
}
