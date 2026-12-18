package main

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"sync"
	"time"
)

// The ordinary HTTP CONNECT socket is also the tunnel's stream transport.
// Each connection is independent; a loss on one SSH connection does not
// stall other streams or require retransmission of unrelated UDP packets.
const (
	tunnelUDP  = 17
	tunnelEcho = 1
	maxPacket  = 1450
	headerLen  = 24
	maxFlows   = 64
)

type tunnelRelay struct {
	local  net.IP
	peer   netip.AddrPort
	cookie [16]byte
	socket *net.UDPConn
	mu     sync.RWMutex
	flows  map[uint32]*tunnelFlow
	nextID uint32
	closed chan struct{}
	once   sync.Once
}

func fetchCookie(ctx context.Context, p phone) ([16]byte, error) {
	var key [16]byte
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.origin()+"tunnel", nil)
	if err != nil {
		return key, err
	}
	cl := &http.Client{Timeout: 2 * time.Second, Transport: localTransport(net.ParseIP(p.link.address)),
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := cl.Do(req)
	if err != nil {
		return key, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return key, fmt.Errorf("GET /tunnel: HTTP %d", res.StatusCode)
	}
	var line [37]byte
	n, err := io.ReadFull(res.Body, line[:])
	if err != io.ErrUnexpectedEOF || n != 36 || string(line[:4]) != "ZR1 " {
		return key, errors.New("invalid relay session")
	}
	_, err = hex.Decode(key[:], line[4:36])
	return key, err
}

func newTunnelRelay(p phone, token [16]byte) (*tunnelRelay, error) {
	var seed [4]byte
	if _, err := rand.Read(seed[:]); err != nil {
		return nil, err
	}
	remote, err := netip.ParseAddr(p.host)
	if err != nil || !remote.Is4() || !remote.IsPrivate() || p.port < 1024 || p.port > 65535 || !private4(net.ParseIP(p.link.address)) {
		return nil, errors.New("invalid Wi-Fi endpoint")
	}
	r := &tunnelRelay{local: net.ParseIP(p.link.address), peer: netip.AddrPortFrom(remote, uint16(p.port)),
		cookie: token, flows: make(map[uint32]*tunnelFlow), nextID: binary.BigEndian.Uint32(seed[:]), closed: make(chan struct{})}
	return r, r.listen()
}

func (r *tunnelRelay) listen() error {
	conn, err := net.DialUDP("udp4", &net.UDPAddr{IP: r.local}, net.UDPAddrFromAddrPort(r.peer))
	if err != nil {
		return err
	}
	r.socket = conn
	_ = conn.SetReadBuffer(1024 * 1024)
	_ = conn.SetWriteBuffer(1024 * 1024)
	go r.receive()
	return nil
}

func (r *tunnelRelay) Close() error {
	r.once.Do(func() {
		close(r.closed)
		r.socket.Close()
		r.mu.Lock()
		for id, f := range r.flows {
			delete(r.flows, id)
			f.closeQueue()
		}
		r.mu.Unlock()
	})
	return nil
}

func (r *tunnelRelay) dialTCP(ctx context.Context, target netip.AddrPort) (net.Conn, error) {
	if !stackPublicIP(target.Addr()) || target.Port() == 0 {
		return nil, errors.New("public TCP destination required")
	}
	select {
	case <-r.closed:
		return nil, net.ErrClosed
	default:
	}
	d := net.Dialer{LocalAddr: &net.TCPAddr{IP: r.local}, Timeout: 4 * time.Second, KeepAlive: 30 * time.Second}
	c, err := d.DialContext(ctx, "tcp4", r.peer.String())
	if err != nil {
		return nil, err
	}
	if err = connectStream(ctx, c, target); err != nil {
		c.Close()
		return nil, err
	}
	return c, nil
}

