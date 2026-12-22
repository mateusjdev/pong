package tui

import (
	"context"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"mateusjdev/pong/internal/ad"
	"mateusjdev/pong/internal/config"
	"mateusjdev/pong/internal/netcheck"
)

type checkHostsResultMsg struct {
	result netcheck.HostState
	ch     <-chan netcheck.HostState
}

type checkHostsDoneMsg struct{}

type adTreeLoadedMsg struct {
	domain string
	res    ad.FetchResult
	err    error
}

func checkHostsCmd(cfg config.Config, hosts []config.HostEntry) tea.Cmd {
	copied := cfg
	copiedHosts := make([]config.HostEntry, len(hosts))
	copy(copiedHosts, hosts)
	return func() tea.Msg {
		ch := make(chan netcheck.HostState, len(copiedHosts))
		go func() {
			defer close(ch)
			netcheck.CheckHostsStream(context.Background(), copied, copiedHosts, func(res netcheck.HostState) {
				ch <- res
			})
		}()
		return waitForCheckHostsResult(ch)()
	}
}

func waitForCheckHostsResult(ch <-chan netcheck.HostState) tea.Cmd {
	return func() tea.Msg {
		res, ok := <-ch
		if !ok {
			return checkHostsDoneMsg{}
		}
		return checkHostsResultMsg{result: res, ch: ch}
	}
}

func fetchADTreeCmd(ctx context.Context, opts ad.FetchOptions, existingKeys map[string]bool) tea.Cmd {
	return func() tea.Msg {
		res, err := ad.FetchTree(ctx, opts, existingKeys)
		return adTreeLoadedMsg{domain: opts.Domain, res: res, err: err}
	}
}

func mergeImportedHosts(existing, incoming []config.HostEntry) (merged []config.HostEntry, added []config.HostEntry, skipped int) {
	seen := make(map[string]bool, len(existing)+len(incoming))
	merged = make([]config.HostEntry, len(existing))
	copy(merged, existing)
	for _, h := range existing {
		seen[hostKey(h)] = true
	}
	for _, e := range incoming {
		k := hostKey(e)
		if seen[k] {
			skipped++
			continue
		}
		seen[k] = true
		merged = append(merged, e)
		added = append(added, e)
	}
	return merged, added, skipped
}

func (m *Model) openADConnectModal() {
	m.mode = modeADConnect
	m.modalError = ""
	m.adLoading = false
	m.adCancel = nil
	if m.domainFilter == 2 {
		m.adDomainIdx = 1
	} else {
		m.adDomainIdx = 0
	}
	m.adPassInput.SetValue("")
	m.adConnectFocus = 0
	m.refreshADCredential()
	m.syncADConnectFocus()
}

func (m *Model) refreshADCredential() {
	m.adCredResolved = nil
	m.adCredErr = ""
	domain := strings.TrimSpace(m.cfg.Domains[m.adDomainIdx])
	if domain == "" {
		return
	}
	explicit := m.cfg.ExplicitCredTarget(config.HostEntry{Domain: domain})
	cred, err := netcheck.ResolveCredential(explicit, domain)
	if err != nil {
		m.adCredErr = err.Error()
		return
	}
	m.adCredResolved = cred
}

func (m Model) adConnectFocusable() []int {
	fields := []int{0, 1, 2} // domain, DC, protocol
	if m.adProtocol == ad.ProtocolLDAPS {
		fields = append(fields, 3) // skip TLS
	}
	if m.adCredResolved == nil {
		fields = append(fields, 4, 5) // username, password
	}
	return fields
}

func (m *Model) ensureValidADConnectFocus() {
	fields := m.adConnectFocusable()
	for _, f := range fields {
		if f == m.adConnectFocus {
			return
		}
	}
	m.adConnectFocus = fields[0]
}

func (m *Model) moveADConnectFocus(delta int) {
	fields := m.adConnectFocusable()
	idx := 0
	for i, f := range fields {
		if f == m.adConnectFocus {
			idx = i
			break
		}
	}
	next := (idx + delta + len(fields)) % len(fields)
	m.adConnectFocus = fields[next]
	m.syncADConnectFocus()
}

