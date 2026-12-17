package netcheck

import (
	"errors"
	"testing"
	"time"
)

func TestParsePingOutput(t *testing.T) {
	en := `Pinging pc01.domain1.local [10.20.30.40] with 32 bytes of data:
Reply from 10.20.30.40: bytes=32 time=14ms TTL=127`
	res := ParsePingOutput(en)
	if !res.Alive || res.IP != "10.20.30.40" || res.Latency != 14*time.Millisecond {
		t.Errorf("EN ping parse = %+v", res)
	}

	pt := `Disparando pc02.domain2.local [192.168.10.5] com 32 bytes de dados:
Resposta de 192.168.10.5: bytes=32 tempo<1ms TTL=128`
	resPT := ParsePingOutput(pt)
	if !resPT.Alive || resPT.IP != "192.168.10.5" || resPT.Latency != time.Millisecond {
		t.Errorf("PT ping parse = %+v", resPT)
	}

	unreach := `Reply from 10.20.30.1: Destination host unreachable.`
	resUnreach := ParsePingOutput(unreach)
	if resUnreach.Alive {
		t.Errorf("expected unreachable host to have Alive=false, got %+v", resUnreach)
	}

	enIPv6 := `Pinging ::1 with 32 bytes of data:
Reply from ::1: time<1ms`
	resEN6 := ParsePingOutput(enIPv6)
	if !resEN6.Alive || resEN6.IP != "::1" || resEN6.Latency != time.Millisecond {
		t.Errorf("EN IPv6 ping parse = %+v", resEN6)
	}

	ptIPv6 := `Disparando ::1 com 32 bytes de dados:
Resposta de ::1: tempo<1ms`
	resPT6 := ParsePingOutput(ptIPv6)
	if !resPT6.Alive || resPT6.IP != "::1" || resPT6.Latency != time.Millisecond {
		t.Errorf("PT IPv6 ping parse = %+v", resPT6)
	}

	llIPv6 := `Pinging workgroup-pc [fe80::1a2b:3c4d%12] with 32 bytes of data:
Reply from fe80::1a2b:3c4d%12: time=3ms`
	resLL6 := ParsePingOutput(llIPv6)
	if !resLL6.Alive || resLL6.IP != "fe80::1a2b:3c4d%12" || resLL6.Latency != 3*time.Millisecond {
		t.Errorf("Link-local IPv6 ping parse = %+v", resLL6)
	}

	llIPv6Literal := `Pinging fe80::1a2b:3c4d%12 with 32 bytes of data:
Reply from fe80::1a2b:3c4d%12: time=3ms`
	resLL6Lit := ParsePingOutput(llIPv6Literal)
	if !resLL6Lit.Alive || resLL6Lit.IP != "fe80::1a2b:3c4d%12" || resLL6Lit.Latency != 3*time.Millisecond {
		t.Errorf("Link-local IPv6 literal ping parse = %+v", resLL6Lit)
	}

	failIPv6 := `Pinging 2001:db8::1 with 32 bytes of data:
Request timed out.`
	resFail6 := ParsePingOutput(failIPv6)
	if resFail6.Alive {
		t.Errorf("expected timed out IPv6 host to have Alive=false, got %+v", resFail6)
	}
}

