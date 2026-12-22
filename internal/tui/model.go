package tui

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"mateusjdev/pong/internal/ad"
	"mateusjdev/pong/internal/config"
	"mateusjdev/pong/internal/netcheck"
)

type viewMode int

const (
	modeList viewMode = iota
	modeFilter
	modeAddEdit
	modeDelete
	modeSettings
	modeImport
	modeADConnect
	modeADTree
	modeHelp
)

type footerSubmenu int

const (
	submenuNone footerSubmenu = iota
	submenuCopy
	submenuAdd
	submenuEdit
	submenuConnect
	submenuPing
	submenuFilter
	submenuOrder
)

type checkAllResultMsg struct {
	result netcheck.HostState
	ch     <-chan netcheck.HostState
}

type checkAllDoneMsg struct{}

type hostCheckedMsg struct {
	result netcheck.HostState
}

type tickMsg time.Time

type clearToastMsg struct{}

const pendingGTimeout = time.Second

type clearPendingGMsg struct {
	seq int
}

// Model is the root Bubbletea model for the network computer manager.
type Model struct {
	cfgPath string
	cfg     config.Config

	states map[string]netcheck.HostState

	mode         viewMode
	submenu      footerSubmenu
	cursor       int
	scrollOffset int
	pendingG     bool
	pendingGSeq  int
	domainFilter int // 0 = All, 1 = Domain[0], 2 = Domain[1]
	filterInput  textinput.Model

	// Add/Edit modal state
	editIndex      int // -1 for add, >=0 for edit
	hostInput      textinput.Model
	noteInput      textinput.Model
	domainChoice   int // 0 = Domain[0], 1 = Domain[1], 2 = None/FQDN
	pingOnlyChoice bool
	addEditFocus   int // 0 = hostname, 1 = domain, 2 = note
	modalError     string

	// Settings modal state
	dom1Input       textinput.Model
	dom1DNSInput    textinput.Model
	dom1CredInput   textinput.Model
	dom2Input       textinput.Model
	dom2DNSInput    textinput.Model
	dom2CredInput   textinput.Model
	refreshInput    textinput.Model
	idleInput       textinput.Model
	autoRefreshEdit bool
	autoStartupEdit bool
	settingsFocus   int // 0..9

	// Bulk import modal state
	importPathInput textinput.Model
	importDomain    int // 0 = Domain[0], 1 = Domain[1]
	importFocus     int // 0 = path, 1 = domain

	// Active Directory connect modal state
	adDomainIdx    int
	adDCInput      textinput.Model
	adProtocol     ad.Protocol
	adSkipTLS      bool
	adCredResolved *netcheck.WinCredential
	adCredErr      string
	adUserInput    textinput.Model
	adPassInput    textinput.Model
	adConnectFocus int // 0=domain, 1=dc, 2=protocol, 3=skipTLS, 4=user, 5=pass
	adLoading      bool
	adCancel       context.CancelFunc

	// Active Directory tree browser state
	adTree            *ad.TreeNode
	adTreeDC          string
	adTreeIP          string
	adTreeBaseDN      string
	adTreeDomain      string
	adTreeCursor      int
	adTreeScroll      int
	adTreeFilterMode  bool
	adTreeFilterInput textinput.Model

	checkingAll      bool
	checkingImported int
	lastRefresh      time.Time
	spinner          spinner.Model

	toastMsg   string
	toastIsErr bool

	width  int
	height int
}

