package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestAllAppsRequiresManualPairedSession(t *testing.T) {
	p := verifiedTestPeer()
	for mask := 0; mask < 8; mask++ {
		p.full = mask&1 != 0
		if useAllApps(p, mask&2 != 0, mask&4 != 0) != (mask == 1) {
			t.Fatal("unexpected privilege prompt", mask)
		}
	}
	c := connection{phone: p, last: time.Now(), close: func() error { return nil }}
	if !c.expired(c.last.Add(systemTimeout), false) {
		t.Fatal("stale full session")
	}
}

func TestTunnelScope(t *testing.T) {
	p := verifiedTestPeer()
	p.full = true
	a := linkTable{p.link: sampleNetwork()}
	v := networkRequest{p.host + ":8877", p.link.address, p.session, p.pin, strings.Repeat("f", 32), "ko", p.link.index, false}
	q, r, err := v.resolve(a)
	if err != nil || !q.sameSession(p) || q.link != p.link || r.addr != v.Phone {
		t.Fatal("scope", err)
	}
	for _, key := range []string{"adapter", "host", "local", "nonce", "session", "pin", "language"} {
		x := v
		switch key {
		case "adapter":
			x.Index++
		case "host":
			x.Phone = "1.1.1.1:8787"
		case "local":
			x.Local = p.host
		case "nonce":
			x.Nonce = ""
		case "session":
			x.Session += "0"
		case "pin":
			x.Pin = strings.Repeat("X", 64)
		case "language":
			x.Lang = "oops"
		}
		if _, _, err := x.resolve(a); err == nil {
			t.Fatal("accepted", key)
		}
	}
}

func TestApprovalProbeRequests(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/status" {
			t.Error("unexpected approval path")
		}
		calls.Add(1)
		fmt.Fprint(w, "approved")
	}))
	defer srv.Close()
	p := phone{host: "127.0.0.1", port: srv.Listener.Addr().(*net.TCPAddr).Port, full: true, link: linkID{address: "127.0.0.1"}}
	ctx := context.Background()
	if !tunnelApproved(ctx, p, approvalProof) || tunnelApproved(ctx, p, invalidProof) || calls.Load() != 0 {
		t.Fatal("combined proof or failed check triggered another HTTP connection")
	}
	if tunnelProofStatus(ctx, p, identityProof, true) != fullUnavailable || tunnelProofStatus(ctx, p, invalidProof, true) != fullUnavailable ||
		tunnelProofStatus(ctx, p, unreachableProof, true) != errNoContact || tunnelProofStatus(ctx, p, approvalProof, true) != nil || calls.Load() != 0 {
		t.Fatal("recovery must require signed approval without any fallback requests")
	}
	if !tunnelApproved(ctx, p, identityProof) || calls.Load() != 1 {
		t.Fatal("identity-only response skipped approval check")
	}
	ctx, cancel := context.WithCancel(ctx)
	cancel()
	if tunnelApproved(ctx, p, approvalProof) || tunnelApproved(ctx, p, identityProof) || calls.Load() != 1 {
		t.Fatal("cancelled setup accepted a proof or retried")
	}
}

func TestTunnelApproval(t *testing.T) {
	for _, value := range []string{"pending", "approved", "blocked", "expired", "exhausted", "approved\n", "redirect"} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/status" {
				t.Error("unexpected path")
				return
			}
			if value == "redirect" {
				http.Redirect(w, r, "/other", 302)
				return
			}
			fmt.Fprint(w, value)
		}))
		addr := srv.Listener.Addr().(*net.TCPAddr)
		p := phone{host: "127.0.0.1", port: addr.Port, full: true, link: linkID{address: "127.0.0.1"}}
		got := laptopApproved(context.Background(), p)
		srv.Close()
		if got != (value == "approved") {
			t.Fatal(value)
		}
	}
}

// The mock only accepts the loopback control request and waits for EOF.
// No elevated process is started, and no host network settings are changed.
func TestHelperBoundToParent(t *testing.T) {
	p := verifiedTestPeer()
	p.full = true
	ready := make(chan error, 1)
	helper := func(exe, port, hash string) error {
		c, err := net.DialTimeout("tcp4", "127.0.0.1:"+port, 2*time.Second)
		if err != nil {
			ready <- err
			return err
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(4 * time.Second))
		fmt.Fprintln(c, hash)
		in := bufio.NewReader(c)
		data, err := in.ReadSlice('\n')
		if err != nil {
			ready <- err
			return err
		}
		var v networkRequest
		if fmt.Sprintf("%x", sha256.Sum256(data[:len(data)-1])) != hash || json.Unmarshal(data, &v) != nil || !hex32(v.Nonce) || v.Phone != p.host+":"+strconv.Itoa(p.port) || v.Pin != p.pin {
			ready <- fmt.Errorf("invalid request")
			return nil
		}
		fmt.Fprint(c, "ready\ninactive\nrecovering\nready\n")
		ready <- nil
		if _, err := in.ReadByte(); err == nil {
			return fmt.Errorf("unexpected control data")
		}
		_, err = fmt.Fprintln(c, "stopped")
		return err
	}
	events := make(chan string, 4)
	m := &monitor{}
	m.ui = func(state, detail string) {
		events <- state + ":" + strconv.FormatBool(m.tunnelReady.Load())
	}
	stop, err := m.startTunnel(context.Background(), p, helper)
	if err != nil {
		t.Fatal(err)
	}
	if err := <-ready; err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"tunnel:true", "connecting:false", "tunnel:true"} {
		select {
		case got := <-events:
			if got != want {
				t.Fatalf("helper reported %q, want %q", got, want)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("no helper event")
		}
	}
	if err := stop(); err != nil || len(events) != 0 || m.tunnelReady.Load() {
		t.Fatal("explicit stop emitted a failure", err)
	}
}

