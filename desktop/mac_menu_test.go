package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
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
	sys                        *stubHost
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
	running                    atomic.Int32 // authorized helpers
	registered                 atomic.Int32
	skew                       atomic.Int64 // the retry clock only moves by advance
	stats                      chan string
	link                       atomic.Pointer[helperLink]
	cancel                     context.CancelFunc
}

func newMenuTest(t *testing.T, saved string) *menuTest {
	t.Helper()
	p := verifiedTestPeer()
	p.full = true
	h := &menuTest{t: t, p: p, sys: newStubHost(t, p), path: filepath.Join(t.TempDir(), "phone.sha256"), saved: saved,
		in: make(chan string), replies: make(chan observation), ticks: make(chan time.Time),
		events: make(chan [2]string, 32), done: make(chan error, 1), allow: make(chan struct{}), ready: make(chan struct{}), stats: make(chan string, 256)}
	if saved != "" {
		if err := savePin(h.path, saved); err != nil {
			t.Fatal(err)
		}
	}
	h.m = &monitor{
		links:   h.sys.table,
		routers: func(context.Context) gatewayTable { return gatewayTable{p.link.index: {net.ParseIP(p.host)}} },
		wake:    make(chan struct{}, 1),
		ui: func(k, v string) {
			if k == "linkstats" {
				h.stats <- v
				return
			}
			h.events <- [2]string{k, v}
		},
	}
	start := time.Now()
	h.g = macMenu{fingerprint: "AABB-CCDD-EEFF", register: func(context.Context, phone) error { h.registered.Add(1); return nil },
		clock: func() time.Time { return start.Add(time.Duration(h.skew.Load())) },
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
			keep := events.keep
			events.keep = func(link *helperLink) { h.link.Store(link); keep(link) }
			return startMenuHelper(ctx, p, func(prompt context.Context, _, port, hash string) error {
				host := h.sys.host()
				prove, routes := host.prove, host.routes
				host.prove = func(ctx context.Context, p phone, local *net.IPNet, approval bool) (proofResult, time.Duration) {
					select {
					case <-h.ready:
						return prove(ctx, p, local, approval)
					case <-ctx.Done():
						return invalidProof, 0
					}
				}
				host.routes = func(target routeDevice, p phone) (func() error, error) {
					restore, err := routes(target, p)
					if err != nil {
						return nil, err
					}
					return func() error {
						if prompt.Err() != nil {
							t.Error("killed authorized helper before route cleanup")
						}
						h.stops.Add(1)
						return restore()
					}, nil
				}
				h.sys.clean()
				h.running.Add(1)
				defer h.running.Add(-1)
				return h.sys.runHelper(host, port, hash)
			}, events)
		},
	}
	return h
}

func (h *menuTest) run() {
	h.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	h.t.Cleanup(cancel)
	h.cancel = cancel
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
	case <-time.After(5 * time.Second):
		h.t.Fatal("timeout waiting for", k)
	}
}

// quiet fails if the menu shows anything without a reason.
func (h *menuTest) quiet() {
	h.t.Helper()
	select {
	case got := <-h.events:
		h.t.Fatalf("unexpected state %s", got[0])
	case <-time.After(50 * time.Millisecond):
	}
}

func (h *menuTest) helperTick() {
	h.t.Helper()
	select {
	case h.sys.ticks <- time.Now():
	case got := <-h.events:
		h.t.Fatalf("state %s while the tunnel should be up", got[0])
	case <-time.After(5 * time.Second):
		h.t.Fatal("no tunnel is checking the phone")
	}
}

// lose stops the phone from answering until the helper gives up.
func (h *menuTest) lose() {
	h.t.Helper()
	h.sys.answer.Store(int64(invalidProof))
	for range missLimit {
		h.helperTick()
	}
	h.want("disconnected")
	h.sys.clean()
	h.sys.answer.Store(int64(approvalProof))
}

