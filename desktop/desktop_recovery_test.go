package main

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// desktopTest runs the watcher of the Windows, Linux and terminal clients
// with the production approval, helper and control code. Only the phone, the
// adapter, the route table and the administrator prompt are replaced.
type desktopTest struct {
	*menuTest
	prompt  func() error                  // the administrator's answer
	helper  func(port, hash string) error // replaces the production helper
	answers atomic.Pointer[func(phone) (bool, error)]
	check   atomic.Int64 // proofResult of the check before a launch
	offline atomic.Bool
	last    atomic.Value // state shown before the current one
}

func newDesktopTest(t *testing.T) *desktopTest {
	d := &desktopTest{menuTest: newMenuTest(t, verifiedTestPeer().pin), prompt: func() error { return nil }}
	d.m.routers = nil
	d.phoneSays(true, nil)
	d.check.Store(int64(approvalProof))
	d.last.Store("")
	ui := d.m.ui
	d.m.ui = func(state, detail string) {
		if state != "linkstats" {
			d.last.Store(state)
		} else if last := d.last.Load(); last == "connecting" || last == "approval" {
			t.Error("link statistics before the tunnel was shown")
		}
		ui(state, detail)
	}
	return d
}

func (d *desktopTest) phoneSays(allowed bool, err error) {
	f := func(phone) (bool, error) { return allowed, err }
	d.answers.Store(&f)
}

func (d *desktopTest) elevate(ctx context.Context, p phone, events helperEvents) (func() error, error) {
	d.launches.Add(1)
	if keep := events.keep; keep != nil {
		events.keep = func(link *helperLink) { d.link.Store(link); keep(link) }
	}
	return startNetworkHelper(ctx, p, func(_, port, hash string) error {
		if err := d.prompt(); err != nil {
			return err
		}
		d.running.Add(1)
		defer d.running.Add(-1)
		if d.helper != nil {
			return d.helper(port, hash)
		}
		return d.sys.runHelper(d.sys.host(), port, hash)
	}, events)
}

func (d *desktopTest) begin() {
	d.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	d.t.Cleanup(cancel)
	d.cancel = cancel
	tunnels := &interactiveTunnel{
		register: func(context.Context, phone) error {
			d.registered.Add(1)
			if d.offline.Load() {
				return errors.New("offline")
			}
			return nil
		},
		approve: func(_ context.Context, p phone, _ *ecdsa.PrivateKey) (bool, error) {
			d.approvals.Add(1)
			return (*d.answers.Load())(p)
		},
		prove:  func(context.Context, phone) proofResult { return proofResult(d.check.Load()) },
		launch: d.elevate,
		clock:  d.g.clock,
	}
	d.m.tunnels = tunnels
	connect := func(ctx context.Context, p phone, _ bool) (func() error, error) {
		return tunnels.connect(ctx, p, d.m.ui.helperEvent(p))
	}
	go func() { d.done <- d.m.watch(ctx, false, d.path, d.saved, d.in, d.replies, d.ticks, connect) }()
	if d.m.ui != nil {
		d.want("searching")
	}
}

// up connects the first tunnel.
func (d *desktopTest) up() {
	d.t.Helper()
	d.begin()
	d.back()
}

// back resumes after the longest wait.
func (d *desktopTest) back() {
	d.t.Helper()
	link, rows := d.link.Load(), uint64(0)
	if link != nil {
		rows = link.reports.Load()
	}
	d.advance(retryMost)
	d.send(d.p)
	d.want("connecting", d.p.host)
	d.want("tunnel", d.p.host)
	// Take the first row of this tunnel, so that checked counts its own.
	if now := d.link.Load(); now != link {
		d.rows(1)
	} else if link != nil {
		d.rows(rows + 1)
	}
}

// rows waits for link statistics at the control connection.
func (d *desktopTest) rows(n uint64) {
	d.t.Helper()
	for end := time.Now().Add(5 * time.Second); d.link.Load().reports.Load() < n; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			d.t.Fatal("missing link statistics")
		}
	}
}

