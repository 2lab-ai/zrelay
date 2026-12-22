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
	"time"
)

// The Mac menu keeps its authorized helper between tunnels. Control lines:
//
//	app to helper    launch request, then "resume {…}" or "pause"
//	helper to app    "ready", link statistics, "failure <reason>", "lost", "stopped"
//
// Every request ends in one "lost", sent after its routes, DNS and adapter
// are gone. "stopped" is the last line. Closing the connection ends the helper.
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

// keep serves one authorized phone key until the control connection closes.
func (host tunnelHost) keep(ctx context.Context, c net.Conn, in *bufio.Reader, v networkRequest) error {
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
	say := func(line string) error {
		if err := c.SetWriteDeadline(time.Now().Add(controlTimeout)); err != nil {
			return err
		}
		defer c.SetWriteDeadline(time.Time{})
		_, err := fmt.Fprintln(c, line)
		return err
	}
	defer say("stopped")

	var guard stallGuard
	request := v
	for {
		attempt, stop := context.WithCancel(ctx)
		done := make(chan error, 1)
		go func() { done <- host.tunnel(attempt, c, request, &guard) }()
		var q *resumeRequest
		var err error
		connected, asked := true, false
		select {
		case err = <-done:
		case q, connected = <-control:
			asked = true
			stop()
			err = <-done
		}
		stop()
		if cleanupFailed(err) {
			say(helperFailure(err))
			return err
		}
		for {
			if !connected || ctx.Err() != nil {
				return nil
			}
			if err != nil && !asked {
				if say(helperFailure(err)) != nil {
					return nil
				}
			}
			if say("lost") != nil {
				return nil
			}
			for q == nil {
				select {
				case <-ctx.Done():
					return nil
				case q, connected = <-control:
					if !connected {
						return nil
					}
				}
			}
			request, err = v.resume(*q)
			q, asked = nil, false
			if err == nil {
				break
			}
		}
	}
}

// tunnel runs one request. A stalled path is replaced here, without the app.
func (host tunnelHost) tunnel(ctx context.Context, c net.Conn, v networkRequest, guard *stallGuard) error {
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
	mu       sync.Mutex
	idle     chan struct{} // closed while no tunnel is requested
}

func (l *helperLink) write(line string) error {
	if err := l.c.SetWriteDeadline(time.Now().Add(controlTimeout)); err != nil {
		return err
	}
	_, err := fmt.Fprintln(l.c, line)
	return err
}

// resume requests a tunnel. The caller has paused any earlier one.
func (l *helperLink) resume(p phone) error {
	v := launchRequest(p)
	b, err := json.Marshal(resumeRequest{Phone: v.Phone, Local: v.Local, Session: v.Session, Pin: v.Pin, Nonce: l.nonce, Index: v.Index})
	if err != nil {
		return err
	}
	l.mu.Lock()
	l.idle = make(chan struct{})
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

func (l *helperLink) waiting() bool {
	if l == nil {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	select {
	case <-l.idle:
		return true
	default:
		return false
	}
}

func (l *helperLink) lost() {
	l.mu.Lock()
	defer l.mu.Unlock()
	select {
	case <-l.idle:
	default:
		close(l.idle)
	}
}