func TestParseQUserOutput(t *testing.T) {
	en := ` USERNAME              SESSIONNAME        ID  STATE   IDLE TIME  LOGON TIME
>jdoe                  console             1  Active      none   12/1/2026 8:00 AM
 asmith                rdp-tcp#0           2  Active         7   12/1/2026 9:15 AM
 bwayne                                    3  Disc      1+02:15 11/30/2026 5:00 PM`

	sessions, err := ParseQUserOutput(en)
	if err != nil {
		t.Fatalf("ParseQUserOutput failed: %v", err)
	}
	if len(sessions) != 3 {
		t.Fatalf("got %d sessions, want 3", len(sessions))
	}
	if sessions[0].Username != "jdoe" || !sessions[0].IsActive || sessions[0].IdleDuration != 0 {
		t.Errorf("session 0 = %+v", sessions[0])
	}
	if sessions[1].Username != "asmith" || sessions[1].IdleDuration != 7*time.Minute {
		t.Errorf("session 1 = %+v", sessions[1])
	}
	if sessions[2].Username != "bwayne" || !sessions[2].IsDisc || sessions[2].SessionName != "" {
		t.Errorf("session 2 = %+v", sessions[2])
	}
	wantDur := 26*time.Hour + 15*time.Minute
	if sessions[2].IdleDuration != wantDur {
		t.Errorf("session 2 idle = %v, want %v", sessions[2].IdleDuration, wantDur)
	}

	pt := ` NOME DE USUÁRIO       NOME DA SESSÃO     ID  ESTADO  TEMPO OCIOSO HORA DE LOGON
>mateus                console             1  Ativo       nenhum  01/12/2026 08:00
 joao                                      2  Desconectado  15    01/12/2026 09:30`
	ptSess, err := ParseQUserOutput(pt)
	if err != nil {
		t.Fatalf("PT ParseQUserOutput failed: %v", err)
	}
	if len(ptSess) != 2 || !ptSess[0].IsActive || !ptSess[1].IsDisc {
		t.Errorf("PT sessions = %+v", ptSess)
	}

	errOut := "Error 0x000006BA enumerating sessionnames\nError [1722]:The RPC server is unavailable."
	errSess, err := ParseQUserOutput(errOut)
	if err != nil || len(errSess) != 0 {
		t.Errorf("expected 0 sessions for error text, got (%+v, %v)", errSess, err)
	}
}

func TestDetermineStatus(t *testing.T) {
	alive := PingResult{Alive: true}
	dead := PingResult{Alive: false}

	if st, _ := DetermineStatus(dead, nil, nil, 5); st != StatusOffline {
		t.Errorf("expected Offline, got %s", st)
	}
	if st, _ := DetermineStatus(alive, nil, errors.New("rpc unavailable"), 5); st != StatusError {
		t.Errorf("expected Error, got %s", st)
	}
	if st, _ := DetermineStatus(alive, nil, nil, 5); st != StatusFree {
		t.Errorf("expected Free, got %s", st)
	}
	if st, _ := DetermineStatus(alive, []UserSession{{Username: "a", IsActive: true, IdleDuration: 2 * time.Minute}}, nil, 5); st != StatusUsing {
		t.Errorf("expected Using, got %s", st)
	}
	if st, _ := DetermineStatus(alive, []UserSession{{Username: "a", IsActive: true, IdleDuration: 5 * time.Minute}}, nil, 5); st != StatusIdle {
		t.Errorf("expected Idle, got %s", st)
	}
	if st, _ := DetermineStatus(alive, []UserSession{{Username: "a", IsDisc: true, IdleDuration: 1 * time.Minute}}, nil, 5); st != StatusDisconnected {
		t.Errorf("expected Disconnected, got %s", st)
	}
}

func TestSplitDomainUserAndResolveCredential(t *testing.T) {
	if dom, usr := SplitDomainUser(`CORP\jdoe`); dom != "CORP" || usr != "jdoe" {
		t.Errorf("SplitDomainUser(CORP\\jdoe) = (%q, %q)", dom, usr)
	}
	if dom, usr := SplitDomainUser(`jdoe@corp.local`); dom != "" || usr != "jdoe@corp.local" {
		t.Errorf("SplitDomainUser(UPN) = (%q, %q)", dom, usr)
	}

	if cred, err := ResolveCredential("nonexistent-pong-test-target-12345", "example.invalid"); err == nil || cred != nil {
		t.Errorf("expected error for missing explicit target, got (%+v, %v)", cred, err)
	}
	if cred, err := ResolveCredential("", "nonexistent-domain-12345.invalid"); err != nil || cred != nil {
		t.Errorf("expected (nil, nil) for missing auto target, got (%+v, %v)", cred, err)
	}
}