// NewModel creates an initialized Bubbletea model.
func NewModel(cfgPath string, cfg config.Config) Model {
	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = lipgloss.NewStyle().Foreground(colorSecondary)

	fi := textinput.New()
	fi.Placeholder = "filter by hostname, user, status, note..."
	fi.CharLimit = 64

	hi := textinput.New()
	hi.Placeholder = "e.g. PC-FIN-01"
	hi.CharLimit = 128

	ni := textinput.New()
	ni.Placeholder = "optional note (e.g. Reception)"
	ni.CharLimit = 64

	d1 := textinput.New()
	d1.Placeholder = "domain1.local"
	d1.CharLimit = 128
	d1.Width = 44

	ddns1 := textinput.New()
	ddns1.Placeholder = "optional DNS IPs, csv (port 53)"
	ddns1.CharLimit = 256
	ddns1.Width = 44

	dc1 := textinput.New()
	dc1.Placeholder = "optional cmdkey target (blank = auto)"
	dc1.CharLimit = 128
	dc1.Width = 44

	d2 := textinput.New()
	d2.Placeholder = "domain2.local"
	d2.CharLimit = 128
	d2.Width = 44

	ddns2 := textinput.New()
	ddns2.Placeholder = "optional DNS IPs, csv (port 53)"
	ddns2.CharLimit = 256
	ddns2.Width = 44

	dc2 := textinput.New()
	dc2.Placeholder = "optional cmdkey target (blank = auto)"
	dc2.CharLimit = 128
	dc2.Width = 44

	ri := textinput.New()
	ri.Placeholder = "30"
	ri.CharLimit = 5
	ri.Width = 8

	ii := textinput.New()
	ii.Placeholder = "5"
	ii.CharLimit = 5
	ii.Width = 8

	imp := textinput.New()
	imp.Placeholder = `C:\path\to\hosts.csv`
	imp.CharLimit = 260

	adDC := textinput.New()
	adDC.Placeholder = "auto (DNS SRV)"
	adDC.CharLimit = 128
	adDC.Width = 42

	adUser := textinput.New()
	adUser.Placeholder = `DOMAIN\user or user@domain.local`
	adUser.CharLimit = 128
	adUser.Width = 42

	adPass := textinput.New()
	adPass.Placeholder = "temporary password (not saved)"
	adPass.CharLimit = 128
	adPass.Width = 42
	adPass.EchoMode = textinput.EchoPassword
	adPass.EchoCharacter = '*'

	adFilter := textinput.New()
	adFilter.Placeholder = "filter by OU or hostname..."
	adFilter.CharLimit = 64

	states := make(map[string]netcheck.HostState, len(cfg.Hosts))
	for _, h := range cfg.Hosts {
		states[hostKey(h)] = netcheck.HostState{
			Host:   h,
			Status: netcheck.StatusUnknown,
		}
	}

	return Model{
		cfgPath:           cfgPath,
		cfg:               cfg,
		states:            states,
		mode:              modeList,
		filterInput:       fi,
		hostInput:         hi,
		noteInput:         ni,
		dom1Input:         d1,
		dom1DNSInput:      ddns1,
		dom1CredInput:     dc1,
		dom2Input:         d2,
		dom2DNSInput:      ddns2,
		dom2CredInput:     dc2,
		refreshInput:      ri,
		idleInput:         ii,
		importPathInput:   imp,
		adDCInput:         adDC,
		adProtocol:        ad.ProtocolLDAPS,
		adUserInput:       adUser,
		adPassInput:       adPass,
		adTreeFilterInput: adFilter,
		spinner:           sp,
		width:             100,
		height:            30,
	}
}

func hostKey(h config.HostEntry) string {
	return strings.ToLower(h.FQDN())
}

// Init starts the initial host checks, spinner, and auto-refresh ticker.
func (m Model) Init() tea.Cmd {
	cmds := []tea.Cmd{m.spinner.Tick}
	if m.cfg.Settings.AutoPingOnStartup && len(m.cfg.Hosts) > 0 {
		m.checkingAll = true
		cmds = append(cmds, checkAllCmd(m.cfg))
	}
	if m.cfg.Settings.AutoRefresh {
		cmds = append(cmds, scheduleTick(m.cfg.Settings.RefreshIntervalSec))
	}
	return tea.Batch(cmds...)
}

