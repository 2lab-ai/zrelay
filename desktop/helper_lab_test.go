package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.zx2c4.com/wireguard/tun"
)

// An adapter without a kernel interface. Read blocks until it is closed.
type idleTUN struct {
	tun.Device
	done   chan struct{}
	events chan tun.Event
	close  func()
}

func (*idleTUN) Name() (string, error)      { return "utun9", nil }
func (*idleTUN) BatchSize() int             { return 1 }
func (d *idleTUN) Events() <-chan tun.Event { return d.events }
func (d *idleTUN) Close() error             { d.close(); return nil }
func (d *idleTUN) Read([][]byte, []int, int) (int, error) {
	<-d.done
	return 0, os.ErrClosed
}
func (*idleTUN) Write(b [][]byte, _ int) (int, error) { return len(b), nil }

// stubHost stands in for the phone, the adapter and the route table. The
// helper that uses it is the production one.
type stubHost struct {
	t       *testing.T
	links   atomic.Pointer[linkTable]
	blinks  atomic.Int32
	answer  atomic.Int64 // proofResult
	took    atomic.Int64 // time.Duration
	session atomic.Value // the only session the phone signs for
	ticks   chan time.Time

	kill                             atomic.Pointer[context.CancelFunc] // SIGTERM for the launched helper
	proofs, opened, adapters, routes atomic.Int32
	routeError, restoreError         atomic.Pointer[error]
	sessions                         chan *packetSession

	available                  atomic.Bool
	published, released, owner atomic.Int32
	releaseError               atomic.Pointer[error]
}

func newStubHost(t *testing.T, p phone) *stubHost {
	f := &stubHost{t: t, ticks: make(chan time.Time), sessions: make(chan *packetSession, 16)}
	f.links.Store(&linkTable{p.link: sampleNetwork()})
	f.answer.Store(int64(approvalProof))
	f.took.Store(int64(20 * time.Millisecond))
	f.session.Store(p.session)
	f.available.Store(true)
	return f
}

func failure(p *atomic.Pointer[error]) error {
	if e := p.Load(); e != nil {
		return *e
	}
	return nil
}

// table is empty while blinks lasts, like a failed interface lookup.
func (f *stubHost) table() linkTable {
	if f.blinks.Add(-1) >= 0 {
		return linkTable{}
	}
	return *f.links.Load()
}

func (f *stubHost) host() tunnelHost {
	return tunnelHost{
		links: f.table,
		prove: func(_ context.Context, p phone, _ *net.IPNet, approval bool) (proofResult, time.Duration) {
			f.proofs.Add(1)
			if !approval {
				f.t.Error("the helper skipped the approval check")
			}
			answer := proofResult(f.answer.Load())
			if answer == invalidProof || p.session != f.session.Load() {
				return invalidProof, 0
			}
			return answer, time.Duration(f.took.Load())
		},
		capabilities: func(context.Context, phone) (int, bool, bool) { return muxMaxFlows, false, true },
		open: func() (tun.Device, error) {
			f.opened.Add(1)
			f.adapters.Add(1)
			d := &idleTUN{done: make(chan struct{}), events: make(chan tun.Event)}
			d.close = sync.OnceFunc(func() { f.adapters.Add(-1); close(d.done); close(d.events) })
			return d, nil
		},
		session: func(ctx context.Context, r relay) *packetSession {
			s := newPacketSession(ctx, r)
			f.sessions <- s
			return s
		},
		routes: func(routeDevice, phone) (func() error, error) {
			if err := failure(&f.routeError); err != nil {
				return nil, err
			}
			f.routes.Add(1)
			return sync.OnceValue(func() error { f.routes.Add(-1); return failure(&f.restoreError) }), nil
		},
		primary: func(context.Context, string, phone) (func() error, func() bool, error) {
			if !f.available.Load() {
				return nil, nil, os.ErrExist
			}
			id := f.published.Add(1)
			f.owner.Store(id)
			return func() error {
				f.released.Add(1)
				f.owner.CompareAndSwap(id, 0)
				return failure(&f.releaseError)
			}, func() bool { return f.owner.Load() == id }, nil
		},
		ticks: func() (<-chan time.Time, func()) { return f.ticks, func() {} },
	}
}

// clean fails if anything of a tunnel is left on the system.
func (f *stubHost) clean() {
	f.t.Helper()
	if f.routes.Load() != 0 || f.adapters.Load() != 0 || f.published.Load() != f.released.Load() {
		f.t.Fatalf("left behind: routes=%d adapters=%d primary=%d", f.routes.Load(), f.adapters.Load(), f.published.Load()-f.released.Load())
	}
}

