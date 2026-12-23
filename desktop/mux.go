package main

import (
	"bufio"
	"cmp"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

const (
	muxOpenTCP byte = iota + 1
	muxOpenUDP
	muxReady
	muxData
	muxFin
	muxReset
	muxBusy
	muxWindow
	muxOpenUDPSource
)

const (
	muxMaxFlows     = 32768
	muxMaxOpening   = 512
	muxCarriers     = 4
	muxFlowsPerLane = 32
	muxHeader       = 7
	muxTCPFrame     = 16384
	muxTurn         = muxHeader + muxTCPFrame // what a carrier may send from the back at a time
	muxCredit       = 65536
	muxQueueBytes   = 16 << 20 // per carrier, allocated only as data arrives
	muxQueueFrames  = 2048
	muxDataFrames   = muxQueueFrames - muxMaxOpening // the rest is for opens
	muxShareFrames  = 256                            // UDP and TCP leave each other this much
	muxShareBytes   = 1 << 20
	muxDatagrams    = 512 // waiting per UDP flow
	muxDatagramAge  = 200 * time.Millisecond
)

var errMuxProtocol = errors.New("zRelay: invalid multiplex response")
var errMuxReset = errors.New("zRelay: stream reset")
var errMuxTimeout = errors.New("zRelay: no answer to an open")

const muxOpenTimeout = 20 * time.Second

// An absent capability on an approved phone selects direct forwarding.
// Never downgrade a failed or ambiguous negotiation to a different protocol.
func muxAdvertisement(h http.Header) (int, error) {
	v := h.Values("X-ZRelay-Mux")
	if len(v) == 0 {
		return 0, nil
	}
	capacity := h.Values("X-ZRelay-Capacity")
	if len(v) != 1 || v[0] != "1" || len(capacity) != 1 {
		return 0, errMuxProtocol
	}
	n, err := strconv.Atoi(capacity[0])
	if err != nil || n < 16 || n > muxMaxFlows || strconv.Itoa(n) != capacity[0] {
		return 0, errMuxProtocol
	}
	return n, nil
}

// Source-aware UDP is optional on both approved status and carrier.
// Ambiguous values never opt a connection in.
func offersUDPSource(h http.Header) bool {
	v := h.Values("X-ZRelay-UDP-Source")
	return len(v) == 1 && v[0] == "1"
}

type muxClient struct {
	ctx     context.Context
	cancel  context.CancelFunc
	relay   relay
	now     func() time.Time
	limit   int
	next    atomic.Uint32
	live    atomic.Int32
	opening flowCounts
	mu      sync.Mutex
	lanes   [muxCarriers]muxLane
	udpLane *muxCarrier // most recent choice, for diagnostics
	sources [2][]uint16
	paths   *pathLog      // connection times, nil outside a packet session
	timeout time.Duration // of one open, zero selects muxOpenTimeout
	steady  bool          // keep uploads below the speed of the mobile network
	upload  uploadPace
}

type muxLane struct {
	carrier *muxCarrier
	dialing chan struct{}
	err     error
	retryAt time.Time
}

func newMuxClient(ctx context.Context, r relay, capacity int) *muxClient {
	ctx, cancel := context.WithCancel(ctx)
	if capacity < 16 || capacity > muxMaxFlows {
		capacity = muxMaxFlows
	}
	return &muxClient{ctx: ctx, cancel: cancel, relay: r, now: time.Now, limit: capacity}
}

func (m *muxClient) Close() error {
	m.cancel()
	m.mu.Lock()
	for i := range m.lanes {
		if c := m.lanes[i].carrier; c != nil {
			c.stop(context.Canceled)
		}
	}
	m.mu.Unlock()
	return nil
}

// laptopPort is a UDP port that an app uses. Zero stands for TCP, and for UDP
// on a phone that opens a new socket for every flow.
type laptopPort struct {
	ipv6 bool
	port uint16
}

// The phone gives each laptop port one socket per carrier. A port therefore
// stays on a carrier while any of its flows is live there: moving would change
// the source port that its peers see.
func (m *muxClient) homeLocked(from laptopPort) *muxCarrier {
	for i := range m.lanes {
		if c := m.lanes[i].carrier; c != nil {
			c.mu.Lock()
			ok := c.err == nil && c.ports[from] > 0
			c.mu.Unlock()
			if ok {
				return c
			}
		}
	}
	return nil
}

// Claim the port before its stream exists, so that two first flows of one
// port cannot end up on different carriers.
func (m *muxClient) claimLocked(c *muxCarrier, from laptopPort) {
	if from.port == 0 {
		return
	}
	c.mu.Lock()
	if c.ports == nil {
		c.ports = make(map[laptopPort]int)
	}
	c.ports[from]++
	c.mu.Unlock()
	m.udpLane = c
}

func (c *muxCarrier) unclaimLocked(from laptopPort) {
	if from.port == 0 {
		return
	}
	if c.ports[from]--; c.ports[from] == 0 {
		delete(c.ports, from)
	}
}

func (m *muxClient) dialLocked(lane *muxLane) {
	if lane.dialing != nil {
		return
	}
	lane.dialing = make(chan struct{})
	go func() {
		c, err := m.dial()
		m.mu.Lock()
		lane.carrier, lane.err = c, err
		lane.retryAt = m.now().Add(250 * time.Millisecond)
		close(lane.dialing)
		lane.dialing = nil
		m.mu.Unlock()
	}()
}

// One in-flight dial per lane. An individual canceled open cannot kill the
// carrier being established for other users of the same tunnel.
func (m *muxClient) carrier(ctx context.Context, from laptopPort) (*muxCarrier, error) {
	source := from.port != 0
	// Grow only with demand so a small session does not occupy four of
	// the phone's shared carrier permits.
	lane := &m.lanes[muxCarriers-1]
	if !source {
		width := uint32(muxCarriers)
		if m.relay.udpSource {
			width--
		}
		width = min(width, 1+uint32(m.live.Load())/muxFlowsPerLane)
		lane = &m.lanes[m.next.Add(1)%width]
	}
	for {
		m.mu.Lock()
		if m.ctx.Err() != nil {
			m.mu.Unlock()
			return nil, m.ctx.Err()
		}
		if source {
			if c := m.homeLocked(from); c != nil {
				m.claimLocked(c, from)
				m.mu.Unlock()
				return c, nil
			}
		}
		if c := lane.carrier; c != nil {
			select {
			case <-c.done:
				lane.carrier = nil
			default:
				m.claimLocked(c, from)
				m.mu.Unlock()
				return c, nil
			}
		}
		early := m.now().Before(lane.retryAt)
		// Only a rejected carrier allocation is safe to redirect: no
		// stream has been opened and no application data was transmitted.
		// Asking the phone again must not hold up the flow either.
		if lane.err == errRelayBusy {
			for i := range m.lanes {
				if c := m.lanes[i].carrier; c != nil {
					c.mu.Lock()
					ok := c.err == nil && c.lastID < math.MaxInt32
					c.mu.Unlock()
					if ok {
						if !early {
							m.dialLocked(lane)
						}
						m.claimLocked(c, from)
						m.mu.Unlock()
						return c, nil
					}
				}
			}
		}
		if lane.err != nil && early {
			err := lane.err
			m.mu.Unlock()
			return nil, err
		}
		m.dialLocked(lane)
		done := lane.dialing
		m.mu.Unlock()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-m.ctx.Done():
			return nil, m.ctx.Err()
		case <-done:
		}
	}
}