func scheduleTick(seconds int) tea.Cmd {
	if seconds <= 0 {
		seconds = 30
	}
	return tea.Tick(time.Duration(seconds)*time.Second, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

func checkAllCmd(cfg config.Config) tea.Cmd {
	copied := cfg
	copied.Hosts = make([]config.HostEntry, len(cfg.Hosts))
	copy(copied.Hosts, cfg.Hosts)
	return func() tea.Msg {
		ch := make(chan netcheck.HostState, len(copied.Hosts))
		go func() {
			defer close(ch)
			netcheck.CheckAllStream(context.Background(), copied, func(res netcheck.HostState) {
				ch <- res
			})
		}()
		return waitForCheckResult(ch)()
	}
}

func waitForCheckResult(ch <-chan netcheck.HostState) tea.Cmd {
	return func() tea.Msg {
		res, ok := <-ch
		if !ok {
			return checkAllDoneMsg{}
		}
		return checkAllResultMsg{result: res, ch: ch}
	}
}

func checkHostCmd(cfg config.Config, host config.HostEntry) tea.Cmd {
	copied := cfg
	return func() tea.Msg {
		res := netcheck.CheckHost(context.Background(), copied, host)
		return hostCheckedMsg{result: res}
	}
}

func clearToastAfter(d time.Duration) tea.Cmd {
	return tea.Tick(d, func(time.Time) tea.Msg {
		return clearToastMsg{}
	})
}

func (m *Model) startPendingG() tea.Cmd {
	m.pendingG = true
	m.pendingGSeq++
	seq := m.pendingGSeq
	return tea.Tick(pendingGTimeout, func(time.Time) tea.Msg {
		return clearPendingGMsg{seq: seq}
	})
}

func (m *Model) clearPendingG() {
	m.pendingG = false
	m.pendingGSeq++
}

// Update handles messages and user input.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.ensureCursorVisible(len(m.filteredHosts()))
		if m.mode == modeADTree && m.adTree != nil {
			rows := ad.VisibleRows(m.adTree, m.adTreeFilterInput.Value())
			m.ensureADTreeCursorVisible(len(rows))
		}
		return m, nil

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case clearToastMsg:
		m.toastMsg = ""
		m.toastIsErr = false
		return m, nil

	case clearPendingGMsg:
		if msg.seq == m.pendingGSeq {
			m.pendingG = false
		}
		return m, nil

	case tickMsg:
		var cmds []tea.Cmd
		if m.cfg.Settings.AutoRefresh {
			cmds = append(cmds, scheduleTick(m.cfg.Settings.RefreshIntervalSec))
			if !m.checkingAll && len(m.cfg.Hosts) > 0 {
				m.checkingAll = true
				cmds = append(cmds, checkAllCmd(m.cfg))
			}
		}
		return m, tea.Batch(cmds...)

	case checkAllResultMsg:
		selectedKey := m.selectedHostKey()
		m.states[hostKey(msg.result.Host)] = msg.result
		m.restoreSelection(selectedKey)
		return m, waitForCheckResult(msg.ch)

	case checkAllDoneMsg:
		m.checkingAll = false
		m.lastRefresh = time.Now()
		return m, nil

	case checkHostsResultMsg:
		selectedKey := m.selectedHostKey()
		m.states[hostKey(msg.result.Host)] = msg.result
		m.restoreSelection(selectedKey)
		return m, waitForCheckHostsResult(msg.ch)

	case checkHostsDoneMsg:
		if m.checkingImported > 0 {
			m.checkingImported--
		}
		m.lastRefresh = time.Now()
		return m, nil

	case adTreeLoadedMsg:
		return m.handleADTreeLoaded(msg)

	case hostCheckedMsg:
		selectedKey := m.selectedHostKey()
		m.states[hostKey(msg.result.Host)] = msg.result
		m.restoreSelection(selectedKey)
		return m, nil

	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		switch m.mode {
		case modeList:
			return m.updateListMode(msg)
		case modeFilter:
			return m.updateFilterMode(msg)
		case modeAddEdit:
			return m.updateAddEditMode(msg)
		case modeDelete:
			return m.updateDeleteMode(msg)
		case modeSettings:
			return m.updateSettingsMode(msg)
		case modeImport:
			return m.updateImportMode(msg)
		case modeADConnect:
			return m.updateADConnectMode(msg)
		case modeADTree:
			return m.updateADTreeMode(msg)
		case modeHelp:
			if msg.String() == "esc" || msg.String() == "?" || msg.String() == "enter" || msg.String() == "q" {
				m.mode = modeList
			}
			return m, nil
		}
	}

	return m, nil
}