func (m *Model) syncADConnectFocus() {
	m.ensureValidADConnectFocus()
	m.adDCInput.Blur()
	m.adUserInput.Blur()
	m.adPassInput.Blur()
	switch m.adConnectFocus {
	case 1:
		m.adDCInput.Focus()
	case 4:
		m.adUserInput.Focus()
	case 5:
		m.adPassInput.Focus()
	}
}

func (m Model) updateADConnectMode(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if msg.String() == "esc" {
		if m.adCancel != nil {
			m.adCancel()
			m.adCancel = nil
		}
		m.adLoading = false
		m.adPassInput.SetValue("")
		m.modalError = ""
		m.mode = modeList
		return m, nil
	}
	if m.adLoading {
		return m, nil
	}

	switch msg.String() {
	case "tab":
		m.moveADConnectFocus(1)
		return m, textinput.Blink
	case "shift+tab":
		m.moveADConnectFocus(-1)
		return m, textinput.Blink
	case " ", "left", "right":
		switch m.adConnectFocus {
		case 0:
			m.adDomainIdx = (m.adDomainIdx + 1) % 2
			m.adPassInput.SetValue("")
			m.modalError = ""
			m.refreshADCredential()
			m.ensureValidADConnectFocus()
			m.syncADConnectFocus()
			return m, nil
		case 2:
			if m.adProtocol == ad.ProtocolLDAPS {
				m.adProtocol = ad.ProtocolLDAP
			} else {
				m.adProtocol = ad.ProtocolLDAPS
			}
			m.ensureValidADConnectFocus()
			m.syncADConnectFocus()
			return m, nil
		case 3:
			m.adSkipTLS = !m.adSkipTLS
			return m, nil
		}
	case "enter":
		return m.startADFetch()
	}

	var cmd tea.Cmd
	switch m.adConnectFocus {
	case 1:
		m.adDCInput, cmd = m.adDCInput.Update(msg)
	case 4:
		m.adUserInput, cmd = m.adUserInput.Update(msg)
	case 5:
		m.adPassInput, cmd = m.adPassInput.Update(msg)
	}
	return m, cmd
}

func (m Model) startADFetch() (tea.Model, tea.Cmd) {
	m.modalError = ""
	domain := strings.TrimSpace(m.cfg.Domains[m.adDomainIdx])
	if domain == "" {
		m.modalError = "Selected domain is empty (configure it in Settings)"
		return m, nil
	}

	dnsServers, err := config.ParseDNSServers(m.cfg.DomainDNS[m.adDomainIdx])
	if err != nil {
		m.modalError = "Invalid domain DNS: " + err.Error()
		return m, nil
	}

	opts := ad.FetchOptions{
		Domain:             domain,
		ManualDC:           strings.TrimSpace(m.adDCInput.Value()),
		DNSServers:         dnsServers,
		Protocol:           m.adProtocol,
		InsecureSkipVerify: m.adProtocol == ad.ProtocolLDAPS && m.adSkipTLS,
	}

	if m.adCredResolved != nil {
		opts.DomainNetBIOS = m.adCredResolved.Domain
		opts.Username = m.adCredResolved.Username
		opts.Password = m.adCredResolved.Password
	} else {
		user := strings.TrimSpace(m.adUserInput.Value())
		pass := m.adPassInput.Value()
		if user == "" || pass == "" {
			m.modalError = "Username and password are required"
			return m, nil
		}
		opts.Username = user
		opts.Password = pass
	}

	existingKeys := make(map[string]bool, len(m.cfg.Hosts))
	for _, h := range m.cfg.Hosts {
		existingKeys[hostKey(h)] = true
	}

	ctx, cancel := context.WithCancel(context.Background())
	m.adCancel = cancel
	m.adLoading = true
	return m, fetchADTreeCmd(ctx, opts, existingKeys)
}