// checked returns after the helper has finished one check. The answer of the
// phone can change then without counting for that check.
func (d *desktopTest) checked() {
	d.t.Helper()
	n := d.link.Load().reports.Load()
	d.helperTick()
	d.rows(n + 1)
}

func (d *desktopTest) prompts(n int32) {
	d.t.Helper()
	if got := d.launches.Load(); got != n {
		d.t.Fatalf("%d administrator prompts, wanted %d", got, n)
	}
}

// ignores fails if the phone is contacted or anything is shown.
func (d *desktopTest) ignores(p phone) {
	d.t.Helper()
	d.advance(time.Hour)
	before := d.registered.Load()
	d.send(p)
	d.send(p)
	d.quiet()
	if d.registered.Load() != before {
		d.t.Fatal("tried again without the user")
	}
}

func (d *desktopTest) exits(want string) {
	d.t.Helper()
	select {
	case err := <-d.done:
		if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			d.t.Fatalf("exit with %v, wanted %q", err, want)
		}
	case <-time.After(5 * time.Second):
		d.t.Fatal("exit blocked")
	}
	d.helpers(0)
}

func (d *desktopTest) finish() {
	d.t.Helper()
	close(d.in)
	d.exits("")
	d.sys.clean()
}

func restarted(p phone) phone {
	p.session = strings.Repeat("b", 32)
	p.port++
	return p
}

func TestDesktopKeepsTheTunnelThroughMissedReplies(t *testing.T) {
	d := newDesktopTest(t)
	d.up()
	d.sys.answer.Store(int64(invalidProof))
	for range missLimit - 1 {
		d.checked()
	}
	d.sys.answer.Store(int64(approvalProof))
	d.checked()
	d.quiet()
	if d.sys.routes.Load() != 1 || d.sys.opened.Load() != 1 {
		t.Fatal("missed replies ended the tunnel")
	}
	d.prompts(1)
	d.finish()
}

func TestDesktopRecoversWithoutPromptOrClick(t *testing.T) {
	d := newDesktopTest(t)
	d.up()
	for range 3 {
		d.lose()
		d.helpers(1)
		d.quiet()
		d.back()
		for len(d.stats) > 0 {
			<-d.stats
		}
		for shown, end := false, time.Now().Add(5*time.Second); !shown; {
			d.checked()
			select {
			case <-d.stats:
				shown = true
			case <-time.After(50 * time.Millisecond):
				if time.Now().After(end) {
					t.Fatal("no link statistics after recovery")
				}
			}
		}
	}
	d.prompts(1)
	if d.sys.opened.Load() != 4 {
		t.Fatal("unexpected number of tunnels", d.sys.opened.Load())
	}
	d.finish()
}

func TestDesktopStopsWithoutPrivileges(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("only the helper on macOS reports this")
	}
	d := newDesktopTest(t)
	refused := error(adminNeeded)
	d.sys.routeError.Store(&refused)
	d.begin()
	d.send(d.p)
	d.want("connecting")
	d.want("error", "Administrator")
	d.helpers(0)
	d.sys.clean()
	d.ignores(restarted(d.p))
	d.sys.routeError.Store(nil)
	d.send("r")
	d.want("searching")
	d.back()
	d.prompts(2)
	d.finish()
}

func TestDesktopNamesTheReason(t *testing.T) {
	conflict := error(net.ErrClosed)
	for name, tc := range map[string]struct {
		change func(*desktopTest)
		undo   func(*desktopTest)
		want   string
	}{
		"silent phone": {func(d *desktopTest) {
			d.sys.answer.Store(int64(invalidProof))
			for range missLimit - 1 {
				d.helperTick()
			}
		}, nil, "Lost contact with the phone"},
		"approval ended": {func(d *desktopTest) { d.sys.answer.Store(int64(refusedProof)) }, nil, "Allow this laptop"},
		"route conflict": {func(d *desktopTest) {
			d.lose()
			d.sys.routeError.Store(&conflict)
			d.advance(retryMost)
			d.send(d.p)
			d.want("connecting")
		}, func(d *desktopTest) { d.sys.routeError.Store(nil) }, "VPN"},
	} {
		t.Run(name, func(t *testing.T) {
			d := newDesktopTest(t)
			d.up()
			tc.change(d)
			if tc.undo == nil {
				d.helperTick()
			}
			d.want("disconnected", tc.want)
			d.sys.answer.Store(int64(approvalProof))
			if tc.undo != nil {
				tc.undo(d)
			}
			d.back()
			d.prompts(1)
			d.finish()
		})
	}
}

