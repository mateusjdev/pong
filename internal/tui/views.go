package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"mateusjdev/pong/internal/netcheck"
	"mateusjdev/pong/internal/version"
)

// View renders the current Bubbletea screen.
func (m Model) View() string {
	switch m.mode {
	case modeAddEdit:
		return m.renderCentered(m.viewAddEditModal())
	case modeDelete:
		return m.renderCentered(m.viewDeleteModal())
	case modeSettings:
		return m.renderCentered(m.viewSettingsModal())
	case modeImport:
		return m.renderCentered(m.viewImportModal())
	case modeADConnect:
		return m.renderCentered(m.viewADConnectModal())
	case modeADTree:
		return m.viewADTree()
	case modeHelp:
		return m.renderCentered(m.viewHelpModal())
	default:
		return m.viewMain()
	}
}

func (m Model) renderCentered(box string) string {
	w := m.width
	h := m.height
	if w <= 0 {
		w = 100
	}
	if h <= 0 {
		h = 30
	}
	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, box)
}

func (m Model) viewMain() string {
	var b strings.Builder

	// Header
	title := headerStyle.Render(" PONG // AD Network Monitor ")
	autoStr := "Auto: OFF"
	if m.cfg.Settings.AutoRefresh {
		autoStr = fmt.Sprintf("Auto: %ds", m.cfg.Settings.RefreshIntervalSec)
	}
	lastStr := "Never checked"
	if !m.lastRefresh.IsZero() {
		lastStr = "Updated " + m.lastRefresh.Format("15:04:05")
	}
	checkingStr := ""
	if m.checkingAll || m.checkingImported > 0 {
		checkingStr = "  " + m.spinner.View() + " Checking..."
	}
	b.WriteString(title + subHeaderStyle.Render(fmt.Sprintf("%s  |  %s%s", autoStr, lastStr, checkingStr)))
	b.WriteString("\n")

	// Summary & Filter bar
	b.WriteString(m.viewSummaryBar())
	b.WriteString("\n")

	// Host table
	filtered := m.filteredHosts()
	b.WriteString(m.viewTable(filtered))
	b.WriteString("\n")

	// Detail pane for selected host
	b.WriteString(m.viewDetailPane(filtered))
	b.WriteString("\n")

	// Toast / Footer
	if m.toastMsg != "" {
		if m.toastIsErr {
			b.WriteString(errorTextStyle.Render(" ! " + m.toastMsg))
		} else {
			b.WriteString(toastStyle.Render(" * " + m.toastMsg))
		}
		b.WriteString("\n")
	}

	b.WriteString(footerStyle.Render(m.viewFooter()))

	return clampScreen(b.String(), m.width, m.height)
}

func clampScreen(out string, width, height int) string {
	if width <= 0 && height <= 0 {
		return out
	}
	lines := strings.Split(out, "\n")
	if width > 0 {
		maxLineWidth := width - 1
		if maxLineWidth < 1 {
			maxLineWidth = 1
		}
		for i := range lines {
			lines[i] = clampLine(lines[i], maxLineWidth)
		}
	}
	if height > 0 {
		for len(lines) < height {
			lines = append(lines, "")
		}
		if len(lines) > height {
			lines = lines[:height]
		}
	}
	return strings.Join(lines, "\n")
}

func (m Model) viewSummaryBar() string {
	counts := map[netcheck.HostStatus]int{}
	for _, h := range m.cfg.Hosts {
		st, ok := m.states[hostKey(h)]
		if !ok {
			counts[netcheck.StatusUnknown]++
			continue
		}
		counts[st.Status]++
	}

	domLabel := "All Domains"
	if m.domainFilter == 1 {
		domLabel = m.cfg.Domains[0]
	} else if m.domainFilter == 2 {
		domLabel = m.cfg.Domains[1]
	}

	summary := fmt.Sprintf(
		"Total:%d  Using:%d  Idle:%d  Free:%d  Online:%d  Disc:%d  Offline:%d  Err:%d   |   Domain: [%s]",
		len(m.cfg.Hosts),
		counts[netcheck.StatusUsing],
		counts[netcheck.StatusIdle],
		counts[netcheck.StatusFree],
		counts[netcheck.StatusOnline],
		counts[netcheck.StatusDisconnected],
		counts[netcheck.StatusOffline],
		counts[netcheck.StatusError],
		domLabel,
	)

	if m.mode == modeFilter {
		return subHeaderStyle.Render(summary) + "\n  Filter: " + m.filterInput.View()
	}
	if strings.TrimSpace(m.filterInput.Value()) != "" {
		return subHeaderStyle.Render(summary + fmt.Sprintf("  |  Filter: %q (x to clear)", m.filterInput.Value()))
	}
	return subHeaderStyle.Render(summary)
}

