package main

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"sync"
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
	refused atomic.Bool  // the phone does not confirm the approval before the prompt
	last    atomic.Value // state shown before the current one
	seen    atomic.Bool  // a tunnel was shown
}

func newDesktopTest(t *testing.T) *desktopTest {
	d := &desktopTest{menuTest: newMenuTest(t, verifiedTestPeer().pin), prompt: func() error { return nil }}
	d.m.routers = nil
	d.phoneSays(true, nil)
	d.check.Store(int64(approvalProof))
	d.last.Store("")
	ui := d.m.ui
	d.m.ui = func(state, detail string) {
		if state == "tunnel" {
			d.seen.Store(true)
		}
		// The last row of an earlier tunnel can still be on its way.
		if state != "linkstats" {
			d.last.Store(state)
		} else if !d.seen.Load() {
			t.Error("link statistics before the tunnel was shown")
		}
		if strings.Contains(detail, "Mac") || strings.Contains(detail, "mac") {
			t.Errorf("%s names a Mac: %s", state, detail)
		}
		ui(state, detail)
	}
	t.Cleanup(func() {
		if d.last.Load() == "connecting" {
			t.Error("the window was left at connecting")
		}
	})
	return d
}

func (d *desktopTest) phoneSays(allowed bool, err error) {
	f := func(phone) (bool, error) { return allowed, err }
	d.answers.Store(&f)
}

func (d *desktopTest) elevate(ctx context.Context, p phone, events helperEvents) (func() error, error) {
	if d.refused.Load() {
		return nil, registrationError{fullUnavailable}
	}
	d.launches.Add(1)
	d.link.Store(nil)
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
		if !p.full {
			return func() error { return nil }, nil
		}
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
	d.start()
}

// start connects while no reason is on screen, or with a new prompt.
func (d *desktopTest) start() {
	d.t.Helper()
	d.returns("connecting", "tunnel")
}

// back resumes with the same helper. The reason stays until the tunnel is up.
func (d *desktopTest) back() {
	d.t.Helper()
	d.returns("tunnel")
}

