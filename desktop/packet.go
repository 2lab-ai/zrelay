package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"golang.zx2c4.com/wireguard/tun"
	"gvisor.dev/gvisor/pkg/buffer"
	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/adapters/gonet"
	"gvisor.dev/gvisor/pkg/tcpip/header"
	"gvisor.dev/gvisor/pkg/tcpip/link/channel"
	"gvisor.dev/gvisor/pkg/tcpip/network/ipv4"
	"gvisor.dev/gvisor/pkg/tcpip/network/ipv6"
	"gvisor.dev/gvisor/pkg/tcpip/stack"
	"gvisor.dev/gvisor/pkg/tcpip/transport/tcp"
	"gvisor.dev/gvisor/pkg/tcpip/transport/udp"
	"gvisor.dev/gvisor/pkg/waiter"
)

// The largest packet with a datagram. It has space for a full packet of a VPN with
// its outer IPv6, UDP and WireGuard headers. TCP ends in this stack, so the virtual
// link itself may take larger packets, see tunnelMTU: every packet costs the laptop
// about the same time, no matter how much it carries.
const datagramMTU = 1280 + 40 + 8 + 32
const packetOffset = 16 // headroom for Darwin AF and Linux virtio headers

// The stack drops what does not fit in the queue to the laptop, and a TCP
// connection that lost packets is slow for a while. So the queue has room for the
// data of many connections, and one connection may have only a part of it on the
// way. Their round trip is within the laptop, so that is no limit for their speed.
const (
	packetQueue = 16384
	localWindow = 256 << 10
)

func tuneTCP(s *stack.Stack) tcpip.Error {
	window := tcpip.TCPSendBufferSizeRangeOption{Min: tcp.MinBufferSize, Default: localWindow, Max: localWindow}
	if err := s.SetTransportProtocolOption(tcp.ProtocolNumber, &window); err != nil {
		return err
	}
	// After a timeout, RACK in this stack sends about two packets for each further
	// timeout until all lost ones are replaced. SACK alone does not.
	recovery := tcpip.TCPRecovery(0)
	return s.SetTransportProtocolOption(tcp.ProtocolNumber, &recovery)
}

// An upload may have half of its receive buffer on the way to this stack. A fast one
// gets more.
const (
	uploadBuffer = 1 << 20
	uploadLarge  = 4 << 20
	uploadFast   = 250 * time.Millisecond // for uploadLarge bytes
)

// appTCP is a TCP connection of an app. Its receive buffer has a fixed size, because
// the stack can forget to tell the laptop about a larger window when it makes the
// buffer larger by itself. A laptop that sends full packets only waits for that then.
type appTCP struct {
	*gonet.TCPConn
	options *tcpip.SocketOptions
	since   time.Time
	bytes   int
	large   bool
}

func newAppTCP(c *gonet.TCPConn, ep tcpip.Endpoint) *appTCP {
	ep.SocketOptions().SetReceiveBufferSize(uploadBuffer, true)
	return &appTCP{TCPConn: c, options: ep.SocketOptions()}
}

func (c *appTCP) Read(p []byte) (int, error) {
	n, err := c.TCPConn.Read(p)
	if c.large {
		return n, err
	}
	if c.bytes == 0 {
		c.since = time.Now()
	}
	if c.bytes += n; c.bytes >= uploadLarge {
		if c.bytes = 0; time.Since(c.since) < uploadFast {
			c.large = true
			c.options.SetReceiveBufferSize(uploadLarge, true)
		}
	}
	return n, err
}

// MakeWithData copies into gVisor-owned storage. The next device read can
// overwrite b as soon as this returns, even if the stack retains the packet.
func inboundPacket(b []byte) *stack.PacketBuffer {
	return stack.NewPacketBuffer(stack.PacketBufferOptions{Payload: buffer.MakeWithData(b)})
}

// Copy the borrowed views directly into the TUN writer's reusable storage.
// Skip only the unused part of the stack's reserved header space.
func copyPacket(dst []byte, pkt *stack.PacketBuffer) []byte {
	dst = slices.Grow(dst[:0], packetOffset+pkt.Size())[:packetOffset]
	clear(dst)
	views, skip := pkt.AsViewList()
	for v := views.Front(); v != nil; v = v.Next() {
		p := v.AsSlice()
		if skip >= len(p) {
			skip -= len(p)
			continue
		}
		dst = append(dst, p[skip:]...)
		skip = 0
	}
	return dst
}

