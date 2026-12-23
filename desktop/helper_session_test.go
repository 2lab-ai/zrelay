package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func (h *helperLab) request() resumeRequest {
	return resumeRequest{Phone: h.launch.Phone, Local: h.launch.Local, Session: h.launch.Session, Pin: h.launch.Pin, Nonce: h.launch.Nonce, Index: h.launch.Index}
}

func (h *helperLab) resume(v resumeRequest) {
	h.t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		h.t.Fatal(err)
	}
	h.write("resume " + string(b) + "\n")
}

func (h *helperLab) up() {
	h.t.Helper()
	h.want("ready")
	if v := h.row(); v.PhoneUs != 20000 {
		h.t.Fatal("wrong proof time", v.PhoneUs)
	}
	if h.routes.Load() != 1 || h.adapters.Load() != 1 {
		h.t.Fatal("ready without one adapter and its routes")
	}
}

func (h *helperLab) pause() {
	h.t.Helper()
	h.write("pause\n")
	h.want("lost")
	h.clean()
}

func TestHelperKeepsTunnelThroughMissedProofs(t *testing.T) {
	// A few slow seconds are survived. A phone that left is given up soon.
	if silent := (missLimit - 1) * 3 * time.Second; silent < 6*time.Second || silent > systemTimeout {
		t.Fatal("unreasonable limit", silent)
	}
	h := newHelperLab(t, nil)
	h.up()
	for range 2 {
		h.answer.Store(int64(invalidProof))
		for range missLimit - 1 {
			h.tick(3 * time.Second)
			if v := h.row(); v.PhoneUs != 0 {
				t.Fatal("reported a time for a missed proof")
			}
			if h.routes.Load() != 1 || h.opened.Load() != 1 {
				t.Fatal("missed proof touched the routes")
			}
		}
		// One reply in time clears the count.
		h.answer.Store(int64(approvalProof))
		h.tick(3 * time.Second)
		if v := h.row(); v.PhoneUs != 20000 {
			t.Fatal("recovered proof has no time")
		}
	}
	h.answer.Store(int64(invalidProof))
	for range missLimit - 1 {
		h.tick(3 * time.Second)
		h.row()
	}
	h.tick(3 * time.Second)
	h.want("failure link", "lost")
	h.clean()
	h.idle()
}

func TestHelperEndsTunnelAtOnce(t *testing.T) {
	for name, tc := range map[string]struct {
		reason string
		change func(*helperLab)
	}{
		"approval withdrawn":     {"failure approval", func(h *helperLab) { h.answer.Store(int64(refusedProof)) }},
		"signed but no approval": {"failure approval", func(h *helperLab) { h.answer.Store(int64(identityProof)) }},
		"local link gone":        {"failure link", func(h *helperLab) { h.links.Store(&linkTable{}) }},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHelperLab(t, nil)
			h.up()
			tc.change(h)
			h.tick(3 * time.Second)
			h.want(tc.reason, "lost")
			h.clean()
			h.idle()
		})
	}
}

// None of these may reach the phone, the adapter or a running tunnel.
var forgedRequests = map[string]func(*resumeRequest){
	"pin":           func(v *resumeRequest) { v.Pin = strings.Repeat("B", 64) },
	"pin case":      func(v *resumeRequest) { v.Pin = strings.ToLower(v.Pin) },
	"launch nonce":  func(v *resumeRequest) { v.Nonce = strings.Repeat("e", 32) },
	"no nonce":      func(v *resumeRequest) { v.Nonce = "" },
	"other link":    func(v *resumeRequest) { v.Index++ },
	"other address": func(v *resumeRequest) { v.Local = "192.168.169.76" },
	"off link":      func(v *resumeRequest) { v.Phone = "10.0.0.1:8877" },
	"public phone":  func(v *resumeRequest) { v.Phone = "1.1.1.1:8877" },
	"itself":        func(v *resumeRequest) { v.Phone = v.Local + ":8877" },
	"low port":      func(v *resumeRequest) { v.Phone = "192.168.169.17:53" },
	"session form":  func(v *resumeRequest) { v.Session = strings.Repeat("Z", 32) },
}