func (h *menuTest) advance(d time.Duration) { h.skew.Add(int64(d)) }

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
		h.ended()
		if h.launches.Load() != 1 || h.stops.Load() != 2 {
			t.Fatal("reconnect asked for an administrator again or skipped cleanup")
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
			var attempts atomic.Int32
			register := h.g.register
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
				register = func(context.Context, phone) error { return errors.New("offline") }
			}
			h.g.register = func(ctx context.Context, p phone) error { attempts.Add(1); return register(ctx, p) }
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
				h.want("disconnected")
			case "proof", "status only", "registration":
				h.want("disconnected")
			case "cancelled":
				h.want("connecting")
			default:
				h.want("error")
			}
			if mode != "pending" && mode != "cancelled" {
				h.send(p)
				h.send(p)
			}
			if h.launches.Load() > 1 || h.approvals.Load() > 1 {
				t.Fatal("failed attempt retried")
			}
			// Only failures that can pass without the user are tried again.
			first := attempts.Load()
			h.advance(retryMost)
			switch mode {
			case "proof", "status only", "registration", "stale":
				h.send(p)
				for end := time.Now().Add(5 * time.Second); attempts.Load() == first; time.Sleep(time.Millisecond) {
					if time.Now().After(end) {
						t.Fatal("temporary failure was not tried again")
					}
				}
				h.settled()
				if mode == "stale" || mode == "status only" {
					h.discard("approval", "connecting", "disconnected")
				}
			case "denied", "admin", "wrong mode":
				h.send(p)
				h.quiet()
				if attempts.Load() != first {
					t.Fatal("tried again without the user")
				}
			}
			h.quit()
			h.ended()
			if h.launches.Load() > 1 {
				t.Fatal("second administrator prompt")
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
	h.want("disconnected", errMenuLink.Error())
	h.sys.clean()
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

func TestMenuRecoversWithoutPromptOrClick(t *testing.T) {
	h := newMenuTest(t, "")
	close(h.allow)
	close(h.ready)
	h.run()
	h.send(h.p)
	h.want("connecting")
	h.want("tunnel")
	for i := int32(1); i < 4; i++ {
		h.lose()
		h.advance(retryMost)
		h.send(h.p)
		h.want("connecting")
		h.want("tunnel")
		if h.launches.Load() != 1 || h.running.Load() != 1 || h.stops.Load() != i || h.sys.routes.Load() != 1 {
			t.Fatal("recovery did not reuse the authorized helper")
		}
	}
	h.quit()
	h.ended()
	h.pin(h.p.pin)
}

// helpers waits for this number of authorized helper processes.
func (h *menuTest) helpers(n int32) {
	h.t.Helper()
	for end := time.Now().Add(5 * time.Second); h.running.Load() != n; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			h.t.Fatalf("%d helpers running, wanted %d", h.running.Load(), n)
		}
	}
}

func (h *menuTest) ended() {
	h.t.Helper()
	h.helpers(0)
	h.sys.clean()
}

func TestMenuRecoversAfterSharingRestarts(t *testing.T) {
	h := newMenuTest(t, "")
	close(h.ready)
	var approved atomic.Pointer[string]
	h.g.approve = func(_ context.Context, p phone) (bool, error) {
		h.approvals.Add(1)
		session := approved.Load()
		return session != nil && *session == p.session, nil
	}
	approved.Store(&h.p.session)
	h.run()
	h.send(h.p)
	h.want("connecting")
	h.want("tunnel")
	h.lose()

	next := h.p
	next.session = strings.Repeat("b", 32)
	next.port++
	next.link.address = "192.168.169.80"
	h.sys.links.Store(&linkTable{next.link: &net.IPNet{IP: net.IPv4(192, 168, 169, 80), Mask: net.CIDRMask(24, 32)}})
	h.sys.session.Store(next.session)
	h.send(next)
	h.want("approval", next.link.address)
	h.quiet()
	if h.sys.opened.Load() != 1 {
		t.Fatal("resumed before the phone approved the new session")
	}
	approved.Store(&next.session)
	h.want("connecting")
	h.want("tunnel")
	if h.launches.Load() != 1 || h.stops.Load() != 1 {
		t.Fatal("a new sharing session asked for an administrator again")
	}
	// Link statistics follow the new session.
	for len(h.stats) > 0 {
		<-h.stats
	}
	for shown, end := false, time.Now().Add(5*time.Second); !shown; {
		h.helperTick() // The menu may skip a row while it still shows another.
		select {
		case <-h.stats:
			shown = true
		case <-time.After(50 * time.Millisecond):
			if time.Now().After(end) {
				t.Fatal("no link statistics after recovery")
			}
		}
	}
	h.quit()
	h.ended()
}

