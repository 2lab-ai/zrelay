package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"gvisor.dev/gvisor/pkg/tcpip/header"
)

// testClock lets a test decide how long frames have waited.
type testClock struct {
	start  time.Time
	passed atomic.Int64
}

func newTestClock() *testClock               { return &testClock{start: time.Now()} }
func (c *testClock) now() time.Time          { return c.start.Add(time.Duration(c.passed.Load())) }
func (c *testClock) advance(d time.Duration) { c.passed.Add(int64(d)) }

type muxLab struct {
	t      *testing.T
	client *muxClient
	clock  *testClock
	c      *muxCarrier
	peer   net.Conn
	next   uint32
}

// A carrier without a writer. Frames only leave once the test calls send.
func newMuxLab(t *testing.T) *muxLab {
	t.Helper()
	conn, peer := net.Pipe()
	l := &muxLab{t: t, client: newMuxClient(context.Background(), relay{udpSource: true}, 32768), clock: newTestClock(), peer: peer}
	l.client.now = l.clock.now
	l.c = &muxCarrier{client: l.client, udpSource: true, conn: conn, stopHook: func() bool { return true },
		streams: make(map[uint32]*muxStream), wake: make(chan struct{}, 1), done: make(chan struct{})}
	t.Cleanup(func() { l.c.stop(context.Canceled); l.client.Close(); peer.Close() })
	return l
}

func (l *muxLab) stream(udp bool) *muxStream {
	l.c.mu.Lock()
	defer l.c.mu.Unlock()
	l.c.lastID++
	s := &muxStream{c: l.c, id: l.c.lastID, udp: udp, ready: true, send: muxCredit, recv: muxCredit}
	l.c.streams[s.id] = s
	l.client.live.Add(1)
	return s
}

// datagram numbers a payload of n bytes so that a test can tell which arrived.
func datagram(i, n int) []byte {
	return append(binary.BigEndian.AppendUint32(nil, uint32(i)), make([]byte, n-4)...)
}

func (l *muxLab) write(s *muxStream, p []byte) {
	l.t.Helper()
	if err := within(func() error { _, err := s.Write(p); return err }); err != nil {
		l.t.Fatalf("stream %d: %v", s.id, err)
	}
}

func (l *muxLab) full() bool {
	l.c.mu.Lock()
	defer l.c.mu.Unlock()
	return l.c.fullLocked()
}

// fill leaves the carrier without room for more TCP data.
func (l *muxLab) fill() *muxStream {
	l.t.Helper()
	s := l.stream(false)
	for !l.full() {
		l.write(s, []byte{0})
	}
	return s
}

var errStuck = errors.New("blocked behind the carrier's own backlog")

func within(f func() error) error {
	done := make(chan error, 1)
	go func() { done <- f() }()
	select {
	case err := <-done:
		return err
	case <-time.After(3 * time.Second):
		return errStuck
	}
}

func (l *muxLab) send() { go l.c.writeLoop() }

type sentFrame struct {
	typ  byte
	id   uint32
	body []byte
}

func (f sentFrame) number() int { return int(binary.BigEndian.Uint32(f.body)) }

func readSentFrame(t *testing.T, c net.Conn) sentFrame {
	t.Helper()
	c.SetReadDeadline(time.Now().Add(3 * time.Second))
	var h [7]byte
	if _, err := io.ReadFull(c, h[:]); err != nil {
		t.Fatal("expected another frame", err)
	}
	f := sentFrame{h[0], binary.BigEndian.Uint32(h[1:]), make([]byte, binary.BigEndian.Uint16(h[5:]))}
	if _, err := io.ReadFull(c, f.body); err != nil {
		t.Fatal(err)
	}
	return f
}

func (l *muxLab) frame() sentFrame { l.t.Helper(); return readSentFrame(l.t, l.peer) }

// drained checks that nothing is left and no byte was counted twice or lost.
func (l *muxLab) drained() {
	l.t.Helper()
	end := time.Now().Add(3 * time.Second)
	for {
		l.c.mu.Lock()
		queued := l.c.queued
		l.c.mu.Unlock()
		if queued == 0 {
			break
		}
		if queued < 0 || time.Now().After(end) {
			l.t.Fatalf("%d bytes still counted as queued", queued)
		}
		time.Sleep(time.Millisecond)
	}
	marker := l.stream(true)
	l.write(marker, []byte("end"))
	if f := l.frame(); f.id != marker.id || string(f.body) != "end" {
		l.t.Fatalf("unexpected frame type %d on stream %d after the backlog", f.typ, f.id)
	}
}