func connectStream(ctx context.Context, c net.Conn, target netip.AddrPort) error {
	end := time.Now().Add(12 * time.Second)
	if t, ok := ctx.Deadline(); ok && t.Before(end) {
		end = t
	}
	if err := c.SetDeadline(end); err != nil {
		return err
	}
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	name := target.String()
	if _, err := io.WriteString(c, "CONNECT "+name+" HTTP/1.1\r\nHost: "+name+"\r\n\r\n"); err != nil {
		return err
	}
	// Consume the exact local response and leave any immediately coalesced
	// application data (e.g. an SSH identification string) on the socket.
	const success = "HTTP/1.1 200 Connection Established\r\n\r\n"
	var response [len(success)]byte
	if _, err := io.ReadFull(c, response[:]); err != nil {
		return err
	}
	if string(response[:]) != success {
		return errors.New("phone rejected TCP connection")
	}
	if !stop() {
		return ctx.Err()
	}
	return c.SetDeadline(time.Time{})
}

// One connected UDP socket per private link. Each flow owns a fixed destination.
// No untrusted datagram can create a client-side flow or choose a reply address.
type frame struct {
	bytes [headerLen + 16 + maxPacket + 1]byte
	n     int
}

var frames = sync.Pool{New: func() any { return new(frame) }}

type tunnelFlow struct {
	r               *tunnelRelay
	id              uint32
	target          netip.AddrPort
	proto           byte
	hdr             [headerLen + 16]byte
	offset          int
	in              chan *frame
	mu              sync.Mutex
	done            chan struct{}
	updated         chan struct{}
	readBy, writeBy time.Time
}

