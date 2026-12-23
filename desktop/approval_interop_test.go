//go:build interop

package main

import (
	"context"
	"crypto/ecdsa"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// All protocol traffic goes through the production Java listener. Only the
// phone's controls and simulated monotonic clock use the child-process pipes.
func TestJavaApproval(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "java", "-ea", "-cp", os.Getenv("ZRELAY_TRANSPORT_CLASSES"), "ai.twolab.relay.ApprovalFixture")
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		in.Close()
		if err := cmd.Wait(); err != nil {
			t.Error("phone fixture exit:", err)
		}
	}()
	control := func(command string) int {
		t.Helper()
		if _, err := fmt.Fprintln(in, command); err != nil {
			t.Fatal("phone control write failed")
		}
		var result int32
		if err := binary.Read(out, binary.BigEndian, &result); err != nil {
			t.Fatal("phone control read failed", err)
		}
		return int(result)
	}
	tap := func(command string) {
		t.Helper()
		if control(command) != 1 {
			t.Fatal("phone action refused", strings.Fields(command)[0])
		}
	}
	mac, display, err := macIdentity(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	other, _, err := macIdentity(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const peer = "127.0.0.1"
	const ap = "192.168.169.17"
	client := http.Client{Transport: localTransport(net.ParseIP(peer)), Timeout: 3 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	var p phone
	discover := func(approval bool) (string, string, int) {
		t.Helper()
		nonce, err := challengeNonce()
		if err != nil {
			t.Fatal(err)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.origin()+"discover/"+nonce, nil)
		if err != nil {
			t.Fatal(err)
		}
		if approval {
			req.Header.Set("X-ZRelay-Check", "approval")
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatal("discovery request failed")
		}
		defer res.Body.Close()
		body, err := io.ReadAll(io.LimitReader(res.Body, 513))
		if err != nil || len(body) > 512 {
			t.Fatal("bad discovery response")
		}
		return string(body), nonce, res.StatusCode
	}
	session := func() {
		t.Helper()
		previous := p
		port := control("session")
		for port == discoveryPort {
			port = control("session")
		}
		p = phone{host: peer, port: port, link: linkID{address: peer}}
		raw, nonce, status := discover(false)
		// Verify the advertised virtual AP before routing its traffic over loopback.
		q, ok := parseReply(raw, &net.UDPAddr{IP: net.ParseIP(ap), Port: discoveryPort}, sampleNetwork(), nonce)
		if !ok || status != 200 || !q.full || q.port != port || q.open {
			t.Fatal("invalid signed Java discovery")
		}
		if previous.pin != "" && (previous.pin != q.pin || previous.session == q.session) {
			t.Fatal("wrong restart identity")
		}
		p.pin, p.full, p.session = q.pin, q.full, q.session
	}
	checkIP := func(approved bool) {
		t.Helper()
		if laptopApproved(ctx, p) != approved {
			t.Fatal("Connect status did not match full authorization")
		}
		raw, nonce, status := discover(true)
		if !approved {
			if status != 403 {
				t.Fatal("expected denied IP proof")
			}
			return
		}
		fields := strings.Split(raw, " ")
		statement := fmt.Sprintf("ZRA %s %s %d %s 2", nonce, ap, p.port, p.session)
		if status != 200 || len(fields) != 8 || strings.Join(fields[:6], " ") != statement ||
			!grantSignature(p.pin, fields[6], fields[7], statement+" "+peer) ||
			grantSignature(p.pin, fields[6], fields[7], statement+" 127.0.0.3") {
			t.Fatal("missing IP-bound signed grant")
		}
	}
	registerMac := func() {
		t.Helper()
		if err := register(ctx, p); err != nil {
			t.Fatal("failed to register client")
		}
	}
	onLink := func() bool { return ctx.Err() == nil && p.host == peer && p.link.address == peer }
	approve := func(key *ecdsa.PrivateKey, want bool, wantErr error) {
		t.Helper()
		ok, err := exchangeApproval(ctx, p, key, onLink)
		if ok != want || err != wantErr {
			t.Fatalf("unexpected Mac approval outcome, allowed=%v error=%v", ok, err)
		}
	}
	code := func(command string) string { return fmt.Sprintf("%06d", control(command)) }
	submit := func(value string, want error) {
		t.Helper()
		if err := exchangeShortCode(ctx, p, value, onLink); err != want {
			t.Fatalf("unexpected phone selection result: %v", err)
		}
	}

	session()
	registerMac()
	approve(mac, false, nil)
	checkIP(false)
	tap("allow " + display)
	approve(mac, true, nil)
	checkIP(true)
	approve(other, false, errMacProof)
	if control("saved") != 0 {
		t.Fatal("one tap remembered this Mac")
	}

	oldSession := p.session
	session()
	registerMac()
	// A Mac signature over the preceding reservation must be rejected.
	currentSession := p.session
	p.session = oldSession
	approve(mac, false, errMacProof)
	p.session = currentSession
	tap("ip")
	checkIP(false)
	approve(mac, false, nil)
	checkIP(false)
	if control("ip") != 0 {
		t.Fatal("stale IP-only row granted the Mac")
	}
	approve(mac, false, nil)
	tap("remember " + display)
	approve(mac, true, nil)
	checkIP(true)
	if control("saved") != 1 {
		t.Fatal("missing remembered Mac")
	}

	session()
	registerMac()
	approve(mac, true, nil)
	checkIP(true)
	tap("deny")
	approve(mac, false, errMacDenied)
	checkIP(false)
	if control("saved") != 0 {
		t.Fatal("blocking did not forget the Mac")
	}

	// Manual Connect signs with a process-local key. Even if the IP already
	// has browser access, only a one-time approval may authorize the helper.
	session()
	tap("ip")
	checkIP(false)
	var launched bool
	manual := interactiveTunnel{
		register: register,
		approve: func(ctx context.Context, p phone, key *ecdsa.PrivateKey) (bool, error) {
			return exchangeDeviceApproval(ctx, p, key, onLink, true)
		},
		prove: func(context.Context, phone) proofResult {
			checkIP(true) // Verifies the signature over the virtual AP address.
			return approvalProof
		},
		launch: func(context.Context, phone, helperEvents) (func() error, error) {
			checkIP(true)
			launched = true
			return func() error { return nil }, nil
		},
	}
	if stop, err := manual.connect(ctx, p, helperEvents{}); stop != nil || err != (approvalPending{manual.code + " · " + peer}) || launched {
		t.Fatal("expected pending signed Connect approval")
	}
	checkIP(false)
	if control("remember "+manual.code) != 0 || control("allow "+manual.code) != 0 || control("saved") != 0 {
		t.Fatal("temporary Connect key exposed a persistent Mac action")
	}
	checkIP(false)
	tap("connect-allow " + manual.code)
	stop, err := manual.connect(ctx, p, helperEvents{})
	if err != nil || stop == nil || !launched || control("saved") != 0 {
		t.Fatal("missing one-time signed Connect launch")
	}
	if err := errors.Join(stop(), manual.end()); err != nil {
		t.Fatal(err)
	}
	tap("deny")
	checkIP(false)
	session()
	checkIP(false)
	if stop, err := manual.connect(ctx, p, helperEvents{}); stop != nil || err != (approvalPending{manual.code + " · " + peer}) {
		t.Fatal("Connect approval crossed Wi-Fi reservations")
	}

	session()
	first := code("open")
	tap("advance 30000")
	if first == code("display") {
		t.Fatal("phone code did not rotate")
	}
	submit(first, nil)
	submit(first, errShortCodeInvalid)
	checkIP(false)
	registerMac()
	approve(mac, false, nil)
	tap("deny")
	approve(mac, false, errMacDenied)

	session()
	old := code("open")
	tap("advance 60000")
	submit(old, errShortCodeInvalid)
	tap("advance 60000")
	current := code("open")
	wrong := string('0'+(current[0]-'0'+1)%10) + current[1:]
	for i := 0; i < 5; i++ {
		submit(wrong, errShortCodeInvalid)
	}
	submit(current, errShortCodeLimited)
	submit(code("open"), errShortCodeLimited)
	tap("advance 60000")
	submit(code("display"), nil)
	checkIP(false)
}