type packetSession struct {
	parent   context.Context
	relay    relay
	flows    *flowPool
	mux      *muxClient
	paths    *pathLog
	mtu      uint32
	up, down atomic.Uint64
}

func newPacketSession(ctx context.Context, r relay) *packetSession {
	s := &packetSession{parent: ctx, relay: r, flows: newFlowPool(), paths: new(pathLog), mtu: tunnelMTU}
	if r.muxCapacity != 0 {
		s.mux = newMuxClient(ctx, r, r.muxCapacity)
		s.mux.paths = s.paths
		s.flows.limit = s.mux.limit
		s.flows.multiplex = true
	}
	return s
}

// This stack terminates the laptop side only. Every Internet socket is opened
// on Android, subject to the same approval, destination and quota checks.
func (session *packetSession) run(device tun.Device) error {
	r, flows, mux := session.relay, session.flows, session.mux
	if mux != nil {
		defer mux.Close()
	}
	ctx, cancel := context.WithCancel(session.parent)
	s := stack.New(stack.Options{
		NetworkProtocols:   []stack.NetworkProtocolFactory{ipv4.NewProtocol, ipv6.NewProtocol},
		TransportProtocols: []stack.TransportProtocolFactory{tcp.NewProtocol, udp.NewProtocol},
	})
	ep := channel.New(packetQueue, session.mtu, "")
	defer ep.Close()
	defer s.Destroy()
	defer cancel()
	for _, problem := range []tcpip.Error{tuneTCP(s), s.CreateNIC(1, ep), s.SetPromiscuousMode(1, true), s.SetSpoofing(1, true)} {
		if problem != nil {
			return fmt.Errorf("TUN: %s", problem)
		}
	}
	s.SetRouteTable([]tcpip.Route{{Destination: header.IPv4EmptySubnet, NIC: 1}, {Destination: header.IPv6EmptySubnet, NIC: 1}})
	maxOpening := maxRelayFlows
	if mux != nil {
		maxOpening = muxMaxOpening
	}
	openTCP := func(req *tcp.ForwarderRequest) {
		dest, ok := flowTarget(req.ID())
		if !ok {
			req.Complete(true)
			return
		}
		kind := regularTCP
		if req.ID().LocalPort == 53 {
			kind = dnsTCP
		}
		slot := flows.acquire(ctx, kind, time.Now())
		if slot == nil {
			// Let the laptop retransmit its SYN. No payload has been sent.
			req.Complete(false)
			return
		}
		// Reject the SYN if the phone denies the connection. Do not report
		// a connected TCP socket to an app until the origin has accepted it.
		completed := false
		err := r.packetTunnel(ctx, mux, "CONNECT", dest, 0, false, func(remote tcpStream, in *bufio.Reader, h http.Header) error {
			slot.connected(h)
			var wq waiter.Queue
			conn, err := req.CreateEndpoint(&wq)
			req.Complete(err != nil)
			completed = true
			if err != nil {
				return errors.New(err.String())
			}
			local := newAppTCP(gonet.NewTCPConn(&wq, conn), conn)
			defer closeOnCancel(ctx, local)()
			return bridgeTCP(local, remote, in)
		})
		slot.release(err)
		if !completed {
			req.Complete(err != errRelayBusy)
		}
	}
	uf := udp.NewForwarder(s, func(req *udp.ForwarderRequest) {
		dest, ok := flowTarget(req.ID())
		if !ok {
			return
		}
		id := req.ID()
		sourcePort := id.RemotePort
		sourceIPv6 := len(id.RemoteAddress.AsSlice()) == 16
		kind, idle := regularUDP, 90*time.Second
		if req.ID().LocalPort == 53 {
			kind, idle = dnsFlow, 5*time.Second
		}
		slot := flows.acquire(ctx, kind, time.Now())
		if slot == nil {
			return
		}
		var wq waiter.Queue
		conn, err := req.CreateEndpoint(&wq)
		if err != nil {
			slot.release(nil)
			return
		}
		local := newUDPFlow(conn, &wq)
		if kind == regularUDP {
			local.activity = slot.touch
		}
		go func() {
			closeLocal := closeOnCancel(slot.ctx, local)
			err := r.packetTunnel(slot.ctx, mux, "ZUDP", dest, sourcePort, sourceIPv6, func(remote tcpStream, in *bufio.Reader, h http.Header) error {
				slot.connected(h)
				return bridgeUDP(local, remote, in, idle)
			})
			closeLocal()
			slot.release(err)
		}()
	})
	// A half-open laptop handshake occupies gVisor even after the phone
	// replies. Isolate TCP DNS here as well as in the shared OPEN budget.
	handleTCP := tcp.NewForwarder(s, 0, maxOpening, openTCP).HandlePacket
	if mux != nil {
		normal := handleTCP
		dns := tcp.NewForwarder(s, 0, muxMaxOpening/32, openTCP)
		handleTCP = func(id stack.TransportEndpointID, pkt *stack.PacketBuffer) bool {
			if id.LocalPort == 53 {
				return dns.HandlePacket(id, pkt)
			}
			return normal(id, pkt)
		}
	}
	s.SetTransportProtocolHandler(tcp.ProtocolNumber, handleTCP)
	s.SetTransportProtocolHandler(udp.ProtocolNumber, uf.HandlePacket)
	var writing sync.Mutex
	var batch [1][]byte
	write := func(b []byte) error {
		writing.Lock()
		defer writing.Unlock()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		batch[0] = b
		n, err := device.Write(batch[:], packetOffset)
		if n == 1 {
			session.down.Add(uint64(len(b) - packetOffset))
		}
		batch[0] = nil
		return err
	}
	failed := make(chan error, 2)
	go func() {
		b := make([]byte, 0, int(session.mtu)+packetOffset)
		for {
			pkt := ep.ReadContext(ctx)
			if pkt == nil {
				return
			}
			b = copyPacket(b, pkt)
			pkt.DecRef()
			if err := write(b); err != nil {
				failed <- err
				return
			}
		}
	}()
	// The caller closes the device on exit to release a pending Read.
	go func() {
		probes := make(chan struct{}, 4)
		bufs := make([][]byte, device.BatchSize())
		sizes := make([]int, len(bufs))
		for i := range bufs {
			bufs[i] = make([]byte, 65535+packetOffset)
		}
		for ctx.Err() == nil {
			n, err := device.Read(bufs, sizes, packetOffset)
			if err != nil {
				failed <- err
				return
			}
			for i := 0; i < n && ctx.Err() == nil; i++ {
				b := bufs[i][packetOffset : packetOffset+sizes[i]]
				session.up.Add(uint64(len(b)))
				if len(b) < 20 {
					continue
				}
				protocol, kind := header.IPv4ProtocolNumber, b[9]
				if b[0]>>4 == 6 && len(b) >= 40 {
					protocol, kind = header.IPv6ProtocolNumber, b[6]
					if kind == 44 && len(b) >= 48 {
						kind = b[40]
					}
				} else if b[0]>>4 != 4 {
					continue
				}
				if kind == 1 || kind == 58 {
					dst, reply := echoPacket(b)
					if reply == nil {
						continue
					}
					select {
					case probes <- struct{}{}:
						go func() {
							defer func() { <-probes }()
							if _, err := r.ping(ctx, dst); err == nil {
								_ = write(reply)
							}
						}()
					default:
					}
					continue
				}
				if kind != 6 && kind != 17 {
					continue
				}
				if kind == 17 && len(b) > datagramMTU {
					// Datagrams go on as they are, over networks with small packets.
					// An app that looks for the largest one has to find it here.
					if reply := packetTooBig(b); reply != nil {
						_ = write(reply)
						continue
					}
				}
				pkt := inboundPacket(b)
				ep.InjectInbound(protocol, pkt)
				pkt.DecRef()
			}
		}
	}()
	select {
	case <-ctx.Done():
		return nil
	case err := <-failed:
		return err
	}
}

