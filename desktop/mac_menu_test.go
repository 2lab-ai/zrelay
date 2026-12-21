package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Exercise the menu command loop, proof gate, helper protocol and real pin file.
// Only the phone, Wi-Fi adapter and privileged process are replaced.
type menuTest struct {
	t                          *testing.T
	p                          phone
	path, saved                string
	m                          *monitor
	g                          macMenu
	in                         chan string
	replies                    chan observation
	ticks                      chan time.Time
	events                     chan [2]string
	done                       chan error
	allow                      chan struct{}
	ready                      chan struct{}
	launches, approvals, stops atomic.Int32
}

func newMenuTest(t *testing.T, saved string) *menuTest {
	t.Helper()
	p := verifiedTestPeer()
	p.full = true
	h := &menuTest{t: t, p: p, path: filepath.Join(t.TempDir(), "phone.sha256"), saved: saved,
		in: make(chan string), replies: make(chan observation), ticks: make(chan time.Time),
		events: make(chan [2]string, 32), done: make(chan error, 1), allow: make(chan struct{}), ready: make(chan struct{})}
	if saved != "" {
		if err := savePin(h.path, saved); err != nil {
			t.Fatal(err)
		}
	}
	h.m = &monitor{
		links:   func() linkTable { return linkTable{p.link: sampleNetwork()} },
		routers: func(context.Context) gatewayTable { return gatewayTable{p.link.index: {net.ParseIP(p.host)}} },
		wake:    make(chan struct{}, 1),
		ui:      func(k, v string) { h.events <- [2]string{k, v} },
	}
	h.g = macMenu{fingerprint: "AABB-CCDD-EEFF", register: func(context.Context, phone) error { return nil },
		approve: func(context.Context, phone) (bool, error) {
			h.approvals.Add(1)
			select {
			case <-h.allow:
				return true, nil
			default:
				return false, nil
			}
		},
		prove:      func(context.Context, phone, *net.IPNet, bool) proofResult { return approvalProof },
		verifyCode: func(context.Context, phone, string) error { return errors.New("wrong code") },
		launch: func(ctx context.Context, p phone, events helperEvents) (func() error, error) {
			h.launches.Add(1)
			return startMenuHelper(ctx, p, func(prompt context.Context, _, port, hash string) error {
				c, err := net.DialTimeout("tcp4", "127.0.0.1:"+port, 2*time.Second)
				if err != nil {
					return err
				}
				defer c.Close()
				c.SetDeadline(time.Now().Add(5 * time.Second))
				fmt.Fprintln(c, hash)
				in := bufio.NewReader(c)
				if _, err := in.ReadSlice('\n'); err != nil {
					return err
				}
				select {
				case <-h.ready:
					fmt.Fprintln(c, "ready")
				case <-ctx.Done():
				}
				in.ReadByte()
				select {
				case <-h.ready:
					if prompt.Err() != nil {
						t.Error("killed authorized helper before route cleanup")
					}
				default:
				}
				h.stops.Add(1)
				_, err = fmt.Fprintln(c, "stopped")
				return err
			}, events)
		},
	}
	return h
}

func (h *menuTest) run() {
	h.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	h.t.Cleanup(cancel)
	go func() { h.done <- h.m.watchMac(ctx, h.path, h.saved, h.in, h.replies, h.ticks, h.g) }()
	h.want("searching")
}

func (h *menuTest) send(in any) {
	h.t.Helper()
	timeout := time.After(3 * time.Second)
	switch v := in.(type) {
	case string:
		select {
		case h.in <- v:
			return
		case <-timeout:
		}
	case phone:
		select {
		case h.replies <- observation{v, time.Now()}:
			return
		case <-timeout:
		}
	case time.Time:
		select {
		case h.ticks <- v:
			return
		case <-timeout:
		}
	}
	h.t.Fatal("menu watcher unresponsive")
}

func (h *menuTest) want(k string, fragments ...string) {
	h.t.Helper()
	select {
	case got := <-h.events:
		if got[0] != k {
			h.t.Fatalf("state %s, wanted %s", got[0], k)
		}
		for _, f := range fragments {
			if !strings.Contains(got[1], f) {
				h.t.Fatalf("%s missing required detail", k)
			}
		}
		if strings.Contains(got[1], h.p.pin) || strings.Contains(got[1], "012345") {
			h.t.Fatal("sensitive value in UI event")
		}
	case <-time.After(3 * time.Second):
		h.t.Fatal("timeout waiting for", k)
	}
}

