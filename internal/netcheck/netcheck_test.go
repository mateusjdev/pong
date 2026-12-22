package netcheck

import (
	"context"
	"encoding/binary"
	"errors"
	"net"
	"strings"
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
	if resFail6.Alive || resFail6.HostNotFound {
		t.Errorf("expected timed out IPv6 host to have Alive=false and HostNotFound=false, got %+v", resFail6)
	}

	notFoundEN := `Ping request could not find host missing.domain2.local. Please check the name and try again.`
	resNotFoundEN := ParsePingOutput(notFoundEN)
	if resNotFoundEN.Alive || !resNotFoundEN.HostNotFound || !strings.Contains(resNotFoundEN.Error, "could not find host") {
		t.Errorf("EN host-not-found ping parse = %+v", resNotFoundEN)
	}

	notFoundPT := `A solicitação ping não pôde encontrar o host missing.domain2.local. Verifique o nome e tente novamente.`
	resNotFoundPT := ParsePingOutput(notFoundPT)
	if resNotFoundPT.Alive || !resNotFoundPT.HostNotFound || !strings.Contains(resNotFoundPT.Error, "encontrar o host") {
		t.Errorf("PT host-not-found ping parse = %+v", resNotFoundPT)
	}

	if resUnreach.HostNotFound {
		t.Errorf("expected unreachable host to have HostNotFound=false, got %+v", resUnreach)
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

func startMockDNSServer(t *testing.T, v4 net.IP, v6 net.IP, nxdomain bool) (host string, port string) {
	t.Helper()
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen mock DNS: %v", err)
	}
	t.Cleanup(func() { _ = pc.Close() })

	go func() {
		buf := make([]byte, 512)
		for {
			n, addr, rErr := pc.ReadFrom(buf)
			if rErr != nil {
				return
			}
			if n < 17 {
				continue
			}
			req := buf[:n]
			qEnd := 12
			for qEnd < n && req[qEnd] != 0 {
				qEnd += int(req[qEnd]) + 1
			}
			if qEnd+5 > n {
				continue
			}
			qType := binary.BigEndian.Uint16(req[qEnd+1 : qEnd+3])
			qEnd += 5

			var resp []byte
			resp = append(resp, req[0], req[1]) // ID
			if nxdomain {
				resp = append(resp, 0x81, 0x83) // QR=1, RA=1, RCODE=NXDOMAIN
			} else {
				resp = append(resp, 0x81, 0x80) // QR=1, RA=1, RCODE=NOERROR
			}
			resp = append(resp, 0x00, 0x01) // QDCOUNT=1

			var answers []byte
			var anCount uint16
			if !nxdomain {
				if qType == 1 && v4 != nil {
					if ip4 := v4.To4(); ip4 != nil {
						answers = append(answers, 0xC0, 0x0C, 0x00, 0x01, 0x00, 0x01, 0x00, 0x00, 0x00, 0x3C, 0x00, 0x04)
						answers = append(answers, ip4...)
						anCount++
					}
				} else if qType == 28 && v6 != nil {
					if ip16 := v6.To16(); ip16 != nil {
						answers = append(answers, 0xC0, 0x0C, 0x00, 0x1C, 0x00, 0x01, 0x00, 0x00, 0x00, 0x3C, 0x00, 0x10)
						answers = append(answers, ip16...)
						anCount++
					}
				}
			}

			var countBytes [2]byte
			binary.BigEndian.PutUint16(countBytes[:], anCount)
			resp = append(resp, countBytes[:]...)   // ANCOUNT
			resp = append(resp, 0x00, 0x00)         // NSCOUNT=0
			resp = append(resp, 0x00, 0x00)         // ARCOUNT=0
			resp = append(resp, req[12:qEnd]...)    // Question
			resp = append(resp, answers...)         // Answers
			_, _ = pc.WriteTo(resp, addr)
		}
	}()

	host, port, err = net.SplitHostPort(pc.LocalAddr().String())
	if err != nil {
		t.Fatalf("split mock DNS addr: %v", err)
	}
	return host, port
}

func TestPickPreferredIP(t *testing.T) {
	if got := pickPreferredIP(nil); got != "" {
		t.Errorf("pickPreferredIP(nil) = %q, want empty", got)
	}
	if got := pickPreferredIP([]net.IP{net.ParseIP("2001:db8::1"), net.ParseIP("10.0.0.2"), net.ParseIP("10.0.0.3")}); got != "10.0.0.2" {
		t.Errorf("pickPreferredIP(v6+v4s) = %q, want 10.0.0.2", got)
	}
	if got := pickPreferredIP([]net.IP{net.ParseIP("2001:db8::1"), net.ParseIP("2001:db8::2")}); got != "2001:db8::1" {
		t.Errorf("pickPreferredIP(v6s) = %q, want 2001:db8::1", got)
	}
}

func TestResolveHostWithPort(t *testing.T) {
	ctx := context.Background()

	// Single server returning both IPv4 and IPv6 should prefer IPv4.
	h1, p1 := startMockDNSServer(t, net.ParseIP("10.20.30.40"), net.ParseIP("2001:db8::10"), false)
	ip, used, err := resolveHostWithPort(ctx, "pc01.domain2.local", []string{h1}, p1)
	if err != nil || ip != "10.20.30.40" || used != h1 {
		t.Errorf("dual-stack resolve = (%q, %q, %v), want (10.20.30.40, %s, nil)", ip, used, err, h1)
	}

	// IPv6-only server should fall back to IPv6.
	h2, p2 := startMockDNSServer(t, nil, net.ParseIP("2001:db8::20"), false)
	ip, used, err = resolveHostWithPort(ctx, "pc02.domain2.local", []string{h2}, p2)
	if err != nil || ip != "2001:db8::20" || used != h2 {
		t.Errorf("ipv6-only resolve = (%q, %q, %v), want (2001:db8::20, %s, nil)", ip, used, err, h2)
	}

	// Primary returning NXDOMAIN should return an error containing the server address.
	h3, p3 := startMockDNSServer(t, nil, nil, true)
	if _, _, err := resolveHostWithPort(ctx, "missing.domain2.local", []string{h3}, p3); err == nil || !strings.Contains(err.Error(), h3) {
		t.Errorf("expected NXDOMAIN error containing %s, got %v", h3, err)
	}

	// Verify sequential fallback across two distinct loopback IPs sharing the same port.
	pc1, err1 := net.ListenPacket("udp", "127.0.0.1:0")
	if err1 != nil {
		t.Fatalf("listen pc1: %v", err1)
	}
	_, sharedPort, _ := net.SplitHostPort(pc1.LocalAddr().String())
	_ = pc1.Close() // primary closed -> unreachable
	if pc2, err2 := net.ListenPacket("udp", "127.0.0.2:"+sharedPort); err2 == nil {
		defer pc2.Close()
		go func() {
			buf := make([]byte, 512)
			for {
				n, addr, rErr := pc2.ReadFrom(buf)
				if rErr != nil {
					return
				}
				if n < 17 {
					continue
				}
				req := buf[:n]
				qEnd := 12
				for qEnd < n && req[qEnd] != 0 {
					qEnd += int(req[qEnd]) + 1
				}
				if qEnd+5 > n {
					continue
				}
				qType := binary.BigEndian.Uint16(req[qEnd+1 : qEnd+3])
				qEnd += 5
				resp := []byte{req[0], req[1], 0x81, 0x80, 0x00, 0x01}
				if qType == 1 {
					resp = append(resp, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00)
					resp = append(resp, req[12:qEnd]...)
					resp = append(resp, 0xC0, 0x0C, 0x00, 0x01, 0x00, 0x01, 0x00, 0x00, 0x00, 0x3C, 0x00, 0x04, 10, 99, 0, 5)
				} else {
					resp = append(resp, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00)
					resp = append(resp, req[12:qEnd]...)
				}
				_, _ = pc2.WriteTo(resp, addr)
			}
		}()

		ip, used, err = resolveHostWithPort(ctx, "pc03.domain2.local", []string{"127.0.0.1", "127.0.0.2"}, sharedPort)
		if err != nil || ip != "10.99.0.5" || used != "127.0.0.2" {
			t.Errorf("secondary fallback resolve = (%q, %q, %v), want (10.99.0.5, 127.0.0.2, nil)", ip, used, err)
		}
	}
}

func encodeDNSName(name string) []byte {
	var out []byte
	for _, label := range strings.Split(strings.TrimSuffix(name, "."), ".") {
		if label == "" {
			continue
		}
		out = append(out, byte(len(label)))
		out = append(out, label...)
	}
	out = append(out, 0)
	return out
}

func startMockSRVServer(t *testing.T, records []*net.SRV) (host string, port string) {
	t.Helper()
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen mock SRV DNS: %v", err)
	}
	t.Cleanup(func() { _ = pc.Close() })

	go func() {
		buf := make([]byte, 512)
		for {
			n, addr, rErr := pc.ReadFrom(buf)
			if rErr != nil {
				return
			}
			if n < 17 {
				continue
			}
			req := buf[:n]
			qEnd := 12
			for qEnd < n && req[qEnd] != 0 {
				qEnd += int(req[qEnd]) + 1
			}
			if qEnd+5 > n {
				continue
			}
			qType := binary.BigEndian.Uint16(req[qEnd+1 : qEnd+3])
			qEnd += 5

			var answers []byte
			var anCount uint16
			if qType == 33 { // SRV
				for _, r := range records {
					target := encodeDNSName(r.Target)
					rdlen := 6 + len(target)
					answers = append(answers, 0xC0, 0x0C, 0x00, 0x21, 0x00, 0x01, 0x00, 0x00, 0x00, 0x3C)
					answers = append(answers, byte(rdlen>>8), byte(rdlen))
					answers = append(answers, byte(r.Priority>>8), byte(r.Priority))
					answers = append(answers, byte(r.Weight>>8), byte(r.Weight))
					answers = append(answers, byte(r.Port>>8), byte(r.Port))
					answers = append(answers, target...)
					anCount++
				}
			}

			resp := []byte{req[0], req[1], 0x81, 0x80, 0x00, 0x01, byte(anCount >> 8), byte(anCount), 0x00, 0x00, 0x00, 0x00}
			resp = append(resp, req[12:qEnd]...)
			resp = append(resp, answers...)
			_, _ = pc.WriteTo(resp, addr)
		}
	}()

	host, port, err = net.SplitHostPort(pc.LocalAddr().String())
	if err != nil {
		t.Fatalf("split mock SRV addr: %v", err)
	}
	return host, port
}

