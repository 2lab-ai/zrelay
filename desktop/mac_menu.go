package main

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// The interactive Mac menu has a different trust boundary from the manual
// pairing and unattended clients. Neither an IP grant nor a saved phone is a
// substitute for this Mac's signed approval.
type macMenu struct {
	fingerprint string
	register    func(context.Context, phone) error
	verifyCode  func(context.Context, phone, string) error
	approve     func(context.Context, phone) (bool, error)
	prove       func(context.Context, phone, *net.IPNet, bool) proofResult
	launch      func(context.Context, phone, helperEvents) (func() error, error)
	clock       func() time.Time // paces automatic retries, nil selects time.Now
}

func (g macMenu) now() time.Time {
	if g.clock == nil {
		return time.Now()
	}
	return g.clock()
}

var (
	errMenuLink  = errors.New(msg("The phone connection changed. Check Wi-Fi.", "휴대전화 연결이 바뀌었습니다. Wi-Fi를 확인하세요."))
	errMenuProof = errors.New(msg("Could not verify this phone's approval. Check the Mac code and IP on the phone.", "휴대전화 승인을 확인할 수 없습니다. 휴대전화에서 Mac 코드와 IP를 확인하세요."))
	errMenuSave  = errors.New(msg("Could not save the approved phone. Check your Connect settings and retry.", "승인한 휴대전화를 저장할 수 없습니다. Connect 설정을 확인하고 다시 시도하세요."))
)

// Waits between automatic attempts double from first to most. A tunnel that
// lasted longer than the longest wait starts over.
const (
	retryFirst = time.Second
	retryMost  = 30 * time.Second
)

// helperSilence bounds how long the menu trusts a helper that sends no link
// statistics. They come every 3 s, and replacing a tunnel or its default route
// delays them. A helper that ends is noticed at once by its closed connection.
const helperSilence = 30 * time.Second

func validPhonePin(pin string) bool {
	if len(pin) != 64 || strings.ToUpper(pin) != pin {
		return false
	}
	_, err := hex.DecodeString(pin)
	return err == nil
}

// loginConfig.begin holds the per-user lock. Publish a complete file only
// after verifying that the record we loaded has not changed during approval.
func commitMenuPin(path, previous, next string) error {
	if !validPhonePin(next) {
		return errMenuSave
	}
	if st, e := os.Lstat(path); e == nil && !st.Mode().IsRegular() {
		return errMenuSave
	}
	current, err := readPin(path)
	if err != nil {
		return errMenuSave
	}
	if current == next {
		return nil
	}
	if current != previous {
		return errMenuSave
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".phone-*")
	if err != nil {
		return errMenuSave
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.WriteString(next + "\n")
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return errMenuSave
	}
	if current == "" {
		err = os.Link(tmp.Name(), path)
	} else {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		return errMenuSave
	}
	return nil
}

func (m *monitor) onRouter(ctx context.Context, p phone) bool {
	links := m.links()
	if ctx.Err() != nil || !links.contains(p) {
		return false
	}
	routers := m.routers(ctx).targets(p.link, links)
	return ctx.Err() == nil && len(routers) == 1 && routers[0].String() == p.host
}

type menuEvent struct {
	state, detail string
	err           error
	again         bool        // err is temporary, the watcher tries again by itself
	link          *helperLink // of a tunnel that is up
}

type menuAttempt struct {
	ctx    context.Context
	phone  phone
	status chan error // nil when the tunnel is ready, else why it is gone
}

// menuHelper is one administrator authorization, bound to one phone key. It
// outlives the attempts that use it. The running attempt owns it, and the
// watcher does between attempts.
type menuHelper struct {
	ctx    context.Context
	cancel context.CancelFunc
	pin    string
	asked  phone                      // named in the last request to the helper
	stop   func() error               // ends the process and confirms cleanup
	link   atomic.Pointer[helperLink] // set once the administrator agreed
	user   atomic.Pointer[menuAttempt]
	ended  chan struct{} // the process ended without a request
	reason error         // why, valid once ended is closed
}

// Helper callbacks must never wait for the UI, including during cancellation.
func (h *menuHelper) report(err error) {
	if a := h.user.Load(); a != nil {
		select {
		case a.status <- err:
		default:
		}
	}
}

