package netcheck

import (
	"context"
	"fmt"
	"net"
	"sort"
	"strings"
	"time"
)

const (
	dnsDefaultPort  = "53"
	dnsQueryTimeout = 2 * time.Second
)

func newCustomResolver(server, port string) *net.Resolver {
	addr := net.JoinHostPort(server, port)
	return &net.Resolver{
		PreferGo: true,
		Dial: func(dialCtx context.Context, network, _ string) (net.Conn, error) {
			d := net.Dialer{Timeout: dnsQueryTimeout}
			return d.DialContext(dialCtx, network, addr)
		},
	}
}

// ResolveHost queries the given DNS server IPs in order on port 53,
// preferring IPv4 (falling back to IPv6) and returning the first IP found
// along with the server address that answered.
func ResolveHost(ctx context.Context, host string, servers []string) (ip string, serverUsed string, err error) {
	return resolveHostWithPort(ctx, host, servers, dnsDefaultPort)
}

func resolveHostWithPort(ctx context.Context, host string, servers []string, port string) (string, string, error) {
	host = strings.TrimSpace(host)
	if host == "" {
		return "", "", fmt.Errorf("empty host")
	}
	if len(servers) == 0 {
		return "", "", fmt.Errorf("no DNS servers provided")
	}

	var errs []string
	for _, rawServer := range servers {
		server := strings.TrimSpace(rawServer)
		if server == "" {
			continue
		}

		resolver := newCustomResolver(server, port)

		queryCtx, cancel := context.WithTimeout(ctx, dnsQueryTimeout)
		ips, qErr := resolver.LookupIP(queryCtx, "ip", host)
		cancel()

		if qErr != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", server, qErr))
			continue
		}
		if chosen := pickPreferredIP(ips); chosen != "" {
			return chosen, server, nil
		}
		errs = append(errs, fmt.Sprintf("%s: no IP records returned", server))
	}

	if len(errs) == 0 {
		return "", "", fmt.Errorf("no valid DNS servers provided")
	}
	return "", "", fmt.Errorf("%s", strings.Join(errs, "; "))
}

// LookupSRV queries DNS SRV records using the given custom DNS server IPs on port 53
// (falling back to the system resolver if none are configured or all fail).
// Returned hostnames have trailing dots removed and are ordered by priority then weight.
func LookupSRV(ctx context.Context, service, proto, name string, servers []string) (targets []string, serverUsed string, err error) {
	return lookupSRVWithPort(ctx, service, proto, name, servers, dnsDefaultPort, true)
}

func lookupSRVWithPort(ctx context.Context, service, proto, name string, servers []string, port string, allowSystemFallback bool) ([]string, string, error) {
	service = strings.TrimSpace(service)
	proto = strings.TrimSpace(proto)
	name = strings.TrimSpace(name)
	if service == "" || proto == "" || name == "" {
		return nil, "", fmt.Errorf("service, proto, and name are required")
	}

	var errs []string
	for _, rawServer := range servers {
		server := strings.TrimSpace(rawServer)
		if server == "" {
			continue
		}
		resolver := newCustomResolver(server, port)
		queryCtx, cancel := context.WithTimeout(ctx, dnsQueryTimeout)
		_, srvs, qErr := resolver.LookupSRV(queryCtx, service, proto, name)
		cancel()
		if qErr != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", server, qErr))
			continue
		}
		if targets := orderedSRVTargets(srvs); len(targets) > 0 {
			return targets, server, nil
		}
		errs = append(errs, fmt.Sprintf("%s: no SRV records returned", server))
	}

	if allowSystemFallback {
		queryCtx, cancel := context.WithTimeout(ctx, dnsQueryTimeout)
		_, srvs, qErr := net.DefaultResolver.LookupSRV(queryCtx, service, proto, name)
		cancel()
		if qErr == nil {
			if targets := orderedSRVTargets(srvs); len(targets) > 0 {
				return targets, "system", nil
			}
			errs = append(errs, "system: no SRV records returned")
		} else {
			errs = append(errs, fmt.Sprintf("system: %v", qErr))
		}
	}

	if len(errs) == 0 {
		return nil, "", fmt.Errorf("no SRV records found")
	}
	return nil, "", fmt.Errorf("%s", strings.Join(errs, "; "))
}

func orderedSRVTargets(srvs []*net.SRV) []string {
	if len(srvs) == 0 {
		return nil
	}
	sorted := make([]*net.SRV, 0, len(srvs))
	for _, r := range srvs {
		if r == nil || strings.TrimSpace(r.Target) == "" {
			continue
		}
		sorted = append(sorted, r)
	}
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].Priority != sorted[j].Priority {
			return sorted[i].Priority < sorted[j].Priority
		}
		return sorted[i].Weight > sorted[j].Weight
	})
	seen := make(map[string]bool, len(sorted))
	out := make([]string, 0, len(sorted))
	for _, r := range sorted {
		t := strings.TrimSuffix(strings.TrimSpace(r.Target), ".")
		if t == "" {
			continue
		}
		key := strings.ToLower(t)
		if !seen[key] {
			seen[key] = true
			out = append(out, t)
		}
	}
	return out
}

// pickPreferredIP returns the first IPv4 address in ips, or the first IPv6 address if no IPv4 exists.
func pickPreferredIP(ips []net.IP) string {
	var firstIPv6 string
	for _, ip := range ips {
		if ip == nil {
			continue
		}
		if v4 := ip.To4(); v4 != nil {
			return v4.String()
		}
		if firstIPv6 == "" {
			firstIPv6 = ip.String()
		}
	}
	return firstIPv6
}
