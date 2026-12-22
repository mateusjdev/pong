package ad

import (
	"testing"

	"github.com/go-ldap/ldap/v3"
)

func TestResolveBindSpec(t *testing.T) {
	// DOMAIN\user -> NTLM on both LDAP and LDAPS
	spec, err := ResolveBindSpec(ProtocolLDAP, "corp.local", "CORP", "alice")
	if err != nil || spec.Method != BindNTLM || spec.Domain != "CORP" || spec.Username != "alice" {
		t.Fatalf("netbios NTLM = (%+v, %v)", spec, err)
	}
	spec, err = ResolveBindSpec(ProtocolLDAPS, "corp.local", "", `CORP\bob`)
	if err != nil || spec.Method != BindNTLM || spec.Domain != "CORP" || spec.Username != "bob" {
		t.Fatalf("slash NTLM = (%+v, %v)", spec, err)
	}

	// UPN on LDAPS -> Simple Bind over TLS
	spec, err = ResolveBindSpec(ProtocolLDAPS, "corp.local", "", "alice@corp.local")
	if err != nil || spec.Method != BindSimpleTLS || spec.Username != "alice@corp.local" {
		t.Fatalf("UPN LDAPS = (%+v, %v)", spec, err)
	}

	// UPN on plain LDAP (389) -> MUST use NTLM (never plaintext Simple Bind)
	spec, err = ResolveBindSpec(ProtocolLDAP, "corp.local", "", "alice@corp.local")
	if err != nil || spec.Method != BindNTLM || spec.Domain != "corp.local" || spec.Username != "alice" {
		t.Fatalf("UPN plain LDAP = (%+v, %v)", spec, err)
	}

	// Bare username -> NTLM with AD domain
	spec, err = ResolveBindSpec(ProtocolLDAP, "corp.local", "", "charlie")
	if err != nil || spec.Method != BindNTLM || spec.Domain != "corp.local" || spec.Username != "charlie" {
		t.Fatalf("bare LDAP = (%+v, %v)", spec, err)
	}

	if _, err := ResolveBindSpec(ProtocolLDAPS, "corp.local", "", ""); err == nil {
		t.Error("expected error for empty username")
	}
}

func TestIsAuthError(t *testing.T) {
	if !isAuthError(ldap.NewError(ldap.LDAPResultInvalidCredentials, nil)) {
		t.Error("expected code 49 to be auth error")
	}
	if !isAuthError(ldap.NewError(ldap.LDAPResultStrongAuthRequired, nil)) {
		t.Error("expected code 8 to be auth error")
	}
	if isAuthError(ldap.NewError(ldap.LDAPResultUnavailable, nil)) {
		t.Error("expected code 52 not to be auth error")
	}
	if isAuthError(nil) {
		t.Error("expected nil not to be auth error")
	}
}