func (h *menuHelper) over() bool {
	select {
	case <-h.ended:
		return true
	default:
		return h.ctx.Err() != nil
	}
}

// use hands the helper to an attempt. If the administrator prompt is still
// open, the helper first reports on the request that opened it.
func (h *menuHelper) use(a *menuAttempt) error {
	h.user.Store(a)
	if h.link.Load() == nil {
		return nil
	}
	return h.request(a)
}

func (h *menuHelper) request(a *menuAttempt) error {
	link := h.link.Load()
	h.user.Store(nil)
	if err := link.pause(); err != nil {
		return err
	}
	for len(a.status) > 0 {
		<-a.status
	}
	h.asked = a.phone
	h.user.Store(a)
	// If this fails, the helper is gone and ended reports it.
	_ = link.resume(a.phone)
	return nil
}

// rest takes the tunnel down and keeps the authorization.
func (h *menuHelper) rest() error {
	h.user.Store(nil)
	if link := h.link.Load(); link != nil {
		return link.pause()
	}
	return nil
}

type helperSlot struct{ helper *menuHelper }

func (s *helperSlot) close() error {
	h := s.helper
	if h == nil {
		return nil
	}
	s.helper = nil
	h.user.Store(nil)
	h.cancel()
	return h.stop()
}

func (s *helperSlot) ended() <-chan struct{} {
	if s.helper == nil {
		return nil
	}
	return s.helper.ended
}

func (s *helperSlot) authorized() bool {
	return s.helper != nil && s.helper.link.Load() != nil
}

// open asks for an administrator. The helper belongs to the session, not to
// the attempt, so losing the link does not take an open prompt away.
func (g macMenu) open(session context.Context, m *monitor, a *menuAttempt, changed bool) (*menuHelper, error) {
	ctx, cancel := context.WithCancel(session)
	h := &menuHelper{ctx: ctx, cancel: cancel, pin: a.phone.pin, asked: a.phone, ended: make(chan struct{})}
	h.user.Store(a)
	var once sync.Once
	stop, err := g.launch(ctx, a.phone, helperEvents{
		changed: changed,
		keep: func(link *helperLink) {
			h.link.Store(link)
			if h.user.Load() == nil {
				_ = link.write("pause") // Authorized between two attempts.
			}
		},
		ui: func(state, detail string) {
			if a := h.user.Load(); a != nil && a.ctx.Err() == nil && m.matches(a.phone) {
				m.ui.emit(state, detail)
			}
		},
		state: func(ready bool) {
			if ready {
				h.report(nil)
			}
		},
		lost:   h.report,
		failed: func(err error) { once.Do(func() { h.reason = err; close(h.ended) }) },
	})
	if err != nil {
		cancel()
		return nil, err
	}
	h.stop = stop
	return h, nil
}