func TestMenuNeverHandsTheHelperToAnotherPhone(t *testing.T) {
	h := newMenuTest(t, "")
	close(h.allow)
	close(h.ready)
	h.run()
	h.send(h.p)
	h.want("connecting")
	h.want("tunnel")
	h.lose()
	other := h.p
	other.pin = strings.Repeat("C", 64)
	h.send(other)
	h.want("approval", "Phone identity changed")
	h.want("connecting")
	h.want("tunnel")
	h.helpers(1)
	if h.launches.Load() != 2 || h.sys.opened.Load() != 2 {
		t.Fatal("another phone did not get its own authorization")
	}
	h.pin(other.pin)
	h.quit()
	h.ended()
}

func TestMenuBacksOffTransientFailures(t *testing.T) {
	h := newMenuTest(t, "")
	close(h.allow)
	close(h.ready)
	var offline atomic.Bool
	offline.Store(true)
	h.g.register = func(context.Context, phone) error {
		h.registered.Add(1)
		if offline.Load() {
			return errors.New("offline")
		}
		return nil
	}
	h.run()
	h.send(h.p)
	h.want("disconnected", "Wi-Fi")
	h.send(h.p)
	attempts := int32(1)
	for _, wait := range []time.Duration{1, 2, 4, 8, 16, 30, 30} {
		h.advance(wait*time.Second - time.Millisecond)
		h.send(h.p)
		h.send(h.p)
		h.quiet()
		if h.registered.Load() != attempts {
			t.Fatalf("retried before %d s", wait)
		}
		h.advance(time.Millisecond)
		h.send(h.p)
		attempts++
		for end := time.Now().Add(5 * time.Second); h.registered.Load() != attempts; time.Sleep(time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("no retry after %d s", wait)
			}
		}
		h.settled()
	}
	offline.Store(false)
	h.advance(retryMost)
	h.send(h.p)
	h.want("connecting")
	h.want("tunnel")
	h.quit()
	h.ended()
}

// discard drops the states that a repeated attempt shows again.
func (h *menuTest) discard(states ...string) {
	for len(h.events) > 0 {
		if got := <-h.events; !slices.Contains(states, got[0]) {
			h.t.Fatalf("unexpected state %s", got[0])
		}
	}
}

// settled waits until the watcher has taken a failed attempt down. A tick
// is only accepted between attempts and events.
func (h *menuTest) settled() {
	h.t.Helper()
	time.Sleep(20 * time.Millisecond)
	h.send(time.Now())
}

func TestMenuRouteConflictKeepsTheAuthorization(t *testing.T) {
	h := newMenuTest(t, "")
	close(h.allow)
	close(h.ready)
	conflict := error(os.ErrExist)
	h.sys.routeError.Store(&conflict)
	h.run()
	h.send(h.p)
	h.want("connecting")
	h.want("disconnected", "VPN")
	h.advance(retryMost)
	h.send(h.p)
	h.want("connecting")
	h.want("disconnected", "VPN")
	h.sys.routeError.Store(nil)
	h.advance(retryMost)
	h.send(h.p)
	h.want("connecting")
	h.want("tunnel")
	if h.launches.Load() != 1 {
		t.Fatal("a route conflict asked for an administrator again")
	}
	h.quit()
	h.ended()
}