func (m Model) updateListMode(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	filtered := m.filteredHosts()
	if m.submenu != submenuNone {
		m.clearPendingG()
		return m.updateSubmenu(msg, filtered)
	}

	wasPendingG := m.pendingG
	if wasPendingG {
		m.clearPendingG()
	}

	switch msg.String() {
	case "q":
		return m, tea.Quit
	case "?":
		m.mode = modeHelp
		return m, nil
	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
			m.ensureCursorVisible(len(filtered))
		}
		return m, nil
	case "down", "j":
		if m.cursor < len(filtered)-1 {
			m.cursor++
			m.ensureCursorVisible(len(filtered))
		}
		return m, nil
	case "g":
		if wasPendingG {
			if len(filtered) > 0 {
				m.cursor = 0
				m.ensureCursorVisible(len(filtered))
			}
			return m, nil
		}
		return m, m.startPendingG()
	case "home":
		if len(filtered) > 0 {
			m.cursor = 0
			m.ensureCursorVisible(len(filtered))
		}
		return m, nil
	case "G", "end":
		if len(filtered) > 0 {
			m.cursor = len(filtered) - 1
			m.ensureCursorVisible(len(filtered))
		}
		return m, nil
	case "/":
		m.submenu = submenuFilter
		return m, nil
	case "o":
		m.submenu = submenuOrder
		return m, nil
	case "p":
		m.cfg.Settings.AutoRefresh = !m.cfg.Settings.AutoRefresh
		_ = config.Save(m.cfgPath, m.cfg)
		if m.cfg.Settings.AutoRefresh {
			return m, tea.Batch(
				m.setToast("Auto-refresh resumed", false),
				scheduleTick(m.cfg.Settings.RefreshIntervalSec),
			)
		}
		return m, m.setToast("Auto-refresh paused", false)

	case "r":
		m.submenu = submenuPing
		return m, nil

	case "a":
		m.submenu = submenuAdd
		return m, nil

	case "e":
		m.submenu = submenuEdit
		return m, nil

	case "delete":
		if _, ok := m.selectedConfigIndex(filtered); !ok {
			return m, nil
		}
		m.mode = modeDelete
		return m, nil

	case "s":
		m.openSettingsModal()
		return m, textinput.Blink

	case "m":
		m.submenu = submenuConnect
		return m, nil

	case "c":
		m.submenu = submenuCopy
		return m, nil
	}

	return m, nil
}

func (m Model) updateSubmenu(msg tea.KeyMsg, filtered []filteredItem) (tea.Model, tea.Cmd) {
	active := m.submenu
	m.submenu = submenuNone

	switch active {
	case submenuCopy:
		switch msg.String() {
		case "i":
			idx, ok := m.selectedConfigIndex(filtered)
			if !ok {
				return m, nil
			}
			st := m.states[hostKey(m.cfg.Hosts[idx])]
			if st.Ping.IP == "" {
				return m, m.setToast("No IP resolved yet", true)
			}
			if err := copyText(st.Ping.IP); err != nil {
				return m, m.setToast("Copy failed: "+err.Error(), true)
			}
			return m, m.setToast("Copied IP "+st.Ping.IP, false)
		case "h":
			idx, ok := m.selectedConfigIndex(filtered)
			if !ok {
				return m, nil
			}
			fqdn := m.cfg.Hosts[idx].FQDN()
			if err := copyText(fqdn); err != nil {
				return m, m.setToast("Copy failed: "+err.Error(), true)
			}
			return m, m.setToast("Copied "+fqdn, false)
		case "u":
			idx, ok := m.selectedConfigIndex(filtered)
			if !ok {
				return m, nil
			}
			st := m.states[hostKey(m.cfg.Hosts[idx])]
			if st.PrimarySession == nil || st.PrimarySession.Username == "" {
				return m, m.setToast("No active user on host", true)
			}
			if err := copyText(st.PrimarySession.Username); err != nil {
				return m, m.setToast("Copy failed: "+err.Error(), true)
			}
			return m, m.setToast("Copied user "+st.PrimarySession.Username, false)
		}

	case submenuAdd:
		switch msg.String() {
		case "a":
			m.openAddModal()
			return m, textinput.Blink
		case "i":
			m.openImportModal()
			return m, textinput.Blink
		case "d":
			m.openADConnectModal()
			return m, textinput.Blink
		}

	case submenuEdit:
		switch msg.String() {
		case "c":
			idx, ok := m.selectedConfigIndex(filtered)
			if !ok {
				return m, nil
			}
			m.openEditModal(idx)
			return m, textinput.Blink
		case "r":
			if _, ok := m.selectedConfigIndex(filtered); !ok {
				return m, nil
			}
			m.mode = modeDelete
			return m, nil
		}

	case submenuConnect:
		switch msg.String() {
		case "r":
			idx, ok := m.selectedConfigIndex(filtered)
			if !ok {
				return m, nil
			}
			host := m.cfg.Hosts[idx]
			target := rdpTargetForHost(host, m.states[hostKey(host)])
			if err := launchRDP(target); err != nil {
				return m, m.setToast("RDP failed: "+err.Error(), true)
			}
			return m, m.setToast("Launched RDP to "+target, false)
		}

	case submenuPing:
		switch msg.String() {
		case "s":
			idx, ok := m.selectedConfigIndex(filtered)
			if !ok {
				return m, nil
			}
			h := m.cfg.Hosts[idx]
			st := m.states[hostKey(h)]
			st.Host = h
			st.Status = netcheck.StatusChecking
			m.states[hostKey(h)] = st
			return m, checkHostCmd(m.cfg, h)
		case "a":
			if len(m.cfg.Hosts) == 0 || m.checkingAll {
				return m, nil
			}
			m.checkingAll = true
			return m, checkAllCmd(m.cfg)
		}

	case submenuFilter:
		switch msg.String() {
		case "t":
			m.mode = modeFilter
			m.filterInput.Focus()
			return m, textinput.Blink
		case "d":
			m.domainFilter = (m.domainFilter + 1) % 3
			m.cursor = 0
			m.scrollOffset = 0
			return m, nil
		case "x":
			m.filterInput.SetValue("")
			m.domainFilter = 0
			m.cursor = 0
			m.scrollOffset = 0
			return m, nil
		}

	case submenuOrder:
		switch msg.String() {
		case "h":
			m.applySort(sortHostname)
			return m, nil
		case "d":
			m.applySort(sortDomain)
			return m, nil
		case "s":
			m.applySort(sortStatus)
			return m, nil
		case "p":
			m.applySort(sortPing)
			return m, nil
		case "u":
			m.applySort(sortUser)
			return m, nil
		case "x":
			m.resetSort()
			return m, nil
		}
	}

	return m, nil
}