func TestLookupSRVWithPortAndOrdering(t *testing.T) {
	ctx := context.Background()
	h, p := startMockSRVServer(t, []*net.SRV{
		{Target: "dc03.corp.local.", Priority: 10, Weight: 50, Port: 636},
		{Target: "dc01.corp.local.", Priority: 0, Weight: 100, Port: 636},
		{Target: "dc02.corp.local.", Priority: 0, Weight: 200, Port: 636},
		{Target: "DC01.CORP.LOCAL.", Priority: 5, Weight: 10, Port: 636},
	})

	targets, used, err := lookupSRVWithPort(ctx, "ldaps", "tcp", "dc._msdcs.corp.local", []string{h}, p, false)
	if err != nil {
		t.Fatalf("lookupSRVWithPort failed: %v", err)
	}
	if used != h {
		t.Errorf("serverUsed = %q, want %q", used, h)
	}
	want := []string{"dc02.corp.local", "dc01.corp.local", "dc03.corp.local"}
	if strings.Join(targets, ",") != strings.Join(want, ",") {
		t.Errorf("targets = %v, want %v", targets, want)
	}

	hEmpty, pEmpty := startMockSRVServer(t, nil)
	if _, _, err := lookupSRVWithPort(ctx, "ldaps", "tcp", "dc._msdcs.corp.local", []string{hEmpty}, pEmpty, false); err == nil {
		t.Error("expected error when no SRV records are returned")
	}
}