func TestHelperResumesOnlyTheAuthorizedPhone(t *testing.T) {
	h := newHelperLab(t, nil)
	h.up()
	h.pause()
	h.pauseIgnored()
	opened, proofs := h.opened.Load(), h.proofs.Load()
	for name, edit := range forgedRequests {
		v := h.request()
		edit(&v)
		h.resume(v)
		h.want("refused")
		if h.opened.Load() != opened || h.proofs.Load() != proofs {
			t.Fatal("acted on a forged request", name)
		}
	}
	// A well-formed session that the phone does not sign for.
	forged := h.request()
	forged.Session = strings.Repeat("b", 32)
	h.resume(forged)
	h.want("failure link", "lost")
	h.answer.Store(int64(identityProof))
	h.resume(h.request())
	h.want("failure approval", "lost")
	if h.opened.Load() != opened {
		t.Fatal("opened an adapter without a fresh approval")
	}
	h.clean()

	h.answer.Store(int64(approvalProof))
	next := h.request()
	next.Session = strings.Repeat("c", 32)
	h.session.Store(next.Session)
	h.resume(next)
	h.up()
	// A second request while connected replaces the tunnel.
	h.resume(next)
	h.want("lost")
	h.up()
	if h.opened.Load() != opened+2 {
		t.Fatal("unexpected number of tunnels")
	}
}

func (h *helperLab) pauseIgnored() {
	h.t.Helper()
	h.write("pause\n")
	h.idle()
}

func TestHelperStopsOnMalformedControlData(t *testing.T) {
	valid := func(h *helperLab) string {
		b, _ := json.Marshal(h.request())
		return string(b)
	}
	for name, line := range map[string]func(*helperLab) string{
		"empty line":      func(*helperLab) string { return "" },
		"unknown word":    func(*helperLab) string { return "/sbin/route delete default" },
		"bare resume":     func(*helperLab) string { return "resume" },
		"null":            func(*helperLab) string { return "resume null" },
		"not an object":   func(*helperLab) string { return "resume [1]" },
		"deep nesting":    func(*helperLab) string { return "resume " + strings.Repeat("[", 400) },
		"binary":          func(*helperLab) string { return "resume \x00\xff\xfe" },
		"extra field":     func(h *helperLab) string { return "resume " + strings.TrimSuffix(valid(h), "}") + `,"Route":"0/0"}` },
		"duplicate field": func(h *helperLab) string { return "resume " + strings.TrimSuffix(valid(h), "}") + `,"Index":3}` },
		"missing field":   func(h *helperLab) string { return "resume " + strings.Replace(valid(h), `,"Index":3`, "", 1) },
		"field case":      func(h *helperLab) string { return "resume " + strings.Replace(valid(h), `"Pin"`, `"pin"`, 1) },
		"trailing data":   func(h *helperLab) string { return "resume " + valid(h) + " {}" },
		"wrong type":      func(h *helperLab) string { return "resume " + strings.Replace(valid(h), `"Index":3`, `"Index":"3"`, 1) },
		"long line":       func(h *helperLab) string { return "resume " + strings.Repeat(" ", 600) + valid(h) },
		"long field": func(h *helperLab) string {
			return "resume " + strings.Replace(valid(h), h.launch.Session, strings.Repeat("a", 600), 1)
		},
		"endless line": func(*helperLab) string { return strings.Repeat("x", 1<<16) },
	} {
		t.Run(name, func(t *testing.T) {
			h := newHelperLab(t, nil)
			h.up()
			h.pause()
			h.write(line(h) + "\n")
			h.want("stopped")
			if err := h.exit(); err != nil {
				t.Fatal(err)
			}
			if h.opened.Load() != 1 {
				t.Fatal("malformed request opened a tunnel")
			}
			h.clean()
		})
	}
	t.Run("while connected", func(t *testing.T) {
		h := newHelperLab(t, nil)
		h.up()
		h.write("resume {}\n")
		h.want("stopped")
		if err := h.exit(); err != nil {
			t.Fatal(err)
		}
		h.clean()
	})
}

func TestHelperEndsWithControlConnection(t *testing.T) {
	for _, state := range []string{"waiting", "connected", "failed"} {
		for _, half := range []bool{true, false} {
			t.Run(state, func(t *testing.T) {
				h := newHelperLab(t, nil)
				h.up()
				switch state {
				case "waiting":
					h.pause()
				case "failed":
					h.links.Store(&linkTable{})
					h.tick(3 * time.Second)
					h.want("failure link", "lost")
				}
				if half {
					h.c.CloseWrite()
					h.want("stopped")
				} else {
					h.c.Close()
				}
				if err := h.exit(); err != nil {
					t.Fatal(err)
				}
				h.clean()
			})
		}
	}
}

