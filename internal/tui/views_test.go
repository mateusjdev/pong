package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"

	"mateusjdev/pong/internal/config"
	"mateusjdev/pong/internal/netcheck"
)

func makeTestModel(width, height int, hosts []config.HostEntry, states map[string]netcheck.HostState) Model {
	cfg := config.DefaultConfig()
	cfg.Hosts = hosts
	m := NewModel("", cfg)
	m.width = width
	m.height = height
	for k, v := range states {
		m.states[k] = v
	}
	return m
}

func TestViewDetailPaneFixedHeight(t *testing.T) {
	host := config.HostEntry{Hostname: "pc01", Domain: "corp.local"}
	key := hostKey(host)

	makeSessions := func(n int) []netcheck.UserSession {
		out := make([]netcheck.UserSession, n)
		for i := range n {
			out[i] = netcheck.UserSession{
				Username:    "user",
				SessionName: "rdp-tcp",
				ID:          i + 1,
				State:       "Active",
				IdleTimeRaw: "none",
				LogonTime:   "12/14/2026 09:00",
			}
		}
		return out
	}

	cases := []struct {
		name     string
		hosts    []config.HostEntry
		state    netcheck.HostState
		wantText string
	}{
		{
			name:     "empty",
			hosts:    nil,
			wantText: "Select a computer to view session details.",
		},
		{
			name:  "offline",
			hosts: []config.HostEntry{host},
			state: netcheck.HostState{
				Host:   host,
				Status: netcheck.StatusOffline,
			},
			wantText: "Host is unreachable / offline.",
		},
		{
			name:  "free",
			hosts: []config.HostEntry{host},
			state: netcheck.HostState{
				Host:   host,
				Status: netcheck.StatusFree,
				Ping:   netcheck.PingResult{Alive: true, IP: "10.0.0.10", Latency: 2 * time.Millisecond},
			},
			wantText: "No users logged in.",
		},
		{
			name:  "dns_error",
			hosts: []config.HostEntry{host},
			state: netcheck.HostState{
				Host:     host,
				Status:   netcheck.StatusError,
				DNSUsed:  "system (fallback)",
				DNSError: "custom DNS [10.0.0.2]: timeout; system DNS: could not find host",
			},
			wantText: "DNS Error:",
		},
		{
			name:  "error",
			hosts: []config.HostEntry{host},
			state: netcheck.HostState{
				Host:       host,
				Status:     netcheck.StatusError,
				Ping:       netcheck.PingResult{Alive: true, IP: "10.0.0.10"},
				QueryError: "RPC server is unavailable",
			},
			wantText: "Query Error:",
		},
		{
			name:  "one_session",
			hosts: []config.HostEntry{host},
			state: netcheck.HostState{
				Host:     host,
				Status:   netcheck.StatusUsing,
				Ping:     netcheck.PingResult{Alive: true, IP: "10.0.0.10"},
				Sessions: makeSessions(1),
			},
			wantText: "rdp-tcp",
		},
		{
			name:  "three_sessions",
			hosts: []config.HostEntry{host},
			state: netcheck.HostState{
				Host:     host,
				Status:   netcheck.StatusUsing,
				Ping:     netcheck.PingResult{Alive: true, IP: "10.0.0.10"},
				Sessions: makeSessions(3),
			},
			wantText: "rdp-tcp",
		},
		{
			name:  "five_sessions_overflow",
			hosts: []config.HostEntry{host},
			state: netcheck.HostState{
				Host:     host,
				Status:   netcheck.StatusUsing,
				Ping:     netcheck.PingResult{Alive: true, IP: "10.0.0.10"},
				Sessions: makeSessions(5),
			},
			wantText: "... and 2 more session(s)",
		},
	}

	const wantLines = 8 // 6 content lines + 2 border lines
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			states := map[string]netcheck.HostState{}
			if len(tc.hosts) > 0 {
				states[key] = tc.state
			}
			m := makeTestModel(100, 30, tc.hosts, states)
			rendered := m.viewDetailPane(m.filteredHosts())
			lines := strings.Split(rendered, "\n")
			if len(lines) != wantLines {
				t.Fatalf("got %d lines, want %d:\n%s", len(lines), wantLines, rendered)
			}
			if !strings.Contains(rendered, tc.wantText) {
				t.Errorf("rendered detail pane missing %q:\n%s", tc.wantText, rendered)
			}
		})
	}
}

