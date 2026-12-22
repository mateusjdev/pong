package ad

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/go-ldap/ldap/v3"

	"mateusjdev/pong/internal/config"
	"mateusjdev/pong/internal/netcheck"
)

const (
	defaultPageSize    uint32 = 500
	defaultDialTimeout        = 5 * time.Second
	enabledCompFilter         = "(&(objectCategory=computer)(!(userAccountControl:1.2.840.113556.1.4.803:=2)))"
)

// Protocol selects the LDAP transport used to connect to a Domain Controller.
type Protocol int

const (
	ProtocolLDAPS Protocol = iota
	ProtocolLDAP
)

// Label returns a human-readable description of the protocol.
func (p Protocol) Label() string {
	if p == ProtocolLDAP {
		return "LDAP + NTLM (389)"
	}
	return "LDAPS (636)"
}

func (p Protocol) port() string {
	if p == ProtocolLDAP {
		return "389"
	}
	return "636"
}

func (p Protocol) scheme() string {
	if p == ProtocolLDAP {
		return "ldap"
	}
	return "ldaps"
}

func (p Protocol) srvService() string {
	if p == ProtocolLDAP {
		return "ldap"
	}
	return "ldaps"
}

// BindMethod identifies how credentials are bound on the LDAP connection.
type BindMethod int

const (
	BindNTLM BindMethod = iota
	BindSimpleTLS
)

// BindSpec holds the resolved bind method and normalized username/domain.
type BindSpec struct {
	Method   BindMethod
	Domain   string
	Username string
}