func TestHelperStopsWhenCleanupFails(t *testing.T) {
	for _, reason := range []string{"pause", "missed proofs", "default route"} {
		t.Run(reason, func(t *testing.T) {
			h := newHelperLab(t, func(v *networkRequest) { v.Primary = true })
			h.up()
			failed := errors.New("private detail")
			if reason == "default route" {
				h.releaseError.Store(&failed)
			} else {
				h.restoreError.Store(&failed)
			}
			if reason == "missed proofs" {
				h.answer.Store(int64(refusedProof))
				h.tick(3 * time.Second)
			} else {
				h.write("pause\n")
			}
			h.want("failure rollback", "stopped")
			if err := h.exit(); !errors.Is(err, failed) {
				t.Fatal("hidden cleanup failure", err)
			}
		})
	}
}

func TestHelperReportsSetupFailureAndWaits(t *testing.T) {
	h := newHelperLab(t, func(v *networkRequest) { v.Primary = true })
	h.up()
	h.pause()
	conflict := error(io.ErrUnexpectedEOF)
	h.routeError.Store(&conflict)
	h.resume(h.request())
	h.want("failure routes", "lost")
	h.clean()
	h.routeError.Store(nil)
	h.resume(h.request())
	h.up()
}

func TestPreferredDefaultRoute(t *testing.T) {
	primary := func(v *networkRequest) { v.Primary = true }
	t.Run("returns in place", func(t *testing.T) {
		h := newHelperLab(t, primary)
		h.want("ready")
		if !h.row().Primary {
			t.Fatal("default route not reported")
		}
		for want := int32(2); want < 4; want++ {
			h.owner.Store(0)
			h.tick(3 * time.Second)
			if !h.row().Primary || h.published.Load() != want || h.released.Load() != want-1 {
				t.Fatal("default route was not replaced exactly once")
			}
		}
		if h.opened.Load() != 1 || h.routes.Load() != 1 {
			t.Fatal("tunnel restarted for its default route")
		}
		h.pause()
	})
	t.Run("falls back", func(t *testing.T) {
		h := newHelperLab(t, primary)
		h.want("ready")
		h.row()
		h.available.Store(false)
		h.owner.Store(0)
		for range 3 {
			h.tick(3 * time.Second)
			if h.row().Primary {
				t.Fatal("reported a default route that is gone")
			}
		}
		if h.published.Load() != 1 || h.released.Load() != 1 || h.opened.Load() != 1 {
			t.Fatal("fallback restarted the tunnel or kept the old value")
		}
		// The phone is the Wi-Fi gateway again.
		h.available.Store(true)
		h.tick(10 * time.Minute)
		if !h.row().Primary || h.published.Load() != 2 {
			t.Fatal("default route did not return")
		}
		h.pause()
	})
	t.Run("unavailable at start", func(t *testing.T) {
		h := newHelperLab(t, func(v *networkRequest) { v.Primary = true })
		h.want("ready")
		h.row()
		h.pause()
		h.available.Store(false)
		h.resume(h.request())
		h.want("ready")
		if h.row().Primary {
			t.Fatal("reported a default route that never started")
		}
		h.pause()
	})
	t.Run("cleanup unconfirmed", func(t *testing.T) {
		h := newHelperLab(t, primary)
		h.want("ready")
		h.row()
		failed := errors.New("still active")
		h.releaseError.Store(&failed)
		h.owner.Store(0)
		h.tick(3 * time.Second)
		h.want("failure rollback", "stopped")
		if !errors.Is(h.exit(), failed) {
			t.Fatal("hidden cleanup failure")
		}
	})
}

// The command line option is a requirement, not a preference.
func TestRequestedDefaultRouteIsRequired(t *testing.T) {
	explicit := func(v *networkRequest) { v.Primary, v.UI, v.Keep = true, false, false }
	h := newHelperLab(t, explicit)
	h.want("ready")
	h.owner.Store(0)
	h.tick(3 * time.Second)
	h.want(fullUnavailable.Error(), "failure routes", "stopped")
	if err := h.exit(); !errors.Is(err, fullUnavailable) {
		t.Fatal(err)
	}
	h.clean()
}

func TestHelperWithoutKeepEndsOnFirstMiss(t *testing.T) {
	for proof, code := range map[proofResult]string{invalidProof: "failure link", refusedProof: "failure approval"} {
		h := newHelperLab(t, func(v *networkRequest) { v.UI, v.Keep = false, false })
		h.want("ready")
		h.answer.Store(int64(proof))
		h.tick(3 * time.Second)
		h.want(fullUnavailable.Error(), code, "stopped")
		if err := h.exit(); !errors.Is(err, fullUnavailable) {
			t.Fatal(err)
		}
		h.clean()
	}
}