func TestViewNarrowWidthAndLongStrings(t *testing.T) {
	longHost := config.HostEntry{
		Hostname: "very-long-workstation-hostname-0123456789",
		Domain:   "sub.department.enterprise.internal.local",
		Note:     "Located on the third floor near the east wing server closet",
	}
	longHost2 := config.HostEntry{
		Hostname: "another-super-long-hostname-9876543210",
		Domain:   "another.very.long.domain.example.local",
		Note:     "Spare machine with an unusually long description",
	}
	states := map[string]netcheck.HostState{
		hostKey(longHost): {
			Host:        longHost,
			Status:      netcheck.StatusUsing,
			Ping:        netcheck.PingResult{Alive: true, IP: "192.168.100.200", Latency: 12 * time.Millisecond},
			CredUsed:    "ENTERPRISE\\administrator.service.account",
			LastChecked: time.Date(2026, 12, 14, 14, 30, 0, 0, time.UTC),
			Sessions: []netcheck.UserSession{
				{
					Username:    "alexander.hamilton.longname",
					SessionName: "rdp-tcp#123456789",
					ID:          42,
					State:       "Active",
					IdleTimeRaw: "1:23:45",
					LogonTime:   "12/14/2026 08:15:30 AM (UTC-03:00)",
				},
			},
		},
		hostKey(longHost2): {
			Host:       longHost2,
			Status:     netcheck.StatusError,
			Ping:       netcheck.PingResult{Alive: true, IP: "192.168.100.201"},
			QueryError: strings.Repeat("RPC connection failed due to firewall policy ", 3),
		},
	}

	for _, width := range []int{24, 40, 60} {
		for cursor := range 2 {
			m := makeTestModel(width, 30, []config.HostEntry{longHost, longHost2}, states)
			m.cursor = cursor
			panelWidth, innerWidth := m.panelDimensions()
			if panelWidth != width-3 {
				t.Fatalf("width=%d: got panelWidth=%d, want %d", width, panelWidth, width-3)
			}

			filtered := m.filteredHosts()
			table := m.viewTable(filtered)
			tableLines := strings.Split(table, "\n")
			if len(tableLines) != 4+len(filtered) {
				t.Fatalf("width=%d cursor=%d: table wrapped, got %d lines, want %d:\n%s", width, cursor, len(tableLines), 4+len(filtered), table)
			}
			for i, line := range tableLines {
				if w := lipgloss.Width(line); w > width {
					t.Errorf("width=%d: table line %d width %d > %d: %q", width, i, w, width, line)
				}
			}

			detail := m.viewDetailPane(filtered)
			detailLines := strings.Split(detail, "\n")
			if len(detailLines) != 8 {
				t.Fatalf("width=%d cursor=%d: detail wrapped, got %d lines, want 8:\n%s", width, cursor, len(detailLines), detail)
			}
			for i, line := range detailLines {
				if w := lipgloss.Width(line); w > width {
					t.Errorf("width=%d: detail line %d width %d > %d: %q", width, i, w, width, line)
				}
			}

			if got := lipgloss.Width(clampLine(strings.Repeat("x", 200), innerWidth)); got > innerWidth {
				t.Errorf("clampLine exceeded innerWidth %d: got %d", innerWidth, got)
			}
		}
	}
}