// helperLab is the app's end of a control connection to a running helper.
type helperLab struct {
	*stubHost
	p      phone
	launch networkRequest
	c      *net.TCPConn
	lines  chan string
	rows   chan linkStats
	done   chan error
	now    time.Time
}

func newHelperLab(t *testing.T, edit func(*networkRequest)) *helperLab {
	t.Helper()
	p := verifiedTestPeer()
	p.full = true
	h := &helperLab{stubHost: newStubHost(t, p), p: p, lines: make(chan string, 32), rows: make(chan linkStats, 32),
		done: make(chan error, 1), now: time.Now(),
		launch: networkRequest{Phone: "192.168.169.17:8877", Local: p.link.address, Session: p.session, Pin: p.pin,
			Nonce: strings.Repeat("f", 32), Lang: "en", Index: p.link.index, UI: true, Keep: true}}
	if edit != nil {
		edit(&h.launch)
	}
	listener := localTCP(t)
	c, err := net.DialTCP("tcp4", nil, listener.Addr().(*net.TCPAddr))
	if err != nil {
		t.Fatal(err)
	}
	h.c = c
	root, err := listener.AcceptTCP()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	exited := make(chan struct{})
	go func() {
		defer close(exited)
		defer root.Close()
		h.done <- h.host().run(ctx, root, bufio.NewReaderSize(root, 2048), h.launch)
	}()
	go func() {
		defer close(h.lines)
		in := bufio.NewReader(c)
		for {
			line, err := in.ReadString('\n')
			if err != nil {
				return
			}
			line = strings.TrimSuffix(line, "\n")
			if row, ok := strings.CutPrefix(line, linkStatsPrefix); ok {
				var v linkStats
				if err := json.Unmarshal([]byte(row), &v); err != nil {
					t.Error("invalid stats row")
				}
				h.rows <- v
				continue
			}
			h.lines <- line
		}
	}()
	t.Cleanup(func() {
		cancel()
		c.Close()
		select {
		case <-exited:
		case <-time.After(5 * time.Second):
			t.Error("helper did not exit")
		}
	})
	return h
}

func (h *helperLab) want(lines ...string) {
	h.t.Helper()
	for _, want := range lines {
		select {
		case got := <-h.lines:
			if got != want {
				h.t.Fatalf("control line %q, wanted %q", got, want)
			}
		case <-time.After(5 * time.Second):
			h.t.Fatalf("timeout waiting for %q", want)
		}
	}
}

func (h *helperLab) row() linkStats {
	h.t.Helper()
	select {
	case v := <-h.rows:
		return v
	case got := <-h.lines:
		h.t.Fatalf("control line %q, wanted link stats", got)
	case <-time.After(5 * time.Second):
		h.t.Fatal("timeout waiting for link stats")
	}
	return linkStats{}
}

func (h *helperLab) tick(after time.Duration) {
	h.t.Helper()
	h.now = h.now.Add(after)
	select {
	case h.ticks <- h.now:
	case got := <-h.lines:
		h.t.Fatalf("control line %q, wanted a running tunnel", got)
	case <-time.After(5 * time.Second):
		h.t.Fatal("tunnel is not checking the phone")
	}
}

func (h *helperLab) write(line string) {
	h.t.Helper()
	if _, err := fmt.Fprint(h.c, line); err != nil {
		h.t.Fatal(err)
	}
}

func (h *helperLab) exit() error {
	h.t.Helper()
	select {
	case err := <-h.done:
		return err
	case <-time.After(5 * time.Second):
		h.t.Fatal("helper is still running")
	}
	return nil
}

func (h *helperLab) idle() {
	h.t.Helper()
	select {
	case err := <-h.done:
		h.t.Fatal("helper ended instead of waiting", err)
	case got := <-h.lines:
		h.t.Fatalf("unexpected control line %q", got)
	case <-time.After(30 * time.Millisecond):
	}
}

// runHelper is the privileged process for tests that start it through the
// launcher, including the request digest check.
func (f *stubHost) runHelper(host tunnelHost, port, hash string) error {
	c, err := net.DialTimeout("tcp4", "127.0.0.1:"+port, 2*time.Second)
	if err != nil {
		return err
	}
	defer c.Close()
	fmt.Fprintln(c, hash)
	in := bufio.NewReaderSize(c, 2048)
	data, err := in.ReadSlice('\n')
	if err != nil {
		return err
	}
	var v networkRequest
	if fmt.Sprintf("%x", sha256.Sum256(data[:len(data)-1])) != hash || json.Unmarshal(data, &v) != nil {
		return os.ErrInvalid
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	f.kill.Store(&cancel)
	return host.run(ctx, c, in, v)
}