func (d *desktopTest) returns(states ...string) {
	d.t.Helper()
	link, rows := d.link.Load(), uint64(0)
	if link != nil {
		rows = link.reports.Load()
	}
	d.settled() // The wait counts from the end of the last attempt.
	d.advance(retryMost)
	d.send(d.p)
	for _, state := range states {
		d.want(state, d.p.host)
	}
	// Take the first row of this tunnel, so that checked counts its own.
	if now := d.link.Load(); now == nil {
		return // A helper for one tunnel.
	} else if now != link {
		d.rows(1)
	} else {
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
	d.start()
	d.prompts(2)
	d.finish()
}

func TestDesktopNamesTheReason(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(*desktopTest)
		want   string
	}{
		"silent phone": {func(d *desktopTest) {
			d.sys.answer.Store(int64(invalidProof))
			for range missLimit - 1 {
				d.helperTick()
			}
		}, "Lost contact with the phone"},
		"approval ended": {func(d *desktopTest) { d.sys.answer.Store(int64(refusedProof)) }, "Allow this laptop"},
	} {
		t.Run(name, func(t *testing.T) {
			d := newDesktopTest(t)
			d.up()
			tc.change(d)
			d.helperTick()
			d.want("disconnected", tc.want)
			d.sys.answer.Store(int64(approvalProof))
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
	d.start()
	d.settled() // The tunnel counts from here.
	// A tunnel that lasted starts over with the shortest wait.
	d.advance(retryMost)
	d.lose()
	d.advance(retryFirst)
	d.send(d.p)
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
	d.start()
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
			d.start()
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
	d.start()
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
		d.start()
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
			d.start()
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
// the default route as a preference. The other one needs a new prompt.
func TestDesktopHelperForOneTunnel(t *testing.T) {
	failed, conflict := errors.New("private detail"), error(os.ErrExist)
	for _, primary := range []bool{false, true} {
		for name, tc := range map[string]struct {
			end  func(*desktopTest)
			want string
		}{
			"silent phone": {func(d *desktopTest) {
				d.sys.answer.Store(int64(invalidProof))
				d.helperTick()
			}, "Lost contact with the phone. Check Wi-Fi"},
			"approval ended": {func(d *desktopTest) {
				d.sys.answer.Store(int64(refusedProof))
				d.helperTick()
			}, "approval ended"},
			"link gone": {func(d *desktopTest) {
				d.sys.links.Store(&linkTable{})
				d.helperTick()
			}, "Lost contact with the phone. Check Wi-Fi"},
			"link gone first noticed here": {func(d *desktopTest) {
				d.sys.links.Store(&linkTable{})
				d.send(time.Now())
			}, "Lost contact with the phone. Check Wi-Fi"},
			"no reply":        {func(d *desktopTest) { d.send(time.Now().Add(systemTimeout + time.Second)) }, "Lost contact with the phone. Check Wi-Fi"},
			"another session": {func(d *desktopTest) { d.send(restarted(d.p)) }, "new sharing session"},
			"helper ended":    {func(d *desktopTest) { (*d.sys.kill.Load())() }, "helper stopped"},
			"cleanup failed": {func(d *desktopTest) {
				d.sys.restoreError.Store(&failed)
				d.sys.answer.Store(int64(refusedProof))
				d.helperTick()
			}, "Could not confirm that network settings were restored"},
			"route conflict":          {nil, "VPN"},
			"default route went away": {func(d *desktopTest) { d.sys.owner.Store(0); d.helperTick() }, "VPN"},
		} {
			if name == "default route went away" && !primary {
				continue
			}
			t.Run(fmt.Sprintf("%s, primary %t", name, primary), func(t *testing.T) {
				d := newDesktopTest(t)
				macPrimaryRequested = primary
				defer func() { macPrimaryRequested = false }()
				if !primary {
					d.check.Store(int64(identityProof))
				}
				output := captureStdout(t)
				links := d.sys.links.Load()
				if tc.end == nil {
					d.sys.routeError.Store(&conflict)
					d.begin()
					d.send(d.p)
					d.want("connecting")
				} else {
					d.up()
					if d.link.Load() != nil {
						t.Fatal("kept the helper")
					}
					d.send(d.p)
					tc.end(d)
				}
				d.want("error", tc.want)
				d.helpers(0)
				d.sys.clean()
				d.sys.answer.Store(int64(approvalProof))
				d.sys.links.Store(links)
				d.sys.restoreError.Store(nil)
				d.sys.routeError.Store(nil)
				d.quiet()
				d.ignores(d.p)
				d.p = restarted(d.p)
				d.sys.session.Store(d.p.session)
				d.ignores(d.p)
				d.prompts(1)
				d.send("r")
				d.want("searching")
				d.start()
				d.prompts(2)
				d.finish()
				if text := output(); strings.Contains(text, "Proxy stopped") || !strings.Contains(text, tc.want) {
					t.Errorf("the terminal shows %q", text)
				}
			})
		}
	}
}

func TestDesktopHelperForOneTunnelDoesNotAnswer(t *testing.T) {
	d := newDesktopTest(t)
	d.check.Store(int64(identityProof))
	d.helper = scripted(func(line string) []string {
		if line == "" {
			return []string{"stopped"}
		}
		return nil
	})
	d.begin()
	d.send(d.p)
	d.want("connecting")
	for end := time.Now().Add(5 * time.Second); !d.m.tunnels.allowed.Load(); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("not authorized")
		}
	}
	for range int(helperSilence/time.Second) + 1 {
		d.send(time.Now())
	}
	d.want("error", "helper stopped")
	d.helpers(0)
	d.ignores(d.p)
	d.prompts(1)
	d.finish()
}

// The phone can stop to sign its approval while a helper waits.
func TestDesktopNeverReplacesAHelperByItself(t *testing.T) {
	d := newDesktopTest(t)
	d.up()
	d.lose()
	d.check.Store(int64(identityProof))
	d.advance(retryMost)
	d.send(d.p)
	d.want("error", "helper stopped")
	d.helpers(0)
	d.ignores(d.p)
	d.prompts(1)
	d.send("r")
	d.want("searching")
	d.start()
	d.prompts(2)
	d.finish()
}

// captureStdout returns what the terminal shows until its result is called.
// All goroutines that print must have ended by then.
func captureStdout(t *testing.T) func() string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old, text := os.Stdout, make(chan string, 1)
	os.Stdout = w
	go func() { b, _ := io.ReadAll(r); text <- string(b) }()
	end := sync.OnceValue(func() string {
		os.Stdout = old
		w.Close()
		defer r.Close()
		return <-text
	})
	t.Cleanup(func() { end() })
	return end
}

// scripted replaces the production helper. answer gets each control line, the
// launch request as "launch" and the end of the connection as "".
func scripted(answer func(line string) []string) func(port, hash string) error {
	return func(port, hash string) error {
		c, err := net.DialTimeout("tcp4", "127.0.0.1:"+port, 2*time.Second)
		if err != nil {
			return err
		}
		defer c.Close()
		fmt.Fprintln(c, hash)
		in, launched := bufio.NewScanner(c), false
		for more := true; more; launched = true {
			line := ""
			if more = in.Scan(); more && launched {
				line = in.Text()
			} else if more {
				line = "launch"
			}
			for _, text := range answer(line) {
				fmt.Fprintln(c, text)
			}
		}
		return nil
	}
}

// Routes, DNS and the adapter are repaired on this laptop. The phone and the
// link are not at fault, and nobody has to click.
func TestDesktopNamesLocalFaults(t *testing.T) {
	for code, want := range map[string]string{"routes": "VPN", "dns": "DNS", "adapter": "network adapter"} {
		t.Run(code, func(t *testing.T) {
			d := newDesktopTest(t)
			var fixed atomic.Bool
			var requests atomic.Int32
			d.helper = scripted(func(line string) []string {
				switch {
				case line == "":
					return []string{"stopped"}
				case line == "pause":
					return []string{"lost"}
				}
				requests.Add(1)
				if fixed.Load() {
					return []string{"ready", linkStatsPrefix + sampleStats}
				}
				return []string{"failure " + code, "lost"}
			})
			d.begin()
			d.send(d.p)
			d.want("connecting")
			d.want("error", want)
			for n := range int32(3) {
				d.settled()
				d.advance(retryMost)
				d.send(d.p)
				d.quiet() // The same reason is shown once.
				if requests.Load() != n+2 {
					t.Fatal("not tried again by itself")
				}
			}
			fixed.Store(true)
			d.settled()
			d.back()
			d.prompts(1)
			d.finish()
		})
	}
	t.Run("production helper", func(t *testing.T) {
		d := newDesktopTest(t)
		conflict := error(os.ErrExist)
		d.up()
		d.lose()
		d.sys.routeError.Store(&conflict)
		d.advance(retryMost)
		d.send(d.p)
		d.want("error", "VPN")
		d.settled()
		// The phone goes away before the user has closed the VPN.
		d.offline.Store(true)
		d.advance(retryMost)
		d.send(d.p)
		d.want("disconnected", "phone")
		d.offline.Store(false)
		d.advance(retryMost)
		d.send(d.p)
		d.want("error", "VPN")
		d.settled()
		d.sys.routeError.Store(nil)
		d.back()
		d.prompts(1)
		d.finish()
	})
	t.Run("link gone later", func(t *testing.T) {
		d := newDesktopTest(t)
		conflict := error(os.ErrExist)
		links := d.sys.links.Load()
		d.sys.routeError.Store(&conflict)
		d.begin()
		d.send(d.p)
		d.want("connecting")
		d.want("error", "VPN")
		d.sys.blinks.Store(1)
		d.send(time.Now()) // One failed system call.
		d.quiet()
		d.sys.links.Store(&linkTable{})
		d.send(time.Now())
		d.want("disconnected", "Lost contact with the phone")
		d.send(time.Now())
		d.quiet()
		d.sys.links.Store(links)
		d.advance(retryMost)
		d.send(d.p)
		d.want("error", "VPN")
		d.settled()
		d.sys.routeError.Store(nil)
		d.back()
		d.sys.links.Store(&linkTable{})
		d.send(time.Now()) // The helper judges the link of a tunnel that is up.
		d.quiet()
		d.sys.links.Store(links)
		d.prompts(1)
		d.finish()
	})
}

// authorized waits until the administrator's answer has reached Connect.
func (d *desktopTest) authorized() {
	d.t.Helper()
	for end := time.Now().Add(5 * time.Second); d.link.Load() == nil; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			d.t.Fatal("not authorized")
		}
	}
}