func (m Model) panelDimensions() (panelWidth, innerWidth int) {
	if m.width <= 0 {
		panelWidth = 76
	} else {
		// Leave 1 column margin (border adds 2, so total <= m.width - 1) to avoid ConPTY right-edge wrap.
		panelWidth = m.width - 3
	}
	if panelWidth < 6 {
		panelWidth = 6
	}
	innerWidth = panelWidth - 4
	return panelWidth, innerWidth
}

func sanitizeLine(s string) string {
	s = strings.ToValidUTF8(s, "\uFFFD")
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r == '\x1b':
			b.WriteRune(r)
		case r == '\t':
			b.WriteByte(' ')
		case r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f):
			// Drop control characters that could move the cursor or desync width.
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func clampLine(s string, maxWidth int) string {
	if maxWidth <= 0 {
		return ""
	}
	s = sanitizeLine(s)
	if lipgloss.Width(s) <= maxWidth {
		return s
	}
	if maxWidth == 1 {
		return ansi.Truncate(s, 1, "")
	}
	return ansi.Truncate(s, maxWidth, "…")
}

func (m Model) columnHeader(label, field string) string {
	if m.cfg.Settings.SortBy == field {
		if m.cfg.Settings.SortDesc {
			return label + " ▼"
		}
		return label + " ▲"
	}
	if field == sortHostname && m.cfg.Settings.SortBy == sortDomain {
		return label + " ▲"
	}
	return label
}

func (m Model) viewTable(filtered []filteredItem) string {
	panelWidth, innerWidth := m.panelDimensions()

	header := fmt.Sprintf(
		"%-1s %-20s %-18s %-13s %-7s %-16s %-8s %s",
		"",
		m.columnHeader("HOSTNAME", sortHostname),
		m.columnHeader("DOMAIN", sortDomain),
		m.columnHeader("STATUS", sortStatus),
		m.columnHeader("PING", sortPing),
		m.columnHeader("USER", sortUser),
		"IDLE",
		"NOTE",
	)
	var rows []string
	rows = append(rows, tableHeaderStyle.Width(innerWidth).Render(clampLine(header, innerWidth)))

	if len(filtered) == 0 {
		if len(m.cfg.Hosts) == 0 {
			rows = append(rows, mutedStyle.Render(clampLine("  No computers added yet. Press 'a' to add one or 'i' to bulk import.", innerWidth)))
		} else {
			rows = append(rows, mutedStyle.Render(clampLine("  No computers match the current filter.", innerWidth)))
		}
		return panelStyle.Width(panelWidth).Render(strings.Join(rows, "\n"))
	}

	maxRows := m.tableVisibleRows()
	start := m.scrollOffset
	end := start + maxRows
	if end > len(filtered) {
		end = len(filtered)
	}

	for i := start; i < end; i++ {
		item := filtered[i]
		st := item.state

		pingStr := "-"
		if st.Status == netcheck.StatusChecking {
			pingStr = "..."
		} else if st.Ping.Alive {
			pingStr = fmt.Sprintf("%dms", st.Ping.Latency.Milliseconds())
			if st.Ping.Latency <= time.Millisecond {
				pingStr = "<1ms"
			}
		}

		userStr := "-"
		idleStr := "-"
		if st.PrimarySession != nil {
			userStr = st.PrimarySession.Username
			if st.PrimarySession.IdleTimeRaw != "" {
				idleStr = st.PrimarySession.IdleTimeRaw
			}
		} else if st.Status == netcheck.StatusFree {
			userStr = "(none)"
		} else if st.Status == netcheck.StatusOnline {
			userStr = "(ping only)"
		} else if st.Status == netcheck.StatusError {
			if st.DNSError != "" {
				userStr = "(dns err)"
			} else {
				userStr = "(rpc err)"
			}
		}

		statusPlain := string(st.Status)
		badge := statusBadge(st.Status)
		// Pad status column manually since ANSI codes affect fmt width
		padStatus := ""
		if len(statusPlain) < 13 {
			padStatus = strings.Repeat(" ", 13-len(statusPlain))
		}

		line := fmt.Sprintf(
			"%-20s %-18s %s%s %-7s %-16s %-8s %s",
			truncate(st.Host.Hostname, 20),
			truncate(st.Host.Domain, 18),
			badge,
			padStatus,
			truncate(pingStr, 7),
			truncate(userStr, 16),
			truncate(idleStr, 8),
			truncate(st.Host.Note, 20),
		)

		if i == m.cursor {
			rows = append(rows, selectedRowStyle.Width(innerWidth).Render(clampLine("> "+line, innerWidth)))
		} else {
			rows = append(rows, normalRowStyle.Render(clampLine("  "+line, innerWidth)))
		}
	}

	return panelStyle.Width(panelWidth).Render(strings.Join(rows, "\n"))
}

