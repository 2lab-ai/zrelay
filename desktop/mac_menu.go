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
}

var (
	errMenuLink  = errors.New(msg("The phone connection changed. Check Wi-Fi and retry.", "휴대전화 연결이 바뀌었습니다. Wi-Fi를 확인하고 다시 시도하세요."))
	errMenuProof = errors.New(msg("Could not verify this phone's approval. Check the Mac code and IP on the phone, then retry.", "휴대전화 승인을 확인할 수 없습니다. 휴대전화에서 Mac 코드와 IP를 확인하고 다시 시도하세요."))
	errMenuSave  = errors.New(msg("Could not save the approved phone. Check your Connect settings and retry.", "승인한 휴대전화를 저장할 수 없습니다. Connect 설정을 확인하고 다시 시도하세요."))
)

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
}

// One goroutine owns cancellable network I/O and helper teardown. Only the
// watcher can commit a pin, and it stops listening before cancelling a worker.
func (g macMenu) connect(ctx context.Context, m *monitor, p phone, changed bool, code string, events chan<- menuEvent) (cleanup error) {
	send := func(state, detail string, err error) bool {
		select {
		case events <- menuEvent{state, detail, err}:
			return true
		case <-ctx.Done():
			return false
		}
	}
	fail := func(err error) error {
		if errors.Is(err, errMacProof) {
			err = errMenuProof
		}
		send("error", "", err)
		return nil
	}
	if !p.full {
		return fail(allAppsRequired)
	}
	if code != "" {
		if err := g.verifyCode(ctx, p, code); err != nil {
			return fail(err)
		}
		code = ""
	}
	if err := g.register(ctx, p); err != nil {
		return fail(errors.New(msg("Could not reach phone setup. Check Wi-Fi and retry.", "휴대전화 연결 설정에 접근하지 못했습니다. Wi-Fi를 확인하고 다시 시도하세요.")))
	}
	detail := fmt.Sprintf(msg("Mac %s · %s · Check both on the phone and allow.", "Mac %s · %s · 휴대전화에서 두 값을 확인하고 승인하세요."), g.fingerprint, p.link.address)
	if changed {
		detail = msg("Phone identity changed. ", "휴대전화 식별자가 바뀌었습니다. ") + detail
	}
	start := time.Now()
	shown := false
	for ctx.Err() == nil {
		allowed, err := g.approve(ctx, p)
		if err != nil {
			return fail(err)
		}
		if elapsed(time.Now(), start, 2*time.Minute) {
			return fail(errors.New(msg("Approval timed out. Open zRelay on your phone and retry.", "승인 시간이 지났습니다. 휴대전화에서 zRelay를 열고 다시 시도하세요.")))
		}
		if !shown && (changed || !allowed) {
			if !send("approval", detail, nil) {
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
		return fail(errMenuLink)
	}
	links := m.links()
	if !links.contains(p) || g.prove(ctx, p, links[p.link], true) != approvalProof {
		return fail(errMenuProof)
	}
	if ctx.Err() != nil || !send("connecting", p.host, nil) {
		return nil
	}
	// The helper reports at most one readiness and one failure. Its callback
	// must never wait for the UI, including during cancellation.
	status := make(chan error, 2)
	stop, err := g.launch(ctx, p, helperEvents{
		changed: changed,
		ui: func(state, detail string) {
			if ctx.Err() == nil && m.matches(p) {
				m.ui.emit(state, detail)
			}
		},
		state: func(ready bool) {
			if ready {
				status <- nil
			}
		},
		failed: func(err error) { status <- err },
	})
	if err != nil {
		if _, ok := err.(registrationError); ok {
			return fail(errMenuProof)
		}
		return fail(err)
	}
	defer func() { cleanup = stop() }()
	for {
		select {
		case <-ctx.Done():
			return nil
		case err := <-status:
			if err != nil {
				return fail(err)
			}
			if !m.onRouter(ctx, p) {
				return fail(errMenuLink)
			}
			select {
			case err := <-status:
				return fail(err)
			default:
			}
			if !send("tunnel", p.host, nil) {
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
	stop := func() error {
		m.current.Store(nil)
		if cancel == nil {
			return nil
		}
		cancel()
		cancel, events = nil, nil
		return <-done
	}
	defer func() {
		if err := stop(); err != nil {
			result = err
		}
	}()
	search := func() {
		searchingSince = time.Now()
		m.ui.emit("searching", msg("Join the Wi-Fi shown on your phone. Check Local Network access if the phone is missing.", "휴대전화에 표시된 Wi-Fi에 연결하세요. 찾지 못하면 로컬 네트워크 권한을 확인하세요."))
		m.rediscover()
	}
	fail := func(err error) error {
		failed = candidate
		// A failed user-selected code must not turn into an automatic
		// attempt if discovery reports another session or identity.
		paused = usingCode || errors.Is(err, errMenuRollback)
		if e := stop(); e != nil {
			return e
		}
		m.ui.emit("error", err.Error())
		return nil
	}
	expire := func(now time.Time) error {
		if code != "" && elapsed(now, armed, time.Minute) {
			code, paused, searchingSince = "", true, time.Time{}
			m.ui.emit("error", errShortCodeInvalid.Error())
			return nil
		}
		if events == nil || (!elapsed(now, last, systemTimeout) && m.links().contains(candidate)) {
			return nil
		}
		if m.current.Load() == nil {
			return fail(errMenuLink)
		}
		if err := stop(); err != nil {
			return err
		}
		m.ui.emit("disconnected", "")
		search()
		return nil
	}
	search()
	for {
		select {
		case <-ctx.Done():
			return nil
		case line, ok := <-input:
			if !ok || line == "q" {
				return nil
			}
			if err := stop(); err != nil {
				return err
			}
			armed, searchingSince = time.Now(), time.Time{}
			code, failed = "", phone{}
			paused, usingCode, wrongPhone = true, false, false
			switch {
			case strings.HasPrefix(line, "expect "):
				value := strings.TrimPrefix(line, "expect ")
				if value == "clear" {
					expected = ""
					m.ui.emit("expected", "clear")
				} else if validPhonePin(value) {
					expected = value
					m.ui.emit("expected", "set")
				} else {
					m.ui.emit("error", msg("Scan the Wi-Fi QR again.", "Wi-Fi QR 코드를 다시 스캔하세요."))
				}
				continue
			case line == "r" || line == "pair":
			case strings.HasPrefix(line, "code "):
				value := strings.TrimPrefix(line, "code ")
				if len(value) != 6 || strings.Trim(value, "0123456789") != "" {
					m.ui.emit("error", msg("Enter the six digits shown on the phone.", "휴대전화에 표시된 숫자 6자리를 입력하세요."))
					continue
				}
				code, usingCode = value, true
			default:
				m.ui.emit("error", msg("Retry from the Connect menu.", "Connect 메뉴에서 다시 시도하세요."))
				continue
			}
			paused = false
			search()
		case now := <-ticks:
			if err := expire(now); err != nil {
				return err
			}
			if !searchingSince.IsZero() && elapsed(now, searchingSince, 15*time.Second) {
				searchingSince = time.Time{}
				m.ui.emit("searching", msg("Phone not found. Turn on All apps, restart sharing and check Wi-Fi and Local Network permission.", "휴대전화를 찾지 못했습니다. 모든 앱을 켜고 공유를 다시 시작한 뒤 Wi-Fi와 로컬 네트워크 권한을 확인하세요."))
			}
		case q := <-replies:
			now := time.Now()
			if err := expire(now); err != nil {
				return err
			}
			if paused || ctx.Err() != nil || q.at.Before(armed) || elapsed(now, q.at, 3*time.Second) || !m.links().contains(q.phone) {
				continue
			}
			if events != nil {
				if (!q.liveness || m.current.Load() != nil) && candidate.sameSession(q.phone) && candidate.link == q.link && q.at.After(last) {
					last = q.at
					if m.current.Load() != nil {
						m.current.Store(&observation{candidate, last})
					}
				}
				continue
			}
			if q.liveness || !validPhonePin(q.pin) || (failed.sameSession(q.phone) && failed.link == q.link) || !m.onRouter(ctx, q.phone) || elapsed(time.Now(), q.at, 3*time.Second) {
				continue
			}
			searchingSince = time.Time{}
			if expected != "" && q.pin != expected {
				if !wrongPhone {
					m.ui.emit("error", msg("This phone does not match the QR. Join the correct Wi-Fi or scan again.", "QR 코드와 휴대전화가 일치하지 않습니다. Wi-Fi를 확인하거나 다시 스캔하세요."))
					wrongPhone = true
				}
				continue
			}
			candidate, last = q.phone, q.at
			attempt, closeAttempt := context.WithCancel(ctx)
			cancel = closeAttempt
			events, done = make(chan menuEvent), make(chan error, 1)
			go func(p phone, changed bool, code string, ch chan menuEvent, finished chan error) {
				finished <- g.connect(attempt, m, p, changed, code, ch)
			}(candidate, pin != "" && candidate.pin != pin, code, events, done)
			code = ""
		case event := <-events:
			if ctx.Err() != nil {
				return nil
			}
			if event.err != nil {
				if err := fail(event.err); err != nil {
					return err
				}
				continue
			}
			if event.state == "tunnel" {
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
				m.current.Store(&observation{candidate, last})
			}
			m.ui.emit(event.state, event.detail)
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
