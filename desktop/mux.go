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
	muxTCPFrame     = 16384
	muxCredit       = 65536
	muxQueueBytes   = 16 << 20 // per carrier, allocated only as data arrives
	muxQueueFrames  = 2048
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
	limit   int
	next    atomic.Uint32
	live    atomic.Int32
	opening flowCounts
	mu      sync.Mutex
	lanes   [muxCarriers]muxLane
	udpLane *muxCarrier
	sources [2][]uint16
	paths   *pathLog      // connection times, nil outside a packet session
	timeout time.Duration // of one open, zero selects muxOpenTimeout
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
	return &muxClient{ctx: ctx, cancel: cancel, relay: r, limit: capacity}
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

// One in-flight dial per lane. An individual canceled open cannot kill the
// carrier being established for other users of the same tunnel.
func (m *muxClient) carrier(ctx context.Context, source bool) (*muxCarrier, error) {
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
		// Keep a 503 fallback pinned even after the retry delay expires.
		// Switching live carriers would change the phone's UDP source port.
		if source && m.udpLane != nil {
			c := m.udpLane
			select {
			case <-c.done:
				m.udpLane = nil
			default:
				m.mu.Unlock()
				return c, nil
			}
		}
		if c := lane.carrier; c != nil {
			select {
			case <-c.done:
				lane.carrier = nil
			default:
				if source {
					m.udpLane = c
				}
				m.mu.Unlock()
				return c, nil
			}
		}
		if lane.err != nil && time.Now().Before(lane.retryAt) {
			err := lane.err
			// Only a rejected carrier allocation is safe to redirect: no
			// stream has been opened and no application data was transmitted.
			if err == errRelayBusy {
				for i := range m.lanes {
					if c := m.lanes[i].carrier; c != nil {
						c.mu.Lock()
						ok := c.err == nil && !c.fullLocked() && c.lastID < math.MaxInt32
						c.mu.Unlock()
						if ok {
							if source {
								m.udpLane = c
							}
							m.mu.Unlock()
							return c, nil
						}
					}
				}
			}
			m.mu.Unlock()
			return nil, err
		}
		if lane.dialing == nil {
			lane.dialing = make(chan struct{})
			go func() {
				c, err := m.dial()
				m.mu.Lock()
				lane.carrier, lane.err = c, err
				lane.retryAt = time.Now().Add(250 * time.Millisecond)
				close(lane.dialing)
				lane.dialing = nil
				m.mu.Unlock()
			}()
		}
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
	c := &muxCarrier{client: m, udpSource: m.relay.udpSource && offersUDPSource(res.Header), conn: conn, stopHook: stop, streams: make(map[uint32]*muxStream), wake: make(chan struct{}, 1), done: make(chan struct{})}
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
	source := udp && sourcePort != 0 && m.relay.udpSource
	c, err := m.carrier(ctx, source)
	if err != nil {
		return nil, err
	}
	typ := muxOpenTCP
	if udp {
		typ = muxOpenUDP
	}
	payload := binary.BigEndian.AppendUint16(addr.Addr().AsSlice(), addr.Port())
	if source && c.udpSource {
		typ = muxOpenUDPSource
		payload = binary.BigEndian.AppendUint16(payload, m.udpToken(sourceIPv6, sourcePort))
	}
	c.mu.Lock()
	if c.err != nil {
		c.mu.Unlock()
		return nil, c.err
	}
	if c.lastID == math.MaxInt32 || c.fullLocked() {
		c.mu.Unlock()
		return nil, errRelayBusy
	}
	if m.live.Add(1) > int32(m.limit) {
		m.live.Add(-1)
		c.mu.Unlock()
		return nil, errRelayBusy
	}
	// Registration and queue insertion share the same lock so concurrent
	// dials cannot reorder stream IDs on the wire.
	c.lastID++
	s := &muxStream{c: c, id: c.lastID, udp: udp, send: muxCredit, recv: muxCredit}
	if !udp {
		s.asked = time.Now()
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
	out              [][]byte
	wake             chan struct{}
	windows          map[uint32][]byte
	space            chan struct{}
	queued, buffered int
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

func (c *muxCarrier) fullLocked() bool {
	return len(c.out) >= muxQueueFrames-muxMaxOpening || c.queued >= muxQueueBytes
}

// DATA and OPEN stop at fullLocked. From then on each live stream can
// contribute only one pending WINDOW, one FIN and one RESET. This bounds
// excess control frames by 3*limit, even with thousands of simultaneous
// closes, without allocating that much storage for a small session.
func (c *muxCarrier) queueLocked(typ byte, id uint32, p []byte) {
	if typ == muxWindow {
		if pending := c.windows[id]; pending != nil {
			binary.BigEndian.PutUint32(pending, binary.BigEndian.Uint32(pending)+binary.BigEndian.Uint32(p))
			return
		}
	}
	frame := make([]byte, 7+len(p))
	frame[0] = typ
	binary.BigEndian.PutUint32(frame[1:], id)
	binary.BigEndian.PutUint16(frame[5:], uint16(len(p)))
	copy(frame[7:], p)
	if typ == muxWindow {
		if c.windows == nil {
			c.windows = make(map[uint32][]byte)
		}
		c.windows[id] = frame[7:]
	}
	c.queued += len(frame)
	c.out = append(c.out, frame)
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

func (c *muxCarrier) writeLoop() {
	out := bufio.NewWriterSize(c.conn, 32<<10)
	for {
		c.mu.Lock()
		if c.err != nil {
			c.mu.Unlock()
			return
		}
		if len(c.out) == 0 {
			c.mu.Unlock()
			select {
			case <-c.done:
				return
			case <-c.wake:
				continue
			}
		}
		b := c.out[0]
		c.out[0] = nil
		c.out = c.out[1:]
		if b[0] == muxWindow {
			delete(c.windows, binary.BigEndian.Uint32(b[1:]))
		}
		c.queued -= len(b)
		if c.space != nil && !c.fullLocked() {
			close(c.space)
			c.space = nil
		}
		flush := len(c.out) == 0
		c.mu.Unlock()
		if err := c.conn.SetWriteDeadline(time.Now().Add(15 * time.Second)); err != nil {
			c.stop(err)
			return
		}
		if _, err := out.Write(b); err != nil {
			c.stop(err)
			return
		}
		if flush {
			if err := out.Flush(); err != nil {
				c.stop(err)
				return
			}
		}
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