// Only a legacy phone without an advertisement uses direct tunnels.
func (r relay) packetTunnel(ctx context.Context, mux *muxClient, method, dest string, sourcePort uint16, sourceIPv6 bool, use func(tcpStream, *bufio.Reader, http.Header) error) error {
	if mux == nil {
		return r.tunnel(ctx, method, dest, func(c *net.TCPConn, in *bufio.Reader, h http.Header) error {
			return use(c, in, h)
		})
	}
	var stream *muxStream
	var err error
	if method == "ZUDP" {
		stream, err = mux.openUDPFromFamily(ctx, dest, sourcePort, sourceIPv6)
	} else {
		stream, err = mux.openTCP(ctx, dest)
	}
	if err != nil {
		return err
	}
	defer closeOnCancel(ctx, stream)()
	return use(stream, nil, nil)
}

func flowTarget(id stack.TransportEndpointID) (string, bool) {
	addr, ok := netip.AddrFromSlice(id.LocalAddress.AsSlice())
	if !ok || !addr.IsGlobalUnicast() || addr.IsPrivate() || id.LocalPort == 0 {
		return "", false
	}
	return netip.AddrPortFrom(addr, id.LocalPort).String(), true
}

type udpFlow struct {
	*gonet.UDPConn
	endpoint tcpip.Endpoint
	queue    *waiter.Queue
	activity func(time.Time)
}

