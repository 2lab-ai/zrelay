package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

// Connect keeps its authorized helper between tunnels. Control lines:
//
//	app to helper    launch request, then "resume {…}" or "pause"
//	helper to app    "ready", link statistics, "failure <reason>", "lost", "refused", "stopped"
//
// Every request, including the launch, is answered exactly once. "lost" means
// that its routes, DNS and adapter are gone. "refused" means that the request
// changed nothing, so a tunnel that was running still is. "stopped" is the
// last line. Closing the connection ends the helper.
type resumeRequest struct {
	Phone, Local, Session, Pin, Nonce string
	Index                             int
}

const (
	resumeLimit    = 512
	controlTimeout = 5 * time.Second
)

var cleanupTimeout = 20 * time.Second // Tests wait less.

var errControlData = errors.New("zRelay helper control data")

// readControl returns a request, or nil for "pause". The caller runs as root
// and its peer does not. Anything but the exact encoding that helperLink
// writes is an error, which ends the helper.
func readControl(in *bufio.Reader) (*resumeRequest, error) {
	line, err := in.ReadSlice('\n')
	if err != nil {
		return nil, err
	}
	line = line[:len(line)-1]
	if string(line) == "pause" {
		return nil, nil
	}
	body, ok := bytes.CutPrefix(line, []byte("resume "))
	if !ok || len(line) > resumeLimit {
		return nil, errControlData
	}
	var v resumeRequest
	if json.Unmarshal(body, &v) != nil {
		return nil, errControlData
	}
	// The two ends run the same executable. Canonical encoding also
	// excludes missing, duplicate and unexpected fields.
	if out, err := json.Marshal(v); err != nil || !bytes.Equal(out, body) {
		return nil, errControlData
	}
	return &v, nil
}

// resume keeps everything the administrator allowed. Only the address,
// session and link of the same phone key can change.
func (v networkRequest) resume(q resumeRequest) (networkRequest, error) {
	if q.Pin != v.Pin || q.Nonce != v.Nonce {
		return networkRequest{}, fullUnavailable
	}
	v.Phone, v.Local, v.Session, v.Index = q.Phone, q.Local, q.Session, q.Index
	return v, nil
}

func cleanupFailed(err error) bool {
	var rollback rollbackError
	return errors.As(err, &rollback)
}

func helperFailure(err error) string {
	switch {
	case cleanupFailed(err):
		return "failure rollback"
	case errors.Is(err, errPhoneSilent):
		return "failure link"
	case errors.Is(err, errTunnelRoutes):
		return "failure routes"
	case errors.Is(err, fullUnavailable):
		return "failure approval"
	default:
		return menuFailureCode(err)
	}
}

// controlConn keeps lines whole and gives each its own deadline, although a
// refusal and the statistics of a running tunnel have different writers.
type controlConn struct {
	net.Conn
	mu sync.Mutex
}

func (c *controlConn) line(s string, timeout time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.SetWriteDeadline(time.Now().Add(timeout)); err != nil {
		return err
	}
	defer c.SetWriteDeadline(time.Time{})
	_, err := fmt.Fprintln(c.Conn, s)
	return err
}

func (c *controlConn) stats(v linkStats) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return v.writeTo(c.Conn)
}

