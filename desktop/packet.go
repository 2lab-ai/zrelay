package main

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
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

// This stack terminates the laptop side only. Every Internet socket is opened
// on Android, subject to the same approval, destination and quota checks.
func runPackets(parent context.Context, device tun.Device, r relay) error {
	ctx, cancel := context.WithCancel(parent)
	s := stack.New(stack.Options{
		NetworkProtocols:   []stack.NetworkProtocolFactory{ipv4.NewProtocol, ipv6.NewProtocol},
		TransportProtocols: []stack.TransportProtocolFactory{tcp.NewProtocol, udp.NewProtocol},
	})
	ep := channel.New(512, tunnelMTU, "")
	defer ep.Close()
	defer s.Destroy()
	defer cancel()
	for _, problem := range []tcpip.Error{s.CreateNIC(1, ep), s.SetPromiscuousMode(1, true), s.SetSpoofing(1, true)} {
		if problem != nil {
			return fmt.Errorf("TUN: %s", problem)
		}
	}
	s.SetRouteTable([]tcpip.Route{{Destination: header.IPv4EmptySubnet, NIC: 1}, {Destination: header.IPv6EmptySubnet, NIC: 1}})
	flows := make(chan struct{}, 120)
	acquire := func() bool {
		select {
		case flows <- struct{}{}:
			return true
		default:
			return false
		}
	}
	tf := tcp.NewForwarder(s, 0, 120, func(req *tcp.ForwarderRequest) {
		dest, ok := flowTarget(req.ID())
		if !ok || !acquire() {
			req.Complete(true)
			return
		}
		defer func() { <-flows }()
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
		if !ok || !acquire() {
			return
		}
		var wq waiter.Queue
		conn, err := req.CreateEndpoint(&wq)
		if err != nil {
			<-flows
			return
		}
		local := gonet.NewUDPConn(&wq, conn)
		idle := 90 * time.Second
		if req.ID().LocalPort == 53 {
			idle = 5 * time.Second
		}
		go func() {
			defer func() { <-flows }()
			defer closeOnCancel(ctx, local)()
			_ = r.tunnel(ctx, "ZUDP", dest, func(remote *net.TCPConn, in *bufio.Reader, _ http.Header) error {
				return bridgeUDP(local, remote, in, idle)
			})
		}()
	})
	s.SetTransportProtocolHandler(tcp.ProtocolNumber, tf.HandlePacket)
	s.SetTransportProtocolHandler(udp.ProtocolNumber, uf.HandlePacket)
	var writing sync.Mutex
	write := func(b []byte) error {
		writing.Lock()
		defer writing.Unlock()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		_, err := device.Write([][]byte{b}, packetOffset)
		return err
	}
	failed := make(chan error, 2)
	go func() {
		for {
			pkt := ep.ReadContext(ctx)
			if pkt == nil {
				return
			}
			view := pkt.ToView()
			pkt.DecRef()
			b := append(make([]byte, packetOffset, packetOffset+view.Size()), view.AsSlice()...)
			view.Release()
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
				pkt := stack.NewPacketBuffer(stack.PacketBufferOptions{Payload: buffer.MakeWithData(append([]byte(nil), b...))})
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

// One connected datagram endpoint per 5-tuple. Maintain exact message
// boundaries in both directions, including zero-length datagrams.
func bridgeUDP(local net.Conn, remote net.Conn, in io.Reader, idle time.Duration) error {
	refresh := func() { remote.SetDeadline(time.Now().Add(idle)) }
	refresh()
	done := make(chan struct{})
	defer func() { local.Close(); remote.Close(); <-done }()
	go func() {
		defer close(done)
		defer remote.Close()
		b := make([]byte, 65535+2)
		for {
			n, err := local.Read(b[2:])
			if err != nil {
				return
			}
			if n > maxDatagram {
				continue
			}
			refresh()
			binary.BigEndian.PutUint16(b, uint16(n))
			if _, err = remote.Write(b[:n+2]); err != nil {
				return
			}
		}
	}()
	b := make([]byte, maxDatagram)
	for {
		if _, err := io.ReadFull(in, b[:2]); err != nil {
			return err
		}
		n := int(binary.BigEndian.Uint16(b))
		if n > len(b) {
			return errors.New("oversized UDP datagram")
		}
		if _, err := io.ReadFull(in, b[:n]); err != nil {
			return err
		}
		refresh()
		if _, err := local.Write(b[:n]); err != nil {
			return err
		}
	}
}