func TestTableVisibleRows(t *testing.T) {
	cases := []struct {
		name   string
		height int
		mode   viewMode
		toast  string
		want   int
	}{
		{name: "normal_30", height: 30, mode: modeList, want: 14},
		{name: "filter_active", height: 30, mode: modeFilter, want: 13},
		{name: "toast_active", height: 30, mode: modeList, toast: "Copied!", want: 13},
		{name: "filter_and_toast", height: 30, mode: modeFilter, toast: "Copied!", want: 12},
		{name: "short_18", height: 18, mode: modeList, want: 2},
		{name: "very_short_10", height: 10, mode: modeList, want: 1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := makeTestModel(100, tc.height, nil, nil)
			m.mode = tc.mode
			m.toastMsg = tc.toast
			if got := m.tableVisibleRows(); got != tc.want {
				t.Errorf("tableVisibleRows() = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestViewMainLineCount(t *testing.T) {
	hosts := []config.HostEntry{
		{Hostname: "pc01", Domain: "corp.local"},
		{Hostname: "pc02", Domain: "corp.local"},
		{Hostname: "pc03", Domain: "corp.local"},
	}
	states := map[string]netcheck.HostState{
		hostKey(hosts[0]): {
			Host:   hosts[0],
			Status: netcheck.StatusUsing,
			Ping:   netcheck.PingResult{Alive: true, IP: "10.0.0.1"},
			Sessions: []netcheck.UserSession{
				{Username: "alice", SessionName: "rdp-tcp", ID: 1, State: "Active"},
				{Username: "bob", SessionName: "rdp-tcp", ID: 2, State: "Active"},
			},
		},
		hostKey(hosts[1]): {
			Host:   hosts[1],
			Status: netcheck.StatusOffline,
		},
	}

	for _, height := range []int{20, 30} {
		m := makeTestModel(100, height, hosts, states)

		// Transition: multi-session host -> offline host -> filter active -> toast active -> cleared
		transitions := []struct {
			name   string
			cursor int
			mode   viewMode
			toast  string
		}{
			{name: "multi_session", cursor: 0, mode: modeList},
			{name: "offline_host", cursor: 1, mode: modeList},
			{name: "filter_open", cursor: 1, mode: modeFilter},
			{name: "filter_and_toast", cursor: 0, mode: modeFilter, toast: "Refreshed"},
			{name: "toast_only", cursor: 1, mode: modeList, toast: "Copied"},
			{name: "cleared", cursor: 1, mode: modeList},
		}

		for _, tr := range transitions {
			m.cursor = tr.cursor
			m.mode = tr.mode
			m.toastMsg = tr.toast
			rendered := m.View()
			lines := strings.Split(rendered, "\n")
			if len(lines) != height {
				t.Errorf("height=%d transition=%s: got %d lines, want %d", height, tr.name, len(lines), height)
			}
		}

		// Empty host list should also pad to height
		empty := makeTestModel(100, height, nil, nil)
		if got := len(strings.Split(empty.View(), "\n")); got != height {
			t.Errorf("height=%d empty hosts: got %d lines, want %d", height, got, height)
		}
	}
}

func TestViewTableAndDetailDNSIndicators(t *testing.T) {
	host := config.HostEntry{Hostname: "pc01", Domain: "domain2.local"}
	states := map[string]netcheck.HostState{
		hostKey(host): {
			Host:     host,
			Status:   netcheck.StatusError,
			DNSUsed:  "10.2.0.1",
			DNSError: "could not find host pc01.domain2.local",
		},
	}
	m := makeTestModel(120, 30, []config.HostEntry{host}, states)
	filtered := m.filteredHosts()

	table := m.viewTable(filtered)
	if !strings.Contains(table, "(dns err)") {
		t.Errorf("expected table to contain (dns err), got:\n%s", table)
	}

	detail := m.viewDetailPane(filtered)
	if !strings.Contains(detail, "DNS: 10.2.0.1") || !strings.Contains(detail, "DNS Error: could not find host pc01.domain2.local") {
		t.Errorf("expected detail pane to contain DNS info and DNS Error, got:\n%s", detail)
	}
}

func TestViewSettingsModalCompactHeightAndDNSFields(t *testing.T) {
	m := makeTestModel(80, 24, nil, nil)
	m.openSettingsModal()
	rendered := m.viewSettingsModal()
	lines := strings.Split(rendered, "\n")
	if len(lines) > 24 {
		t.Errorf("settings modal height %d > 24:\n%s", len(lines), rendered)
	}
	for i, line := range lines {
		if w := lipgloss.Width(line); w > 80 {
			t.Errorf("settings modal line %d width %d > 80: %q", i, w, line)
		}
	}
	if !strings.Contains(rendered, "Domain 1 DNS (IPs):") || !strings.Contains(rendered, "Domain 2 DNS (IPs):") {
		t.Errorf("settings modal missing DNS fields:\n%s", rendered)
	}

	m.modalError = "Domain 1 DNS: invalid DNS server IP \"bad.host\""
	renderedErr := m.viewSettingsModal()
	errLines := strings.Split(renderedErr, "\n")
	if len(errLines) > 24 {
		t.Errorf("settings modal with error height %d > 24:\n%s", len(errLines), renderedErr)
	}
	if !strings.Contains(renderedErr, "invalid DNS server IP") {
		t.Errorf("settings modal missing error message:\n%s", renderedErr)
	}
}

func TestViewMainLineWidthClamping(t *testing.T) {
	hosts := []config.HostEntry{
		{Hostname: "pc01", Domain: "very.long.domain.corp.local"},
		{Hostname: "pc02", Domain: "very.long.domain.corp.local"},
	}
	for _, width := range []int{60, 80, 100} {
		m := makeTestModel(width, 25, hosts, nil)
		m.checkingAll = true
		m.cfg.Domains[0] = "very.long.domain.corp.local"
		m.domainFilter = 1
		m.filterInput.SetValue("pc0")
		m.toastMsg = strings.Repeat("toast ", 20)

		rendered := m.View()
		lines := strings.Split(rendered, "\n")
		if len(lines) != 25 {
			t.Fatalf("width=%d: got %d lines, want 25", width, len(lines))
		}
		for i, line := range lines {
			if w := lipgloss.Width(line); w > width-1 {
				t.Errorf("width=%d line %d width %d > %d: %q", width, i, w, width-1, line)
			}
		}
	}
}