const detailContentLines = 6

func (m Model) viewDetailPane(filtered []filteredItem) string {
	panelWidth, innerWidth := m.panelDimensions()

	var lines []string
	if len(filtered) == 0 || m.cursor < 0 || m.cursor >= len(filtered) {
		lines = append(lines, mutedStyle.Render("Select a computer to view session details."))
	} else {
		st := filtered[m.cursor].state

		ipStr := "-"
		if st.Ping.IP != "" {
			ipStr = st.Ping.IP
		}
		checkedStr := "-"
		if !st.LastChecked.IsZero() {
			checkedStr = st.LastChecked.Format("15:04:05")
		}

		credStr := "(current user)"
		if st.CredUsed != "" {
			credStr = st.CredUsed
		}

		dnsPart := ""
		if st.DNSUsed != "" {
			dnsPart = "   DNS: " + st.DNSUsed
		}

		lines = append(lines, fmt.Sprintf(
			"Selected: %s   IP: %s   Status: %s%s   Cred: %s   Checked: %s",
			lipgloss.NewStyle().Bold(true).Render(st.Host.FQDN()),
			ipStr,
			statusBadge(st.Status),
			dnsPart,
			credStr,
			checkedStr,
		))

		if st.DNSError != "" {
			lines = append(lines, errorTextStyle.Render("DNS Error: "+st.DNSError))
		} else if st.QueryError != "" {
			lines = append(lines, errorTextStyle.Render("Query Error: "+st.QueryError))
		} else if len(st.Sessions) == 0 {
			if st.Ping.Alive {
				lines = append(lines, mutedStyle.Render("Sessions: No users logged in."))
			} else {
				lines = append(lines, mutedStyle.Render("Sessions: Host is unreachable / offline."))
			}
		} else {
			lines = append(lines, fmt.Sprintf(
				"%-18s %-14s %-4s %-12s %-10s %s",
				"USERNAME", "SESSION", "ID", "STATE", "IDLE", "LOGON TIME",
			))
			maxShow := 3
			for i, s := range st.Sessions {
				if i >= maxShow {
					lines = append(lines, mutedStyle.Render(fmt.Sprintf("... and %d more session(s)", len(st.Sessions)-maxShow)))
					break
				}
				sessName := s.SessionName
				if sessName == "" {
					sessName = "-"
				}
				lines = append(lines, fmt.Sprintf(
					"%-18s %-14s %-4d %-12s %-10s %s",
					truncate(s.Username, 18),
					truncate(sessName, 14),
					s.ID,
					truncate(s.State, 12),
					truncate(s.IdleTimeRaw, 10),
					s.LogonTime,
				))
			}
		}
	}

	for len(lines) < detailContentLines {
		lines = append(lines, "")
	}
	if len(lines) > detailContentLines {
		lines = lines[:detailContentLines]
	}
	for i := range lines {
		lines[i] = clampLine(lines[i], innerWidth)
	}

	return panelStyle.Width(panelWidth).Render(strings.Join(lines, "\n"))
}