func (h *helperLab) stallFor(checks int, now *packetSession) {
	h.t.Helper()
	for range checks {
		for range 4 {
			now.paths.add(h.now.Add(2*time.Second), 3*time.Second)
		}
		h.tick(3 * time.Second)
	}
}

func TestStalledPathRebuildsTheTunnel(t *testing.T) {
	h := newHelperLab(t, func(v *networkRequest) { v.Primary = true })
	h.up()
	path := <-h.sessions
	path.up.Store(700)
	path.down.Store(900)

	// A slow phone explains slow connections. Rebuilding cannot help.
	h.took.Store(int64(700 * time.Millisecond))
	for range 6 {
		h.stallFor(1, path)
		h.row()
	}
	h.took.Store(int64(20 * time.Millisecond))
	h.answer.Store(int64(invalidProof))
	h.stallFor(1, path)
	h.row()
	h.answer.Store(int64(approvalProof))
	if h.opened.Load() != 1 {
		t.Fatal("rebuilt while the phone was slow")
	}

	for range 2 {
		h.stallFor(1, path)
		h.row()
	}
	h.stallFor(1, path)
	h.want("ready")
	v := h.row()
	if h.opened.Load() != 2 || h.routes.Load() != 1 || h.adapters.Load() != 1 || h.published.Load() != 2 || h.released.Load() != 1 {
		t.Fatal("rebuild did not replace exactly one tunnel")
	}
	if v.Up != 700 || v.Down != 900 || !v.Primary {
		t.Fatal("rebuild reset the session counters", v)
	}

	// Still slow. The next rebuild waits, also across a lost tunnel.
	path = <-h.sessions
	for range 5 {
		h.stallFor(1, path)
		h.row()
	}
	h.pause()
	h.resume(h.request())
	h.up()
	path = <-h.sessions
	for range 5 {
		h.stallFor(1, path)
		h.row()
	}
	if h.opened.Load() != 3 {
		t.Fatal("rebuilt again without waiting")
	}
	h.now = h.now.Add(rebuildWait)
	h.stallFor(1, path)
	h.want("ready")
	h.row()

	// A rebuild that cannot finish is an ordinary lost tunnel.
	path = <-h.sessions
	h.now = h.now.Add(rebuildMost)
	for range 2 {
		h.stallFor(1, path)
		h.row()
	}
	conflict := error(os.ErrExist)
	h.routeError.Store(&conflict)
	h.stallFor(1, path)
	h.want("failure routes", "lost")
	h.clean()
	h.idle()
}

func TestHelperChecksTheLinkTwice(t *testing.T) {
	h := newHelperLab(t, nil)
	h.up()
	h.blinks.Store(1)
	h.tick(3 * time.Second)
	if v := h.row(); v.PhoneUs != 20000 {
		t.Fatal("skipped the phone check")
	}
	h.blinks.Store(2)
	h.tick(3 * time.Second)
	h.want("failure link", "lost")
}

func TestRefusedRequestKeepsTheTunnel(t *testing.T) {
	h := newHelperLab(t, func(v *networkRequest) { v.Primary = true })
	h.up()
	opened, proofs, sessions := h.opened.Load(), h.proofs.Load(), len(h.sessions)
	for name, edit := range forgedRequests {
		v := h.request()
		edit(&v)
		h.resume(v)
		h.want("refused")
		if h.opened.Load() != opened || h.proofs.Load() != proofs || h.routes.Load() != 1 || h.adapters.Load() != 1 || h.published.Load()-h.released.Load() != 1 {
			t.Fatal("forged request touched the tunnel", name)
		}
	}
	h.tick(3 * time.Second)
	if v := h.row(); v.PhoneUs != 20000 || !v.Primary {
		t.Fatal("tunnel stopped serving", v)
	}
	if len(h.sessions) != sessions {
		t.Fatal("tunnel was replaced")
	}
	// The next loss is still answered once.
	h.pause()
	h.idle()
}