// keep serves one authorized phone key until the control connection closes.
func (host tunnelHost) keep(ctx context.Context, c *controlConn, in *bufio.Reader, v networkRequest) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	control := make(chan *resumeRequest)
	go func() {
		defer close(control)
		for {
			q, err := readControl(in)
			if err != nil {
				return
			}
			select {
			case control <- q:
			case <-ctx.Done():
				return
			}
		}
	}()
	say := func(line string) error { return c.line(line, controlTimeout) }
	defer say("stopped")

	var guard stallGuard
	request := v
	for {
		attempt, stop := context.WithCancel(ctx)
		done := make(chan error, 1)
		go func() { done <- host.tunnel(attempt, c, request, &guard) }()
		var next *networkRequest
		var err error
		connected, asked := true, false
		for running := true; running; {
			var q *resumeRequest
			select {
			case err = <-done:
				running = false
				continue
			case q, connected = <-control:
			}
			if q != nil {
				// Check before stopping anything. A refusal changes nothing.
				if next = host.accept(v, *q); next == nil {
					if connected = say("refused") == nil; connected {
						continue
					}
				}
			}
			stop()
			err, asked, running = <-done, true, false
		}
		stop()
		if cleanupFailed(err) {
			say(helperFailure(err))
			return err
		}
		if !connected || ctx.Err() != nil {
			return nil
		}
		if err != nil && !asked && say(helperFailure(err)) != nil {
			return nil
		}
		if say("lost") != nil {
			return nil
		}
		for next == nil {
			select {
			case <-ctx.Done():
				return nil
			case q, ok := <-control:
				if !ok {
					return nil
				}
				if q == nil {
					continue // Nothing to pause.
				}
				if next = host.accept(v, *q); next == nil && say("refused") != nil {
					return nil
				}
			}
		}
		request = *next
	}
}

// accept returns the request to run, or nil. It decides without the phone,
// so only an approval check can still fail an accepted request.
func (host tunnelHost) accept(launch networkRequest, q resumeRequest) *networkRequest {
	v, err := launch.resume(q)
	if err != nil {
		return nil
	}
	if _, _, err := v.resolve(host.links()); err != nil {
		return nil
	}
	return &v
}

// tunnel runs one request. A stalled path is replaced here, without the app.
func (host tunnelHost) tunnel(ctx context.Context, c *controlConn, v networkRequest, guard *stallGuard) error {
	p, r, err := v.resolve(host.links())
	if err != nil {
		return err
	}
	o := tunnelOptions{primary: v.Primary, ui: v.UI, keep: true, stall: guard, before: new(linkStats)}
	for {
		err = host.serve(ctx, p, r, c, o)
		if !errors.Is(err, errPathStalled) || cleanupFailed(err) || ctx.Err() != nil {
			return err
		}
	}
}

// appConn sends requests and the end of the session one after the other. A
// kernel can send a write that races with CloseWrite after the end. The reset
// that follows would drop the last lines of the helper.
type appConn struct {
	*net.TCPConn
	mu sync.Mutex
}

func newAppConn(c *net.TCPConn) *appConn { return &appConn{TCPConn: c} }

func (c *appConn) Write(b []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.TCPConn.Write(b)
}

func (c *appConn) CloseWrite() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.TCPConn.CloseWrite()
}

// helperLink is the app's end of an authorized control connection.
type helperLink struct {
	c        net.Conn
	nonce    string          // of the launch request
	finished <-chan struct{} // the helper is gone
	reports  atomic.Uint64   // link statistics received
	mu       sync.Mutex
	open     int           // requests without an answer
	idle     chan struct{} // closed while there is none
}

func newHelperLink(c net.Conn, nonce string, finished <-chan struct{}) *helperLink {
	return &helperLink{c: c, nonce: nonce, finished: finished, open: 1, idle: make(chan struct{})}
}

func (l *helperLink) write(line string) error {
	if err := l.c.SetWriteDeadline(time.Now().Add(controlTimeout)); err != nil {
		return err
	}
	_, err := fmt.Fprintln(l.c, line)
	return err
}

// resume requests a tunnel. The caller has paused any earlier one, since the
// helper would replace it.
func (l *helperLink) resume(p phone) error {
	v := launchRequest(p)
	b, err := json.Marshal(resumeRequest{Phone: v.Phone, Local: v.Local, Session: v.Session, Pin: v.Pin, Nonce: l.nonce, Index: v.Index})
	if err != nil {
		return err
	}
	l.mu.Lock()
	if l.open == 0 {
		l.idle = make(chan struct{})
	}
	l.open++
	l.mu.Unlock()
	return l.write("resume " + string(b))
}