func TestMenuDenialStopsRetryAndKeepsTheHelper(t *testing.T) {
	h := newMenuTest(t, "")
	close(h.ready)
	var denied atomic.Bool
	h.g.approve = func(context.Context, phone) (bool, error) {
		h.approvals.Add(1)
		if denied.Load() {
			return false, errMacDenied
		}
		return true, nil
	}
	h.run()
	h.send(h.p)
	h.want("connecting")
	h.want("tunnel")
	denied.Store(true)
	h.sys.answer.Store(int64(refusedProof))
	h.helperTick()
	h.want("disconnected", "approval")
	h.advance(retryMost)
	h.send(h.p)
	h.want("error", errMacDenied.Error())
	h.advance(time.Hour)
	next := h.p
	next.session = strings.Repeat("b", 32)
	h.send(h.p)
	h.send(next)
	h.quiet()
	if h.approvals.Load() != 2 {
		t.Fatal("asked the phone again after it declined")
	}
	denied.Store(false)
	h.sys.answer.Store(int64(approvalProof))
	h.send("r")
	h.want("searching")
	h.send(h.p)
	h.want("connecting")
	h.want("tunnel")
	if h.launches.Load() != 1 {
		t.Fatal("reconnect after a denial asked for an administrator again")
	}
	h.quit()
	h.ended()
}

// The link can drop while the administrator prompt is open. The answer to
// that prompt still counts, and no second prompt appears.
func TestMenuKeepsOnePromptThroughALostLink(t *testing.T) {
	h := newMenuTest(t, "")
	close(h.allow)
	close(h.ready)
	answer := make(chan struct{})
	h.g.launch = func(ctx context.Context, p phone, events helperEvents) (func() error, error) {
		h.launches.Add(1)
		return startMenuHelper(ctx, p, func(prompt context.Context, _, port, hash string) error {
			select {
			case <-answer:
				h.running.Add(1)
				defer h.running.Add(-1)
				return h.sys.runHelper(h.sys.host(), port, hash)
			case <-prompt.Done():
				return prompt.Err()
			}
		}, events)
	}
	h.run()
	h.send(h.p)
	h.want("connecting")
	h.send(time.Now().Add(systemTimeout + time.Second))
	h.want("disconnected")
	h.advance(retryMost)
	next := h.p
	next.session = strings.Repeat("b", 32)
	h.sys.session.Store(next.session)
	h.send(next)
	h.want("connecting")
	close(answer)
	h.want("tunnel")
	if h.launches.Load() != 1 {
		t.Fatal("a lost link opened a second administrator prompt")
	}
	h.quit()
	h.ended()
}

func TestMenuStopsWhenTheWaitingHelperEnds(t *testing.T) {
	h := newMenuTest(t, "")
	close(h.allow)
	close(h.ready)
	h.run()
	h.send(h.p)
	h.want("connecting")
	h.want("tunnel")
	h.lose()
	(*h.sys.kill.Load())()
	h.want("error", "helper")
	h.ended()
	h.advance(time.Hour)
	h.send(h.p)
	h.quiet()
	if h.launches.Load() != 1 {
		t.Fatal("opened an administrator prompt without a request")
	}
	h.send("r")
	h.want("searching")
	h.send(h.p)
	h.want("connecting")
	h.want("tunnel")
	if h.launches.Load() != 2 {
		t.Fatal("reconnect did not ask for a new authorization")
	}
	h.quit()
	h.ended()
}

func TestMenuExitEndsTheHelper(t *testing.T) {
	for _, state := range []string{"connected", "waiting"} {
		for _, how := range []string{"q", "stdin", "signal"} {
			t.Run(state+" "+how, func(t *testing.T) {
				h := newMenuTest(t, "")
				close(h.allow)
				close(h.ready)
				h.run()
				h.send(h.p)
				h.want("connecting")
				h.want("tunnel")
				if state == "waiting" {
					h.lose()
				}
				switch how {
				case "q":
					h.send("q")
				case "stdin":
					close(h.in)
				case "signal":
					h.cancel()
				}
				select {
				case err := <-h.done:
					if err != nil {
						t.Fatal(err)
					}
				case <-time.After(2 * time.Second):
					t.Fatal("exit blocked")
				}
				h.ended()
				h.quiet()
			})
		}
	}
}