// Both ends of the real connection: refusals and losses answer exactly the
// requests they belong to, whichever arrives first.
func TestLinkCountsEveryAnswer(t *testing.T) {
	p := verifiedTestPeer()
	p.full = true
	system := newStubHost(t, p)
	links := make(chan *helperLink, 1)
	ready, lost := make(chan struct{}, 8), make(chan error, 8)
	stop, err := startNetworkHelper(context.Background(), p, func(_, port, hash string) error {
		return system.runHelper(system.host(), port, hash)
	}, helperEvents{keep: func(l *helperLink) { links <- l }, lost: func(err error) { lost <- err },
		state: func(up bool) { ready <- struct{}{} }, failed: func(err error) { t.Error("helper ended", err) }})
	if err != nil {
		t.Fatal(err)
	}
	up := func() {
		t.Helper()
		select {
		case <-ready:
		case <-time.After(5 * time.Second):
			t.Fatal("no tunnel")
		}
	}
	link := <-links
	up()
	other := p
	other.pin = strings.Repeat("B", 64)
	for range 3 {
		if err := link.resume(other); err != nil {
			t.Fatal(err)
		}
	}
	for end := time.Now().Add(5 * time.Second); link.pending() != 1; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("refusals were not counted", link.pending())
		}
	}
	if link.waiting() || len(lost) != 0 || system.routes.Load() != 1 {
		t.Fatal("a refusal was taken for a lost tunnel")
	}
	// Refusals still under way must not let pause return early.
	if err := link.resume(other); err != nil {
		t.Fatal(err)
	}
	if err := link.pause(); err != nil {
		t.Fatal(err)
	}
	system.clean()
	if !link.waiting() || len(lost) != 1 {
		t.Fatal("pause was not answered once")
	}
	<-lost
	// While waiting, the refusal is the answer to the attempt.
	if err := link.resume(other); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-lost:
		if err == nil || !strings.Contains(err.Error(), "approval") {
			t.Fatal("wrong reason", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("refused attempt got no answer")
	}
	if err := link.pause(); err != nil {
		t.Fatal(err)
	}
	if err := link.resume(p); err != nil {
		t.Fatal(err)
	}
	up()
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	system.clean()
}

func TestBusyPathIsNotRebuilt(t *testing.T) {
	h := newHelperLab(t, nil)
	h.up()
	path := <-h.sessions
	// Four uploads share a 0.5 Mbit/s uplink, so opening takes seconds.
	const tick = 3 * pathBusy / pathWindow
	for range 40 {
		path.up.Add(tick - 1000)
		path.down.Add(1000)
		h.stallFor(1, path)
		h.row()
	}
	if h.opened.Load() != 1 {
		t.Fatal("cut a healthy transfer")
	}
	// The transfer stops and connections stay slow.
	checks := 1
	for rebuilt := false; !rebuilt; checks++ {
		h.stallFor(1, path)
		select {
		case <-h.rows:
		case line := <-h.lines:
			if line != "ready" {
				t.Fatal("unexpected control line", line)
			}
			rebuilt = true
		case <-time.After(5 * time.Second):
			t.Fatal("no answer to a check")
		}
		if checks > 12 {
			t.Fatal("stalled path was not rebuilt")
		}
	}
	if checks <= stallChecks || h.opened.Load() != 2 {
		t.Fatal("rebuilt on bytes that had just moved", checks)
	}
}

// The session can end while a control line is on its way. The line goes out
// first, or the connection would be reset with the last lines of the helper.
func TestSessionEndsAfterItsLastRequest(t *testing.T) {
	listener := localTCP(t)
	b, err := json.Marshal(resumeRequest{Phone: "192.168.169.17:8877", Local: "192.168.169.75", Session: strings.Repeat("a", 32),
		Pin: strings.Repeat("A", 64), Nonce: strings.Repeat("f", 32), Index: 3})
	if err != nil {
		t.Fatal(err)
	}
	for i := range 40 {
		line := []string{"pause\n", "resume " + string(b) + "\n"}[i%2]
		c, err := net.DialTCP("tcp4", nil, listener.Addr().(*net.TCPAddr))
		if err != nil {
			t.Fatal(err)
		}
		root, err := listener.AcceptTCP()
		if err != nil {
			t.Fatal(err)
		}
		for _, end := range []*net.TCPConn{c, root} {
			end.SetDeadline(time.Now().Add(10 * time.Second))
		}
		go func() {
			defer root.Close()
			for in := bufio.NewScanner(root); in.Scan(); {
			}
			io.WriteString(root, "stopped\n")
		}()
		app := newAppConn(c)
		var ready atomic.Int32
		var ended sync.WaitGroup
		for _, act := range []func(){func() { io.WriteString(app, line) }, func() { app.CloseWrite() }} {
			ended.Add(1)
			go func() {
				defer ended.Done()
				for ready.Add(1); ready.Load() < 2; {
				}
				act()
			}()
		}
		last, err := io.ReadAll(app)
		ended.Wait()
		c.Close()
		if err != nil || string(last) != "stopped\n" {
			t.Fatalf("a line of %d bytes cost the last line of the helper: %q, %v", len(line), last, err)
		}
	}
}
