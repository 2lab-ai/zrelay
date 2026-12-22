package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"errors"
	"sync/atomic"
	"time"
)

// Interactive manual clients authenticate only after the watcher has checked
// the phone pin. Keep the same key while polling or reconnecting in this process.
// One authorized helper serves every tunnel to the same phone key. The watcher
// owns all fields except the atomic ones.
type interactiveTunnel struct {
	key      *ecdsa.PrivateKey
	code     string
	register func(context.Context, phone) error
	approve  func(context.Context, phone, *ecdsa.PrivateKey) (bool, error)
	prove    func(context.Context, phone) proofResult
	launch   launchFunc
	clock    func() time.Time // paces automatic retries, nil selects time.Now

	slot    helperSlot
	once    bool                          // the helper serves one tunnel, and the next one needs the user
	attempt *helperAttempt                // of the current connection
	shown   atomic.Pointer[helperAttempt] // the attempt whose tunnel is up
	allowed atomic.Bool                   // the administrator has agreed to the helper

	// The reason that is on screen, empty while another state is.
	problem string

	// The last failed attempt and the wait before the next one.
	tried  phone
	lostAt time.Time
	delay  time.Duration
	upAt   time.Time
	// Link statistics of the tunnel that is up, and the ticks since they came
	// or since the helper got a request.
	stats   bool
	reports uint64
	quiet   time.Duration
}

type approvalPending struct{ detail string }

func (approvalPending) Error() string { return "waiting for phone approval" }

// phoneAction is a reason that the user removes on the phone. The laptop
// notices without a click.
type phoneAction struct{ error }

func (g *interactiveTunnel) connect(ctx context.Context, p phone, events helperEvents) (func() error, error) {
	if ctx.Err() != nil || !p.full || p.liveness || !validPhonePin(p.pin) {
		return nil, fullUnavailable
	}
	if g.key == nil {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return nil, fullUnavailable
		}
		code, err := macDeviceCode(key)
		if err != nil {
			return nil, fullUnavailable
		}
		g.key, g.code = key, code
	}
	if g.register(ctx, p) != nil {
		return nil, registrationError{errPhoneSilent}
	}
	ok, err := g.approve(ctx, p, g.key)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	switch {
	case errors.Is(err, errMacDenied):
		return nil, errors.New(msg("The phone blocked this computer. Unblock the matching IP and try again.",
			"휴대폰에서 이 컴퓨터를 차단했습니다. 일치하는 IP를 차단 해제하고 다시 시도하세요."))
	case errors.Is(err, errNoAnswer):
		return nil, registrationError{errPhoneSilent}
	case errors.Is(err, errMacUpdate):
		return nil, phoneAction{errors.New(msg("Update zRelay on your phone to use signed Connect approval.",
			"Connect 서명 승인을 사용하려면 휴대폰의 zRelay를 업데이트하세요."))}
	case errors.Is(err, errMacKey), errors.Is(err, errMacProof):
		return nil, phoneAction{errors.New(msg("Could not verify Connect. If this IP has an earlier approval, block it and unblock it on the phone before retrying.",
			"Connect 승인을 확인하지 못했습니다. 이 IP에 이전 승인이 남아 있으면 휴대폰에서 차단한 뒤 차단 해제하고 다시 시도하세요."))}
	case err != nil:
		return nil, phoneAction{err}
	case !ok:
		return nil, approvalPending{g.code + " · " + p.link.address}
	}
	// A helper that waits needs a signed approval for each of its tunnels and
	// treats the default route as a preference. Without that signature, or
	// with -mac-primary, a helper serves one tunnel.
	keep := !macPrimaryRequested
	if keep {
		switch g.prove(ctx, p) {
		case approvalProof:
		case identityProof:
			keep = false
		default:
			return nil, registrationError{fullUnavailable}
		}
	}
	if h := g.slot.helper; h != nil && (!keep || h.pin != p.pin) {
		if err := g.end(); err != nil {
			return nil, err
		}
		return nil, connectReason(errHelperStopped) // Never ask again without the user.
	}
	connecting := func() {
		g.problem = ""
		events.ui.emit("connecting", p.host)
	}
	// An automatic attempt leaves the reason on screen, unless the
	// administrator is asked. A launch can still fail before that.
	asks := g.slot.helper == nil || !g.allowed.Load()
	if g.problem == "" {
		connecting()
	}
	a := &helperAttempt{ctx, p, make(chan error, 8)}
	if h := g.slot.helper; h != nil {
		err = h.use(a)
	} else {
		var show func(*helperAttempt, string, string)
		if events.ui != nil {
			show = func(a *helperAttempt, state, detail string) {
				if g.shown.Load() == a {
					events.ui.emit(state, detail)
				}
			}
		}
		g.once = !keep
		g.allowed.Store(false)
		g.slot.helper, err = openHelper(ctx, func(ctx context.Context, p phone, events helperEvents) (func() error, error) {
			events.authorized = func() bool { g.allowed.Store(true); return true }
			if !keep {
				events.keep, events.lost = nil, nil
			}
			return g.launch(ctx, p, events)
		}, a, false, show)
	}
	if err != nil {
		return nil, connectReason(err)
	}
	if asks && g.problem != "" {
		connecting()
	}
	g.attempt, g.stats, g.quiet = a, events.ui != nil, 0
	return g.rest, nil
}