func (m *Model) applySort(field string) {
	if m.cfg.Settings.SortBy == field {
		m.cfg.Settings.SortDesc = !m.cfg.Settings.SortDesc
	} else {
		m.cfg.Settings.SortBy = field
		m.cfg.Settings.SortDesc = false
	}
	m.cursor = 0
	m.scrollOffset = 0
	_ = config.Save(m.cfgPath, m.cfg)
}

func (m *Model) resetSort() {
	m.cfg.Settings.SortBy = sortNone
	m.cfg.Settings.SortDesc = false
	m.cursor = 0
	m.scrollOffset = 0
	_ = config.Save(m.cfgPath, m.cfg)
}

func (m Model) updateFilterMode(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.filterInput.SetValue("")
		m.filterInput.Blur()
		m.mode = modeList
		m.cursor = 0
		m.scrollOffset = 0
		return m, nil
	case "enter":
		m.filterInput.Blur()
		m.mode = modeList
		m.cursor = 0
		m.scrollOffset = 0
		return m, nil
	}
	var cmd tea.Cmd
	m.filterInput, cmd = m.filterInput.Update(msg)
	m.cursor = 0
	m.scrollOffset = 0
	return m, cmd
}

func (m *Model) openAddModal() {
	m.mode = modeAddEdit
	m.editIndex = -1
	m.modalError = ""
	m.hostInput.SetValue("")
	m.noteInput.SetValue("")
	m.domainChoice = 0
	if m.domainFilter == 2 {
		m.domainChoice = 1
	}
	m.pingOnlyChoice = false
	m.addEditFocus = 0
	m.hostInput.Focus()
	m.noteInput.Blur()
}

func (m *Model) openEditModal(idx int) {
	h := m.cfg.Hosts[idx]
	m.mode = modeAddEdit
	m.editIndex = idx
	m.modalError = ""
	m.hostInput.SetValue(h.Hostname)
	m.noteInput.SetValue(h.Note)
	switch {
	case strings.EqualFold(h.Domain, m.cfg.Domains[0]):
		m.domainChoice = 0
	case strings.EqualFold(h.Domain, m.cfg.Domains[1]):
		m.domainChoice = 1
	default:
		m.domainChoice = 2
	}
	m.addEditFocus = 0
	m.pingOnlyChoice = h.PingOnly
	m.hostInput.Focus()
	m.noteInput.Blur()
}