func (m Model) handleADTreeLoaded(msg adTreeLoadedMsg) (tea.Model, tea.Cmd) {
	if !m.adLoading {
		return m, nil
	}
	m.adLoading = false
	m.adCancel = nil
	if msg.err != nil {
		m.modalError = msg.err.Error()
		return m, nil
	}

	// Clear temporary password from memory immediately on success.
	m.adPassInput.SetValue("")
	m.modalError = ""
	m.adTree = msg.res.Root
	m.adTreeDC = msg.res.DCUsed
	m.adTreeIP = msg.res.IPUsed
	m.adTreeBaseDN = msg.res.BaseDN
	m.adTreeDomain = msg.domain
	m.adTreeCursor = 0
	m.adTreeScroll = 0
	m.adTreeFilterMode = false
	m.adTreeFilterInput.SetValue("")
	m.adTreeFilterInput.Blur()
	m.mode = modeADTree
	return m, nil
}

func (m Model) updateADTreeMode(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.adTreeFilterMode {
		switch msg.String() {
		case "esc":
			m.adTreeFilterInput.SetValue("")
			m.adTreeFilterInput.Blur()
			m.adTreeFilterMode = false
			m.adTreeCursor = 0
			m.adTreeScroll = 0
			return m, nil
		case "enter":
			m.adTreeFilterInput.Blur()
			m.adTreeFilterMode = false
			m.adTreeCursor = 0
			m.adTreeScroll = 0
			return m, nil
		}
		var cmd tea.Cmd
		m.adTreeFilterInput, cmd = m.adTreeFilterInput.Update(msg)
		m.adTreeCursor = 0
		m.adTreeScroll = 0
		return m, cmd
	}

	filter := m.adTreeFilterInput.Value()
	rows := ad.VisibleRows(m.adTree, filter)
	if len(rows) > 0 && m.adTreeCursor >= len(rows) {
		m.adTreeCursor = len(rows) - 1
	}

	wasPendingG := m.pendingG
	if wasPendingG {
		m.clearPendingG()
	}

	switch msg.String() {
	case "esc":
		m.adTree = nil
		m.adPassInput.SetValue("")
		m.mode = modeList
		return m, nil
	case "b":
		m.adTree = nil
		m.mode = modeADConnect
		m.modalError = ""
		m.refreshADCredential()
		m.syncADConnectFocus()
		return m, textinput.Blink
	case "/":
		m.adTreeFilterMode = true
		m.adTreeFilterInput.Focus()
		return m, textinput.Blink
	case "up", "k":
		if m.adTreeCursor > 0 {
			m.adTreeCursor--
			m.ensureADTreeCursorVisible(len(rows))
		}
		return m, nil
	case "down", "j":
		if m.adTreeCursor < len(rows)-1 {
			m.adTreeCursor++
			m.ensureADTreeCursorVisible(len(rows))
		}
		return m, nil
	case "g":
		if wasPendingG {
			if len(rows) > 0 {
				m.adTreeCursor = 0
				m.ensureADTreeCursorVisible(len(rows))
			}
			return m, nil
		}
		return m, m.startPendingG()
	case "home":
		if len(rows) > 0 {
			m.adTreeCursor = 0
			m.ensureADTreeCursorVisible(len(rows))
		}
		return m, nil
	case "G", "end":
		if len(rows) > 0 {
			m.adTreeCursor = len(rows) - 1
			m.ensureADTreeCursorVisible(len(rows))
		}
		return m, nil
	case "right", "l":
		if len(rows) == 0 {
			return m, nil
		}
		cur := rows[m.adTreeCursor].Node
		if cur.Kind != ad.NodeComputer {
			if !cur.Expanded && strings.TrimSpace(filter) == "" {
				cur.Expanded = true
			} else if len(cur.Children) > 0 && m.adTreeCursor+1 < len(rows) {
				m.adTreeCursor++
				m.ensureADTreeCursorVisible(len(ad.VisibleRows(m.adTree, filter)))
			}
		}
		return m, nil
	case "left", "h":
		if len(rows) == 0 {
			return m, nil
		}
		cur := rows[m.adTreeCursor].Node
		if cur.Kind != ad.NodeComputer && cur.Expanded && strings.TrimSpace(filter) == "" {
			cur.Expanded = false
			m.ensureADTreeCursorVisible(len(ad.VisibleRows(m.adTree, filter)))
			return m, nil
		}
		if cur.Parent != nil {
			for i, r := range rows {
				if r.Node == cur.Parent {
					m.adTreeCursor = i
					m.ensureADTreeCursorVisible(len(rows))
					break
				}
			}
		}
		return m, nil
	case "enter":
		if len(rows) == 0 {
			return m, nil
		}
		cur := rows[m.adTreeCursor].Node
		if cur.Kind == ad.NodeComputer {
			ad.ToggleNode(cur)
		} else if strings.TrimSpace(filter) == "" {
			cur.Expanded = !cur.Expanded
			m.ensureADTreeCursorVisible(len(ad.VisibleRows(m.adTree, filter)))
		}
		return m, nil
	case " ":
		if len(rows) == 0 {
			return m, nil
		}
		ad.ToggleNode(rows[m.adTreeCursor].Node)
		return m, nil
	case "a":
		ad.ToggleAllVisible(rows)
		return m, nil
	case "i":
		return m.confirmADImport()
	}

	return m, nil
}