// Everything fails while Wi-Fi goes away. The reason is the link.
func TestDesktopNamesTheLostLink(t *testing.T) {
	for _, during := range []string{"routes", "request"} {
		t.Run(during, func(t *testing.T) {
			d := newDesktopTest(t)
			links := d.sys.links.Load()
			var away atomic.Bool
			d.helper = func(port, hash string) error {
				host := d.sys.host()
				routes, known := host.routes, host.links
				host.routes = func(target routeDevice, p phone) (func() error, error) {
					if away.Load() && during == "routes" {
						d.sys.links.Store(&linkTable{})
						return nil, os.ErrExist
					}
					return routes(target, p)
				}
				host.links = func() linkTable {
					if away.Load() && during == "request" {
						d.sys.links.Store(&linkTable{})
					}
					return known()
				}
				return d.sys.runHelper(host, port, hash)
			}
			d.up()
			d.sys.answer.Store(int64(refusedProof))
			d.helperTick()
			d.want("disconnected", "approval ended")
			d.sys.answer.Store(int64(approvalProof))
			away.Store(true)
			d.advance(retryMost)
			d.send(d.p)
			d.want("disconnected", "Lost contact with the phone")
			away.Store(false)
			d.sys.links.Store(links)
			d.settled()
			d.back()
			d.prompts(1)
			d.finish()
		})
	}
}

