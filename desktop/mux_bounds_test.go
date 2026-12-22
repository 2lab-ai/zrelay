package main

import (
	"bytes"
	"context"
	"io"
	"net"
	"testing"
	"time"
)

const (
	mostFrames = muxQueueFrames - muxMaxOpening
	timeToSend = 15 * time.Second
)

// recordConn accepts everything at once and notes how much time each write had.
type recordConn struct {
	net.Conn
	clock    *testClock
	sent     bytes.Buffer
	deadline time.Time
	left     []time.Duration
}

func (c *recordConn) SetWriteDeadline(t time.Time) error { c.deadline = t; return nil }
func (c *recordConn) Close() error                       { return nil }
func (c *recordConn) Write(p []byte) (int, error) {
	c.left = append(c.left, c.deadline.Sub(c.clock.now()))
	return c.sent.Write(p)
}

func (l *muxLab) record() *recordConn {
	r := &recordConn{clock: l.clock}
	l.c.conn = r
	return r
}

// work runs the writer until it would sleep.
func (l *muxLab) work(w *muxWriter) {
	l.t.Helper()
	for {
		more, err := w.step()
		if err != nil {
			l.t.Fatal(err)
		}
		if !more {
			return
		}
	}
}

func (l *muxLab) reset(s *muxStream) {
	l.c.mu.Lock()
	defer l.c.mu.Unlock()
	s.frameLocked(muxReset, nil)
}

// The writer has taken a query, and the phone resets the only other flow with
// something to send. The query must not wait for the next frame to come along,
// and a write after a long silence must have its full time.
func TestMuxResetBetweenFrames(t *testing.T) {
	l := newMuxLab(t)
	conn := l.record()
	query, other := l.stream(true), l.stream(false)
	l.write(query, []byte("query"))
	l.write(other, make([]byte, 100))
	w := l.c.writer()
	if more, err := w.step(); !more || err != nil {
		t.Fatal(more, err)
	}
	l.reset(other)
	l.work(w)
	if !bytes.Contains(conn.sent.Bytes(), []byte("query")) {
		t.Error("the writer went to sleep on a query it had taken")
	}
	l.clock.advance(time.Minute)
	l.write(query, []byte("again"))
	l.work(w)
	if !bytes.HasSuffix(conn.sent.Bytes(), []byte("again")) {
		t.Error("nothing was sent after the pause")
	}
	for i, left := range conn.left {
		if left < timeToSend-time.Second {
			t.Errorf("write %d had %v left", i, left)
		}
	}
}

// A batch that takes long to collect must not leave a stale deadline behind.
func TestMuxEveryWriteHasItsFullTime(t *testing.T) {
	l := newMuxLab(t)
	conn := l.record()
	first, second := l.stream(true), l.stream(true)
	l.write(first, make([]byte, 1000))
	l.write(second, make([]byte, maxDatagram))
	w := l.c.writer()
	for {
		more, err := w.step()
		if err != nil {
			t.Fatal(err)
		}
		if !more {
			break
		}
		l.clock.advance(time.Minute)
	}
	if want := 1000 + maxDatagram + 14; conn.sent.Len() != want {
		t.Fatalf("sent %d of %d bytes", conn.sent.Len(), want)
	}
	for i, left := range conn.left {
		if left < timeToSend-time.Second {
			t.Fatalf("write %d had %v left", i, left)
		}
	}
}

// The carrier ends after a flow chose it and before the flow is registered.
func TestMuxDeadCarrierReturnsPort(t *testing.T) {
	l := newMuxLab(t)
	l.client.lanes[muxCarriers-1].carrier = l.c
	l.c.mu.Lock()
	l.c.err = io.ErrUnexpectedEOF
	l.c.mu.Unlock()
	if _, err := l.client.openUDPFrom(context.Background(), "192.0.2.1:443", 52000); err != io.ErrUnexpectedEOF {
		t.Fatal("open on a dead carrier", err)
	}
	l.c.mu.Lock()
	defer l.c.mu.Unlock()
	if len(l.c.ports) != 0 {
		t.Fatalf("port still claimed: %v", l.c.ports)
	}
}

func (l *muxLab) within(what string) {
	l.t.Helper()
	l.c.mu.Lock()
	defer l.c.mu.Unlock()
	if l.c.frames > mostFrames || l.c.queued > muxQueueBytes {
		l.t.Fatalf("%s: %d frames, %d bytes queued", what, l.c.frames, l.c.queued)
	}
}

func (l *muxLab) queuedOf(s *muxStream) int {
	l.c.mu.Lock()
	defer l.c.mu.Unlock()
	return len(s.out)
}

// Thousands of flows start at once, as in a peer-to-peer app or a port scan.
// The caps hold for the carrier as a whole, and not only for each flow.
func TestMuxManyFlowsStayWithinCaps(t *testing.T) {
	for name, size := range map[string]int{"small": 40, "full packets": 1300, "largest": maxDatagram} {
		t.Run(name, func(t *testing.T) {
			l := newMuxLab(t)
			for i := range 5000 {
				s := l.stream(true)
				for range 1 + i%3 {
					if n, err := s.Write(make([]byte, size)); n != size || err != nil {
						t.Fatal(n, err)
					}
				}
				l.within(name)
			}
			// Opens have their own bound, on top of the data.
			l.c.mu.Lock()
			for range muxMaxOpening {
				l.c.queueLocked(muxOpenTCP, l.c.lastID, make([]byte, 6))
			}
			frames := l.c.frames
			l.c.mu.Unlock()
			if frames > muxQueueFrames {
				t.Fatalf("%d frames with all opens waiting", frames)
			}
		})
	}
}