// pause returns after the helper confirmed that nothing of the tunnel is
// left, or after the helper has ended. Its exit tells how that went.
func (l *helperLink) pause() error {
	if l.waiting() {
		return nil
	}
	l.mu.Lock()
	idle := l.idle
	l.mu.Unlock()
	// A failed write means that the connection is closing already.
	_ = l.write("pause")
	timeout := time.NewTimer(cleanupTimeout)
	defer timeout.Stop()
	select {
	case <-idle:
		return nil
	case <-l.finished:
		return nil
	case <-timeout.C:
		return errMenuRollback
	}
}

func (l *helperLink) pending() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.open
}

func (l *helperLink) waiting() bool { return l != nil && l.pending() == 0 }

// answered takes one "lost" or "refused" from the helper.
func (l *helperLink) answered() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.open == 0 {
		return
	}
	if l.open--; l.open == 0 {
		close(l.idle)
	}
}

type launchFunc = func(context.Context, phone, helperEvents) (func() error, error)

type helperAttempt struct {
	ctx    context.Context
	phone  phone
	status chan error // nil when the tunnel is ready, else why it is gone
}

// keptHelper is one administrator authorization, bound to one phone key. It
// outlives the attempts that use it. The running attempt owns it, and the
// watcher does between attempts.
type keptHelper struct {
	ctx    context.Context
	cancel context.CancelFunc
	pin    string
	asked  phone                      // named in the last request to the helper
	stop   func() error               // ends the process and confirms cleanup
	link   atomic.Pointer[helperLink] // set once the administrator agreed
	user   atomic.Pointer[helperAttempt]
	ended  chan struct{} // the process ended without a request
	reason error         // why, valid once ended is closed
}

// Helper callbacks must never wait for the UI, including during cancellation.
func (h *keptHelper) report(err error) {
	if a := h.user.Load(); a != nil {
		select {
		case a.status <- err:
		default:
		}
	}
}

func (h *keptHelper) over() bool {
	select {
	case <-h.ended:
		return true
	default:
		return h.ctx.Err() != nil
	}
}

// use hands the helper to an attempt. If the administrator prompt is still
// open, the helper first reports on the request that opened it.
func (h *keptHelper) use(a *helperAttempt) error {
	h.user.Store(a)
	if h.link.Load() == nil {
		return nil
	}
	return h.request(a)
}

func (h *keptHelper) request(a *helperAttempt) error {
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
func (h *keptHelper) rest() error {
	h.user.Store(nil)
	if link := h.link.Load(); link != nil {
		return link.pause()
	}
	return nil
}

type helperSlot struct{ helper *keptHelper }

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

// openHelper asks for an administrator. The helper belongs to the session,
// not to the attempt, so losing the link does not take an open prompt away.
func openHelper(session context.Context, launch launchFunc, a *helperAttempt, changed bool, show func(a *helperAttempt, state, detail string)) (*keptHelper, error) {
	ctx, cancel := context.WithCancel(session)
	h := &keptHelper{ctx: ctx, cancel: cancel, pin: a.phone.pin, asked: a.phone, ended: make(chan struct{})}
	h.user.Store(a)
	var once sync.Once
	events := helperEvents{
		changed: changed,
		keep: func(link *helperLink) {
			h.link.Store(link)
			if h.user.Load() == nil {
				_ = link.write("pause") // Authorized between two attempts.
			}
		},
		state: func(ready bool) {
			if ready {
				h.report(nil)
			}
		},
		lost:   h.report,
		failed: func(err error) { once.Do(func() { h.reason = err; close(h.ended) }) },
	}
	if show != nil {
		events.ui = func(state, detail string) {
			if a := h.user.Load(); a != nil && a.ctx.Err() == nil {
				show(a, state, detail)
			}
		}
	}
	stop, err := launch(ctx, a.phone, events)
	if err != nil {
		cancel()
		return nil, err
	}
	h.stop = stop
	return h, nil
}