func TestDesktopConnectingIsFollowed(t *testing.T) {
	t.Run("approval not confirmed", func(t *testing.T) {
		d := newDesktopTest(t)
		d.refused.Store(true)
		d.begin()
		d.send(d.p)
		d.want("connecting")
		d.want("disconnected", "approved phone")
		for n := range int32(3) {
			d.advance(retryMost)
			d.send(d.p)
			d.quiet() // No prompt opens, and the reason is on screen.
			if d.registered.Load() != n+2 {
				t.Fatal("not tried again by itself")
			}
			d.settled()
		}
		d.prompts(0)
		d.refused.Store(false)
		d.start()
		d.prompts(1)
		d.finish()
	})
	t.Run("link gone during the request", func(t *testing.T) {
		d := newDesktopTest(t)
		links := d.sys.links.Load()
		away := func(phone) (bool, error) { d.sys.links.Store(&linkTable{}); return true, nil }
		d.answers.Store(&away)
		answer := make(chan error, 1)
		d.prompt = func() error { return <-answer }
		d.begin()
		d.send(d.p)
		d.want("connecting")
		d.want("disconnected", "Lost contact with the phone")
		d.phoneSays(true, nil)
		d.sys.links.Store(links)
		d.settled()
		d.advance(retryMost)
		d.send(d.p)
		d.want("connecting") // The prompt is still open.
		answer <- nil
		d.want("tunnel")
		d.prompts(1)
		d.finish()
	})
	for _, first := range []bool{true, false} {
		t.Run(fmt.Sprintf("no answer to a request, first %t", first), func(t *testing.T) {
			d := newDesktopTest(t)
			var deaf atomic.Bool
			answer := make(chan error, 1)
			d.prompt = func() error { return <-answer }
			d.helper = scripted(func(line string) []string {
				switch {
				case line == "":
					return []string{"stopped"}
				case line == "pause":
					return []string{"lost"}
				case deaf.Load():
					return nil
				}
				return []string{"ready", linkStatsPrefix + sampleStats}
			})
			seconds := func(n int) {
				t.Helper()
				for range n {
					d.send(time.Now())
				}
			}
			deaf.Store(first)
			d.begin()
			d.send(d.p)
			d.want("connecting")
			seconds(2 * int(helperSilence/time.Second))
			d.quiet() // The administrator has time to answer.
			answer <- nil
			if first {
				d.authorized()
			} else {
				d.want("tunnel")
				d.send("r")
				d.want("disconnected")
				d.want("searching")
				deaf.Store(true)
				d.send(d.p)
				d.want("connecting")
			}
			seconds(int(helperSilence / time.Second))
			d.quiet()
			seconds(1)
			d.want("disconnected", "helper is not responding")
			d.settled()
			deaf.Store(false)
			d.back()
			d.prompts(1)
			d.finish()
		})
	}
}