// rest takes the tunnel down and keeps the helper or its open prompt, unless
// they serve one tunnel.
func (g *interactiveTunnel) rest() error {
	if g.once {
		return g.end()
	}
	g.shown.Store(nil)
	g.attempt = nil
	if h := g.slot.helper; h != nil {
		return connectReason(h.rest())
	}
	return nil
}

// end closes the helper and confirms that nothing of its tunnel is left.
// Its only error is errCleanup.
func (g *interactiveTunnel) end() error {
	if g == nil || g.slot.helper == nil {
		return nil
	}
	h := g.slot.helper
	g.shown.Store(nil)
	g.attempt = nil
	if g.slot.close() != nil {
		return errCleanup
	}
	select {
	case <-h.ended:
		if errors.Is(h.reason, errMenuRollback) {
			return errCleanup
		}
	default:
	}
	return nil
}

// reason words err for the window.
func (g *interactiveTunnel) reason(err error) error {
	if g.once {
		switch {
		case errors.Is(err, errPhoneSilent):
			return errPhoneLost
		case errors.Is(err, errHelperSilent):
			err = errHelperStopped
		}
	}
	return connectReason(err)
}

// gone takes the reason why the helper ended by itself.
func (g *interactiveTunnel) gone() error {
	reason := g.slot.helper.reason
	g.shown.Store(nil)
	g.attempt = nil
	if g.slot.close() != nil {
		reason = errMenuRollback // Nobody confirmed the cleanup.
	}
	return reason
}

// status reports each change of the current tunnel, nil when it is ready.
func (g *interactiveTunnel) status() <-chan error {
	if g == nil || g.attempt == nil {
		return nil
	}
	return g.attempt.status
}

func (g *interactiveTunnel) ended() <-chan struct{} {
	if g == nil {
		return nil
	}
	return g.slot.ended()
}

// opening is true from the request for a tunnel until it is lost.
func (g *interactiveTunnel) opening() bool { return g != nil && g.attempt != nil }

// up is true while only the helper judges the phone and the link. For one
// tunnel, this process does too.
func (g *interactiveTunnel) up() bool { return g != nil && g.shown.Load() != nil && !g.once }

// answer handles one status. ready is true if the tunnel is up now. The
// answer to a prompt that an earlier session or link opened is a new request.
func (g *interactiveTunnel) answer(err error) (ready bool, reason error) {
	h, a := g.slot.helper, g.attempt
	if !h.asked.sameSession(a.phone) || h.asked.link != a.phone.link {
		return false, connectReason(h.request(a))
	}
	return err == nil, err
}

func (g *interactiveTunnel) show() {
	g.upAt, g.quiet = g.now(), 0
	g.shown.Store(g.attempt)
}

// silent counts the ticks of a second in which an authorized helper answers
// no request, or sends no link statistics while its tunnel is up. The clock of
// some systems goes on during sleep, and ticks do not.
func (g *interactiveTunnel) silent() bool {
	if !g.opening() || !g.allowed.Load() || g.shown.Load() != nil && (g.once || !g.stats) {
		return false
	}
	if link := g.slot.helper.link.Load(); link != nil {
		if n := link.reports.Load(); n != g.reports {
			g.reports, g.quiet = n, 0
		}
	}
	g.quiet += time.Second
	return g.quiet > helperSilence
}

func (g *interactiveTunnel) now() time.Time {
	if g.clock == nil {
		return time.Now()
	}
	return g.clock()
}

// backoff doubles the wait before the next attempt with this phone session.
func (g *interactiveTunnel) backoff(p phone) {
	if g.up() && elapsed(g.now(), g.upAt, retryMost) {
		g.delay = 0
	}
	g.wait(p, min(max(2*g.delay, retryFirst), retryMost))
}

func (g *interactiveTunnel) wait(p phone, delay time.Duration) {
	g.tried, g.lostAt, g.delay = p, g.now(), delay
}

func (g *interactiveTunnel) due(p phone) bool {
	return !g.tried.sameSession(p) || g.tried.link != p.link || elapsed(g.now(), g.lostAt, g.delay)
}

// forget lets the next attempt start at once.
func (g *interactiveTunnel) forget() {
	if g != nil {
		g.wait(phone{}, 0)
	}
}
