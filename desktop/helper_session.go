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

// The Mac menu keeps its authorized helper between tunnels. Control lines:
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
	cleanupTimeout = 20 * time.Second
)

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