// ResolveBindSpec chooses the safest bind method for the given protocol and credential format.
// Over plain LDAP (389), Simple Bind is never used so credentials are not sent in cleartext.
func ResolveBindSpec(protocol Protocol, adDomain, netbiosDomain, username string) (BindSpec, error) {
	adDomain = strings.TrimSpace(adDomain)
	netbiosDomain = strings.TrimSpace(netbiosDomain)
	username = strings.TrimSpace(username)
	if username == "" {
		return BindSpec{}, errors.New("username is required")
	}

	if netbiosDomain != "" {
		return BindSpec{
			Method:   BindNTLM,
			Domain:   netbiosDomain,
			Username: username,
		}, nil
	}

	if idx := strings.Index(username, `\`); idx != -1 {
		dom := strings.TrimSpace(username[:idx])
		usr := strings.TrimSpace(username[idx+1:])
		if usr == "" {
			return BindSpec{}, errors.New("username is required")
		}
		if dom == "" {
			dom = adDomain
		}
		return BindSpec{
			Method:   BindNTLM,
			Domain:   dom,
			Username: usr,
		}, nil
	}

	if idx := strings.Index(username, "@"); idx != -1 {
		if protocol == ProtocolLDAPS {
			return BindSpec{
				Method:   BindSimpleTLS,
				Username: username,
			}, nil
		}
		usr := strings.TrimSpace(username[:idx])
		dom := strings.TrimSpace(username[idx+1:])
		if usr == "" {
			return BindSpec{}, errors.New("username is required")
		}
		if dom == "" {
			dom = adDomain
		}
		return BindSpec{
			Method:   BindNTLM,
			Domain:   dom,
			Username: usr,
		}, nil
	}

	return BindSpec{
		Method:   BindNTLM,
		Domain:   adDomain,
		Username: username,
	}, nil
}

// FetchOptions configures an Active Directory tree fetch.
type FetchOptions struct {
	Domain             string
	ManualDC           string
	DNSServers         []string
	Protocol           Protocol
	InsecureSkipVerify bool
	Username           string
	DomainNetBIOS      string
	Password           string
	PageSize           uint32
}

// FetchResult contains the discovered connection metadata, raw records, and built tree.
type FetchResult struct {
	DCUsed  string
	IPUsed  string
	BaseDN  string
	Records []ComputerRecord
	Root    *TreeNode
}

// isAuthError reports whether err is an LDAP authentication/policy error where
// retrying against additional DCs should stop immediately to avoid account lockout.
func isAuthError(err error) bool {
	if err == nil {
		return false
	}
	return ldap.IsErrorWithCode(err, ldap.LDAPResultInvalidCredentials) ||
		ldap.IsErrorWithCode(err, ldap.LDAPResultInappropriateAuthentication) ||
		ldap.IsErrorWithCode(err, ldap.LDAPResultStrongAuthRequired) ||
		ldap.IsErrorWithCode(err, ldap.LDAPResultConfidentialityRequired)
}

// FetchTree discovers a Domain Controller, binds with a single bind attempt (never retrying
// across bind methods or DCs on auth failures), fetches all enabled computers in one paged
// search, and returns the pruned AD tree.
func FetchTree(ctx context.Context, opts FetchOptions, existingKeys map[string]bool) (FetchResult, error) {
	domain := strings.Trim(strings.TrimSpace(opts.Domain), ".")
	if domain == "" {
		return FetchResult{}, errors.New("domain is required")
	}

	bindSpec, err := ResolveBindSpec(opts.Protocol, domain, opts.DomainNetBIOS, opts.Username)
	if err != nil {
		return FetchResult{}, err
	}
	if opts.Password == "" {
		return FetchResult{}, errors.New("password is required")
	}

	pageSize := opts.PageSize
	if pageSize == 0 {
		pageSize = defaultPageSize
	}

	candidates := candidateDCs(ctx, domain, opts.ManualDC, opts.Protocol, opts.DNSServers)
	var errs []string

	for _, dc := range candidates {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return FetchResult{}, ctxErr
		}

		res, authFailed, dialErr := fetchFromDC(ctx, domain, dc, opts, bindSpec, pageSize, existingKeys)
		if dialErr == nil {
			return res, nil
		}
		if ctx.Err() != nil {
			return FetchResult{}, ctx.Err()
		}
		if authFailed {
			return FetchResult{}, fmt.Errorf("authentication failed on %s: %w", dc, dialErr)
		}
		errs = append(errs, fmt.Sprintf("%s: %v", dc, dialErr))
	}

	if len(errs) == 0 {
		return FetchResult{}, errors.New("no Domain Controllers found")
	}
	return FetchResult{}, fmt.Errorf("failed to query AD (%s): %s", domain, strings.Join(errs, "; "))
}

func candidateDCs(ctx context.Context, domain, manualDC string, protocol Protocol, dnsServers []string) []string {
	manualDC = strings.TrimSpace(manualDC)
	if manualDC != "" {
		return []string{manualDC}
	}
	srvName := "dc._msdcs." + domain
	targets, _, err := netcheck.LookupSRV(ctx, protocol.srvService(), "tcp", srvName, dnsServers)
	if err == nil && len(targets) > 0 {
		return targets
	}
	return []string{domain}
}

func fetchFromDC(
	ctx context.Context,
	domain string,
	dcHost string,
	opts FetchOptions,
	bindSpec BindSpec,
	pageSize uint32,
	existingKeys map[string]bool,
) (FetchResult, bool, error) {
	dialTarget := dcHost
	ipUsed := ""
	if len(opts.DNSServers) > 0 && !config.IsIPLiteral(dcHost) {
		if resolved, _, rErr := netcheck.ResolveHost(ctx, dcHost, opts.DNSServers); rErr == nil && resolved != "" {
			dialTarget = resolved
			ipUsed = resolved
		}
	}

	addr := net.JoinHostPort(dialTarget, opts.Protocol.port())
	url := opts.Protocol.scheme() + "://" + addr

	dialOpts := []ldap.DialOpt{
		ldap.DialWithDialer(&net.Dialer{Timeout: defaultDialTimeout}),
	}
	if opts.Protocol == ProtocolLDAPS {
		serverName := strings.Trim(dcHost, "[]")
		dialOpts = append(dialOpts, ldap.DialWithTLSConfig(&tls.Config{
			ServerName:         serverName,
			InsecureSkipVerify: opts.InsecureSkipVerify,
			MinVersion:         tls.VersionTLS12,
		}))
	}

	conn, err := ldap.DialURL(url, dialOpts...)
	if err != nil {
		return FetchResult{}, false, err
	}
	done := make(chan struct{})
	defer func() {
		close(done)
		_ = conn.Close()
	}()
	go func() {
		select {
		case <-ctx.Done():
			_ = conn.Close()
		case <-done:
		}
	}()

	conn.SetTimeout(15 * time.Second)

	switch bindSpec.Method {
	case BindSimpleTLS:
		err = conn.Bind(bindSpec.Username, opts.Password)
	default:
		err = conn.NTLMBind(bindSpec.Domain, bindSpec.Username, opts.Password)
	}
	if err != nil {
		return FetchResult{}, isAuthError(err), err
	}

	baseDN := readDefaultNamingContext(conn)
	if baseDN == "" {
		baseDN = DomainToBaseDN(domain)
	}

	req := ldap.NewSearchRequest(
		baseDN,
		ldap.ScopeWholeSubtree,
		ldap.NeverDerefAliases,
		0,
		0,
		false,
		enabledCompFilter,
		[]string{"distinguishedName", "cn", "name", "sAMAccountName", "dNSHostName"},
		nil,
	)

	sr, err := conn.SearchWithPaging(req, pageSize)
	if err != nil {
		return FetchResult{}, false, fmt.Errorf("search failed: %w", err)
	}

	records := make([]ComputerRecord, 0, len(sr.Entries))
	for _, entry := range sr.Entries {
		dn := entry.DN
		if dn == "" {
			dn = entry.GetAttributeValue("distinguishedName")
		}
		records = append(records, ComputerRecord{
			DN:             dn,
			CN:             entry.GetAttributeValue("cn"),
			Name:           entry.GetAttributeValue("name"),
			SAMAccountName: entry.GetAttributeValue("sAMAccountName"),
			DNSHostName:    entry.GetAttributeValue("dNSHostName"),
		})
	}

	root := BuildTree(domain, baseDN, records, existingKeys)
	return FetchResult{
		DCUsed:  dcHost,
		IPUsed:  ipUsed,
		BaseDN:  baseDN,
		Records: records,
		Root:    root,
	}, false, nil
}

func readDefaultNamingContext(conn *ldap.Conn) string {
	req := ldap.NewSearchRequest(
		"",
		ldap.ScopeBaseObject,
		ldap.NeverDerefAliases,
		1,
		0,
		false,
		"(objectClass=*)",
		[]string{"defaultNamingContext"},
		nil,
	)
	sr, err := conn.Search(req)
	if err != nil || len(sr.Entries) == 0 {
		return ""
	}
	return strings.TrimSpace(sr.Entries[0].GetAttributeValue("defaultNamingContext"))
}