func (m *muxClient) dial() (*muxCarrier, error) {
	ctx, cancel := context.WithTimeout(m.ctx, 10*time.Second)
	defer cancel()
	conn, err := m.relay.dial.DialContext(ctx, "tcp4", m.relay.addr)
	if err != nil {
		return nil, err
	}
	stop := context.AfterFunc(m.ctx, func() { conn.Close() })
	ok := false
	defer func() {
		if !ok {
			stop()
			conn.Close()
		}
	}()
	if err = conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		return nil, err
	}
	if _, err = fmt.Fprintf(conn, "ZMUX /mux HTTP/1.1\r\nHost: %s\r\n\r\n", m.relay.addr); err != nil {
		return nil, err
	}
	bounded := &io.LimitedReader{R: conn, N: 8192}
	in := bufio.NewReader(bounded)
	res, err := http.ReadResponse(in, nil)
	if err != nil || res.Proto != "HTTP/1.1" {
		return nil, errMuxProtocol
	}
	if res.StatusCode == http.StatusServiceUnavailable {
		return nil, errRelayBusy
	}
	n, err := muxAdvertisement(res.Header)
	if err != nil || n != m.limit || res.StatusCode != http.StatusOK || res.ContentLength > 0 || len(res.TransferEncoding) != 0 {
		return nil, errMuxProtocol
	}
	bounded.N = math.MaxInt64
	if err = conn.SetDeadline(time.Time{}); err != nil {
		return nil, err
	}
	c := &muxCarrier{client: m, udpSource: m.relay.udpSource && offersUDPSource(res.Header), conn: conn, stopHook: stop, room: unsentGate(conn), streams: make(map[uint32]*muxStream), wake: make(chan struct{}, 1), done: make(chan struct{})}
	ok = true
	go c.readLoop(in)
	go c.writeLoop()
	return c, nil
}