// A sender that outruns the link loses its oldest datagrams. It never waits,
// it never takes the room that TCP needs, and the newest datagram survives.
func TestMuxDatagramsNeverBlock(t *testing.T) {
	l := newMuxLab(t)
	const total = 5000
	senders := []*muxStream{l.stream(true), l.stream(true), l.stream(true)}
	if err := within(func() error {
		for i := range total {
			for _, s := range senders {
				if _, err := s.Write(datagram(i, 1300)); err != nil {
					return err
				}
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	tcp := l.stream(false)
	l.write(tcp, bytes.Repeat([]byte("t"), muxCredit))
	l.send()
	last, received := map[uint32]int{}, 0
	for received < muxCredit || last[1] != total-1 || last[2] != total-1 || last[3] != total-1 {
		f := l.frame()
		if f.id == tcp.id {
			received += len(f.body)
			continue
		}
		if n, seen := last[f.id]; seen && f.number() <= n {
			t.Fatalf("stream %d: datagram %d after %d", f.id, f.number(), n)
		}
		last[f.id] = f.number()
	}
	l.drained()
}

// A backlog on this laptop says nothing about the phone, so it must not be
// reported as a busy phone, and it must not delay the open either.
func TestMuxFullCarrierStillOpens(t *testing.T) {
	for _, tcp := range []bool{false, true} {
		t.Run(fmt.Sprintf("tcp=%t", tcp), func(t *testing.T) {
			l := newMuxLab(t)
			l.client.lanes[0].carrier, l.client.lanes[muxCarriers-1].carrier = l.c, l.c
			bulk := l.fill()
			opened := make(chan error, 1)
			go func() {
				var err error
				if tcp {
					_, err = l.client.openTCP(context.Background(), "192.0.2.1:443")
				} else {
					_, err = l.client.openUDPFrom(context.Background(), "192.0.2.1:53", 52000)
				}
				opened <- err
			}()
			for end := time.Now().Add(3 * time.Second); ; time.Sleep(time.Millisecond) {
				l.c.mu.Lock()
				asked := l.c.lastID == bulk.id+1
				l.c.mu.Unlock()
				if asked {
					break
				}
				select {
				case err := <-opened:
					t.Fatalf("refused by a local backlog: %v", err)
				default:
				}
				if time.Now().After(end) {
					t.Fatal("open is still waiting")
				}
			}
			l.send()
			if f := l.frame(); f.id != bulk.id+1 || f.typ != muxOpenTCP && f.typ != muxOpenUDPSource {
				t.Fatalf("frame type %d of stream %d overtook the open", f.typ, f.id)
			}
		})
	}
}

// The UDP carrier is stuck. A new UDP flow and then a new TCP connection
// arrive from the laptop. The TCP carrier is healthy and must be used at once.
func TestPacketTCPBesideStuckUDP(t *testing.T) {
	l := newMuxLab(t)
	bulk := l.stream(true)
	for i := range muxQueueFrames - muxMaxOpening {
		l.write(bulk, datagram(i, 1300))
	}
	phone := localTCP(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := newPacketSession(ctx, relay{addr: phone.Addr().String(), muxCapacity: 32768, udpSource: true})
	l.c.client = s.mux
	s.mux.lanes[muxCarriers-1].carrier = l.c
	d := &memoryTUN{inbound: make(chan []byte, 1), outbound: make(chan []byte, 1), done: make(chan struct{})}
	t.Cleanup(func() { close(d.done) })
	startForward(t, func(run context.Context) error { stop := context.AfterFunc(run, cancel); defer stop(); return s.run(d) })
	d.inbound <- pressureDatagram(51900, 443, "new")
	for end := time.Now().Add(3 * time.Second); ; time.Sleep(time.Millisecond) {
		// Either outcome of the UDP open is visible here.
		l.c.mu.Lock()
		asked := l.c.lastID
		l.c.mu.Unlock()
		if v := s.snapshot(); v.Busy != 0 || asked == bulk.id+1 {
			break
		}
		if time.Now().After(end) {
			t.Fatal("UDP flow never reached its carrier")
		}
	}
	d.inbound <- laptopTCP(header.TCPFlagSyn, 10, 0, "")
	c := acceptMuxCarrier(t, phone)
	expectMuxFrame(t, c, muxOpenTCP, 1, "\x01\x01\x01\x01\xff\xff")
	if v := s.snapshot(); v.Busy != 0 {
		t.Fatalf("local backlog counted as %d refusals by the phone", v.Busy)
	}
}

// Old datagrams make room for new ones of the same flow. TCP data is never
// dropped, and neither is a lone query, however long the link was silent.
func TestMuxStaleDatagrams(t *testing.T) {
	l := newMuxLab(t)
	udp, tcp, dns := l.stream(true), l.stream(false), l.stream(true)
	for i := range 100 {
		l.write(udp, datagram(i, 1300))
	}
	l.write(tcp, bytes.Repeat([]byte("t"), muxCredit))
	l.write(dns, []byte("A"))
	l.write(dns, []byte("AAAA"))
	l.clock.advance(muxDatagramAge - time.Millisecond)
	for i := 100; i < 200; i++ {
		l.write(udp, datagram(i, 1300))
	}
	l.clock.advance(2 * time.Millisecond)
	l.send()
	want, received, queries := 100, 0, ""
	for want < 200 || received < muxCredit || queries != "AAAAA" {
		switch f := l.frame(); f.id {
		case udp.id:
			if f.number() != want {
				t.Fatalf("datagram %d arrived, expected %d", f.number(), want)
			}
			want++
		case tcp.id:
			received += len(f.body)
		case dns.id:
			queries += string(f.body)
		}
	}
	if tcp.send != 0 {
		t.Fatalf("dropped datagrams changed the TCP credit to %d", tcp.send)
	}
	l.drained()
}

// Two flows already have a long backlog. Whatever starts now goes ahead of
// it, while each of the two still arrives complete and in order.
func TestMuxNewWorkPassesBacklog(t *testing.T) {
	l := newMuxLab(t)
	l.client.lanes[0].carrier = l.c
	bulk, upload, reader, closing, ending := l.stream(true), l.stream(false), l.stream(false), l.stream(false), l.stream(false)
	const datagrams = 300
	for i := range datagrams {
		l.write(bulk, datagram(i, 1300))
	}
	sent := make([]byte, muxCredit)
	for i := range sent {
		sent[i] = byte(i / 251)
	}
	l.write(upload, sent)
	l.send()
	var received []byte
	next, before := 0, 0
	take := func(f sentFrame) bool {
		switch f.id {
		case bulk.id:
			if f.number() != next {
				t.Fatalf("datagram %d arrived, expected %d", f.number(), next)
			}
			next++
		case upload.id:
			received = append(received, f.body...)
		default:
			return false
		}
		return true
	}
	for next < 20 {
		take(l.frame())
	}

	dns := l.stream(true)
	l.write(dns, []byte("query"))
	l.c.mu.Lock()
	reader.frameLocked(muxData, []byte("reply"))
	l.c.mu.Unlock()
	if _, err := reader.readPacket(9); err != nil {
		t.Fatal(err)
	}
	closing.Close()
	ending.CloseWrite()
	go l.client.openTCP(context.Background(), "192.0.2.1:443")
	for end := time.Now().Add(3 * time.Second); ; time.Sleep(time.Millisecond) {
		l.c.mu.Lock()
		asked := l.c.lastID == dns.id+1
		l.c.mu.Unlock()
		if asked {
			break
		}
		if time.Now().After(end) {
			t.Fatal("open is still waiting")
		}
	}

	want := map[uint32]byte{dns.id: muxData, reader.id: muxWindow, closing.id: muxReset, ending.id: muxFin, dns.id + 1: muxOpenTCP}
	for len(want) > 0 {
		f := l.frame()
		if take(f) {
			// What the writer had already taken cannot be recalled.
			if before += len(f.body); before > 4*muxTCPFrame {
				t.Fatalf("%d bytes of backlog sent first, still waiting for %v", before, want)
			}
			continue
		}
		if want[f.id] != f.typ {
			t.Fatalf("frame type %d on stream %d", f.typ, f.id)
		}
		delete(want, f.id)
	}
	for next < datagrams || len(received) < len(sent) {
		take(l.frame())
	}
	if !bytes.Equal(received, sent) {
		t.Fatal("upload changed on the way")
	}
	l.drained()
}

// Flows that never have more than one datagram waiting keep the link busy on
// their own. An upload and a bulk UDP flow must still get their share.
func TestMuxQueueIsFair(t *testing.T) {
	l := newMuxLab(t)
	bulk, upload := l.stream(true), l.stream(false)
	for i := range 200 {
		l.write(bulk, datagram(i, 1300))
	}
	l.write(upload, make([]byte, muxCredit))
	chatty := map[uint32]*muxStream{}
	for range 64 {
		s := l.stream(true)
		chatty[s.id] = s
		l.write(s, datagram(0, 1000))
	}
	l.send()
	datagrams, uploaded, other := 0, 0, 0
	for datagrams < 200 || uploaded < muxCredit {
		f := l.frame()
		switch f.id {
		case bulk.id:
			datagrams++
		case upload.id:
			uploaded += len(f.body)
		default:
			if other += len(f.body); other > 4<<20 {
				t.Fatalf("starved: %d of 200 datagrams and %d upload bytes after %d other bytes", datagrams, uploaded, other)
			}
			l.write(chatty[f.id], datagram(0, 1000))
		}
	}
}

// Nobody reads the data of a stream that was reset, so it is not sent. An
// orderly close still delivers everything first.
func TestMuxCloseWithBacklog(t *testing.T) {
	l := newMuxLab(t)
	reset, orderly := l.stream(false), l.stream(false)
	l.write(reset, make([]byte, muxCredit))
	l.write(orderly, bytes.Repeat([]byte("o"), muxCredit))
	reset.Close()
	orderly.CloseWrite()
	l.c.mu.Lock()
	orderly.frameLocked(muxFin, nil)
	l.c.mu.Unlock()
	orderly.Close()
	l.send()
	if f := l.frame(); f.typ != muxReset || f.id != reset.id {
		t.Fatalf("frame type %d of stream %d sent before the reset", f.typ, f.id)
	}
	for received := 0; ; {
		f := l.frame()
		if f.id != orderly.id || f.typ != muxData && f.typ != muxFin {
			t.Fatalf("frame type %d on stream %d", f.typ, f.id)
		}
		if f.typ == muxFin {
			if received != muxCredit {
				t.Fatalf("closed after %d bytes", received)
			}
			break
		}
		received += len(f.body)
	}
	l.drained()
}

// Dropping a backlog wakes a writer that waited for room on the carrier.
func TestMuxResetWakesWriter(t *testing.T) {
	l := newMuxLab(t)
	bulk := l.fill()
	waiting := l.stream(false)
	done := make(chan error, 1)
	go func() { _, err := waiting.Write([]byte("w")); done <- err }()
	for end := time.Now().Add(3 * time.Second); ; time.Sleep(time.Millisecond) {
		l.c.mu.Lock()
		parked := l.c.space != nil
		l.c.mu.Unlock()
		if parked {
			break
		}
		if time.Now().After(end) {
			t.Fatal("the carrier accepted more than its limit")
		}
	}
	bulk.Close()
	if err := within(func() error { return <-done }); err != nil {
		t.Fatal(err)
	}
}

// The wait for the kernel only improves the order of frames. A link that is
// slow to empty the kernel's buffer is not a dead one.
func TestMuxSlowKernelIsNotFailure(t *testing.T) {
	l := newMuxLab(t)
	waits := 0
	l.c.room = func(int) error { waits++; return os.ErrDeadlineExceeded }
	s := l.stream(false)
	l.write(s, make([]byte, muxCredit))
	l.send()
	for received := 0; received < muxCredit; {
		received += len(l.frame().body)
	}
	l.drained()
	if waits < 4 {
		t.Fatalf("asked the kernel %d times", waits)
	}
}

// Time spent in the local queue is part of what an app waits for, so the
// stall check must see all of it.
func TestMuxPathSamplesIncludeQueue(t *testing.T) {
	l := newMuxLab(t)
	l.client.paths = new(pathLog)
	l.client.lanes[0].carrier, l.client.lanes[muxCarriers-1].carrier = l.c, l.c
	bulk := l.stream(true)
	for i := range 400 {
		l.write(bulk, datagram(i, 1300))
	}
	go l.client.openTCP(context.Background(), "192.0.2.1:443")
	dns := l.stream(true)
	dns.dns = true
	l.write(dns, []byte("query"))
	for end := time.Now().Add(3 * time.Second); ; time.Sleep(time.Millisecond) {
		l.c.mu.Lock()
		asked := len(l.c.streams) == 3
		l.c.mu.Unlock()
		if asked {
			break
		}
		if time.Now().After(end) {
			t.Fatal("open is still waiting")
		}
	}
	l.clock.advance(3 * time.Second)
	l.c.mu.Lock()
	for id, s := range l.c.streams {
		switch {
		case s == dns:
			s.frameLocked(muxData, []byte("answer"))
		case id != bulk.id:
			s.frameLocked(muxReady, nil)
		}
	}
	l.c.mu.Unlock()
	if n, fastest := l.client.paths.recent(l.clock.now()); n != 2 || fastest != 3*time.Second {
		t.Fatalf("%d samples, fastest %v", n, fastest)
	}
}

// The phone had no carrier left for UDP, so UDP borrows a TCP carrier. The
// phone gives each laptop port one socket per carrier: a port moves to the UDP
// carrier only once nothing uses its old socket.
func TestMuxUDPReturnsToItsCarrier(t *testing.T) {
	phone := localTCP(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	client := newMuxClient(ctx, relay{addr: phone.Addr().String(), udpSource: true}, 32768)
	defer client.Close()
	clock := newTestClock()
	client.now = clock.now
	type result struct {
		s   *muxStream
		err error
	}
	done := make(chan result, 1)
	finish := func() *muxStream {
		t.Helper()
		r := <-done
		if r.err != nil {
			t.Fatal(r.err)
		}
		return r.s
	}
	go func() { s, err := client.openTCP(ctx, "192.0.2.1:443"); done <- result{s, err} }()
	borrowed := openSourceCarrier(t, phone, udpOffer)
	expectMuxFrame(t, borrowed, muxOpenTCP, 1, "\xc0\x00\x02\x01\x01\xbb")
	sendMuxFrame(t, borrowed, muxReady, 1, "")
	finish()
	open := func(on net.Conn, id uint32, laptopPort uint16, port byte) (*muxStream, uint16) {
		t.Helper()
		go func() {
			s, err := client.openUDPFrom(ctx, fmt.Sprintf("192.0.2.2:%d", port), laptopPort)
			done <- result{s, err}
		}()
		token := readSourceOpen(t, on, id, []byte{192, 0, 2, 2, 0, port})
		sendMuxFrame(t, on.(*net.TCPConn), muxReady, id, "")
		return finish(), token
	}

	// The first flow meets the refusal and borrows the TCP carrier.
	go func() { s, err := client.openUDPFrom(ctx, "192.0.2.2:20", 51800); done <- result{s, err} }()
	refused := receiveMuxRequest(t, phone)
	io.WriteString(refused, "HTTP/1.1 503 Service Unavailable\r\nContent-Length: 0\r\n\r\n")
	refused.Close()
	token := readSourceOpen(t, borrowed, 2, []byte{192, 0, 2, 2, 0, 20})
	sendMuxFrame(t, borrowed, muxReady, 2, "")
	live := finish()

	// The next one does not wait while the client asks for a carrier again.
	clock.advance(time.Second)
	other, _ := open(borrowed, 3, 51801, 21)
	own := openSourceCarrier(t, phone, udpOffer)
	for end := time.Now().Add(3 * time.Second); ; time.Sleep(time.Millisecond) {
		client.mu.Lock()
		ready := client.lanes[muxCarriers-1].carrier != nil
		client.mu.Unlock()
		if ready {
			break
		}
		if time.Now().After(end) {
			t.Fatal("UDP carrier was not used")
		}
	}
	other.Close()
	expectMuxFrame(t, borrowed, muxReset, 3, "")

	if _, moved := open(own, 1, 51801, 22); moved == token {
		t.Fatal("two laptop ports share a token")
	}
	second, same := open(borrowed, 4, 51800, 23)
	if same != token {
		t.Fatal("a live laptop port changed its token")
	}
	live.Close()
	expectMuxFrame(t, borrowed, muxReset, 2, "")
	third, same := open(borrowed, 5, 51800, 24)
	if same != token {
		t.Fatal("a live laptop port changed its token")
	}
	second.Close()
	expectMuxFrame(t, borrowed, muxReset, 4, "")
	third.Close()
	expectMuxFrame(t, borrowed, muxReset, 5, "")
	if _, same = open(own, 2, 51800, 25); same != token {
		t.Fatal("a laptop port changed its token on another carrier")
	}
}