func TestDesktopBacksOff(t *testing.T) {
	d := newDesktopTest(t)
	d.offline.Store(true)
	d.begin()
	d.send(d.p)
	d.want("disconnected")
	attempts := int32(1)
	for _, wait := range []time.Duration{1, 2, 4, 8, 16, 30, 30} {
		d.advance(wait*time.Second - time.Millisecond)
		d.send(d.p)
		d.quiet() // The same reason is shown once.
		if d.registered.Load() != attempts {
			t.Fatalf("tried again before %d s", wait)
		}
		d.advance(time.Millisecond)
		d.send(d.p)
		d.settled()
		if attempts++; d.registered.Load() != attempts {
			t.Fatalf("not tried again after %d s", wait)
		}
	}
	d.offline.Store(false)
	d.back()
	// A tunnel that lasted starts over with the shortest wait.
	d.advance(retryMost)
	d.lose()
	d.advance(retryFirst)
	d.send(d.p)
	d.want("connecting")
	d.want("tunnel")
	d.prompts(1)
	d.finish()
}

func TestDesktopStopsWhenThePhoneBlocksIt(t *testing.T) {
	d := newDesktopTest(t)
	d.up()
	d.sys.answer.Store(int64(refusedProof))
	d.helperTick()
	d.want("disconnected")
	d.phoneSays(false, errMacDenied)
	d.advance(retryMost)
	d.send(d.p)
	d.want("error", "blocked this computer")
	d.ignores(d.p)
	d.ignores(restarted(d.p))
	d.phoneSays(true, nil)
	d.sys.answer.Store(int64(approvalProof))
	d.send("r")
	d.want("searching")
	d.back()
	d.prompts(1)
	d.finish()
}

func TestDesktopStopsWhenTheHelperEnds(t *testing.T) {
	for _, state := range []string{"up", "waiting"} {
		t.Run(state, func(t *testing.T) {
			d := newDesktopTest(t)
			d.up()
			if state == "waiting" {
				d.lose()
			}
			(*d.sys.kill.Load())()
			d.want("error", "helper")
			d.helpers(0)
			d.sys.clean()
			d.ignores(d.p)
			d.ignores(restarted(d.p))
			d.prompts(1)
			d.send("r")
			d.want("searching")
			d.back()
			d.prompts(2)
			d.finish()
		})
	}
}

// Without "stopped" nobody knows what is left on the system.
func TestDesktopStopsWhenTheHelperCrashes(t *testing.T) {
	d := newDesktopTest(t)
	crash := make(chan struct{})
	d.helper = func(port, hash string) error {
		c, err := net.DialTimeout("tcp4", "127.0.0.1:"+port, 2*time.Second)
		if err != nil {
			return err
		}
		defer c.Close()
		fmt.Fprintln(c, hash)
		if _, err := bufio.NewReader(c).ReadSlice('\n'); err != nil {
			return err
		}
		fmt.Fprintln(c, "ready")
		fmt.Fprintln(c, linkStatsPrefix+sampleStats)
		<-crash
		return nil
	}
	d.up()
	close(crash)
	d.want("error", "Could not confirm that network settings were restored")
	d.ignores(d.p)
	d.helper = nil
	d.send("r")
	d.want("searching")
	d.back()
	d.prompts(2)
	d.finish()
}