func (m Model) updateAddEditMode(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.mode = modeList
		return m, nil
	case "tab", "shift+tab":
		if msg.String() == "shift+tab" {
			m.addEditFocus = (m.addEditFocus + 3) % 4
		} else {
			m.addEditFocus = (m.addEditFocus + 1) % 4
		}
		m.syncAddEditFocus()
		return m, nil
	case "left", "right", " ":
		if m.addEditFocus == 1 {
			if msg.String() == "left" {
				m.domainChoice = (m.domainChoice + 2) % 3
			} else {
				m.domainChoice = (m.domainChoice + 1) % 3
			}
			return m, nil
		}
		if m.addEditFocus == 3 {
			m.pingOnlyChoice = !m.pingOnlyChoice
			return m, nil
		}
	case "enter":
		hostname := strings.TrimSpace(m.hostInput.Value())
		if hostname == "" {
			m.modalError = "Hostname is required"
			return m, nil
		}
		domain := ""
		if m.domainChoice == 0 {
			domain = m.cfg.Domains[0]
		} else if m.domainChoice == 1 {
			domain = m.cfg.Domains[1]
		}
		entry := config.HostEntry{
			Hostname: hostname,
			Domain:   domain,
			Note:     strings.TrimSpace(m.noteInput.Value()),
			PingOnly: m.pingOnlyChoice,
		}

		// Prevent duplicates
		newKey := hostKey(entry)
		for i, existing := range m.cfg.Hosts {
			if i != m.editIndex && hostKey(existing) == newKey {
				m.modalError = "Host already exists: " + entry.FQDN()
				return m, nil
			}
		}

		if m.editIndex >= 0 {
			oldKey := hostKey(m.cfg.Hosts[m.editIndex])
			if oldKey != newKey {
				delete(m.states, oldKey)
			}
			m.cfg.Hosts[m.editIndex] = entry
		} else {
			m.cfg.Hosts = append(m.cfg.Hosts, entry)
		}

		if err := config.Save(m.cfgPath, m.cfg); err != nil {
			m.modalError = "Save failed: " + err.Error()
			return m, nil
		}

		m.states[newKey] = netcheck.HostState{
			Host:   entry,
			Status: netcheck.StatusChecking,
		}
		m.mode = modeList
		return m, checkHostCmd(m.cfg, entry)
	}

	var cmd tea.Cmd
	if m.addEditFocus == 0 {
		m.hostInput, cmd = m.hostInput.Update(msg)
	} else if m.addEditFocus == 2 {
		m.noteInput, cmd = m.noteInput.Update(msg)
	}
	return m, cmd
}

func (m *Model) syncAddEditFocus() {
	m.hostInput.Blur()
	m.noteInput.Blur()
	if m.addEditFocus == 0 {
		m.hostInput.Focus()
	} else if m.addEditFocus == 2 {
		m.noteInput.Focus()
	}
}

func (m Model) updateDeleteMode(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "n":
		m.mode = modeList
		return m, nil
	case "y", "enter":
		filtered := m.filteredHosts()
		idx, ok := m.selectedConfigIndex(filtered)
		if ok {
			removed := m.cfg.Hosts[idx]
			delete(m.states, hostKey(removed))
			m.cfg.Hosts = append(m.cfg.Hosts[:idx], m.cfg.Hosts[idx+1:]...)
			_ = config.Save(m.cfgPath, m.cfg)
			if m.cursor >= len(m.filteredHosts()) && m.cursor > 0 {
				m.cursor--
			}
			m.mode = modeList
			return m, m.setToast("Deleted "+removed.FQDN(), false)
		}
		m.mode = modeList
		return m, nil
	}
	return m, nil
}

func (m *Model) openSettingsModal() {
	m.mode = modeSettings
	m.modalError = ""
	m.dom1Input.SetValue(m.cfg.Domains[0])
	m.dom1DNSInput.SetValue(m.cfg.DomainDNS[0])
	m.dom1CredInput.SetValue(m.cfg.DomainCreds[0])
	m.dom2Input.SetValue(m.cfg.Domains[1])
	m.dom2DNSInput.SetValue(m.cfg.DomainDNS[1])
	m.dom2CredInput.SetValue(m.cfg.DomainCreds[1])
	m.refreshInput.SetValue(strconv.Itoa(m.cfg.Settings.RefreshIntervalSec))
	m.idleInput.SetValue(strconv.Itoa(m.cfg.Settings.IdleThresholdMin))
	m.autoRefreshEdit = m.cfg.Settings.AutoRefresh
	m.autoStartupEdit = m.cfg.Settings.AutoPingOnStartup
	m.settingsFocus = 0
	m.syncSettingsFocus()
}