func (m Model) confirmADImport() (tea.Model, tea.Cmd) {
	selected := ad.SelectedEntries(m.adTree)
	if len(selected) == 0 {
		return m, m.setToast("No new hosts selected", true)
	}

	merged, added, dupSkipped := mergeImportedHosts(m.cfg.Hosts, selected)
	skipped := ad.SkippedExistingCount(m.adTree) + dupSkipped

	prevHosts := m.cfg.Hosts
	m.cfg.Hosts = merged
	if err := config.Save(m.cfgPath, m.cfg); err != nil {
		m.cfg.Hosts = prevHosts
		return m, m.setToast("Save failed: "+err.Error(), true)
	}

	for _, e := range added {
		m.states[hostKey(e)] = netcheck.HostState{
			Host:   e,
			Status: netcheck.StatusChecking,
		}
	}

	m.adTree = nil
	m.adPassInput.SetValue("")
	m.mode = modeList

	toast := fmt.Sprintf("Imported %d new host(s), skipped %d existing", len(added), skipped)
	cmds := []tea.Cmd{m.setToast(toast, false)}
	if len(added) > 0 {
		m.checkingImported++
		cmds = append(cmds, checkHostsCmd(m.cfg, added))
	}
	return m, tea.Batch(cmds...)
}

func (m *Model) ensureADTreeCursorVisible(total int) {
	maxRows := m.adTreeVisibleRows()
	if m.adTreeCursor < m.adTreeScroll {
		m.adTreeScroll = m.adTreeCursor
	} else if m.adTreeCursor >= m.adTreeScroll+maxRows {
		m.adTreeScroll = m.adTreeCursor - maxRows + 1
	}
	if m.adTreeScroll < 0 {
		m.adTreeScroll = 0
	}
	if total <= maxRows {
		m.adTreeScroll = 0
	}
}

func (m Model) adTreeVisibleRows() int {
	// header (1) + summary (1) + panel borders (2) + footer (1) + bottom margin (1) = 6
	overhead := 6
	if m.adTreeFilterMode {
		overhead++
	}
	if m.toastMsg != "" {
		overhead++
	}
	avail := m.height - overhead
	if avail < 1 {
		return 1
	}
	return avail
}