func (r *tunnelRelay) flow(ctx context.Context, dest netip.AddrPort, proto byte) (*tunnelFlow, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	ip := dest.Addr()
	if !stackPublicIP(ip) || ip.Zone() != "" || !(proto == tunnelUDP && dest.Port() != 0 || proto == tunnelEcho && dest.Port() == 0 && ip.Is4()) {
		return nil, errors.New("invalid datagram destination")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	select {
	case <-r.closed:
		return nil, net.ErrClosed
	default:
	}
	if len(r.flows) >= maxFlows {
		return nil, errors.New("too many active datagrams")
	}
	for {
		r.nextID++
		if r.flows[r.nextID] == nil {
			break
		}
	}
	f := &tunnelFlow{r: r, id: r.nextID, target: dest, proto: proto, in: make(chan *frame, 32), done: make(chan struct{}), updated: make(chan struct{}, 1)}
	copy(f.hdr[:16], r.cookie[:])
	f.hdr[16] = proto
	f.hdr[17] = byte(ip.BitLen() / 8)
	binary.BigEndian.PutUint32(f.hdr[18:22], f.id)
	binary.BigEndian.PutUint16(f.hdr[22:24], dest.Port())
	f.offset = headerLen + copy(f.hdr[headerLen:], ip.AsSlice())
	r.flows[f.id] = f
	return f, nil
}

func (r *tunnelRelay) openUDP(ctx context.Context, target netip.AddrPort) (net.Conn, error) {
	f, err := r.flow(ctx, target, tunnelUDP)
	if err != nil {
		return nil, err
	}
	return f, nil
}

func (r *tunnelRelay) echo(ctx context.Context, target netip.Addr, icmp []byte) ([]byte, error) {
	if len(icmp) < 8 || icmp[0] != 8 || icmp[1] != 0 {
		return nil, errors.New("invalid echo request")
	}
	f, err := r.flow(ctx, netip.AddrPortFrom(target, 0), tunnelEcho)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	stop := context.AfterFunc(ctx, func() { f.Close() })
	defer stop()
	_ = f.SetDeadline(time.Now().Add(2500 * time.Millisecond))
	if _, err = f.Write(icmp); err != nil {
		return nil, err
	}
	body := make([]byte, len(icmp)+1)
	n, err := f.Read(body)
	if err != nil {
		return nil, err
	}
	if n != len(icmp) || body[0] != 0 || body[1] != 0 || string(icmp[4:]) != string(body[4:n]) {
		return nil, errors.New("incorrect ICMP response")
	}
	return body[:n], nil
}

func (r *tunnelRelay) receive() {
	defer r.Close()
	b := frames.Get().(*frame)
	defer func() { frames.Put(b) }()
	for {
		n, err := r.socket.Read(b.bytes[:])
		if err != nil {
			return
		}
		if n < headerLen+4 {
			continue
		}
		id := binary.BigEndian.Uint32(b.bytes[18:22])
		r.mu.RLock()
		f := r.flows[id]
		if f != nil && n >= f.offset && n <= f.offset+maxPacket && string(b.bytes[:f.offset]) == string(f.hdr[:f.offset]) {
			b.n = n
			select {
			case f.in <- b:
				b = frames.Get().(*frame)
			default: // never let a slow local flow stall DNS or another client
			}
		}
		r.mu.RUnlock()
	}
}

func (f *tunnelFlow) LocalAddr() net.Addr  { return f.r.socket.LocalAddr() }
func (f *tunnelFlow) RemoteAddr() net.Addr { return net.UDPAddrFromAddrPort(f.target) }
func (f *tunnelFlow) Close() error {
	f.r.mu.Lock()
	defer f.r.mu.Unlock()
	if f.r.flows[f.id] == f {
		delete(f.r.flows, f.id)
		f.closeQueue()
	}
	return nil
}
func (f *tunnelFlow) closeQueue() {
	close(f.done)
	for {
		select {
		case b := <-f.in:
			frames.Put(b)
		default:
			return
		}
	}
}
func (f *tunnelFlow) SetDeadline(t time.Time) error {
	f.SetWriteDeadline(t)
	return f.SetReadDeadline(t)
}
func (f *tunnelFlow) SetReadDeadline(t time.Time) error {
	f.mu.Lock()
	f.readBy = t
	f.mu.Unlock()
	select {
	case f.updated <- struct{}{}:
	default:
	}
	return nil
}
func (f *tunnelFlow) SetWriteDeadline(t time.Time) error {
	f.mu.Lock()
	f.writeBy = t
	f.mu.Unlock()
	return nil
}
func (f *tunnelFlow) Read(dst []byte) (int, error) {
	var timer *time.Timer
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()
	for {
		f.mu.Lock()
		end := f.readBy
		f.mu.Unlock()
		var timeout <-chan time.Time
		if !end.IsZero() {
			d := time.Until(end)
			if d <= 0 {
				return 0, os.ErrDeadlineExceeded
			}
			if timer == nil {
				timer = time.NewTimer(d)
			} else {
				timer.Reset(d)
			}
			timeout = timer.C
		}
		select {
		case <-f.done:
			return 0, net.ErrClosed
		case <-timeout:
			return 0, os.ErrDeadlineExceeded
		case <-f.updated:
			continue
		case b := <-f.in:
			n := copy(dst, b.bytes[f.offset:b.n])
			frames.Put(b)
			return n, nil
		}
	}
}
func (f *tunnelFlow) Write(src []byte) (int, error) {
	if len(src) > maxPacket {
		return 0, errors.New("datagram exceeds MTU")
	}
	select {
	case <-f.done:
		return 0, net.ErrClosed
	default:
	}
	f.mu.Lock()
	end := f.writeBy
	f.mu.Unlock()
	if !end.IsZero() && !time.Now().Before(end) {
		return 0, os.ErrDeadlineExceeded
	}
	b := frames.Get().(*frame)
	copy(b.bytes[:], f.hdr[:f.offset])
	copy(b.bytes[f.offset:], src)
	n, err := f.r.socket.Write(b.bytes[:f.offset+len(src)])
	frames.Put(b)
	if err != nil {
		return 0, err
	}
	if n != f.offset+len(src) {
		return 0, io.ErrShortWrite
	}
	return len(src), nil
}
