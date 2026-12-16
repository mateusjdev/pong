package tui

import (
	"sort"
	"strings"

	"mateusjdev/pong/internal/netcheck"
)

const (
	sortNone     = ""
	sortHostname = "hostname"
	sortDomain   = "domain"
	sortStatus   = "status"
	sortPing     = "ping"
	sortUser     = "user"
)

func statusRank(s netcheck.HostStatus) int {
	switch s {
	case netcheck.StatusFree:
		return 0
	case netcheck.StatusOnline:
		return 1
	case netcheck.StatusIdle:
		return 2
	case netcheck.StatusUsing:
		return 3
	case netcheck.StatusDisconnected:
		return 4
	case netcheck.StatusOffline:
		return 5
	case netcheck.StatusError:
		return 6
	case netcheck.StatusChecking:
		return 7
	default:
		return 8
	}
}

func hasValidPing(st netcheck.HostState) bool {
	return st.Status != netcheck.StatusChecking && st.Ping.Alive
}

func activeUsername(st netcheck.HostState) string {
	if st.PrimarySession == nil {
		return ""
	}
	return strings.TrimSpace(st.PrimarySession.Username)
}

func compareHostnameAsc(a, b filteredItem) int {
	ah := strings.ToLower(a.state.Host.Hostname)
	bh := strings.ToLower(b.state.Host.Hostname)
	if ah < bh {
		return -1
	}
	if ah > bh {
		return 1
	}
	return 0
}

func sortItems(items []filteredItem, field string, desc bool) {
	if field == sortNone || len(items) < 2 {
		return
	}

	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]

		switch field {
		case sortHostname:
			cmp := compareHostnameAsc(a, b)
			if cmp == 0 {
				return false
			}
			if desc {
				return cmp > 0
			}
			return cmp < 0

		case sortDomain:
			ad := strings.ToLower(a.state.Host.Domain)
			bd := strings.ToLower(b.state.Host.Domain)
			if ad != bd {
				if desc {
					return ad > bd
				}
				return ad < bd
			}
			return compareHostnameAsc(a, b) < 0

		case sortStatus:
			ar := statusRank(a.state.Status)
			br := statusRank(b.state.Status)
			if ar != br {
				if desc {
					return ar > br
				}
				return ar < br
			}
			return compareHostnameAsc(a, b) < 0

		case sortPing:
			aHas := hasValidPing(a.state)
			bHas := hasValidPing(b.state)
			if aHas != bHas {
				return aHas
			}
			if !aHas {
				return compareHostnameAsc(a, b) < 0
			}
			al := a.state.Ping.Latency
			bl := b.state.Ping.Latency
			if al != bl {
				if desc {
					return al > bl
				}
				return al < bl
			}
			return compareHostnameAsc(a, b) < 0

		case sortUser:
			au := strings.ToLower(activeUsername(a.state))
			bu := strings.ToLower(activeUsername(b.state))
			aHas := au != ""
			bHas := bu != ""
			if aHas != bHas {
				return aHas
			}
			if !aHas {
				return compareHostnameAsc(a, b) < 0
			}
			if au != bu {
				if desc {
					return au > bu
				}
				return au < bu
			}
			return compareHostnameAsc(a, b) < 0

		default:
			return false
		}
	})
}