func (m Model) viewADConnectModal() string {
	const modalWidth = 72
	const contentWidth = modalWidth - 6

	fieldLabel := func(text string, focusIdx int) string {
		padded := fmt.Sprintf("%-20s", text)
		if m.adConnectFocus == focusIdx && !m.adLoading {
			return lipgloss.NewStyle().Foreground(colorSecondary).Bold(true).Render(padded)
		}
		return padded
	}

	var domButtons []string
	for i, d := range m.cfg.Domains {
		label := strings.TrimSpace(d)
		if label == "" {
			label = fmt.Sprintf("(Domain %d empty)", i+1)
		}
		if i == m.adDomainIdx {
			domButtons = append(domButtons, lipgloss.NewStyle().Bold(true).Foreground(colorText).Background(colorPrimary).Padding(0, 1).Render(label))
		} else {
			domButtons = append(domButtons, mutedStyle.Padding(0, 1).Render(label))
		}
	}

	protocols := []ad.Protocol{ad.ProtocolLDAPS, ad.ProtocolLDAP}
	var protoButtons []string
	for _, p := range protocols {
		if p == m.adProtocol {
			protoButtons = append(protoButtons, lipgloss.NewStyle().Bold(true).Foreground(colorText).Background(colorPrimary).Padding(0, 1).Render(p.Label()))
		} else {
			protoButtons = append(protoButtons, mutedStyle.Padding(0, 1).Render(p.Label()))
		}
	}

	var b strings.Builder
	b.WriteString(lipgloss.NewStyle().Bold(true).Foreground(colorSecondary).Render("Import Active Directory Tree") + "\n\n")
	b.WriteString(fieldLabel("Domain:", 0) + strings.Join(domButtons, " ") + "\n")
	b.WriteString(fieldLabel("DC Host/IP (opt):", 1) + m.adDCInput.View() + "\n")
	b.WriteString(fieldLabel("Protocol:", 2) + strings.Join(protoButtons, " ") + "\n")

	if m.adProtocol == ad.ProtocolLDAPS {
		skipVal := "[ ] No (validate CA)"
		if m.adSkipTLS {
			skipVal = "[x] Yes (allow self-signed)"
		}
		if m.adConnectFocus == 3 && !m.adLoading {
			skipVal = lipgloss.NewStyle().Bold(true).Foreground(colorText).Background(colorPrimary).Padding(0, 1).Render(skipVal)
		}
		b.WriteString(fieldLabel("Skip TLS Verify:", 3) + skipVal + "\n")
	}

	b.WriteString("\n")
	if m.adCredResolved != nil {
		userDisplay := m.adCredResolved.Username
		if m.adCredResolved.Domain != "" {
			userDisplay = m.adCredResolved.Domain + `\` + userDisplay
		}
		credLine := fmt.Sprintf("Credential Manager: %s (%s)", m.adCredResolved.Target, userDisplay)
		b.WriteString(clampLine(toastStyle.Render(credLine), contentWidth) + "\n")
	} else {
		if m.adCredErr != "" {
			b.WriteString(clampLine(errorTextStyle.Render("Cred Manager: "+m.adCredErr), contentWidth) + "\n")
		} else {
			b.WriteString(clampLine(mutedStyle.Render("No saved Credential Manager entry; enter temporary credentials:"), contentWidth) + "\n")
		}
		b.WriteString(fieldLabel("Username:", 4) + m.adUserInput.View() + "\n")
		b.WriteString(fieldLabel("Password:", 5) + m.adPassInput.View() + "\n")
	}

	if m.adLoading {
		dom := strings.TrimSpace(m.cfg.Domains[m.adDomainIdx])
		b.WriteString("\n" + clampLine(m.spinner.View()+" Connecting to "+dom+"... (Esc to cancel)", contentWidth))
	} else if m.modalError != "" {
		b.WriteString("\n" + clampLine(errorTextStyle.Render(m.modalError), contentWidth))
	}

	footer := "Tab: Next  |  Space/Arrows: Toggle  |  Enter: Connect  |  Esc: Cancel"
	if m.adLoading {
		footer = "Esc: Cancel"
	}
	b.WriteString("\n\n" + clampLine(mutedStyle.Render(footer), contentWidth))

	lines := strings.Split(b.String(), "\n")
	for i := range lines {
		lines[i] = clampLine(lines[i], contentWidth)
	}
	return modalStyle.Width(modalWidth).Render(strings.Join(lines, "\n"))
}

func (m Model) viewADTree() string {
	var b strings.Builder

	title := headerStyle.Render(" PONG // Import from Active Directory ")
	dcInfo := m.adTreeDC
	if m.adTreeIP != "" && m.adTreeIP != m.adTreeDC {
		dcInfo += " (" + m.adTreeIP + ")"
	}
	meta := m.adTreeDomain
	if dcInfo != "" {
		meta += "  |  DC: " + dcInfo
	}
	if m.adTreeBaseDN != "" {
		meta += "  |  " + m.adTreeBaseDN
	}
	b.WriteString(title + subHeaderStyle.Render(meta) + "\n")

	selCount := ad.SelectedCount(m.adTree)
	newTotal := 0
	existingTotal := 0
	if m.adTree != nil {
		newTotal = m.adTree.NewCount
		existingTotal = m.adTree.ExistingCount
	}
	enabledTotal := newTotal + existingTotal
	summary := fmt.Sprintf(
		"Selected: %d new  |  Enabled: %d (%d new, %d existing)  |  Domain: %s",
		selCount,
		enabledTotal,
		newTotal,
		existingTotal,
		m.adTreeDomain,
	)
	if m.adTreeFilterMode {
		b.WriteString(subHeaderStyle.Render(summary) + "\n  Filter: " + m.adTreeFilterInput.View() + "\n")
	} else if strings.TrimSpace(m.adTreeFilterInput.Value()) != "" {
		b.WriteString(subHeaderStyle.Render(summary+fmt.Sprintf("  |  Filter: %q", m.adTreeFilterInput.Value())) + "\n")
	} else {
		b.WriteString(subHeaderStyle.Render(summary) + "\n")
	}

	panelWidth, innerWidth := m.panelDimensions()
	filter := m.adTreeFilterInput.Value()
	rows := ad.VisibleRows(m.adTree, filter)
	maxRows := m.adTreeVisibleRows()

	var renderedRows []string
	if len(rows) == 0 {
		if m.adTree == nil || (m.adTree.NewCount == 0 && m.adTree.ExistingCount == 0) {
			renderedRows = append(renderedRows, mutedStyle.Render(clampLine("  No enabled computers found in this domain.", innerWidth)))
		} else {
			renderedRows = append(renderedRows, mutedStyle.Render(clampLine("  No OUs or computers match the current filter.", innerWidth)))
		}
	} else {
		start := m.adTreeScroll
		if start < 0 {
			start = 0
		}
		end := start + maxRows
		if end > len(rows) {
			end = len(rows)
		}
		filtering := strings.TrimSpace(filter) != ""
		for i := start; i < end; i++ {
			line := formatADTreeRow(rows[i], filtering)
			if i == m.adTreeCursor {
				renderedRows = append(renderedRows, selectedRowStyle.Width(innerWidth).Render(clampLine("> "+line, innerWidth)))
			} else {
				renderedRows = append(renderedRows, normalRowStyle.Render(clampLine("  "+line, innerWidth)))
			}
		}
	}
	for len(renderedRows) < maxRows {
		renderedRows = append(renderedRows, "")
	}
	b.WriteString(panelStyle.Width(panelWidth).Render(strings.Join(renderedRows, "\n")) + "\n")

	if m.toastMsg != "" {
		if m.toastIsErr {
			b.WriteString(errorTextStyle.Render(" ! "+m.toastMsg) + "\n")
		} else {
			b.WriteString(toastStyle.Render(" * "+m.toastMsg) + "\n")
		}
	}

	footer := fmt.Sprintf("Space:Toggle  Enter/←/→:Expand  a:All/None  /:Filter  i:Import(%d)  b:Back  Esc:Cancel", selCount)
	b.WriteString(footerStyle.Render(footer))

	return clampScreen(b.String(), m.width, m.height)
}

func formatADTreeRow(r ad.FlatRow, filtering bool) string {
	n := r.Node
	indent := strings.Repeat("  ", r.Depth)

	if n.Kind == ad.NodeComputer {
		if n.Exists {
			return mutedStyle.Render(indent + "·   " + n.Label + " [exists]")
		}
		box := "[ ]"
		if n.Selected {
			box = "[x]"
		}
		return indent + box + " " + n.Label
	}

	box := "[ ]"
	switch ad.NodeCheckState(n) {
	case ad.CheckAll:
		box = "[x]"
	case ad.CheckPartial:
		box = "[-]"
	}
	arrow := "▸"
	if filtering || n.Expanded {
		arrow = "▾"
	}
	counts := fmt.Sprintf("(%d new)", n.NewCount)
	if n.ExistingCount > 0 {
		counts = fmt.Sprintf("(%d new, %d existing)", n.NewCount, n.ExistingCount)
	}
	return fmt.Sprintf("%s%s %s %s %s", indent, box, arrow, n.Label, mutedStyle.Render(counts))
}