func (m Model) updateSettingsMode(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.mode = modeList
		return m, nil
	case "tab", "shift+tab":
		if msg.String() == "shift+tab" {
			m.settingsFocus = (m.settingsFocus + 9) % 10
		} else {
			m.settingsFocus = (m.settingsFocus + 1) % 10
		}
		m.syncSettingsFocus()
		return m, nil
	case " ", "left", "right":
		if m.settingsFocus == 8 {
			m.autoRefreshEdit = !m.autoRefreshEdit
			return m, nil
		}
		if m.settingsFocus == 9 {
			m.autoStartupEdit = !m.autoStartupEdit
			return m, nil
		}
	case "enter":
		m.modalError = ""
		d1 := strings.TrimSpace(m.dom1Input.Value())
		ddns1, errDNS1 := config.ParseDNSServers(m.dom1DNSInput.Value())
		if errDNS1 != nil {
			m.modalError = "Domain 1 DNS: " + errDNS1.Error()
			return m, nil
		}
		dc1 := strings.TrimSpace(m.dom1CredInput.Value())
		d2 := strings.TrimSpace(m.dom2Input.Value())
		ddns2, errDNS2 := config.ParseDNSServers(m.dom2DNSInput.Value())
		if errDNS2 != nil {
			m.modalError = "Domain 2 DNS: " + errDNS2.Error()
			return m, nil
		}
		dc2 := strings.TrimSpace(m.dom2CredInput.Value())
		refSec, err1 := strconv.Atoi(strings.TrimSpace(m.refreshInput.Value()))
		idleMin, err2 := strconv.Atoi(strings.TrimSpace(m.idleInput.Value()))
		if err1 != nil || refSec < 5 {
			m.modalError = "Refresh interval must be >= 5 seconds"
			return m, nil
		}
		if err2 != nil || idleMin < 1 {
			m.modalError = "Idle threshold must be >= 1 minute"
			return m, nil
		}

		m.cfg.Domains[0] = d1
		m.cfg.DomainDNS[0] = strings.Join(ddns1, ", ")
		m.cfg.DomainCreds[0] = dc1
		m.cfg.Domains[1] = d2
		m.cfg.DomainDNS[1] = strings.Join(ddns2, ", ")
		m.cfg.DomainCreds[1] = dc2
		m.cfg.Settings.RefreshIntervalSec = refSec
		m.cfg.Settings.IdleThresholdMin = idleMin
		m.cfg.Settings.AutoRefresh = m.autoRefreshEdit
		m.cfg.Settings.AutoPingOnStartup = m.autoStartupEdit

		if err := config.Save(m.cfgPath, m.cfg); err != nil {
			m.modalError = "Save failed: " + err.Error()
			return m, nil
		}
		m.mode = modeList
		return m, m.setToast("Settings saved", false)
	}

	var cmd tea.Cmd
	switch m.settingsFocus {
	case 0:
		m.dom1Input, cmd = m.dom1Input.Update(msg)
	case 1:
		m.dom1DNSInput, cmd = m.dom1DNSInput.Update(msg)
	case 2:
		m.dom1CredInput, cmd = m.dom1CredInput.Update(msg)
	case 3:
		m.dom2Input, cmd = m.dom2Input.Update(msg)
	case 4:
		m.dom2DNSInput, cmd = m.dom2DNSInput.Update(msg)
	case 5:
		m.dom2CredInput, cmd = m.dom2CredInput.Update(msg)
	case 6:
		m.refreshInput, cmd = m.refreshInput.Update(msg)
	case 7:
		m.idleInput, cmd = m.idleInput.Update(msg)
	}
	return m, cmd
}

func (m *Model) syncSettingsFocus() {
	m.dom1Input.Blur()
	m.dom1DNSInput.Blur()
	m.dom1CredInput.Blur()
	m.dom2Input.Blur()
	m.dom2DNSInput.Blur()
	m.dom2CredInput.Blur()
	m.refreshInput.Blur()
	m.idleInput.Blur()
	switch m.settingsFocus {
	case 0:
		m.dom1Input.Focus()
	case 1:
		m.dom1DNSInput.Focus()
	case 2:
		m.dom1CredInput.Focus()
	case 3:
		m.dom2Input.Focus()
	case 4:
		m.dom2DNSInput.Focus()
	case 5:
		m.dom2CredInput.Focus()
	case 6:
		m.refreshInput.Focus()
	case 7:
		m.idleInput.Focus()
	}
}

func (m *Model) openImportModal() {
	m.mode = modeImport
	m.modalError = ""
	m.importPathInput.SetValue("")
	m.importDomain = 0
	m.importFocus = 0
	m.importPathInput.Focus()
}