func (h *menuTest) pin(want string) {
	h.t.Helper()
	if got, err := readPin(h.path); err != nil || got != want {
		h.t.Fatal("unexpected persisted phone identity")
	}
}

func (h *menuTest) quit() {
	h.t.Helper()
	close(h.in)
	select {
	case err := <-h.done:
		if err != nil {
			h.t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		h.t.Fatal("quit blocked")
	}
	if len(h.events) != 0 {
		h.t.Fatal("unexpected additional UI event")
	}
}

func TestMenuApprovalBeforePinAndReconnect(t *testing.T) {
	for _, saved := range []string{"", strings.Repeat("A", 64), strings.Repeat("B", 64)} {
		h := newMenuTest(t, saved)
		h.run()
		other := h.p
		other.host = "192.168.169.18"
		other.pin = strings.Repeat("C", 64)
		h.send(other)
		h.send(h.p)
		detail := []string{"AABB-CCDD-EEFF", h.p.link.address}
		if saved != "" && saved != h.p.pin {
			detail = append(detail, "Phone identity changed")
		}
		h.want("approval", detail...)
		h.pin(saved)
		h.send(h.p)
		close(h.allow)
		h.want("connecting", h.p.host)
		h.pin(saved)
		h.send(h.p)
		close(h.ready)
		h.want("tunnel", h.p.host)
		h.pin(h.p.pin)
		h.send(other)
		other.host = h.p.host
		h.send(other)
		h.send(h.p)
		h.send("r")
		h.want("searching")
		h.send(h.p)
		h.want("connecting", h.p.host)
		h.want("tunnel", h.p.host)
		h.quit()
		if h.launches.Load() != 2 || h.stops.Load() != 2 {
			t.Fatal("duplicate helper or missing cleanup")
		}
		h.pin(h.p.pin)
	}
}

func TestMenuNeverPinsFailedAttempts(t *testing.T) {
	for _, mode := range []string{"wrong mode", "denied", "proof", "status only", "admin", "stale", "pending", "cancelled", "registration"} {
		t.Run(mode, func(t *testing.T) {
			saved := strings.Repeat("B", 64)
			if mode == "wrong mode" {
				saved = ""
			}
			h := newMenuTest(t, saved)
			key, _, err := macIdentity(filepath.Dir(h.path))
			if err != nil {
				t.Fatal(err)
			}
			if mode != "pending" {
				close(h.allow)
			}
			p := h.p
			switch mode {
			case "wrong mode":
				p.full = false
			case "denied":
				h.g.approve = func(context.Context, phone) (bool, error) { h.approvals.Add(1); return false, errMacDenied }
			case "proof":
				h.g.approve = func(context.Context, phone) (bool, error) { return false, errMacProof }
			case "status only":
				h.g.prove = func(context.Context, phone, *net.IPNet, bool) proofResult { return identityProof }
			case "admin":
				h.g.launch = func(ctx context.Context, p phone, e helperEvents) (func() error, error) {
					h.launches.Add(1)
					return startNetworkHelper(ctx, p, func(string, string, string) error { return adminNeeded }, e)
				}
			case "registration":
				h.g.register = func(context.Context, phone) error { return errors.New("offline") }
			}
			h.run()
			h.send(p)
			switch mode {
			case "admin", "stale", "cancelled", "status only":
				h.want("approval", "Phone identity changed")
			}
			switch mode {
			case "wrong mode":
				h.want("error", "All apps")
			case "admin":
				h.want("connecting")
				h.want("error", "Administrator")
			case "denied":
				h.want("error", errMacDenied.Error())
			case "pending":
				h.want("approval")
			case "stale":
				h.want("connecting")
				h.send(time.Now().Add(systemTimeout + time.Second))
				h.want("error")
			case "cancelled":
				h.want("connecting")
			default:
				h.want("error")
			}
			if mode != "pending" && mode != "cancelled" && mode != "stale" {
				h.send(p)
				h.send(p)
			}
			h.quit()
			if h.launches.Load() > 1 || h.approvals.Load() > 1 {
				t.Fatal("failed attempt retried")
			}
			h.pin(saved)
			if got, _, err := macIdentity(filepath.Dir(h.path)); err != nil || !got.Equal(key) {
				t.Fatal("Mac key changed during recovery")
			}
		})
	}
}

func TestMenuQRAndCodeSelection(t *testing.T) {
	h := newMenuTest(t, strings.Repeat("B", 64))
	close(h.allow)
	close(h.ready)
	h.g.verifyCode = func(_ context.Context, p phone, code string) error {
		if p != h.p || code != "012345" {
			return errors.New("wrong code")
		}
		return nil
	}
	h.run()
	h.send("expect " + h.p.pin)
	h.want("expected", "set")
	h.send(h.p)
	h.send("r")
	h.want("searching")
	other := h.p
	other.pin = h.saved
	h.send(other)
	h.want("error", "QR")
	h.send("code 12345x")
	h.want("error")
	h.send("code 123456")
	h.want("searching")
	h.send(h.p)
	h.want("error", "wrong code")
	h.pin(h.saved)
	h.send("code 012345")
	h.want("searching")
	h.send(h.p)
	h.want("approval", "Phone identity changed")
	h.want("connecting")
	h.want("tunnel")
	h.send("expect clear")
	h.want("expected", "clear")
	if h.stops.Load() != 1 || h.approvals.Load() != 1 {
		t.Fatal("expect did not wait for teardown, or wrong phone accepted")
	}
	h.quit()
	h.pin(h.p.pin)
}

func TestMenuPinCommitRejectsConcurrentChange(t *testing.T) {
	h := newMenuTest(t, strings.Repeat("B", 64))
	close(h.allow)
	h.run()
	h.send(h.p)
	h.want("approval", "Phone identity changed")
	h.want("connecting")
	newPin := strings.Repeat("C", 64)
	if err := os.WriteFile(h.path, []byte(newPin+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	close(h.ready)
	h.want("error")
	h.quit()
	h.pin(newPin)
}

func TestMenuCodeCannotBeBypassedBySessionChange(t *testing.T) {
	h := newMenuTest(t, "")
	close(h.allow)
	close(h.ready)
	h.run()
	h.send("code 123456")
	h.want("searching")
	h.send(h.p)
	h.want("error", "wrong code")
	changed := h.p
	changed.session = strings.Repeat("b", 32)
	h.send(changed)
	h.send(changed)
	select {
	case ev := <-h.events:
		t.Fatalf("unverified code fell through to %s", ev[0])
	case <-time.After(100 * time.Millisecond):
	}
	h.quit()
	h.pin("")
	if h.approvals.Load() != 0 {
		t.Fatal("started approval after code failure")
	}
}

func TestMenuCancellationDuringPhoneRequests(t *testing.T) {
	h := newMenuTest(t, "")
	started := make(chan struct{})
	h.g.approve = func(ctx context.Context, p phone) (bool, error) {
		close(started)
		<-ctx.Done()
		return false, ctx.Err()
	}
	h.run()
	h.send(h.p)
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("approval never started")
	}
	h.send("expect clear")
	h.want("expected", "clear")
	h.quit()
	h.pin("")
}

func TestMenuChangedGatewayBeforeReady(t *testing.T) {
	h := newMenuTest(t, "")
	var replaced atomic.Bool
	h.m.routers = func(context.Context) gatewayTable {
		if replaced.Load() {
			return nil
		}
		return gatewayTable{h.p.link.index: {net.ParseIP(h.p.host)}}
	}
	close(h.allow)
	h.run()
	h.send(h.p)
	h.want("connecting")
	replaced.Store(true)
	close(h.ready)
	h.want("error", errMenuLink.Error())
	h.quit()
	h.pin("")
}

func TestMenuRejectsAmbiguousRouter(t *testing.T) {
	h := newMenuTest(t, "")
	h.m.routers = func(context.Context) gatewayTable {
		return gatewayTable{h.p.link.index: {net.ParseIP(h.p.host), net.ParseIP("192.168.169.18")}}
	}
	if h.m.onRouter(context.Background(), h.p) {
		t.Fatal("one of several routers was selected arbitrarily")
	}
}

func TestMenuQuitAtAdminPrompt(t *testing.T) {
	h := newMenuTest(t, strings.Repeat("B", 64))
	close(h.allow)
	prompt, cancelled := make(chan struct{}), make(chan struct{})
	h.g.launch = func(ctx context.Context, p phone, events helperEvents) (func() error, error) {
		return startMenuHelper(ctx, p, func(promptCtx context.Context, _, _, _ string) error {
			close(prompt)
			<-promptCtx.Done()
			close(cancelled)
			return promptCtx.Err()
		}, events)
	}
	h.run()
	h.send(h.p)
	h.want("approval", "Phone identity changed")
	h.want("connecting")
	select {
	case <-prompt:
	case <-time.After(time.Second):
		t.Fatal("missing admin prompt")
	}
	h.quit()
	select {
	case <-cancelled:
	case <-time.After(time.Second):
		t.Fatal("left pending admin prompt")
	}
	h.pin(h.saved)
}

func TestMenuIgnoresLateHelperAfterRetry(t *testing.T) {
	h := newMenuTest(t, "")
	close(h.allow)
	calls := make(chan helperEvents, 1)
	h.g.launch = func(_ context.Context, p phone, events helperEvents) (func() error, error) {
		calls <- events
		return func() error { return nil }, nil
	}
	h.run()
	h.send(h.p)
	h.want("connecting")
	first := <-calls
	h.send("r")
	h.want("searching")
	h.send(h.p)
	h.want("connecting")
	second := <-calls
	first.state(true)
	first.failed(adminNeeded)
	second.failed(adminNeeded)
	h.want("error", "Administrator")
	h.quit()
	h.pin("")
}

func TestMenuMissingPhoneDiagnosticKeepsListening(t *testing.T) {
	h := newMenuTest(t, "")
	h.run()
	h.send(time.Now().Add(16 * time.Second))
	h.want("searching", "All apps", "Wi-Fi", "Local Network")
	h.send(time.Now().Add(45 * time.Second))
	h.send(h.p)
	h.want("approval")
	h.quit()
	h.pin("")
}

func TestMenuDiagnosticDoesNotOverwriteModeFailure(t *testing.T) {
	h := newMenuTest(t, "")
	h.run()
	p := h.p
	p.full = false
	h.send(p)
	h.want("error", "All apps")
	h.send(time.Now().Add(20 * time.Second))
	h.send("r")
	h.want("searching")
	h.send(time.Now().Add(18 * time.Second))
	h.want("searching", "All apps")
	h.quit()
}

func TestMenuHelperFailureDetails(t *testing.T) {
	for _, tc := range []struct {
		reason, want string
		active       bool
	}{
		{"failure approval", "approval", false},
		{"failure approval", "approval", true},
		{"failure primary", "default route", false},
		{"failure rollback", "restore", true},
		{"failure untrusted-payload", "Wi-Fi", false},
	} {
		t.Run(tc.reason, func(t *testing.T) {
			h := newMenuTest(t, "")
			close(h.allow)
			release := make(chan struct{})
			h.g.launch = func(ctx context.Context, p phone, events helperEvents) (func() error, error) {
				return startNetworkHelper(ctx, p, func(_, port, hash string) error {
					c, err := net.DialTimeout("tcp4", "127.0.0.1:"+port, 2*time.Second)
					if err != nil {
						return err
					}
					defer c.Close()
					c.SetDeadline(time.Now().Add(4 * time.Second))
					fmt.Fprintln(c, hash)
					if _, err := bufio.NewReader(c).ReadSlice('\n'); err != nil {
						return err
					}
					if tc.active {
						fmt.Fprintln(c, "ready")
						select {
						case <-release:
						case <-ctx.Done():
						}
					}
					fmt.Fprintln(c, tc.reason)
					_, err = fmt.Fprintln(c, "stopped")
					return err
				}, events)
			}
			h.run()
			h.send(h.p)
			h.want("connecting")
			if tc.active {
				h.want("tunnel")
			}
			close(release)
			h.want("error", tc.want)
			h.quit()
			if !tc.active {
				h.pin("")
			}
		})
	}
}

func TestMenuDropsCodeWhileWaitingForDiscovery(t *testing.T) {
	h := newMenuTest(t, "")
	h.run()
	h.send("code 123456")
	h.want("searching")
	h.send(time.Now().Add(time.Minute + time.Second))
	h.want("error", errShortCodeInvalid.Error())
	h.send(h.p)
	h.send("r")
	h.want("searching")
	h.send(h.p)
	h.want("approval")
	h.quit()
	h.pin("")
}

func TestMenuReportsRollbackFailureDuringQuit(t *testing.T) {
	h := newMenuTest(t, "")
	started := make(chan struct{})
	stop, err := startNetworkHelper(context.Background(), h.p, func(_, port, hash string) error {
		c, err := net.DialTimeout("tcp4", "127.0.0.1:"+port, 2*time.Second)
		if err != nil {
			return err
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(4 * time.Second))
		fmt.Fprintln(c, hash)
		in := bufio.NewReader(c)
		if _, err := in.ReadSlice('\n'); err != nil {
			return err
		}
		fmt.Fprintln(c, "ready")
		close(started)
		in.ReadByte()
		fmt.Fprintln(c, "failure rollback")
		_, err = fmt.Fprintln(c, "stopped")
		return err
	}, helperEvents{failed: func(error) {}})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("helper startup timed out")
	}
	if !errors.Is(stop(), errMenuRollback) {
		t.Fatal("quit suppressed rollback error")
	}
}
