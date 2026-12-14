# AGENTS.md

Project overview and conventions for AI coding assistants working in `mateusjdev/pong`.

## Project Summary

**pong** is a Windows-focused Go terminal UI (TUI) application built with [Bubbletea](https://github.com/charmbracelet/bubbletea) for monitoring Active Directory / network computers:
- Pings configured hosts and checks logged-in user sessions (`quser`).
- Supports multi-domain environments and Windows Credential Manager (`wincred_windows.go`) for cross-domain / untrusted-domain authentication.
- Provides quick actions from the TUI: launch RDP (`mstsc /v:<target>`), copy host/info to clipboard, filter/search, add/edit/delete hosts, bulk import from `.txt`/`.csv`, and configure settings.

## Tech Stack

- **Language:** Go (`go 1.27.4` in `go.mod`)
- **TUI:** `github.com/charmbracelet/bubbletea`, `bubbles`, `lipgloss`
- **Clipboard:** `github.com/atotto/clipboard`
- **Platform:** Windows-targeted (uses `mstsc`, Windows Credential Manager, `quser`, `ping`)

## Repository Structure

```text
.
├── main.go                          # Entrypoint: -config flag, loads config, starts Bubbletea TUI
├── go.mod / go.sum                  # Go module mateusjdev/pong
└── internal/
    ├── config/
    │   ├── config.go                # Config, HostEntry, Settings, DefaultPath, Load, FQDN
    │   └── config_test.go
    ├── netcheck/
    │   ├── checker.go               # CheckHost, CheckAll (12-worker pool), DetermineStatus, HostStatus
    │   ├── ping.go                  # PingHost
    │   ├── quser.go                 # QueryUser (RDP/user session parsing)
    │   ├── wincred_windows.go       # ResolveCredential via Windows Credential Manager
    │   └── netcheck_test.go
    └── tui/
        ├── model.go                 # Root Bubbletea Model, viewMode state machine, Update loop
        ├── views.go                 # Rendering for list, filter, modals, settings, import, help
        ├── styles.go                # Lipgloss styles
        ├── actions.go               # launchRDP, copyText, importHostsFromFile
        └── actions_test.go
    └── version/
        └── version.go               # Application semantic version constant (Version)
```

## Key Architecture & Conventions

- **Config Resolution (`internal/config/config.go`):**
  - `-config <path>` CLI flag overrides default path.
  - `DefaultPath()` checks `./config.json` first; otherwise uses `os.UserConfigDir()/pong/config.json` (`%APPDATA%\pong\config.json` on Windows).
  - `Config` stores `Domains [2]string`, `DomainCreds [2]string`, `Settings`, and `Hosts []HostEntry`.
- **Host Checking (`internal/netcheck/checker.go`):**
  - `CheckAll` runs `CheckHost` concurrently using a bounded pool (`maxWorkers = 12`).
  - `CheckHost` pings first; if alive, resolves credentials and runs `QueryUser`. When using explicit/resolved credentials with a known IP, it queries by IP so RPC uses NTLM over `IPC$` instead of failing Kerberos across untrusted domains.
  - `HostStatus` values: `Unknown`, `Checking`, `Offline`, `Free`, `Using`, `Idle`, `Disconnected`, `Error`.
- **TUI (`internal/tui/`):**
  - `Model` manages `viewMode` (`modeList`, `modeFilter`, `modeAddEdit`, `modeDelete`, `modeSettings`, `modeImport`, `modeHelp`).
- **Versioning (`internal/version/version.go`):**
  - `Version` holds the semantic version string (e.g., `v0.1.0`) displayed in the help modal.
  - **Every code-change iteration must bump the patch version** in `internal/version/version.go` (e.g., `v0.1.0` → `v0.1.1`). Skip bumping for doc-only edits.

## Common Commands

- **Run tests:** `go test ./...`
- **Build:** `go build .`
- **Run:** `go run .` (or `go run . -config path/to/config.json`)