func TestMenuReportsCleanupFailure(t *testing.T) {
	h := newMenuTest(t, "")
	close(h.allow)
	close(h.ready)
	h.run()
	h.send(h.p)
	h.want("connecting")
	h.want("tunnel")
	failed := errors.New("private detail")
	h.sys.restoreError.Store(&failed)
	h.sys.answer.Store(int64(refusedProof))
	h.helperTick()
	h.want("error", errMenuRollback.Error())
	h.sys.restoreError.Store(nil)
	h.sys.answer.Store(int64(approvalProof))
	h.advance(time.Hour)
	h.send(h.p)
	h.quiet()
	if h.launches.Load() != 1 {
		t.Fatal("retried after a cleanup failure")
	}
	h.quit()
}

// The administrator prompt can outlive the attempt that opened it. A late
// answer must not start a tunnel that the menu does not show.
func TestMenuPromptWithoutAnAttempt(t *testing.T) {
	for _, mode := range []string{"answered", "dismissed", "declined on phone", "refused"} {
		t.Run(mode, func(t *testing.T) {
			h := newMenuTest(t, "")
			close(h.ready)
			var denied atomic.Bool
			h.g.approve = func(context.Context, phone) (bool, error) {
				if denied.Load() {
					return false, errMacDenied
				}
				return true, nil
			}
			answer, refuse, closed := make(chan struct{}), make(chan struct{}), make(chan struct{})
			h.g.launch = func(ctx context.Context, p phone, events helperEvents) (func() error, error) {
				h.launches.Add(1)
				return startMenuHelper(ctx, p, func(prompt context.Context, _, port, hash string) error {
					select {
					case <-answer:
						h.running.Add(1)
						defer h.running.Add(-1)
						return h.sys.runHelper(h.sys.host(), port, hash)
					case <-refuse:
						return adminNeeded
					case <-prompt.Done():
						close(closed)
						return prompt.Err()
					}
				}, events)
			}
			gone := func() {
				t.Helper()
				select {
				case <-closed:
				case <-time.After(5 * time.Second):
					t.Fatal("left an administrator prompt open")
				}
			}
			h.run()
			h.send(h.p)
			h.want("connecting")
			h.send(time.Now().Add(systemTimeout + time.Second))
			h.want("disconnected")
			h.advance(retryMost)
			switch mode {
			case "answered":
				close(answer)
				h.helpers(1)
				time.Sleep(50 * time.Millisecond)
				for end := time.Now().Add(5 * time.Second); h.sys.routes.Load()+h.sys.adapters.Load() != 0; time.Sleep(time.Millisecond) {
					if time.Now().After(end) {
						t.Fatal("tunnel runs while the menu shows none")
					}
				}
				h.quiet()
				h.send(h.p)
				h.want("connecting")
				h.want("tunnel")
			case "dismissed":
				h.send("expect clear")
				h.want("expected", "clear")
				gone()
			case "declined on phone":
				denied.Store(true)
				h.send(h.p)
				h.want("error", errMacDenied.Error())
				gone()
			case "refused":
				close(refuse)
				h.want("error", "Administrator")
				h.advance(time.Hour)
				h.send(h.p)
				h.quiet()
			}
			if h.launches.Load() != 1 {
				t.Fatal("second administrator prompt")
			}
			h.quit()
			h.ended()
		})
	}
}

func TestMenuRetryStaysWithTheCodesPhone(t *testing.T) {
	h := newMenuTest(t, "")
	close(h.allow)
	close(h.ready)
	h.g.verifyCode = func(context.Context, phone, string) error { return nil }
	var offline atomic.Bool
	offline.Store(true)
	h.g.register = func(context.Context, phone) error {
		if offline.Load() {
			return errors.New("offline")
		}
		return nil
	}
	h.run()
	h.send("code 012345")
	h.want("searching")
	h.send(h.p)
	h.want("disconnected")
	offline.Store(false)
	h.advance(retryMost)
	other := h.p
	other.pin = strings.Repeat("C", 64)
	h.send(other)
	h.want("error")
	if h.launches.Load() != 0 || h.approvals.Load() != 0 {
		t.Fatal("retry left the phone that the code selected")
	}
	h.send(h.p)
	h.want("connecting")
	h.want("tunnel")
	h.pin(h.p.pin)
	h.quit()
	h.ended()
}