func TestDesktopStopsWhenCleanupFails(t *testing.T) {
	failed := errors.New("private detail")
	t.Run("lost", func(t *testing.T) {
		d := newDesktopTest(t)
		d.up()
		d.sys.restoreError.Store(&failed)
		d.sys.answer.Store(int64(refusedProof))
		d.helperTick()
		d.want("error", "Could not confirm that network settings were restored")
		d.sys.restoreError.Store(nil)
		d.sys.answer.Store(int64(approvalProof))
		d.ignores(d.p)
		d.prompts(1)
		d.send("r")
		d.want("searching")
		d.back()
		d.prompts(2)
		d.finish()
	})
	for _, how := range []string{"q", "stdin", "signal"} {
		t.Run(how, func(t *testing.T) {
			d := newDesktopTest(t)
			d.up()
			d.sys.restoreError.Store(&failed)
			switch how {
			case "q":
				d.send("q")
			case "stdin":
				close(d.in)
			case "signal":
				d.cancel()
			}
			d.exits("Could not confirm that network settings were restored")
		})
	}
}

func TestDesktopRetryKeepsTheHelper(t *testing.T) {
	d := newDesktopTest(t)
	d.up()
	d.send("r")
	d.want("disconnected")
	d.want("searching")
	d.sys.clean()
	d.helpers(1)
	d.send(d.p) // Now, without waiting.
	d.want("connecting")
	d.want("tunnel")
	d.lose()
	d.send("r")
	d.want("searching")
	d.send(d.p)
	d.want("connecting")
	d.want("tunnel")
	d.prompts(1)
	d.finish()
}

func TestDesktopExitEndsTheHelper(t *testing.T) {
	for _, state := range []string{"up", "waiting"} {
		for _, how := range []string{"q", "stdin", "signal"} {
			t.Run(state+" "+how, func(t *testing.T) {
				d := newDesktopTest(t)
				d.up()
				if state == "waiting" {
					d.lose()
				}
				switch how {
				case "q":
					d.send("q")
				case "stdin":
					close(d.in)
				case "signal":
					d.cancel()
				}
				d.exits("")
				d.sys.clean()
				if state == "up" {
					d.want("disconnected")
				}
				d.quiet()
			})
		}
	}
}

func TestDesktopAsksAgainForAnotherPhone(t *testing.T) {
	for _, state := range []string{"up", "waiting"} {
		t.Run(state, func(t *testing.T) {
			d := newDesktopTest(t)
			d.up()
			other := d.p
			other.pin = strings.Repeat("C", 64)
			d.send(other)
			d.quiet()
			if state == "waiting" {
				d.lose()
				d.ignores(other)
			}
			d.send("pair")
			if state == "up" {
				d.want("disconnected")
			}
			d.want("pairing")
			d.helpers(0)
			d.sys.clean()
			d.send(other.pin[:12])
			d.want("searching")
			d.p = other
			d.back()
			d.prompts(2)
			d.pin(other.pin)
			d.finish()
		})
	}
}

// After sleep the wall clock is hours ahead of every reply and row.
func TestDesktopSurvivesSleep(t *testing.T) {
	d := newDesktopTest(t)
	d.up()
	for range 3 {
		d.send(time.Now().Round(0).Add(8 * time.Hour))
	}
	d.send(d.p)
	d.checked()
	d.quiet()
	if d.sys.opened.Load() != 1 || d.sys.routes.Load() != 1 {
		t.Fatal("sleep ended a good tunnel")
	}
	// Wi-Fi is not back yet.
	links := d.sys.links.Load()
	d.sys.links.Store(&linkTable{})
	d.send(time.Now().Round(0).Add(8 * time.Hour))
	d.quiet()
	d.helperTick()
	d.want("disconnected", "phone")
	d.sys.links.Store(links)
	d.back()
	d.prompts(1)
	d.finish()
}

