//go:build interop

package main

import (
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
)

// scripts/test-discovery.sh supplies fresh packets from the actual Android signer.
func TestJavaDiscoveryProof(t *testing.T) {
	raw, err := os.ReadFile(os.Getenv("ZRELAY_DISCOVERY_FIXTURE"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	if len(lines) != 8 {
		t.Fatalf("unexpected JVM fixture format, got %d lines", len(lines))
	}
	code, first, second, restarted, public := lines[0], lines[1], lines[2], lines[3], lines[4]
	src := &net.UDPAddr{IP: net.IPv4(192, 168, 169, 17), Port: discoveryPort}
	parse := func(data, nonce string) (phone, bool) { return parseReply(data, src, sampleNetwork(), nonce) }
	a, ok := parse(first, challenge)
	if !ok || !a.open || a.full || a.host != "192.168.169.17" || a.port != 8877 || !hex32(a.session) {
		t.Fatal("could not verify JVM response or its endpoint")
	}
	if len(code) != 12 || parseCode(code) != a.pin[:12] || code != a.pin[:12] {
		t.Fatal("desktop pin does not match the phone's displayed code")
	}
	checkHTTP := func(body string) bool {
		res := &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"text/plain; charset=utf-8"}}, Body: io.NopCloser(strings.NewReader(body)), ContentLength: int64(len(body))}
		return verifyHTTPReply(a, sampleNetwork(), sessionID, res, false) == identityProof
	}
	if !checkHTTP(second) || checkHTTP(first) || checkHTTP(restarted) {
		t.Fatal("JVM HTTP proof failed or accepted a stale session")
	}
	if _, ok = parse(first, sessionID); ok {
		t.Fatal("replayed proof accepted for a different nonce")
	}
	b, ok := parse(second, sessionID)
	if !ok || !a.sameSession(b) {
		t.Fatal("second challenge did not preserve the same AP session")
	}
	c, ok := parse(restarted, challenge)
	if !ok || c.open || c.full || c.pin != a.pin || c.session == a.session {
		t.Fatal("wrong identity, preference, or new session")
	}
	for i, raw := range lines[5:7] {
		d, ok := parse(raw, challenge)
		if !ok || !d.full || d.open != (i == 1) || d.pin != a.pin {
			t.Fatalf("wrong Java all-apps flags for page preference %d", i)
		}
	}
	full, ok := parse(lines[6], challenge)
	if !ok {
		t.Fatal("missing full session")
	}
	check := func(p phone, network *net.IPNet, nonce, body string, approval bool) proofResult {
		res := &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/plain"}}, Body: io.NopCloser(strings.NewReader(body))}
		return verifyHTTPReply(p, network, nonce, res, approval)
	}
	net2 := sampleNetwork()
	net2.IP = net.IPv4(192, 168, 169, 76)
	if check(full, sampleNetwork(), sessionID, lines[7], true) != approvalProof ||
		check(full, sampleNetwork(), challenge, lines[6], true) != identityProof ||
		check(full, sampleNetwork(), sessionID, lines[7], false) != invalidProof ||
		check(full, net2, sessionID, lines[7], true) != invalidProof ||
		check(full, sampleNetwork(), challenge, lines[7], true) != invalidProof ||
		check(full, sampleNetwork(), challenge, strings.Replace(lines[6], "ZR1 ", "ZRA ", 1), true) != invalidProof ||
		check(a, sampleNetwork(), sessionID, lines[7], true) != invalidProof {
		t.Fatal("approval must match the complete session, challenge and local address")
	}
	if _, ok = parse(lines[7], sessionID); ok {
		t.Fatal("approval accepted as UDP discovery")
	}
	for _, change := range [][2]string{{a.session, strings.Repeat("0", 32)}, {" 8877 ", " 8899 "}, {" 1 ", " 0 "}, {" 1 ", " 3 "}} {
		if _, ok = parse(strings.Replace(first, change[0], change[1], 1), challenge); ok {
			t.Fatal("accepted modified signed message")
		}
	}
	src.IP = net.IPv4(192, 168, 169, 18)
	if _, ok = parse(first, challenge); ok {
		t.Fatal("accepted proof from a different private IP")
	}
	src.IP = net.IPv4(192, 0, 2, 17)
	external := &net.IPNet{IP: net.IPv4(192, 0, 2, 75), Mask: net.CIDRMask(24, 32)}
	if _, ok = parseReply(public, src, external, challenge); ok {
		t.Fatal("accepted a signed non-private address")
	}
}