func (m *muxClient) openTCP(ctx context.Context, dest string) (*muxStream, error) {
	return m.open(ctx, dest, false)
}
func (m *muxClient) openUDP(ctx context.Context, dest string) (*muxStream, error) {
	return m.open(ctx, dest, true)
}

func (m *muxClient) openUDPFrom(ctx context.Context, dest string, sourcePort uint16) (*muxStream, error) {
	addr, err := netip.ParseAddrPort(dest)
	if err != nil {
		return nil, errMuxProtocol
	}
	return m.openUDPFromFamily(ctx, dest, sourcePort, addr.Addr().Is6())
}

func (m *muxClient) openUDPFromFamily(ctx context.Context, dest string, sourcePort uint16, sourceIPv6 bool) (*muxStream, error) {
	return m.openStream(ctx, dest, true, sourcePort, sourceIPv6)
}

func (m *muxClient) open(ctx context.Context, dest string, udp bool) (*muxStream, error) {
	return m.openStream(ctx, dest, udp, 0, false)
}

// One session-local permutation per IP family. A single cycle over 1..65535
// keeps every nonzero source distinct without putting its port on the wire.
// The tokens identify sockets only and are never used for authorization.
func (m *muxClient) udpToken(ipv6 bool, port uint16) uint16 {
	m.mu.Lock()
	defer m.mu.Unlock()
	family := 0
	if ipv6 {
		family = 1
	}
	ids := m.sources[family]
	if ids == nil {
		ids = make([]uint16, 1<<16)
		for i := 1; i < len(ids); i++ {
			ids[i] = uint16(i)
		}
		for i := len(ids) - 1; i > 1; i-- {
			j := 1 + rand.IntN(i-1)
			ids[i], ids[j] = ids[j], ids[i]
		}
		m.sources[family] = ids
	}
	return ids[port]
}