// A helper that waits needs a signed approval for each tunnel, and it takes
// the default route as a preference.
func TestDesktopHelperForOneTunnel(t *testing.T) {
	for _, mode := range []string{"phone without signed approval", "required default route"} {
		t.Run(mode, func(t *testing.T) {
			d := newDesktopTest(t)
			if mode == "required default route" {
				macPrimaryRequested = true
				defer func() { macPrimaryRequested = false }()
			} else {
				d.check.Store(int64(identityProof))
			}
			d.up()
			if d.link.Load() != nil {
				t.Fatal("kept the helper")
			}
			d.sys.answer.Store(int64(invalidProof))
			d.helperTick()
			d.want("error")
			d.helpers(0)
			d.sys.clean()
			d.sys.answer.Store(int64(approvalProof))
			d.send(d.p)
			d.quiet()
			d.send("r")
			d.want("disconnected")
			d.want("searching")
			d.back()
			d.prompts(2)
			d.finish()
		})
	}
}

// The approval check can lose its answer while discovery still works.
func TestDesktopTriesAgainAfterAnUnansweredApproval(t *testing.T) {
	for name, tc := range map[string]struct {
		status int // 0 closes the connection without an answer
		state  string
		detail string
	}{
		"no answer":   {0, "", ""}, // The reason that is shown already.
		"old grant":   {http.StatusConflict, "error", "block it and unblock it"},
		"data limit":  {http.StatusInsufficientStorage, "error", "data limit"},
		"unavailable": {http.StatusServiceUnavailable, "error", "Restart sharing"},
		"old app":     {http.StatusNotFound, "error", "Update zRelay"},
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if tc.status == 0 {
					panic(http.ErrAbortHandler)
				}
				w.WriteHeader(tc.status)
			}))
			defer server.Close()
			d := newDesktopTest(t)
			d.up()
			d.lose()
			local := phone{host: "127.0.0.1", port: server.Listener.Addr().(*net.TCPAddr).Port, session: d.p.session,
				pin: d.p.pin, full: true, link: linkID{address: "127.0.0.1"}}
			key, _, err := macIdentity(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			ask := func(phone) (bool, error) {
				return exchangeDeviceApproval(context.Background(), local, key, func() bool { return true }, true)
			}
			d.answers.Store(&ask)
			d.advance(retryMost)
			d.send(d.p)
			if tc.state == "" {
				d.settled()
				d.quiet()
			} else {
				d.want(tc.state, tc.detail)
			}
			d.advance(retryMost)
			d.send(d.p)
			d.quiet()
			if d.approvals.Load() != 3 {
				t.Fatal("not tried again by itself")
			}
			d.phoneSays(true, nil)
			d.back()
			d.prompts(1)
			d.finish()
		})
	}
}

func TestDesktopRecoversAfterSharingRestarts(t *testing.T) {
	d := newDesktopTest(t)
	d.up()
	d.phoneSays(false, nil)
	next := restarted(d.p)
	d.sys.session.Store(next.session)
	d.send(next) // The helper decides when the old session is over.
	d.quiet()
	for range missLimit {
		d.helperTick()
	}
	d.want("disconnected")
	d.p = next
	d.send(next)
	d.want("approval", next.link.address)
	d.advance(time.Second)
	d.send(next)
	d.quiet()
	if d.sys.opened.Load() != 1 {
		t.Fatal("resumed before the phone allowed the new session")
	}
	d.phoneSays(true, nil)
	d.back()
	d.prompts(1)
	d.finish()
}

func TestDesktopNoticesASilentHelper(t *testing.T) {
	d := newDesktopTest(t)
	d.up()
	seconds := int(helperSilence / time.Second)
	for i := range 2 {
		for range seconds - 1 {
			d.send(time.Now())
		}
		d.helperTick()
		d.rows(uint64(i) + 2)
	}
	d.quiet()
	for range seconds + 1 {
		d.send(time.Now())
	}
	d.want("disconnected", "helper")
	d.settled()
	d.sys.clean()
	d.back()
	d.prompts(1)
	d.finish()
}

