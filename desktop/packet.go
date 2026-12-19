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

// Include space for an outer IPv6, UDP and WireGuard header on the virtual link.
const tunnelMTU = 1280 + 40 + 8 + 32
const packetOffset = 16 // headroom for Darwin AF and Linux virtio headers
const packetFlowLimit = 120
const packetFlowReserve = 8

// A browser can use a separate UDP source port for every DNS lookup. Even
// answered queries retain their association for a while. Leave room for new
// DNS, TCP and UDP flows within the same total limit, regardless of arrival
// order. Only opening and closing a flow touches the lock.
type packetFlows struct {
	mu            sync.Mutex
	dns, tcp, udp int
}

func (f *packetFlows) acquire(protocol tcpip.TransportProtocolNumber, port uint16) func() {
	count := &f.udp
	if port == 53 {
		count = &f.dns
	} else if protocol == tcp.ProtocolNumber {
		count = &f.tcp
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	*count++
	if max(f.dns, packetFlowReserve)+max(f.tcp, packetFlowReserve)+max(f.udp, packetFlowReserve) > packetFlowLimit {
		*count--
		return nil
	}
	return func() {
		f.mu.Lock()
		*count--
		f.mu.Unlock()
	}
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

// Each helper session owns a separate UDP cancellation scope. Reset closes
// both pending ZUDP handshakes and open associations before admitting another
// one. The next datagram makes a fresh, authorized connection. Never replay
// packets or disturb TCP, DNS settings or routes.
type packetUDP struct {
	mu     sync.Mutex
	ctx    context.Context
	cancel context.CancelFunc
	active sync.WaitGroup
}

func (u *packetUDP) begin(parent context.Context) context.Context {
	u.mu.Lock()
	defer u.mu.Unlock()
	if parent.Err() != nil {
		return nil
	}
	if u.ctx == nil {
		u.ctx, u.cancel = context.WithCancel(parent)
	}
	u.active.Add(1)
	return u.ctx
}

func (u *packetUDP) reset() {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.cancel != nil {
		u.cancel()
		u.active.Wait()
		u.ctx, u.cancel = nil, nil
	}
}

func runPackets(parent context.Context, device tun.Device, r relay) error {
	var u packetUDP
	return u.runPackets(parent, device, r)
}

// This stack terminates the laptop side only. Every Internet socket is opened
// on Android, subject to the same approval, destination and quota checks.
func (u *packetUDP) runPackets(parent context.Context, device tun.Device, r relay) error {
	ctx, cancel := context.WithCancel(parent)
	s := stack.New(stack.Options{
		NetworkProtocols:   []stack.NetworkProtocolFactory{ipv4.NewProtocol, ipv6.NewProtocol},
		TransportProtocols: []stack.TransportProtocolFactory{tcp.NewProtocol, udp.NewProtocol},
	})
	ep := channel.New(512, tunnelMTU, "")
	defer ep.Close()
	defer s.Destroy()
	defer u.reset()
	defer cancel()
	for _, problem := range []tcpip.Error{s.CreateNIC(1, ep), s.SetPromiscuousMode(1, true), s.SetSpoofing(1, true)} {
		if problem != nil {
			return fmt.Errorf("TUN: %s", problem)
		}
	}
	s.SetRouteTable([]tcpip.Route{{Destination: header.IPv4EmptySubnet, NIC: 1}, {Destination: header.IPv6EmptySubnet, NIC: 1}})
	var flows packetFlows
	tf := tcp.NewForwarder(s, 0, packetFlowLimit, func(req *tcp.ForwarderRequest) {
		dest, ok := flowTarget(req.ID())
		if !ok {
			req.Complete(true)
			return
		}
		release := flows.acquire(tcp.ProtocolNumber, req.ID().LocalPort)
		if release == nil {
			// Temporary saturation can clear on the next SYN retransmission.
			req.Complete(false)
			return
		}
		defer release()
		// Reject the SYN if the phone denies the connection. Do not report
		// a connected TCP socket to an app until the origin has accepted it.
		completed := false
		_ = r.tunnel(ctx, "CONNECT", dest, func(remote *net.TCPConn, in *bufio.Reader, _ http.Header) error {
			var wq waiter.Queue
			conn, err := req.CreateEndpoint(&wq)
			req.Complete(err != nil)
			completed = true
			if err != nil {
				return errors.New(err.String())
			}
			local := gonet.NewTCPConn(&wq, conn)
			defer closeOnCancel(ctx, local)()
			return bridgeTCP(local, remote, in)
		})
		if !completed {
			req.Complete(true)
		}
	})
	uf := udp.NewForwarder(s, func(req *udp.ForwarderRequest) {
		dest, ok := flowTarget(req.ID())
		if !ok {
			return
		}
		scope := u.begin(ctx)
		if scope == nil {
			return
		}
		release := flows.acquire(udp.ProtocolNumber, req.ID().LocalPort)
		if release == nil {
			u.active.Done()
			return
		}
		var wq waiter.Queue
		conn, err := req.CreateEndpoint(&wq)
		if err != nil {
			release()
			u.active.Done()
			return
		}
		local := newUDPFlow(conn, &wq)
		idle := 90 * time.Second
		if req.ID().LocalPort == 53 {
			idle = 5 * time.Second
		}
		go func() {
			defer u.active.Done()
			defer release()
			defer closeOnCancel(scope, local)()
			_ = r.tunnel(scope, "ZUDP", dest, func(remote *net.TCPConn, in *bufio.Reader, _ http.Header) error {
				return bridgeUDP(local, remote, in, idle)
			})
		}()
	})
	s.SetTransportProtocolHandler(tcp.ProtocolNumber, tf.HandlePacket)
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
		_, err := device.Write(batch[:], packetOffset)
		batch[0] = nil
		return err
	}
	failed := make(chan error, 2)
	go func() {
		b := make([]byte, 0, tunnelMTU+packetOffset)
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

func flowTarget(id stack.TransportEndpointID) (string, bool) {
	addr, ok := netip.AddrFromSlice(id.LocalAddress.AsSlice())
	if !ok || !addr.IsGlobalUnicast() || addr.IsPrivate() || id.LocalPort == 0 {
		return "", false
	}
	return netip.AddrPortFrom(addr, id.LocalPort).String(), true
}

type udpFlow struct {
	endpoint tcpip.Endpoint
	queue    *waiter.Queue
}

func newUDPFlow(ep tcpip.Endpoint, q *waiter.Queue) udpFlow {
	return udpFlow{ep, q}
}

func (f udpFlow) Close() error {
	f.endpoint.Close()
	return nil
}

// Short flows can reuse an MTU-sized frame. Erase the whole backing array
// before reuse and let exceptionally large, reassembled datagrams go.
var udpFrames = sync.Pool{New: func() any {
	return bytes.NewBuffer(make([]byte, 0, tunnelMTU))
}}

func releaseUDPFrame(frame *bytes.Buffer) {
	if frame.Cap() == tunnelMTU {
		frame.Reset()
		clear(frame.Bytes()[:frame.Cap()])
		udpFrames.Put(frame)
	}
}

// Only a blocked write to the local phone is bounded here. UDP peers may
// legitimately send or receive indefinitely without traffic in reverse.
const udpWriteLimit = 5 * time.Second

// One connected datagram endpoint per 5-tuple. Maintain exact message
// boundaries in both directions, including zero-length datagrams.
func bridgeUDP(local udpFlow, remote net.Conn, in *bufio.Reader, idle time.Duration) error {
	refresh := func() { remote.SetReadDeadline(time.Now().Add(idle)) }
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
			// Replies cannot extend a pending upload. Once a write stalls,
			// close this association so later datagrams can start afresh.
			now := time.Now()
			remote.SetReadDeadline(now.Add(idle))
			remote.SetWriteDeadline(now.Add(min(idle, udpWriteLimit)))
			binary.BigEndian.PutUint16(frame.Bytes(), uint16(result.Total))
			if _, err := remote.Write(frame.Bytes()); err != nil {
				return
			}
		}
	}()
	// Never wait on a full UDP send buffer. Its readiness edge can pass
	// between the failed write and a waiter registration, stalling both
	// delivery and shutdown. Recheck once if no bytes were accepted.
	// A persistently full queue loses only the congested datagram.
	var reply bytes.Reader
	return readUDPFrames(in, func(payload []byte) error {
		refresh()
		reply.Reset(payload)
		n, problem := local.endpoint.Write(&reply, tcpip.WriteOptions{})
		if _, blocked := problem.(*tcpip.ErrWouldBlock); blocked && n == 0 && reply.Len() == len(payload) {
			_, problem = local.endpoint.Write(&reply, tcpip.WriteOptions{})
		}
		if problem != nil {
			if _, blocked := problem.(*tcpip.ErrWouldBlock); !blocked {
				return errors.New(problem.String())
			}
		}
		return nil
	})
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
