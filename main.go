package main

import (
	"flag"
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"

	"mateusjdev/pong/internal/config"
	"mateusjdev/pong/internal/tui"
)

func main() {
	cfgFlag := flag.String("config", "", "path to config.json")
	flag.Parse()

	cfgPath := *cfgFlag
	if cfgPath == "" {
		var err error
		cfgPath, err = config.DefaultPath()
		if err != nil {
			fmt.Fprintf(os.Stderr, "failed to resolve config path: %v\n", err)
			os.Exit(1)
		}
	}

	cfg, err := config.Load(cfgPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to load config (%s): %v\n", cfgPath, err)
		os.Exit(1)
	}

	model := tui.NewModel(cfgPath, cfg)
	p := tea.NewProgram(model, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "error running TUI: %v\n", err)
		os.Exit(1)
	}
}