// At the cap the longest queue gives way. If all are short, waiting datagrams
// give way once they are old, and until then the new one is lost.
func TestMuxWhoGivesWay(t *testing.T) {
	crowd := func(l *muxLab) (first *muxStream) {
		first = l.stream(true)
		l.write(first, make([]byte, 40))
		for range 2 * mostFrames {
			if _, err := l.stream(true).Write(make([]byte, 40)); err != nil {
				t.Fatal(err)
			}
		}
		return first
	}
	t.Run("long queue", func(t *testing.T) {
		l := newMuxLab(t)
		bulk := l.stream(true)
		for i := range muxDatagrams {
			l.write(bulk, datagram(i, 1300))
		}
		for l.queuedOf(bulk) > 100 {
			if _, err := l.stream(true).Write(make([]byte, 40)); err != nil {
				t.Fatal(err)
			}
			l.within("crowd")
		}
		query := l.stream(true)
		l.write(query, []byte("query"))
		if l.queuedOf(query) != 1 || l.queuedOf(bulk) != 99 {
			t.Fatalf("query %d, bulk %d frames", l.queuedOf(query), l.queuedOf(bulk))
		}
		if n := bulk.out[len(bulk.out)-1].b; !bytes.Equal(n[7:], datagram(muxDatagrams-1, 1300)) {
			t.Fatal("the bulk flow lost its newest datagram")
		}
	})
	t.Run("short queues", func(t *testing.T) {
		l := newMuxLab(t)
		first := crowd(l)
		query := l.stream(true)
		l.write(query, []byte("query"))
		if l.queuedOf(first) != 1 || l.queuedOf(query) != 0 {
			t.Fatal("a datagram that just arrived pushed out another one")
		}
		l.clock.advance(muxDatagramAge + time.Millisecond)
		l.write(query, []byte("query"))
		if l.queuedOf(first) != 0 || l.queuedOf(query) != 1 {
			t.Fatal("an old datagram kept a new one out")
		}
		l.within("after")
	})
}

// UDP and TCP share a carrier when the phone has none left for UDP. Neither
// may fill it so far that the other gets nothing through.
func TestMuxSharedCarrierHasRoomForBoth(t *testing.T) {
	t.Run("TCP beside many datagrams", func(t *testing.T) {
		l := newMuxLab(t)
		for range 3 * mostFrames {
			if _, err := l.stream(true).Write(make([]byte, 40)); err != nil {
				t.Fatal(err)
			}
		}
		l.write(l.stream(false), make([]byte, muxTCPFrame))
		l.within("TCP added")
	})
	for _, size := range []int{1, muxTCPFrame} {
		l := newMuxLab(t)
		for !l.full() {
			s := l.stream(false)
			for sent := 0; sent < 4 && !l.full(); sent++ {
				l.write(s, make([]byte, size))
			}
		}
		query := l.stream(true)
		l.write(query, []byte("query"))
		if l.queuedOf(query) != 1 {
			t.Fatalf("a query was lost behind TCP frames of %d bytes", size)
		}
		l.within("query added")
	}
}

// Past half of the carrier's queue a flow still keeps one packet's worth, so
// the pairs that lookups and handshakes send are not split.
func TestMuxCrowdedCarrierKeepsPairs(t *testing.T) {
	l := newMuxLab(t)
	for range muxQueueFrames / 2 / muxDatagrams {
		s := l.stream(true)
		for i := range muxDatagrams {
			l.write(s, datagram(i, 1300))
		}
	}
	lookup, handshake, steady, large := l.stream(true), l.stream(true), l.stream(true), l.stream(true)
	l.write(lookup, []byte("A"))
	l.write(lookup, []byte("AAAA"))
	l.write(handshake, datagram(0, 1250))
	l.write(handshake, datagram(1, 1250))
	for i := range 50 {
		l.write(steady, datagram(i, 1250))
	}
	l.write(large, datagram(0, 4000)) // arrived in fragments
	l.write(large, datagram(1, 4000))
	if n := l.queuedOf(lookup); n != 2 {
		t.Errorf("%d of 2 lookups kept", n)
	}
	if n := l.queuedOf(handshake); n != 2 {
		t.Errorf("%d of 2 handshake packets kept", n)
	}
	if n := l.queuedOf(steady); n != 2 {
		t.Errorf("a steady flow has %d datagrams waiting", n)
	}
	if n := l.queuedOf(large); n != 2 {
		t.Errorf("%d of 2 large datagrams kept", n)
	}
}

// An app that closes thousands of flows at once queues as many resets. They
// have their own bound and leave quickly, so they cost other flows nothing.
func TestMuxControlBurstKeepsDatagrams(t *testing.T) {
	l := newMuxLab(t)
	bulk := l.stream(true)
	for i := range 100 {
		l.write(bulk, datagram(i, 1300))
	}
	for range 2 * muxQueueFrames {
		l.stream(true).Close()
	}
	query := l.stream(true)
	l.write(query, []byte("query"))
	if n, q := l.queuedOf(bulk), l.queuedOf(query); n != 100 || q != 1 {
		t.Fatalf("%d of 100 datagrams and %d of 1 query left", n, q)
	}
	if l.full() {
		t.Fatal("resets keep TCP waiting")
	}
}
