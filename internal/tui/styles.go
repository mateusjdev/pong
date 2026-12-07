package tui

import (
	"github.com/charmbracelet/lipgloss"

	"mateusjdev/pong/internal/netcheck"
)

var (
	colorPrimary   = lipgloss.Color("#7C3AED")
	colorSecondary = lipgloss.Color("#38BDF8")
	colorMuted     = lipgloss.Color("#6B7280")
	colorBorder    = lipgloss.Color("#374151")
	colorBgPanel   = lipgloss.Color("#111827")
	colorBgSelect  = lipgloss.Color("#1F2937")
	colorText      = lipgloss.Color("#F9FAFB")
	colorGreen     = lipgloss.Color("#10B981")
	colorYellow    = lipgloss.Color("#F59E0B")
	colorOrange    = lipgloss.Color("#F97316")
	colorRed       = lipgloss.Color("#EF4444")
	colorCyan      = lipgloss.Color("#06B6D4")

	headerStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorText).
			Background(colorPrimary).
			Padding(0, 1)

	subHeaderStyle = lipgloss.NewStyle().
			Foreground(colorMuted).
			Padding(0, 1)

	panelStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorBorder).
			Padding(0, 1)

	modalStyle = lipgloss.NewStyle().
			Border(lipgloss.ThickBorder()).
			BorderForeground(colorPrimary).
			Background(colorBgPanel).
			Padding(1, 2)

	tableHeaderStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(colorSecondary).
				BorderBottom(true).
				BorderStyle(lipgloss.NormalBorder()).
				BorderForeground(colorBorder)

	selectedRowStyle = lipgloss.NewStyle().
				Background(colorBgSelect).
				Foreground(colorText).
				Bold(true)

	normalRowStyle = lipgloss.NewStyle().
			Foreground(colorText)

	mutedStyle = lipgloss.NewStyle().
			Foreground(colorMuted)

	toastStyle = lipgloss.NewStyle().
			Foreground(colorGreen).
			Bold(true)

	errorTextStyle = lipgloss.NewStyle().
			Foreground(colorRed)

	footerStyle = lipgloss.NewStyle().
			Foreground(colorMuted).
			Padding(0, 1)
)

func statusBadge(status netcheck.HostStatus) string {
	var color lipgloss.Color
	switch status {
	case netcheck.StatusFree, netcheck.StatusOnline:
		color = colorGreen
	case netcheck.StatusUsing:
		color = colorCyan
	case netcheck.StatusIdle:
		color = colorYellow
	case netcheck.StatusDisconnected:
		color = colorOrange
	case netcheck.StatusOffline, netcheck.StatusError:
		color = colorRed
	case netcheck.StatusChecking:
		color = colorSecondary
	default:
		color = colorMuted
	}
	return lipgloss.NewStyle().
		Foreground(color).
		Bold(true).
		Render(string(status))
}