func TestTunnelRecoveryBounds(t *testing.T) {
	for _, test := range []struct {
		name              string
		failure           error
		firstReady        bool
		recoverAt, starts int
		want              string
	}{
		{"transient", errNoContact, true, 3, 3, "ready\nrecovering\nready\n"},
		{"offline", errNoContact, true, 0, 4, "ready\nrecovering\n"},
		{"setup", errNoContact, false, 0, 1, ""},
		{"denied", fullUnavailable, true, 0, 1, "ready\n"},
		{"restore", errors.Join(errNoContact, errCleanup), true, 0, 1, "ready\n"},
		{"adapter", io.ErrUnexpectedEOF, true, 0, 1, "ready\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			var out strings.Builder
			calls, cleanups := 0, 0
			err := maintainTunnel(context.Background(), &out, time.Millisecond, func(recovering bool, ready func() error) error {
				if calls != cleanups || recovering != (calls > 0) {
					t.Fatal("overlapping attempts or wrong approval policy")
				}
				calls++
				defer func() { cleanups++ }()
				if calls == test.recoverAt {
					return ready()
				}
				if calls == 1 && test.firstReady {
					if err := ready(); err != nil {
						t.Fatal(err)
					}
				}
				return test.failure
			})
			if calls != test.starts || out.String() != test.want || (test.recoverAt != 0 && err != nil) || (test.recoverAt == 0 && err != test.failure) {
				t.Fatalf("starts=%d, control=%q, err=%v", calls, out.String(), err)
			}
		})
	}
}

func TestTunnelRecoveryCancelled(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	in, out := io.Pipe()
	defer in.Close()
	defer out.Close()
	done := make(chan error, 1)
	calls := 0
	go func() {
		defer out.Close()
		done <- maintainTunnel(ctx, out, time.Minute, func(_ bool, ready func() error) error {
			calls++
			if err := ready(); err != nil {
				return err
			}
			return errNoContact
		})
	}()
	reader := bufio.NewReader(in)
	for _, want := range []string{"ready\n", "recovering\n"} {
		if got, err := reader.ReadString('\n'); err != nil || got != want {
			t.Fatal(got, err)
		}
	}
	cancel()
	select {
	case err := <-done:
		if err != nil || calls != 1 {
			t.Fatal("retried after cancellation", calls, err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("stop did not interrupt recovery")
	}
}

func TestChallengeFailurePolicy(t *testing.T) {
	var status atomic.Int32
	challenges := make(chan string, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-ZRelay-Check") != "approval" || !strings.HasPrefix(r.URL.Path, "/discover/") {
			t.Error("unexpected probe")
		}
		challenges <- r.URL.Path
		w.WriteHeader(int(status.Load()))
		fmt.Fprint(w, "bad proof")
	}))
	defer srv.Close()
	addr := srv.Listener.Addr().(*net.TCPAddr)
	p := phone{host: "127.0.0.1", port: addr.Port, full: true}
	local := &net.IPNet{IP: addr.IP}
	for _, code := range []int{http.StatusServiceUnavailable, http.StatusForbidden, http.StatusOK} {
		status.Store(int32(code))
		got := requestProof(context.Background(), p, local, true)
		if code == http.StatusServiceUnavailable && got != unreachableProof || code != http.StatusServiceUnavailable && got != invalidProof {
			t.Fatalf("HTTP %d => %d", code, got)
		}
	}
	srv.Close()
	if len(challenges) != 3 {
		t.Fatal("missing or extra challenge")
	}
	a, b, c := <-challenges, <-challenges, <-challenges
	if a == b || a == c || b == c {
		t.Fatal("reused challenge")
	}
	if requestProof(context.Background(), p, local, true) != unreachableProof {
		t.Fatal("transport outage was not recognized")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if requestProof(ctx, p, local, true) != invalidProof {
		t.Fatal("cancelled request entered recovery")
	}
	if tunnelCheck(context.Background(), verifiedTestPeer(), nil, true) != fullUnavailable {
		t.Fatal("recovery on missing link")
	}
}

func TestInterruptedApprovalBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.Header().Set("Content-Length", "48")
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		fmt.Fprint(w, "ZRA ")
	}))
	defer srv.Close()
	addr := srv.Listener.Addr().(*net.TCPAddr)
	p := phone{host: "127.0.0.1", port: addr.Port, full: true}
	ctx := context.Background()
	proof := requestProof(ctx, p, &net.IPNet{IP: addr.IP}, true)
	if proof != unreachableProof || tunnelApproved(ctx, p, proof) {
		t.Fatalf("interrupted response must require a new proof, got %v", proof)
	}
}

func TestLimitedPhoneChecks(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-ZRelay-Checks", "manual")
		fmt.Fprint(w, "approved")
	}))
	defer srv.Close()
	addr := srv.Listener.Addr().(*net.TCPAddr)
	p := phone{host: "127.0.0.1", port: addr.Port, full: true, link: linkID{address: "127.0.0.1"}}
	if ok, manual := laptopPolicy(context.Background(), p); !ok || !manual {
		t.Fatal("missing idle or data limit hint")
	}
}