// One goroutine owns cancellable network I/O and helper teardown. Only the
// watcher can commit a pin, and it stops listening before cancelling a worker.
// The helper in slot stays authorized when the worker returns.
func (g macMenu) connect(ctx, session context.Context, m *monitor, p phone, changed bool, code string, slot *helperSlot, events chan<- menuEvent) (cleanup error) {
	send := func(v menuEvent) bool {
		select {
		case events <- v:
			return true
		case <-ctx.Done():
			return false
		}
	}
	// fail waits for the user. again is for anything the phone, the link or
	// the network can change without one.
	fail := func(err error) error {
		send(menuEvent{err: err})
		return nil
	}
	again := func(err error) error {
		if errors.Is(err, errMacProof) {
			err = errMenuProof
		}
		send(menuEvent{err: err, again: true})
		return nil
	}
	if !p.full {
		return fail(allAppsRequired)
	}
	if code != "" {
		if err := g.verifyCode(ctx, p, code); err != nil {
			if errors.Is(err, errMacProof) {
				err = errMenuProof
			}
			return fail(err)
		}
		code = ""
		if !send(menuEvent{state: "verified"}) {
			return nil
		}
	}
	if err := g.register(ctx, p); err != nil {
		return again(errors.New(msg("Could not reach phone setup. Check Wi-Fi.", "휴대전화 연결 설정에 접근하지 못했습니다. Wi-Fi를 확인하세요.")))
	}
	detail := fmt.Sprintf(msg("Mac %s · %s · Check both on the phone and allow.", "Mac %s · %s · 휴대전화에서 두 값을 확인하고 승인하세요."), g.fingerprint, p.link.address)
	if changed {
		detail = msg("Phone identity changed. ", "휴대전화 식별자가 바뀌었습니다. ") + detail
	}
	start := time.Now()
	shown := false
	for ctx.Err() == nil {
		allowed, err := g.approve(ctx, p)
		if errors.Is(err, errMacDenied) {
			return fail(err)
		}
		if err != nil {
			return again(err)
		}
		if elapsed(time.Now(), start, 2*time.Minute) {
			return again(errors.New(msg("No approval yet. Open zRelay on your phone.", "아직 승인되지 않았습니다. 휴대전화에서 zRelay를 여세요.")))
		}
		if !shown && (changed || !allowed) {
			if !send(menuEvent{state: "approval", detail: detail}) {
				return nil
			}
			shown = true
		}
		if allowed {
			break
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(time.Second):
		}
	}
	if !m.onRouter(ctx, p) {
		return again(errMenuLink)
	}
	links := m.links()
	if !links.contains(p) || g.prove(ctx, p, links[p.link], true) != approvalProof {
		return again(errMenuProof)
	}
	if h := slot.helper; h != nil && h.pin != p.pin {
		if err := slot.close(); err != nil {
			fail(err)
			return err
		}
	}
	if ctx.Err() != nil || !send(menuEvent{state: "connecting", detail: p.host}) {
		return nil
	}
	a := &menuAttempt{ctx, p, make(chan error, 8)}
	reuse := slot.helper != nil
	if !reuse {
		h, err := g.open(session, m, a, changed)
		if err != nil {
			if _, ok := err.(registrationError); ok {
				err = errMenuProof
			}
			return again(err)
		}
		slot.helper = h
	}
	h := slot.helper
	reported := false
	defer func() {
		cleanup = errors.Join(cleanup, h.rest())
		if cleanup == nil && !h.over() {
			return
		}
		if err := slot.close(); err != nil {
			cleanup = err
		}
		select {
		case <-h.ended:
			// A cleanup failure during cancellation has no other way out.
			if !reported && errors.Is(h.reason, errMenuRollback) {
				cleanup = h.reason
			}
		default:
		}
	}()
	gone := func() error {
		reported = true
		return fail(h.reason)
	}
	if reuse {
		if err := h.use(a); err != nil {
			fail(err)
			return err
		}
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-h.ended:
			return gone()
		case err := <-a.status:
			if !h.asked.sameSession(p) || h.asked.link != p.link {
				// The prompt was opened for an earlier session or link.
				if err := h.request(a); err != nil {
					fail(err)
					return err
				}
				continue
			}
			if errors.Is(err, adminNeeded) {
				h.cancel() // This helper has no privileges to offer.
				return fail(err)
			}
			if err != nil {
				return again(err)
			}
			// Ask twice. A slow DHCP lookup must not end a working tunnel.
			if !m.onRouter(ctx, p) && !m.onRouter(ctx, p) {
				return again(errMenuLink)
			}
			select {
			case <-h.ended:
				return gone()
			case err := <-a.status:
				if err != nil {
					return again(err)
				}
			default:
			}
			if !send(menuEvent{state: "tunnel", detail: p.host, link: h.link.Load()}) {
				return nil
			}
		}
	}
}