func (m Model) viewAddEditModal() string {
	title := "Add Computer"
	if m.editIndex >= 0 {
		title = "Edit Computer"
	}

	domains := []string{
		m.cfg.Domains[0],
		m.cfg.Domains[1],
		"(None / FQDN)",
	}
	var domButtons []string
	for i, d := range domains {
		if d == "" {
			d = "(empty)"
		}
		if i == m.domainChoice {
			domButtons = append(domButtons, lipgloss.NewStyle().Bold(true).Foreground(colorText).Background(colorPrimary).Padding(0, 1).Render(d))
		} else {
			domButtons = append(domButtons, mutedStyle.Padding(0, 1).Render(d))
		}
	}

	domLabel := "Domain:"
	if m.addEditFocus == 1 {
		domLabel = lipgloss.NewStyle().Foreground(colorSecondary).Bold(true).Render("Domain (Left/Right):")
	}

	pingOnlyVal := "[ ] No (check quser)"
	if m.pingOnlyChoice {
		pingOnlyVal = "[x] Yes (ping only, skip quser)"
	}
	pingOnlyLabel := "Ping-Only:"
	if m.addEditFocus == 3 {
		pingOnlyLabel = lipgloss.NewStyle().Foreground(colorSecondary).Bold(true).Render("Ping-Only (Space/Left/Right):")
		pingOnlyVal = lipgloss.NewStyle().Bold(true).Foreground(colorText).Background(colorPrimary).Padding(0, 1).Render(pingOnlyVal)
	}

	var b strings.Builder
	b.WriteString(lipgloss.NewStyle().Bold(true).Foreground(colorSecondary).Render(title) + "\n\n")
	b.WriteString("Hostname:\n" + m.hostInput.View() + "\n\n")
	b.WriteString(domLabel + "\n" + strings.Join(domButtons, " ") + "\n\n")
	b.WriteString("Note (optional):\n" + m.noteInput.View() + "\n\n")
	b.WriteString(pingOnlyLabel + " " + pingOnlyVal + "\n")
	if m.modalError != "" {
		b.WriteString("\n" + errorTextStyle.Render(m.modalError))
	}
	b.WriteString("\n\n" + mutedStyle.Render("Tab: Next field  |  Enter: Save  |  Esc: Cancel"))

	return modalStyle.Width(64).Render(b.String())
}

func (m Model) viewDeleteModal() string {
	filtered := m.filteredHosts()
	idx, ok := m.selectedConfigIndex(filtered)
	target := ""
	if ok {
		target = m.cfg.Hosts[idx].FQDN()
	}
	body := fmt.Sprintf(
		"%s\n\nRemove %s from managed computers?\n\n%s",
		lipgloss.NewStyle().Bold(true).Foreground(colorRed).Render("Confirm Delete"),
		lipgloss.NewStyle().Bold(true).Render(target),
		mutedStyle.Render("y / Enter: Delete   |   n / Esc: Cancel"),
	)
	return modalStyle.Width(54).Render(body)
}

func (m Model) viewSettingsModal() string {
	fieldLabel := func(text string, focusIdx int) string {
		padded := fmt.Sprintf("%-22s", text)
		if m.settingsFocus == focusIdx {
			return lipgloss.NewStyle().Foreground(colorSecondary).Bold(true).Render(padded)
		}
		return padded
	}

	autoLabel := "Auto-Refresh: "
	autoVal := "[ OFF ]"
	if m.autoRefreshEdit {
		autoVal = lipgloss.NewStyle().Foreground(colorGreen).Bold(true).Render("[ ON ]")
	}
	if m.settingsFocus == 8 {
		autoLabel = lipgloss.NewStyle().Foreground(colorSecondary).Bold(true).Render("Auto-Refresh (Space): ")
	}

	startupLabel := "Auto-Ping on Startup: "
	startupVal := "[ OFF ]"
	if m.autoStartupEdit {
		startupVal = lipgloss.NewStyle().Foreground(colorGreen).Bold(true).Render("[ ON ]")
	}
	if m.settingsFocus == 9 {
		startupLabel = lipgloss.NewStyle().Foreground(colorSecondary).Bold(true).Render("Auto-Ping (Space): ")
	}

	var b strings.Builder
	b.WriteString(lipgloss.NewStyle().Bold(true).Foreground(colorSecondary).Render("Settings") + "\n\n")
	b.WriteString(fieldLabel("Domain 1 Suffix:", 0) + m.dom1Input.View() + "\n")
	b.WriteString(fieldLabel("Domain 1 DNS (IPs):", 1) + m.dom1DNSInput.View() + "\n")
	b.WriteString(fieldLabel("Domain 1 Cred Target:", 2) + m.dom1CredInput.View() + "\n\n")
	b.WriteString(fieldLabel("Domain 2 Suffix:", 3) + m.dom2Input.View() + "\n")
	b.WriteString(fieldLabel("Domain 2 DNS (IPs):", 4) + m.dom2DNSInput.View() + "\n")
	b.WriteString(fieldLabel("Domain 2 Cred Target:", 5) + m.dom2CredInput.View() + "\n\n")
	b.WriteString(fieldLabel("Refresh Interval (s):", 6) + m.refreshInput.View() + "\n")
	b.WriteString(fieldLabel("Idle Threshold (min):", 7) + m.idleInput.View() + "\n\n")
	b.WriteString(autoLabel + autoVal + "   " + startupLabel + startupVal + "\n")
	if m.modalError != "" {
		b.WriteString(clampLine(errorTextStyle.Render(m.modalError), 72) + "\n")
	}
	b.WriteString(mutedStyle.Render("Tip: DNS uses port 53 (csv)  |  Creds: cmdkey /add:<target> /user:D\\u") + "\n")
	b.WriteString(mutedStyle.Render("Tab: Next field  |  Enter: Save  |  Esc: Cancel"))

	return modalStyle.Width(76).Render(b.String())
}