func (h *menuTest) connected() {
	h.t.Helper()
	close(h.allow)
	close(h.ready)
	h.run()
	h.send(h.p)
	h.want("connecting")
	h.want("tunnel")
}

// The menu and the helper must not both judge the phone. After sleep the
// wall clock is hours ahead of every reply, and the tunnel is still good.
func TestMenuLeavesTheRunningTunnelToTheHelper(t *testing.T) {
	h := newMenuTest(t, "")
	h.connected()
	h.send(time.Now().Add(systemTimeout + time.Second))
	h.send(time.Now().Round(0).Add(8 * time.Hour))
	h.quiet()
	h.sys.answer.Store(int64(invalidProof))
	for range missLimit - 1 {
		h.helperTick()
		h.send(time.Now().Round(0).Add(8 * time.Hour))
	}
	h.quiet()
	if h.sys.routes.Load() != 1 || h.sys.opened.Load() != 1 {
		t.Fatal("the menu took a running tunnel down")
	}
	h.helperTick()
	h.want("disconnected", "phone")
	h.sys.clean()
	h.quit()
	h.ended()
}

func TestMenuFollowsTheHelperOnALostLink(t *testing.T) {
	h := newMenuTest(t, "")
	h.connected()
	h.sys.links.Store(&linkTable{})
	h.send(time.Now())
	h.helperTick()
	h.want("disconnected", "phone")
	h.sys.clean()
	h.quit()
	h.ended()
}

// A helper that is alive but stuck sends no statistics. The menu stops
// showing a connection and recovers without a prompt if the helper answers.
func TestMenuNoticesASilentHelper(t *testing.T) {
	h := newMenuTest(t, "")
	h.connected()
	// The helper sends one row when the tunnel is up and one per check. Count
	// them at the control connection, because the menu may skip a row that it
	// has no time to show. A row still on its way would be news later.
	link := h.link.Load()
	reported := func(rows int) {
		for end := time.Now().Add(5 * time.Second); int(link.reports.Load()) != rows; time.Sleep(time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("%d rows of link statistics, wanted %d", link.reports.Load(), rows)
			}
		}
	}
	reported(1)
	for i := range 3 {
		h.advance(helperSilence - time.Second)
		h.send(time.Now())
		h.helperTick()
		reported(i + 2)
		h.send(time.Now())
	}
	h.quiet()
	h.send(time.Now()) // Taken only after the last one was handled.
	h.advance(helperSilence)
	h.send(time.Now())
	h.want("disconnected", "helper")
	h.settled()
	h.sys.clean()
	h.advance(retryMost)
	h.send(h.p)
	h.want("connecting")
	h.want("tunnel")
	if h.launches.Load() != 1 {
		t.Fatal("a slow helper cost another administrator prompt")
	}
	h.quit()
	h.ended()
}

func TestMenuNeverShowsADeadHelperAsConnected(t *testing.T) {
	for _, mode := range []string{"exits", "hangs"} {
		t.Run(mode, func(t *testing.T) {
			h := newMenuTest(t, "")
			release := make(chan struct{})
			h.g.launch = func(ctx context.Context, p phone, events helperEvents) (func() error, error) {
				return startMenuHelper(ctx, p, func(_ context.Context, _, port, hash string) error {
					c, err := net.DialTimeout("tcp4", "127.0.0.1:"+port, 2*time.Second)
					if err != nil {
						return err
					}
					defer c.Close() // Without "stopped", nobody knows what is left.
					fmt.Fprintln(c, hash)
					if _, err := bufio.NewReader(c).ReadSlice('\n'); err != nil {
						return err
					}
					fmt.Fprintln(c, "ready")
					<-release
					return nil
				}, events)
			}
			h.connected()
			if mode == "exits" {
				close(release)
			} else {
				h.advance(helperSilence)
				h.send(time.Now())
				h.want("disconnected", "helper") // Before the helper answered anything.
				close(release)
			}
			select {
			case err := <-h.done:
				if err == nil {
					t.Fatal("unconfirmed cleanup was hidden")
				}
			case <-time.After(5 * time.Second):
				t.Fatal("menu keeps waiting for a dead helper")
			}
		})
	}
}