func TestDesktopPrompt(t *testing.T) {
	for _, mode := range []string{"refused", "refused while waiting", "answered between attempts", "answered later", "retry", "quit"} {
		t.Run(mode, func(t *testing.T) {
			d := newDesktopTest(t)
			answer := make(chan error, 1)
			d.prompt = func() error { return <-answer }
			d.begin()
			d.send(d.p)
			d.want("connecting")
			switch mode {
			case "refused":
				answer <- adminNeeded
				d.want("error", "Administrator")
			case "retry":
				d.send("r")
				d.want("disconnected")
				d.want("searching")
				d.send(d.p)
				d.want("connecting")
				answer <- nil
				d.want("tunnel")
				d.lose()
				d.back()
			case "quit":
				d.send("q")
				d.want("disconnected")
			default:
				// The link is lost while the prompt is open.
				d.send(time.Now().Add(systemTimeout + time.Second))
				d.want("disconnected", "phone")
			}
			switch mode {
			case "refused while waiting":
				answer <- adminNeeded
				d.want("error", "Administrator")
			case "answered between attempts":
				answer <- nil
				d.helpers(1)
				for end := time.Now().Add(5 * time.Second); !d.link.Load().waiting(); time.Sleep(time.Millisecond) {
					if time.Now().After(end) {
						t.Fatal("tunnel runs while none is shown")
					}
				}
				d.sys.clean()
				d.quiet()
				d.back()
			case "answered later":
				// Sharing restarted in the meantime.
				d.p = restarted(d.p)
				d.sys.session.Store(d.p.session)
				d.advance(retryMost)
				d.send(d.p)
				d.want("connecting")
				answer <- nil
				d.want("tunnel", d.p.host)
			}
			d.prompts(1)
			if strings.HasPrefix(mode, "refused") {
				d.ignores(d.p)
				d.ignores(restarted(d.p))
				d.prompts(1)
				answer <- nil
				d.send("r")
				d.want("searching")
				d.back()
				d.prompts(2)
			}
			if mode == "quit" {
				d.exits("")
				answer <- adminNeeded
				return
			}
			d.finish()
		})
	}
}

// The terminal has no status lines and asks for no link statistics.
func TestDesktopTerminalRecovers(t *testing.T) {
	d := newDesktopTest(t)
	d.m.ui = nil
	d.begin()
	routes := func(n int32) {
		t.Helper()
		for end := time.Now().Add(5 * time.Second); d.sys.routes.Load() != n; time.Sleep(time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("%d route sets, wanted %d", d.sys.routes.Load(), n)
			}
		}
	}
	d.send(d.p)
	routes(1)
	for range 2 * int(helperSilence/time.Second) {
		d.send(time.Now())
	}
	routes(1)
	d.sys.answer.Store(int64(invalidProof))
	for range missLimit {
		d.helperTick()
	}
	routes(0)
	d.sys.answer.Store(int64(approvalProof))
	d.settled()
	d.advance(retryMost)
	d.send(d.p)
	routes(1)
	d.prompts(1)
	d.send("q")
	d.exits("")
	d.sys.clean()
}

func TestDesktopReasonsNameNoMac(t *testing.T) {
	previous := language
	defer func() { language = previous }()
	reasons := []error{errPhoneSilent, errHelperSilent, errHelperStopped, errMenuRollback, adminNeeded, fullUnavailable}
	for _, code := range []string{"admin", "approval", "link", "rollback", "dns", "adapter", "routes"} {
		detail := menuFailureDetail("failure "+code, nil)
		if detail == nil {
			t.Fatal("no text for", code)
		}
		reasons = append(reasons, detail)
	}
	for _, language = range []string{"en", "ko"} {
		for _, reason := range reasons {
			text := connectReason(reason).Error()
			for _, word := range []string{"Mac", "mac", "Retry connection", "연결 다시 시도", "휴대전화"} {
				if text == "" || strings.Contains(text, word) {
					t.Errorf("%q names %q", text, word)
				}
			}
		}
	}
}