func (m Model) viewImportModal() string {
	var domButtons []string
	for i, d := range m.cfg.Domains {
		if d == "" {
			d = fmt.Sprintf("Domain %d", i+1)
		}
		if i == m.importDomain {
			domButtons = append(domButtons, lipgloss.NewStyle().Bold(true).Foreground(colorText).Background(colorPrimary).Padding(0, 1).Render(d))
		} else {
			domButtons = append(domButtons, mutedStyle.Padding(0, 1).Render(d))
		}
	}

	domLabel := "Default Domain:"
	if m.importFocus == 1 {
		domLabel = lipgloss.NewStyle().Foreground(colorSecondary).Bold(true).Render("Default Domain (Left/Right):")
	}

	var b strings.Builder
	b.WriteString(lipgloss.NewStyle().Bold(true).Foreground(colorSecondary).Render("Bulk Import Hosts (.txt / .csv)") + "\n\n")
	b.WriteString("File Path:\n" + m.importPathInput.View() + "\n\n")
	b.WriteString(domLabel + "\n" + strings.Join(domButtons, " ") + "\n\n")
	b.WriteString(mutedStyle.Render("Format per line: hostname  OR  hostname,domain,note"))
	if m.modalError != "" {
		b.WriteString("\n\n" + errorTextStyle.Render(m.modalError))
	}
	b.WriteString("\n\n" + mutedStyle.Render("Tab: Next field  |  Enter: Import  |  Esc: Cancel"))

	return modalStyle.Width(64).Render(b.String())
}

func (m Model) viewHelpModal() string {
	help := strings.Join([]string{
		lipgloss.NewStyle().Bold(true).Foreground(colorSecondary).Render("Keyboard Shortcuts  ") + mutedStyle.Render(version.Version),
		"",
		"  Up/Down, j/k    Move selection",
		"  Home/End, gg/G  Jump to top / bottom",
		"  a               Add menu (a:Add normal, i:Import file, d:Import AD)",
		"  e               Edit menu (c:Change, r:Remove)",
		"  c               Copy menu (i:IP, h:Hostname, u:User)",
		"  m               Connect menu (r:RDP)",
		"  Delete          Delete selected computer",
		"  r               Ping menu (s:Selected, a:All)",
		"  /               Filter menu (t:Text, d:Domain, x:Clear)",
		"  o               Order menu (h:Host, d:Domain, s:Status, p:Ping, u:User, x:Reset)",
		"  p               Pause / resume auto-refresh",
		"  s               Settings (AD domains, intervals)",
		"  q / Ctrl+C      Quit",
		"",
		mutedStyle.Render("Press Esc, Enter, or ? to close"),
	}, "\n")
	return modalStyle.Width(86).Render(help)
}

func (m Model) viewFooter() string {
	switch m.submenu {
	case submenuCopy:
		return "Copy >  i:IP  h:Hostname  u:User  esc:Back"
	case submenuAdd:
		return "Add >  a:Add normal  i:Import file  d:Import AD  esc:Back"
	case submenuEdit:
		return "Edit >  c:Change  r:Remove  esc:Back"
	case submenuConnect:
		return "Connect >  r:RDP  esc:Back"
	case submenuPing:
		return "Ping >  s:Selected  a:All  esc:Back"
	case submenuFilter:
		return "Filter >  t:Text  d:Domain  x:Clear  esc:Back"
	case submenuOrder:
		return "Order >  h:Hostname  d:Domain  s:Status  p:Ping  u:User  x:Reset  esc:Back"
	default:
		return "a:Add  e:Edit  c:Copy  m:Connect  r:Ping  /:Filter  o:Order  s:Settings  ?:Help  q:Quit"
	}
}

func truncate(s string, max int) string {
	if max <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	if max <= 1 {
		return string(runes[:max])
	}
	return string(runes[:max-1]) + "…"
}