// Nobody knows what a helper left behind that does not answer in time.
func TestDesktopStopsWhenCleanupIsNotConfirmed(t *testing.T) {
	previous := cleanupTimeout
	defer func() { cleanupTimeout = previous }()
	const unconfirmed = "Could not confirm that network settings were restored"
	deaf := func(line string) []string {
		if line == "" || line == "pause" {
			return nil
		}
		return []string{"ready", linkStatsPrefix + sampleStats}
	}
	for _, how := range []string{"silent helper", "r", "pair", "another session", "resumed attempt", "prompt of another session", "q", "signal"} {
		t.Run(how, func(t *testing.T) {
			cleanupTimeout = 50 * time.Millisecond
			d := newDesktopTest(t)
			answer := make(chan error, 2)
			answer <- nil
			d.prompt = func() error { return <-answer }
			d.helper = scripted(deaf)
			// waits loses the link while the prompt is open.
			waits := func() {
				t.Helper()
				<-answer
				d.begin()
				d.send(d.p)
				d.want("connecting")
				d.send(time.Now().Add(systemTimeout + time.Second))
				d.want("disconnected", "phone")
			}
			switch how {
			case "silent helper":
				d.up()
				for range int(helperSilence/time.Second) + 1 {
					d.send(time.Now())
				}
				d.want("disconnected", "not responding")
			case "r", "pair", "q":
				d.up()
				d.send(how)
			case "another session":
				d.helper = scripted(func(string) []string { return nil })
				d.begin()
				d.send(d.p)
				d.want("connecting")
				d.authorized()
				d.p = restarted(d.p)
				d.send(d.p)
				d.want("disconnected", "new sharing session")
			case "resumed attempt":
				waits()
				answer <- nil
				d.authorized()
				d.advance(retryMost)
				d.send(d.p)
			case "prompt of another session":
				waits()
				d.p = restarted(d.p)
				d.advance(retryMost)
				d.send(d.p)
				d.want("connecting")
				answer <- nil
			case "signal":
				d.up()
				d.cancel()
			}
			if how == "q" || how == "signal" {
				d.exits(unconfirmed)
				return
			}
			for end := time.Now().Add(5 * time.Second); len(d.events) == 0 && time.Now().Before(end); time.Sleep(time.Millisecond) {
				if len(d.done) != 0 {
					t.Fatal("Connect quit with ", <-d.done)
				}
			}
			d.want("error", unconfirmed)
			cleanupTimeout = previous // The next helper is the production one.
			d.helpers(0)
			d.ignores(d.p)
			d.ignores(restarted(d.p))
			d.prompts(1)
			d.pin(d.p.pin)
			d.helper = nil
			d.sys.session.Store(d.p.session)
			answer <- nil
			d.send("r")
			d.want("searching")
			d.start()
			d.prompts(2)
			d.finish()
		})
	}
}

