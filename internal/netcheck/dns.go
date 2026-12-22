package netcheck

import (
	"context"
	"fmt"
	"net"
	"strings"
	"time"
)

const (
	dnsDefaultPort  = "53"
	dnsQueryTimeout = 2 * time.Second
)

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

		addr := net.JoinHostPort(server, port)
		resolver := &net.Resolver{
			PreferGo: true,
			Dial: func(dialCtx context.Context, network, _ string) (net.Conn, error) {
				d := net.Dialer{Timeout: dnsQueryTimeout}
				return d.DialContext(dialCtx, network, addr)
			},
		}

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
