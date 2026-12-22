package netcheck

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"mateusjdev/pong/internal/config"
)

// HostStatus represents the high-level availability and usage state of a computer.
type HostStatus string

const (
	StatusUnknown      HostStatus = "Unknown"
	StatusChecking     HostStatus = "Checking"
	StatusOffline      HostStatus = "Offline"
	StatusOnline       HostStatus = "Online"
	StatusFree         HostStatus = "Free"
	StatusUsing        HostStatus = "Using"
	StatusIdle         HostStatus = "Idle"
	StatusDisconnected HostStatus = "Disconnected"
	StatusError        HostStatus = "Error"
)

// HostState holds the latest check results for a configured host.
type HostState struct {
	Host                config.HostEntry
	Status              HostStatus
	Ping                PingResult
	Sessions            []UserSession
	PrimarySession      *UserSession
	QueryError          string
	DNSError            string
	DNSUsed             string
	ResolvedByCustomDNS bool
	CredUsed            string
	LastChecked         time.Time
}

// CheckHost pings the host and, if awake, queries logged-in user sessions.
func CheckHost(ctx context.Context, cfg config.Config, host config.HostEntry) HostState {
	fqdn := host.FQDN()
	state := HostState{
		Host:        host,
		LastChecked: time.Now(),
	}

	var pingRes PingResult
	if config.IsIPLiteral(fqdn) {
		pingRes = PingHost(ctx, fqdn)
	} else {
		dnsServers, dnsCfgErr := cfg.DNSServers(host)
		if dnsCfgErr != nil {
			state.DNSError = "invalid domain DNS config: " + dnsCfgErr.Error()
			state.Status = StatusError
			return state
		}

		if len(dnsServers) > 0 {
			resolvedIP, serverUsed, resolveErr := ResolveHost(ctx, fqdn, dnsServers)
			if resolveErr == nil {
				state.DNSUsed = serverUsed
				state.ResolvedByCustomDNS = true
				pingRes = PingHost(ctx, resolvedIP)
				if pingRes.IP == "" {
					pingRes.IP = resolvedIP
				}
			} else {
				// All configured domain DNS servers failed; fall back to system DNS.
				pingRes = PingHost(ctx, fqdn)
				state.DNSUsed = "system (fallback)"
				state.ResolvedByCustomDNS = false
				if pingRes.HostNotFound {
					state.Ping = pingRes
					state.DNSError = fmt.Sprintf("custom DNS [%s]: %s; system DNS: %s", strings.Join(dnsServers, ", "), resolveErr.Error(), pingRes.Error)
					state.Status = StatusError
					return state
				}
			}
		} else {
			pingRes = PingHost(ctx, fqdn)
			state.DNSUsed = "system"
			if pingRes.HostNotFound {
				state.Ping = pingRes
				state.DNSError = pingRes.Error
				state.Status = StatusError
				return state
			}
		}
	}

	state.Ping = pingRes

	if !pingRes.Alive {
		state.Status = StatusOffline
		return state
	}

	if host.PingOnly {
		state.Status = StatusOnline
		return state
	}

	explicitTarget := cfg.ExplicitCredTarget(host)
	cred, credErr := ResolveCredential(explicitTarget, host.Domain)
	if credErr != nil {
		state.QueryError = credErr.Error()
		state.Status = StatusError
		return state
	}
	queryTarget := fqdn
	if cred != nil {
		state.CredUsed = cred.Target
	}
	if (cred != nil || state.ResolvedByCustomDNS) && pingRes.IP != "" {
		// Use IP when authenticating across untrusted domains so RPC uses NTLM over IPC$
		// instead of failing Kerberos with error 1825 (0x721), and when resolved via custom DNS
		// because the local OS DNS cannot resolve the remote hostname.
		queryTarget = pingRes.IP
	}

	sessions, qErr := QueryUser(ctx, queryTarget, cred)
	if qErr != nil {
		state.QueryError = qErr.Error()
	}
	state.Sessions = sessions
	state.Status, state.PrimarySession = DetermineStatus(pingRes, sessions, qErr, cfg.Settings.IdleThresholdMin)
	return state
}

// CheckAllStream checks all hosts in cfg.Hosts concurrently with a bounded worker pool,
// invoking onResult as each host check completes.
func CheckAllStream(ctx context.Context, cfg config.Config, onResult func(HostState)) {
	CheckHostsStream(ctx, cfg, cfg.Hosts, onResult)
}

// CheckHostsStream checks the given slice of hosts concurrently with a bounded worker pool,
// invoking onResult as each host check completes.
func CheckHostsStream(ctx context.Context, cfg config.Config, hosts []config.HostEntry, onResult func(HostState)) {
	if len(hosts) == 0 {
		return
	}

	const maxWorkers = 12
	workers := maxWorkers
	if len(hosts) < workers {
		workers = len(hosts)
	}

	jobs := make(chan int, len(hosts))
	var wg sync.WaitGroup

	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				res := CheckHost(ctx, cfg, hosts[idx])
				if onResult != nil {
					onResult(res)
				}
			}
		}()
	}

	for i := range hosts {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
}

// CheckAll checks all hosts concurrently with a bounded worker pool.
func CheckAll(ctx context.Context, cfg config.Config) []HostState {
	hosts := cfg.Hosts
	results := make([]HostState, len(hosts))
	if len(hosts) == 0 {
		return results
	}

	indexByKey := make(map[string]int, len(hosts))
	for i, h := range hosts {
		indexByKey[h.FQDN()] = i
	}

	var mu sync.Mutex
	CheckAllStream(ctx, cfg, func(res HostState) {
		mu.Lock()
		if idx, ok := indexByKey[res.Host.FQDN()]; ok {
			results[idx] = res
		}
		mu.Unlock()
	})

	return results
}

// DetermineStatus classifies the host status and selects the most relevant session.
func DetermineStatus(ping PingResult, sessions []UserSession, qErr error, idleThresholdMin int) (HostStatus, *UserSession) {
	if !ping.Alive {
		return StatusOffline, nil
	}
	if qErr != nil {
		return StatusError, nil
	}
	if len(sessions) == 0 {
		return StatusFree, nil
	}

	threshold := time.Duration(idleThresholdMin) * time.Minute
	if threshold <= 0 {
		threshold = 5 * time.Minute
	}

	var bestUsing *UserSession
	var bestIdle *UserSession
	var bestDisc *UserSession

	for i := range sessions {
		s := &sessions[i]
		if s.IsActive {
			if s.IdleDuration < threshold {
				if bestUsing == nil || s.IdleDuration < bestUsing.IdleDuration {
					bestUsing = s
				}
			} else {
				if bestIdle == nil || s.IdleDuration < bestIdle.IdleDuration {
					bestIdle = s
				}
			}
		} else if s.IsDisc {
			if bestDisc == nil || s.IdleDuration < bestDisc.IdleDuration {
				bestDisc = s
			}
		}
	}

	if bestUsing != nil {
		return StatusUsing, bestUsing
	}
	if bestIdle != nil {
		return StatusIdle, bestIdle
	}
	if bestDisc != nil {
		return StatusDisconnected, bestDisc
	}

	return StatusUsing, &sessions[0]
}