// Nothing of All apps is on screen when the helper ends, and nobody has asked
// for another prompt when All apps is due.
func TestDesktopHelperEndsDuringABrowserSession(t *testing.T) {
	d := newDesktopTest(t)
	d.up()
	d.send("r")
	d.want("disconnected")
	d.want("searching")
	browser := restarted(d.p)
	browser.full = false
	d.send(browser)
	d.want("connecting")
	d.want("browser")
	d.helpers(1)
	(*d.sys.kill.Load())()
	d.helpers(0)
	d.quiet()
	d.p = restarted(browser)
	d.p.full, d.p.session = true, strings.Repeat("c", 32)
	d.sys.session.Store(d.p.session)
	d.send(d.p)
	d.want("disconnected")
	d.want("error", "helper stopped")
	d.ignores(d.p)
	d.prompts(1)
	d.send("r")
	d.want("searching")
	d.start()
	d.prompts(2)
	d.finish()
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
	d.start()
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
	for _, mode := range []string{"refused", "refused while waiting", "answered between attempts", "answered later", "another session", "retry", "quit"} {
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
			case "another session":
				d.p = restarted(d.p)
				d.sys.session.Store(d.p.session)
				d.send(d.p)
				d.want("disconnected", "new sharing session")
				d.want("connecting") // The prompt is still open.
				answer <- nil
				d.want("tunnel", d.p.host)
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
				d.start()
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

// lapse loses the tunnel and resumes it. No status line tells when the loss
// has arrived, so the phone answers until the tunnel is back.
func (d *desktopTest) lapse() {
	d.t.Helper()
	d.sys.answer.Store(int64(invalidProof))
	for range missLimit {
		d.helperTick()
	}
	d.routes(0)
	d.sys.answer.Store(int64(approvalProof))
	for end := time.Now().Add(5 * time.Second); d.sys.routes.Load() == 0; d.settled() {
		if time.Now().After(end) {
			d.t.Fatal("no tunnel")
		}
		d.advance(retryMost)
		d.send(d.p)
	}
	d.routes(1)
}

func (d *desktopTest) routes(n int32) {
	d.t.Helper()
	for end := time.Now().Add(5 * time.Second); d.sys.routes.Load() != n; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			d.t.Fatalf("%d route sets, wanted %d", d.sys.routes.Load(), n)
		}
	}
}

// The terminal has no status lines and asks for no link statistics.
func TestDesktopTerminalRecovers(t *testing.T) {
	d := newDesktopTest(t)
	d.m.ui = nil
	d.begin()
	d.send(d.p)
	d.routes(1)
	for end := time.Now().Add(5 * time.Second); d.m.tunnels.shown.Load() == nil; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("no tunnel")
		}
	}
	for range 2 * int(helperSilence/time.Second) {
		d.send(time.Now())
	}
	d.routes(1)
	d.lapse()
	d.prompts(1)
	d.send("q")
	d.exits("")
	d.sys.clean()
}

// The reason stays the last thing to read while attempts repeat.
func TestDesktopTerminalPrintsTheReasonOnce(t *testing.T) {
	d := newDesktopTest(t)
	d.m.ui = nil
	conflict := error(os.ErrExist)
	d.sys.routeError.Store(&conflict)
	output := captureStdout(t)
	d.begin()
	for n := range int32(4) {
		d.send(d.p)
		for end := time.Now().Add(5 * time.Second); d.sys.opened.Load() <= n; time.Sleep(time.Millisecond) {
			if time.Now().After(end) {
				t.Fatal("not tried again by itself")
			}
		}
		for end := time.Now().Add(5 * time.Second); !d.link.Load().waiting(); time.Sleep(time.Millisecond) {
			if time.Now().After(end) {
				t.Fatal("no answer from the helper")
			}
		}
		d.settled()
		d.advance(retryMost)
	}
	d.send("q")
	d.exits("")
	text := output()
	if n := strings.Count(text, errTunnelRoutes.Error()); n != 1 {
		t.Errorf("printed the reason %d times", n)
	}
	const quit = "All apps disconnected. Press r to reconnect.\n"
	if _, after, _ := strings.Cut(text, errTunnelRoutes.Error()+"\n"); after != quit {
		t.Errorf("printed after the reason: %q", after)
	}
}

// A terminal client can run in the background, where its input is closed.
func TestDesktopTerminalGoesOnWithoutInput(t *testing.T) {
	d := newDesktopTest(t)
	d.m.ui = nil
	d.begin()
	d.send(d.p)
	d.routes(1)
	close(d.in)
	d.settled()
	d.routes(1)
	d.lapse()
	d.prompts(1)
	d.cancel()
	d.exits("")
	d.sys.clean()
}

func TestDesktopReasonsNameNoMac(t *testing.T) {
	previous := language
	defer func() { language = previous }()
	reasons := []error{errPhoneSilent, errPhoneLost, errNewSession, errHelperSilent, errHelperStopped, errMenuRollback, errCleanup, adminNeeded, fullUnavailable}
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
			for _, word := range []string{"Mac", "mac", "Choose Retry", "다시 시도를 눌러", "휴대전화"} {
				if text == "" || strings.Contains(text, word) {
					t.Errorf("%q names %q", text, word)
				}
			}
		}
	}
}