func (m Model) updateImportMode(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.mode = modeList
		return m, nil
	case "tab", "shift+tab":
		m.importFocus = (m.importFocus + 1) % 2
		if m.importFocus == 0 {
			m.importPathInput.Focus()
		} else {
			m.importPathInput.Blur()
		}
		return m, nil
	case " ", "left", "right":
		if m.importFocus == 1 {
			m.importDomain = (m.importDomain + 1) % 2
			return m, nil
		}
	case "enter":
		path := strings.Trim(strings.TrimSpace(m.importPathInput.Value()), `"`)
		if path == "" {
			m.modalError = "File path is required"
			return m, nil
		}
		entries, err := importHostsFromFile(path, m.cfg.Domains[m.importDomain])
		if err != nil {
			m.modalError = "Import failed: " + err.Error()
			return m, nil
		}
		existing := make(map[string]bool, len(m.cfg.Hosts))
		for _, h := range m.cfg.Hosts {
			existing[hostKey(h)] = true
		}
		added := 0
		for _, e := range entries {
			k := hostKey(e)
			if !existing[k] {
				existing[k] = true
				m.cfg.Hosts = append(m.cfg.Hosts, e)
				m.states[k] = netcheck.HostState{Host: e, Status: netcheck.StatusUnknown}
				added++
			}
		}
		if err := config.Save(m.cfgPath, m.cfg); err != nil {
			m.modalError = "Save failed: " + err.Error()
			return m, nil
		}
		m.mode = modeList
		cmds := []tea.Cmd{m.setToast(fmt.Sprintf("Imported %d new host(s)", added), false)}
		if added > 0 && !m.checkingAll {
			m.checkingAll = true
			cmds = append(cmds, checkAllCmd(m.cfg))
		}
		return m, tea.Batch(cmds...)
	}

	var cmd tea.Cmd
	if m.importFocus == 0 {
		m.importPathInput, cmd = m.importPathInput.Update(msg)
	}
	return m, cmd
}

func (m *Model) setToast(msg string, isErr bool) tea.Cmd {
	m.toastMsg = msg
	m.toastIsErr = isErr
	return clearToastAfter(4 * time.Second)
}

type filteredItem struct {
	configIdx int
	state     netcheck.HostState
}

func (m Model) filteredHosts() []filteredItem {
	query := strings.ToLower(strings.TrimSpace(m.filterInput.Value()))
	var items []filteredItem

	for i, h := range m.cfg.Hosts {
		if m.domainFilter == 1 && !strings.EqualFold(h.Domain, m.cfg.Domains[0]) {
			continue
		}
		if m.domainFilter == 2 && !strings.EqualFold(h.Domain, m.cfg.Domains[1]) {
			continue
		}

		st, ok := m.states[hostKey(h)]
		if !ok {
			st = netcheck.HostState{Host: h, Status: netcheck.StatusUnknown}
		}

		if query != "" {
			user := ""
			if st.PrimarySession != nil {
				user = st.PrimarySession.Username
			}
			haystack := strings.ToLower(h.Hostname + " " + h.Domain + " " + h.Note + " " + string(st.Status) + " " + user + " " + st.Ping.IP)
			if !strings.Contains(haystack, query) {
				continue
			}
		}

		items = append(items, filteredItem{configIdx: i, state: st})
	}
	sortItems(items, m.cfg.Settings.SortBy, m.cfg.Settings.SortDesc)
	return items
}

func (m Model) selectedHostKey() string {
	filtered := m.filteredHosts()
	if len(filtered) == 0 || m.cursor < 0 || m.cursor >= len(filtered) {
		return ""
	}
	return hostKey(filtered[m.cursor].state.Host)
}

func (m *Model) restoreSelection(key string) {
	if key == "" {
		return
	}
	filtered := m.filteredHosts()
	for i, item := range filtered {
		if hostKey(item.state.Host) == key {
			m.cursor = i
			m.ensureCursorVisible(len(filtered))
			return
		}
	}
}

func (m Model) selectedConfigIndex(filtered []filteredItem) (int, bool) {
	if len(filtered) == 0 || m.cursor < 0 || m.cursor >= len(filtered) {
		return -1, false
	}
	return filtered[m.cursor].configIdx, true
}

func (m *Model) ensureCursorVisible(total int) {
	maxRows := m.tableVisibleRows()
	if m.cursor < m.scrollOffset {
		m.scrollOffset = m.cursor
	} else if m.cursor >= m.scrollOffset+maxRows {
		m.scrollOffset = m.cursor - maxRows + 1
	}
	if m.scrollOffset < 0 {
		m.scrollOffset = 0
	}
	if total <= maxRows {
		m.scrollOffset = 0
	}
}

func (m Model) tableVisibleRows() int {
	// Non-table chrome: header (1) + summary (1) + table borders/header (4) + detail pane (8) + footer (1) + bottom margin (1) = 16
	overhead := 16
	if m.mode == modeFilter {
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