func newUDPFlow(ep tcpip.Endpoint, q *waiter.Queue) udpFlow {
	return udpFlow{UDPConn: gonet.NewUDPConn(q, ep), endpoint: ep, queue: q}
}

// Short flows can reuse a frame of the usual size. Erase the whole backing array
// before reuse and let exceptionally large, reassembled datagrams go.
var udpFrames = sync.Pool{New: func() any {
	return bytes.NewBuffer(make([]byte, 0, datagramMTU))
}}

func releaseUDPFrame(frame *bytes.Buffer) {
	if frame.Cap() == datagramMTU {
		frame.Reset()
		clear(frame.Bytes()[:frame.Cap()])
		udpFrames.Put(frame)
	}
}

// One connected datagram endpoint per 5-tuple. Maintain exact message
// boundaries in both directions, including zero-length datagrams.
func bridgeUDP(local udpFlow, remote net.Conn, in *bufio.Reader, idle time.Duration) error {
	stream, multiplex := remote.(*muxStream)
	refresh := func() {
		now := time.Now()
		if local.activity != nil {
			local.activity(now)
		}
		remote.SetDeadline(now.Add(idle))
	}
	refresh()
	done := make(chan struct{})
	defer func() { local.Close(); remote.Close(); <-done }()
	go func() {
		defer close(done)
		defer remote.Close()
		// A single waiter covers the flow. Reading directly into an io.Writer
		// lets a complete, reassembled datagram grow the buffer on demand.
		entry, ready := waiter.NewChannelEntry(waiter.ReadableEvents)
		local.queue.EventRegister(&entry)
		defer local.queue.EventUnregister(&entry)
		frame := udpFrames.Get().(*bytes.Buffer)
		defer releaseUDPFrame(frame)
		for {
			frame.Reset()
			frame.WriteString("\x00\x00")
			result, err := local.endpoint.Read(frame, tcpip.ReadOptions{})
			if _, blocked := err.(*tcpip.ErrWouldBlock); blocked {
				<-ready
				continue
			}
			if err != nil {
				return
			}
			if result.Total > maxDatagram || result.Count != result.Total {
				continue
			}
			refresh()
			payload := frame.Bytes()
			if multiplex {
				payload = payload[2:]
			} else {
				binary.BigEndian.PutUint16(payload, uint16(result.Total))
			}
			if _, err := remote.Write(payload); err != nil {
				return
			}
		}
	}()
	deliver := func(payload []byte) error {
		refresh()
		_, err := local.Write(payload)
		return err
	}
	if multiplex {
		for {
			payload, err := stream.readPacket(maxDatagram)
			if err != nil {
				return err
			}
			if err := deliver(payload); err != nil {
				return err
			}
		}
	}
	return readUDPFrames(in, deliver)
}

// readUDPFrames borrows the reader's storage for ordinary datagrams. The
// callback must finish using each payload before returning.
func readUDPFrames(in *bufio.Reader, deliver func([]byte) error) error {
	var header [2]byte
	var large []byte
	for {
		if _, err := io.ReadFull(in, header[:]); err != nil {
			return err
		}
		n := int(binary.BigEndian.Uint16(header[:]))
		if n > maxDatagram {
			return errors.New(msg("Oversized datagram.", "데이터그램이 너무 큽니다."))
		}
		var payload []byte
		var err error
		if n <= in.Size() {
			payload, err = in.Peek(n)
		} else {
			large = slices.Grow(large[:0], n)[:n]
			_, err = io.ReadFull(in, large)
			payload = large
		}
		if err == io.EOF {
			return io.ErrUnexpectedEOF
		}
		if err != nil {
			return err
		}
		if err := deliver(payload); err != nil {
			return err
		}
		if n <= in.Size() {
			in.Discard(n)
		}
	}
}