func (m *muxClient) openStream(ctx context.Context, dest string, udp bool, sourcePort uint16, sourceIPv6 bool) (*muxStream, error) {
	addr, err := netip.ParseAddrPort(dest)
	if err != nil || addr.Port() == 0 || addr.Addr().Zone() != "" || addr.Addr().Is4In6() || !addr.Addr().IsGlobalUnicast() || addr.Addr().IsPrivate() {
		return nil, errMuxProtocol
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	kind := regularTCP
	if udp {
		kind = regularUDP
	}
	if addr.Port() == 53 {
		kind = dnsFlow
	}
	m.mu.Lock()
	if !m.opening.permits(kind, muxMaxOpening) {
		m.mu.Unlock()
		return nil, errRelayBusy
	}
	m.opening.change(kind == dnsFlow, 1)
	m.mu.Unlock()
	defer func() { m.mu.Lock(); m.opening.change(kind == dnsFlow, -1); m.mu.Unlock() }()
	limit := cmp.Or(m.timeout, muxOpenTimeout)
	ctx, cancel := context.WithTimeoutCause(ctx, limit, errMuxTimeout)
	defer cancel()
	var from laptopPort
	if udp && m.relay.udpSource {
		from = laptopPort{sourceIPv6, sourcePort}
	}
	c, err := m.carrier(ctx, from)
	if err != nil {
		return nil, err
	}
	typ := muxOpenTCP
	if udp {
		typ = muxOpenUDP
	}
	payload := binary.BigEndian.AppendUint16(addr.Addr().AsSlice(), addr.Port())
	if from.port != 0 && c.udpSource {
		typ = muxOpenUDPSource
		payload = binary.BigEndian.AppendUint16(payload, m.udpToken(sourceIPv6, sourcePort))
	}
	c.mu.Lock()
	if c.err != nil {
		c.unclaimLocked(from)
		c.mu.Unlock()
		return nil, c.err
	}
	// A local backlog is no reason to refuse: the open passes it, and
	// muxMaxOpening bounds how many can wait. Refusing here would also look
	// like a busy phone and hold back flows on every other carrier.
	busy := c.lastID == math.MaxInt32
	if !busy && m.live.Add(1) > int32(m.limit) {
		m.live.Add(-1)
		busy = true
	}
	if busy {
		c.unclaimLocked(from)
		c.mu.Unlock()
		return nil, errRelayBusy
	}
	// Registration and queue insertion share the same lock so concurrent
	// dials cannot reorder stream IDs on the wire.
	c.lastID++
	s := &muxStream{c: c, id: c.lastID, udp: udp, from: from, send: muxCredit, recv: muxCredit}
	if !udp {
		s.asked = m.now()
	} else {
		s.dns = addr.Port() == 53
	}
	c.streams[s.id] = s
	c.queueLocked(typ, s.id, payload)
	for !s.ready && s.err == nil {
		if err := s.waitLocked(ctx, false, time.Time{}); err != nil {
			if context.Cause(ctx) == errMuxTimeout {
				// The phone gives up on a destination much earlier and says so.
				m.paths.add(time.Now(), limit)
			}
			s.retireLocked(err, true)
			break
		}
	}
	err = s.err
	if err == nil && ctx.Err() != nil {
		err = ctx.Err()
		s.retireLocked(err, true)
	}
	c.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return s, nil
}

// A carrier owns a single reader and writer. No per-stream worker is
// needed while the client is idle. All stream state is guarded by mu.
type muxCarrier struct {
	client           *muxClient
	udpSource        bool
	conn             net.Conn
	stopHook         func() bool
	mu               sync.Mutex
	lastID           uint32
	streams          map[uint32]*muxStream
	ports            map[laptopPort]int // live flows per laptop port
	urgent           [][]byte           // opens and control frames
	fresh, waiting   []*muxStream       // streams with data, see takeLocked
	room             func(int) error    // waits until the kernel has fewer unsent bytes
	wake             chan struct{}
	windows          map[uint32][]byte
	space            chan struct{}
	queued, buffered int // bytes
	frames           int
	tcp, udp         muxLoad // the data among them
	done             chan struct{}
	err              error
}

func (c *muxCarrier) stop(err error) {
	// A carrier EOF is not a stream FIN. FIN is an explicit per-stream frame.
	// Map a clean socket EOF to a truncation error so io.Copy cannot report a
	// partial response as a successful transfer.
	if errors.Is(err, io.EOF) {
		err = io.ErrUnexpectedEOF
	}
	c.mu.Lock()
	if c.err == nil {
		c.err = err
		close(c.done)
		for _, s := range c.streams {
			s.retireLocked(err, false)
		}
		c.stopHook()
		c.conn.Close()
	}
	c.mu.Unlock()
}

// muxLoad is the data of all TCP or all UDP streams that waits on a carrier.
type muxLoad struct{ frames, bytes int }

// noRoomLocked applies to one more data frame of n bytes. The limits hold for
// all streams together, and each protocol leaves the other a share.
func (c *muxCarrier) noRoomLocked(own muxLoad, n int) bool {
	return c.tcp.frames+c.udp.frames >= muxDataFrames || c.tcp.bytes+c.udp.bytes+n > muxQueueBytes ||
		own.frames >= muxDataFrames-muxShareFrames || own.bytes+n > muxQueueBytes-muxShareBytes
}

// fullLocked tells a TCP stream to wait before it queues another frame.
func (c *muxCarrier) fullLocked() bool { return c.noRoomLocked(c.tcp, muxHeader+muxTCPFrame) }

// longestLocked finds the UDP flow with the most bytes waiting, among equals
// the one that has waited for its turn the longest.
func (c *muxCarrier) longestLocked() (most *muxStream) {
	for _, list := range [...][]*muxStream{c.fresh, c.waiting} {
		for _, s := range list {
			if s.udp && len(s.out) > 0 && (most == nil || s.waiting > most.waiting) {
				most = s
			}
		}
	}
	return most
}

// Data stops at the limits above. Next to it each live stream can contribute
// only its OPEN, one pending WINDOW, one FIN and one RESET. This bounds the
// excess, even with thousands of simultaneous closes, without allocating that
// much storage for a small session.
func (c *muxCarrier) queueLocked(typ byte, id uint32, p []byte) {
	if typ == muxWindow {
		if pending := c.windows[id]; pending != nil {
			binary.BigEndian.PutUint32(pending, binary.BigEndian.Uint32(pending)+binary.BigEndian.Uint32(p))
			return
		}
	}
	frame := make([]byte, muxHeader+len(p))
	frame[0] = typ
	binary.BigEndian.PutUint32(frame[1:], id)
	binary.BigEndian.PutUint16(frame[5:], uint16(len(p)))
	copy(frame[muxHeader:], p)
	if typ == muxWindow {
		if c.windows == nil {
			c.windows = make(map[uint32][]byte)
		}
		c.windows[id] = frame[muxHeader:]
	}
	c.queued += len(frame)
	c.frames++
	// Data keeps its order within a stream, and FIN follows the data. All
	// other frames may overtake it.
	if s := c.streams[id]; s != nil && !s.ahead && (typ == muxData || typ == muxFin && len(s.out) > 0) {
		s.out = append(s.out, muxFrame{frame, c.client.now()})
		s.waiting += len(frame)
		load := s.loadLocked()
		load.frames++
		load.bytes += len(frame)
		if !s.listed {
			s.listed, s.share = true, muxTCPFrame
			c.fresh = append(c.fresh, s)
		}
	} else {
		c.urgent = append(c.urgent, frame)
	}
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

func (c *muxCarrier) forgetLocked(b []byte) {
	c.queued -= len(b)
	c.frames--
	if c.space != nil && !c.fullLocked() {
		close(c.space)
		c.space = nil
	}
}

// takeLocked picks the next frame. Streams take turns of about one TCP frame
// each. A stream that had nothing waiting gets its first turn at once, so a
// DNS query passes any bulk transfer. It then joins the others at the back,
// even with nothing left to send, so no number of small flows can shut out a
// large one. This is the scheduler of fq_codel (RFC 8290) without its hashing.
// Only the streams at the back have to wait until the phone can send more. It
// reports whether the frame came from there.
func (c *muxCarrier) takeLocked(back bool) ([]byte, bool) {
	if len(c.urgent) > 0 {
		b := c.urgent[0]
		c.urgent[0] = nil
		c.urgent = c.urgent[1:]
		if b[0] == muxWindow {
			delete(c.windows, binary.BigEndian.Uint32(b[1:]))
		}
		c.forgetLocked(b)
		return b, false
	}
	for {
		list, waited := &c.fresh, false
		if len(*list) == 0 {
			list, waited = &c.waiting, true
		}
		if len(*list) == 0 || waited && !back {
			return nil, false
		}
		s := (*list)[0]
		if s.share > 0 {
			s.expireLocked()
			if len(s.out) > 0 {
				b := s.popLocked()
				s.share -= len(b)
				return b, waited
			}
		}
		(*list)[0] = nil
		*list = (*list)[1:]
		switch {
		case s.share <= 0:
			s.share += muxTCPFrame
			c.waiting = append(c.waiting, s)
		case !waited:
			c.waiting = append(c.waiting, s)
		default:
			s.listed = false
		}
	}
}

// prepare waits a moment for the kernel to send most of what it has, so that
// the next frame is chosen as late as possible. A kernel that needs longer is
// slow, not dead: only a write that makes no progress ends the carrier.
func (c *muxCarrier) prepare(limit int) error {
	if c.room == nil {
		return nil
	}
	if err := c.conn.SetWriteDeadline(c.client.now().Add(time.Second)); err != nil {
		return err
	}
	if err := c.room(limit); err != nil && !errors.Is(err, os.ErrDeadlineExceeded) {
		return err
	}
	return nil
}

// Write gives each write to the connection its full time, no matter how long
// ago the writer started to collect the data.
func (w *muxWriter) Write(p []byte) (int, error) {
	if err := w.c.conn.SetWriteDeadline(w.c.client.now().Add(15 * time.Second)); err != nil {
		return 0, err
	}
	return w.c.conn.Write(p)
}

// muxWriter sends the queue of one carrier.
type muxWriter struct {
	c     *muxCarrier
	out   *bufio.Writer
	pace  sendPace
	batch int       // bytes taken from the queue since the last flush
	turn  time.Time // when this carrier may send from the back again, if booked
	paid  int       // bytes it may still send from there
}

func (c *muxCarrier) writer() *muxWriter {
	w := &muxWriter{c: c, pace: sendPace{limit: paceStart}}
	w.out = bufio.NewWriterSize(w, 32<<10)
	return w
}

func (c *muxCarrier) writeLoop() {
	w := c.writer()
	for {
		more, err := w.step()
		if err != nil {
			c.stop(err)
			return
		}
		if !more {
			var turn <-chan time.Time
			if !w.turn.IsZero() {
				turn = time.After(w.turn.Sub(c.client.now()))
			}
			select {
			case <-c.done:
				return
			case <-c.wake:
			case <-turn:
			}
		}
	}
}

// step takes one frame and sends the batch once it is large enough or nothing
// may follow. It reports false when there is nothing to do yet. A stream can
// lose its frames between two steps, so an empty queue does not mean that all
// is sent.
func (w *muxWriter) step() (more bool, err error) {
	c := w.c
	c.mu.Lock()
	if c.err != nil {
		c.mu.Unlock()
		return false, c.err
	}
	if c.frames == 0 && w.batch == 0 {
		w.restLocked()
		c.mu.Unlock()
		return false, nil
	}
	c.mu.Unlock()
	if w.batch == 0 {
		if err := c.prepare(w.pace.limit); err != nil {
			return false, err
		}
	}
	c.mu.Lock()
	b := w.nextLocked()
	w.batch += len(b)
	idle := b == nil || c.frames == 0
	c.mu.Unlock()
	if w.batch == 0 {
		return false, nil
	}
	if _, err := w.out.Write(b); err != nil {
		return false, err
	}
	if idle || w.batch >= muxTCPFrame {
		if err := w.out.Flush(); err != nil {
			return false, err
		}
		now := c.client.now()
		w.pace.sent(now, w.batch, idle)
		if c.client.steady && c.client.upload.left(now, w.batch) {
			go c.client.watchUpload()
		}
		w.batch = 0
	}
	return b != nil, nil
}

// nextLocked takes a frame, from the back only in turn with the other carriers.
func (w *muxWriter) nextLocked() []byte {
	c, now := w.c, w.c.client.now()
	pace := &c.client.upload
	b, back := c.takeLocked(w.paid > 0)
	if b == nil && c.frames > 0 && w.paid <= 0 {
		if w.turn.IsZero() {
			w.turn = pace.reserve(now, muxTurn)
		}
		if w.turn.After(now) {
			return nil
		}
		w.turn = time.Time{}
		w.paid += muxTurn
		b, back = c.takeLocked(true)
	}
	if back {
		w.paid -= len(b)
	} else if b != nil {
		pace.book(now, len(b))
	}
	return b
}

// restLocked gives back what this carrier booked and does not need.
func (w *muxWriter) restLocked() {
	c, now := w.c, w.c.client.now()
	pace := &c.client.upload
	unused := w.paid
	if !w.turn.IsZero() {
		unused += muxTurn
	}
	if unused != 0 {
		pace.book(now, -unused)
	}
	w.turn, w.paid = time.Time{}, 0
	if pace.clear(now) {
		for i, s := range c.waiting {
			s.listed, c.waiting[i] = false, nil
		}
		c.waiting = c.waiting[:0]
	}
}

func (c *muxCarrier) readLoop(in *bufio.Reader) {
	var header [7]byte
	for {
		if _, err := io.ReadFull(in, header[:]); err != nil {
			c.stop(err)
			return
		}
		typ, id, n := header[0], binary.BigEndian.Uint32(header[1:]), int(binary.BigEndian.Uint16(header[5:]))
		if id == 0 || typ < muxReady || typ > muxWindow || typ == muxData && n > maxDatagram || typ == muxWindow && n != 4 || typ != muxData && typ != muxWindow && n != 0 {
			c.stop(errMuxProtocol)
			return
		}
		b := make([]byte, n)
		if _, err := io.ReadFull(in, b); err != nil {
			c.stop(err)
			return
		}
		c.mu.Lock()
		s := c.streams[id]
		valid := id <= c.lastID && (s == nil || s.frameLocked(typ, b))
		c.mu.Unlock()
		if !valid {
			c.stop(errMuxProtocol)
			return
		}
	}
}