func (m *monitor) watchMac(ctx context.Context, path, pin string, input <-chan string, replies <-chan observation, ticks <-chan time.Time, g macMenu) (result error) {
	var candidate, failed phone
	var last, armed, searchingSince time.Time
	var expected, code string
	var paused, usingCode, wrongPhone bool
	var cancel context.CancelFunc
	var events chan menuEvent
	var done chan error
	// Automatic retry. lostAt and upAt use the clock of g.
	var delay time.Duration
	var lostAt, upAt time.Time
	var retrying bool
	var slot helperSlot
	// The tunnel that is up, with its last statistics and when they came.
	var live *helperLink
	var reports uint64
	var heard time.Time
	stop := func() error {
		live = nil
		m.current.Store(nil)
		if cancel == nil {
			return nil
		}
		cancel()
		cancel, events = nil, nil
		return <-done
	}
	defer func() {
		err := stop()
		if e := slot.close(); err == nil {
			err = e
		}
		if err != nil {
			result = err
		}
	}()
	closePrompt := func() error {
		if slot.authorized() {
			return nil
		}
		return slot.close()
	}
	var shown [2]string
	emit := func(state, detail string) {
		next := [2]string{state, detail}
		if state == "disconnected" && next == shown {
			return // Another attempt failed for the same reason.
		}
		shown = next
		m.ui.emit(state, detail)
	}
	waiting := ""
	search := func() {
		searchingSince, waiting = time.Now(), "searching"
		emit("searching", msg("Join the Wi-Fi shown on your phone. Check Local Network access if the phone is missing.", "휴대전화에 표시된 Wi-Fi에 연결하세요. 찾지 못하면 로컬 네트워크 권한을 확인하세요."))
		m.rediscover()
	}
	fail := func(err error) error {
		failed = candidate
		// Only the user can lift these. Another sharing session can offer
		// All apps, unless a code selected this phone.
		paused = usingCode || !errors.Is(err, allAppsRequired)
		if e := stop(); e != nil {
			return e
		}
		if e := closePrompt(); e != nil {
			return e
		}
		emit("error", err.Error())
		return nil
	}
	again := func(err error) error {
		if m.current.Load() != nil && elapsed(g.now(), upAt, retryMost) {
			delay = 0
		}
		if e := stop(); e != nil {
			return e
		}
		delay = min(max(2*delay, retryFirst), retryMost)
		lostAt, retrying = g.now(), true
		searchingSince, waiting = time.Now(), "disconnected"
		emit("disconnected", err.Error())
		return nil
	}
	expire := func(now time.Time) error {
		if code != "" && elapsed(now, armed, time.Minute) {
			code, paused, searchingSince = "", true, time.Time{}
			emit("error", errShortCodeInvalid.Error())
			return nil
		}
		if live != nil {
			// The helper checks the phone and the link of a running tunnel.
			// This only checks the helper. Its silence is measured without
			// the time asleep, when neither process runs.
			if n := live.reports.Load(); n != reports {
				reports, heard = n, g.now()
			}
			if g.now().Sub(heard) < helperSilence {
				return nil
			}
			// Say so first. Taking the tunnel down waits for the helper.
			emit("disconnected", errHelperSilent.Error())
			return again(errHelperSilent)
		}
		// Ask twice. One failed system call is not a lost link.
		if events == nil || (!elapsed(now, last, systemTimeout) && (m.links().contains(candidate) || m.links().contains(candidate))) {
			return nil
		}
		if usingCode {
			// A code that was not verified must not turn into an automatic
			// attempt if discovery reports another session or identity.
			return fail(errMenuLink)
		}
		return again(errPhoneSilent)
	}
	search()
	for {
		var ended <-chan struct{}
		if events == nil {
			ended = slot.ended()
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ended:
			// The waiting helper ended, or the administrator said no after
			// the link was lost. A new prompt needs a new request.
			reason := slot.helper.reason
			if err := slot.close(); err != nil {
				return err
			}
			if !paused {
				searchingSince = time.Time{}
				if err := fail(reason); err != nil {
					return err
				}
			}
		case line, ok := <-input:
			if !ok || line == "q" {
				return nil
			}
			if err := stop(); err != nil {
				return err
			}
			if err := closePrompt(); err != nil {
				return err
			}
			armed, searchingSince = time.Now(), time.Time{}
			code, failed = "", phone{}
			paused, usingCode, wrongPhone = true, false, false
			delay, lostAt, retrying = 0, time.Time{}, false
			switch {
			case strings.HasPrefix(line, "expect "):
				value := strings.TrimPrefix(line, "expect ")
				if value == "clear" {
					expected = ""
					emit("expected", "clear")
				} else if validPhonePin(value) {
					expected = value
					emit("expected", "set")
				} else {
					emit("error", msg("Scan the Wi-Fi QR again.", "Wi-Fi QR 코드를 다시 스캔하세요."))
				}
				continue
			case line == "r" || line == "pair":
			case strings.HasPrefix(line, "code "):
				value := strings.TrimPrefix(line, "code ")
				if len(value) != 6 || strings.Trim(value, "0123456789") != "" {
					emit("error", msg("Enter the six digits shown on the phone.", "휴대전화에 표시된 숫자 6자리를 입력하세요."))
					continue
				}
				code, usingCode = value, true
			default:
				emit("error", msg("Retry from the Connect menu.", "Connect 메뉴에서 다시 시도하세요."))
				continue
			}
			paused = false
			search()
		case now := <-ticks:
			if err := expire(now); err != nil {
				return err
			}
			if retrying && elapsed(g.now(), lostAt, delay) {
				retrying = false
				m.rediscover()
			}
			if !searchingSince.IsZero() && elapsed(now, searchingSince, 15*time.Second) {
				searchingSince = time.Time{}
				emit(waiting, msg("Phone not found. Turn on All apps, restart sharing and check Wi-Fi and Local Network permission.", "휴대전화를 찾지 못했습니다. 모든 앱을 켜고 공유를 다시 시작한 뒤 Wi-Fi와 로컬 네트워크 권한을 확인하세요."))
			}
		case q := <-replies:
			now := time.Now()
			if err := expire(now); err != nil {
				return err
			}
			if paused || ctx.Err() != nil || q.at.Before(armed) || elapsed(now, q.at, 3*time.Second) || !m.links().contains(q.phone) {
				continue
			}
			same := candidate.sameSession(q.phone) && candidate.link == q.link
			if events != nil {
				if (!q.liveness || m.current.Load() != nil) && same && q.at.After(last) {
					last = q.at
					if m.current.Load() != nil {
						m.current.Store(&observation{candidate, last})
					}
				}
				continue
			}
			if q.liveness || !validPhonePin(q.pin) || (failed.sameSession(q.phone) && failed.link == q.link) {
				continue
			}
			if same && !elapsed(g.now(), lostAt, delay) {
				searchingSince = time.Time{} // The phone is there. Only the wait is left.
				continue
			}
			if !m.onRouter(ctx, q.phone) || elapsed(time.Now(), q.at, 3*time.Second) {
				continue
			}
			searchingSince = time.Time{}
			if expected != "" && q.pin != expected {
				if !wrongPhone {
					emit("error", msg("This phone does not match the QR. Join the correct Wi-Fi or scan again.", "QR 코드와 휴대전화가 일치하지 않습니다. Wi-Fi를 확인하거나 다시 스캔하세요."))
					wrongPhone = true
				}
				continue
			}
			candidate, last, retrying = q.phone, q.at, false
			attempt, closeAttempt := context.WithCancel(ctx)
			cancel = closeAttempt
			events, done = make(chan menuEvent), make(chan error, 1)
			go func(p phone, changed bool, code string, ch chan menuEvent, finished chan error) {
				finished <- g.connect(attempt, ctx, m, p, changed, code, &slot, ch)
			}(candidate, pin != "" && candidate.pin != pin, code, events, done)
			code = ""
		case event := <-events:
			if ctx.Err() != nil {
				return nil
			}
			if event.err != nil {
				end := fail
				if event.again {
					end = again
				}
				if err := end(event.err); err != nil {
					return err
				}
				continue
			}
			switch event.state {
			case "verified":
				// The code selected this phone. Automatic retry stays with it.
				expected, usingCode = candidate.pin, false
				continue
			case "tunnel":
				if err := expire(time.Now()); err != nil {
					return err
				}
				if events == nil {
					continue
				}
				if err := commitMenuPin(path, pin, candidate.pin); err != nil {
					if err := fail(err); err != nil {
						return err
					}
					continue
				}
				pin, expected, usingCode = candidate.pin, "", false
				upAt = g.now()
				if live = event.link; live != nil {
					reports, heard = live.reports.Load(), upAt
				}
				m.current.Store(&observation{candidate, last})
			}
			emit(event.state, event.detail)
		}
	}
}

// A pending AppleScript prompt can be cancelled. Once the helper is
// authenticated, let its control socket drive shutdown and route rollback.
func startMenuHelper(ctx context.Context, p phone, launch func(context.Context, string, string, string) error, events helperEvents) (func() error, error) {
	prompt, cancel := context.WithCancel(context.WithoutCancel(ctx))
	detach := context.AfterFunc(ctx, cancel)
	events.authorized = detach
	stop, err := startNetworkHelper(ctx, p, func(exe, port, hash string) error {
		defer cancel()
		defer detach()
		return launch(prompt, exe, port, hash)
	}, events)
	if err != nil {
		detach()
		cancel()
	}
	return stop, err
}
