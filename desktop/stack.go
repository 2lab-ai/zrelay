package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"sync"
	"time"

	"github.com/metacubex/gvisor/pkg/buffer"
	"github.com/metacubex/gvisor/pkg/tcpip"
	"github.com/metacubex/gvisor/pkg/tcpip/adapters/gonet"
	"github.com/metacubex/gvisor/pkg/tcpip/header"
	"github.com/metacubex/gvisor/pkg/tcpip/link/channel"
	"github.com/metacubex/gvisor/pkg/tcpip/network/ipv4"
	"github.com/metacubex/gvisor/pkg/tcpip/network/ipv6"
	"github.com/metacubex/gvisor/pkg/tcpip/stack"
	"github.com/metacubex/gvisor/pkg/tcpip/transport/tcp"
	"github.com/metacubex/gvisor/pkg/tcpip/transport/udp"
	"github.com/metacubex/gvisor/pkg/waiter"
)

type stackRelay interface {
	dialTCP(context.Context, netip.AddrPort) (net.Conn, error)
	openUDP(context.Context, netip.AddrPort) (net.Conn, error)
	echo(context.Context, netip.Addr, []byte) ([]byte, error)
}

const (
	stackTCP = iota
	stackUDP
	stackEcho
)

var stackLimits = [...]int{stackTCP: 256, stackUDP: maxFlows, stackEcho: 16}

type packetBridge struct {
	ctx   context.Context
	dev   io.ReadWriteCloser
	relay stackRelay
	stack *stack.Stack
	link  *channel.Endpoint

	mu     sync.Mutex
	counts [len(stackLimits)]int
	flows  sync.WaitGroup

	writeMu sync.Mutex
	failure error
}

// The TCP forwarder invokes handlers asynchronously. Serialize admission with
// shutdown so a late callback cannot start work after Wait has begun.
func (b *packetBridge) admit(kind int) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.ctx.Err() != nil || b.counts[kind] >= stackLimits[kind] {
		return false
	}
	b.counts[kind]++
	b.flows.Add(1)
	return true
}

func (b *packetBridge) release(kind int) {
	b.mu.Lock()
	b.counts[kind]--
	b.mu.Unlock()
	b.flows.Done()
}

func stackTarget(id stack.TransportEndpointID) netip.AddrPort {
	ip, _ := netip.AddrFromSlice(id.LocalAddress.AsSlice())
	return netip.AddrPortFrom(ip, id.LocalPort)
}

func (b *packetBridge) tcpRequest(req *tcp.ForwarderRequest) {
	target := stackTarget(req.ID())
	if !stackPublicIP(target.Addr()) || target.Port() == 0 || !b.admit(stackTCP) {
		req.Complete(b.ctx.Err() == nil)
		return
	}
	defer b.release(stackTCP)
	// Delay the local handshake until the phone has reached the destination.
	ctx, cancel := context.WithTimeout(b.ctx, 15*time.Second)
	remote, err := b.relay.dialTCP(ctx, target)
	cancel()
	if err != nil {
		req.Complete(b.ctx.Err() == nil)
		return
	}
	if b.ctx.Err() != nil {
		remote.Close()
		req.Complete(false)
		return
	}
	var queue waiter.Queue
	ep, problem := req.CreateEndpoint(&queue)
	req.Complete(problem != nil && b.ctx.Err() == nil)
	if problem != nil {
		remote.Close()
		return
	}
	bridgeStackFlow(b.ctx, gonet.NewTCPConn(&queue, ep), remote, false, stackTCPIdle)
}

func (b *packetBridge) udpPacket(id stack.TransportEndpointID, pkt *stack.PacketBuffer) bool {
	target := stackTarget(id)
	if !stackPublicIP(target.Addr()) || target.Port() == 0 || !b.admit(stackUDP) {
		return true
	}
	// Register the connected four-tuple synchronously before the next packet.
	// CreateEndpoint queues a clone of the first datagram on the endpoint.
	var queue waiter.Queue
	req := udp.NewForwarderRequest(b.stack, id, pkt)
	ep, problem := req.CreateEndpoint(&queue)
	if problem != nil {
		b.release(stackUDP)
		return true
	}
	go func() {
		defer b.release(stackUDP)
		local := gonet.NewUDPConn(&queue, ep)
		remote, err := b.relay.openUDP(b.ctx, target)
		if err != nil {
			local.Close()
			return
		}
		idle := stackUDPIdle
		if target.Port() == 53 {
			idle = stackDNSIdle
		}
		bridgeStackFlow(b.ctx, local, remote, true, idle)
	}()
	return true
}

func (b *packetBridge) sendEcho(target netip.Addr, v *buffer.View) {
	defer b.release(stackEcho)
	defer v.Release()
	ctx, cancel := context.WithTimeout(b.ctx, 5*time.Second)
	defer cancel()
	packet := v.AsSlice()
	reply, err := b.relay.echo(ctx, target, packet[20:])
	if err == nil && ctx.Err() == nil && stackEchoReply(packet, reply) {
		b.write(packet)
	}
}

func (b *packetBridge) readLoop() error {
	for b.ctx.Err() == nil {
		// Transfer the pooled view directly to netstack or the echo worker.
		v := buffer.NewViewSize(systemTunnelMTU + 1)
		n, err := b.dev.Read(v.AsSlice())
		if err != nil {
			v.Release()
			return err
		}
		v.CapLength(n)
		p, ok := inspectStackPacket(v.AsSlice())
		if !ok {
			v.Release()
			continue
		}
		if p.echo {
			if b.admit(stackEcho) {
				go b.sendEcho(p.target, v)
			} else {
				v.Release()
			}
			continue
		}
		pkt := stack.NewPacketBuffer(stack.PacketBufferOptions{Payload: buffer.MakeWithView(v)})
		pkt.RXChecksumValidated = true // Verified including the pseudo-header.
		b.link.InjectInbound(p.network, pkt)
		pkt.DecRef()
	}
	return nil
}

func (b *packetBridge) write(payload []byte) bool {
	b.writeMu.Lock()
	defer b.writeMu.Unlock()
	if b.failure != nil || b.ctx.Err() != nil {
		return false
	}
	n, err := b.dev.Write(payload)
	if err == nil && n != len(payload) {
		err = io.ErrShortWrite
	}
	if err != nil {
		// Unblock a pending TUN read on output failure.
		b.failure = errors.Join(err, b.dev.Close())
		return false
	}
	return true
}

func (b *packetBridge) writeLoop() {
	var scratch [systemTunnelMTU]byte
	for {
		pkt := b.link.ReadContext(b.ctx)
		if pkt == nil {
			return
		}
		// A TUN write is one packet. Pass a contiguous view directly and
		// coalesce scattered headers and payload only when necessary.
		views, skip := pkt.AsViewList()
		data := scratch[:0]
		for v := views.Front(); v != nil; v = v.Next() {
			part := v.AsSlice()
			if skip >= len(part) {
				skip -= len(part)
				continue
			}
			part = part[skip:]
			skip = 0
			if len(data) == 0 && v.Next() == nil {
				data = part
				break
			}
			data = append(data, part...)
		}
		ok := len(data) == 0 || len(data) > systemTunnelMTU || b.write(data)
		pkt.DecRef()
		if !ok {
			return
		}
	}
}

func runPacketStack(ctx context.Context, dev io.ReadWriteCloser, relay *tunnelRelay) error {
	return servePacketStack(ctx, dev, relay)
}

func servePacketStack(parent context.Context, dev io.ReadWriteCloser, relay stackRelay) error {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	s := stack.New(stack.Options{
		NetworkProtocols:   []stack.NetworkProtocolFactory{ipv4.NewProtocol, ipv6.NewProtocol},
		TransportProtocols: []stack.TransportProtocolFactory{tcp.NewProtocol, udp.NewProtocol},
	})
	link := channel.New(256, systemTunnelMTU, "")
	b := &packetBridge{ctx: ctx, dev: dev, relay: relay, stack: s, link: link}
	forwarder := tcp.NewForwarder(s, 0, 64, b.tcpRequest)
	s.SetTransportProtocolHandler(header.TCPProtocolNumber, forwarder.HandlePacket)
	s.SetTransportProtocolHandler(header.UDPProtocolNumber, b.udpPacket)
	const nic = 1
	problem := s.CreateNIC(nic, link)
	// Only the in-memory NIC needs to accept virtual destination addresses.
	if problem == nil {
		problem = s.SetPromiscuousMode(nic, true)
	}
	if problem == nil {
		problem = s.SetSpoofing(nic, true)
	}
	if problem != nil {
		s.Destroy()
		link.Close()
		return fmt.Errorf("zRelay TUN: %s", problem)
	}
	s.SetRouteTable([]tcpip.Route{
		{Destination: header.IPv4EmptySubnet, NIC: nic},
		{Destination: header.IPv6EmptySubnet, NIC: nic},
	})
	outputDone := make(chan struct{})
	go func() {
		defer close(outputDone)
		b.writeLoop()
	}()
	// The device owner closes it on parent cancellation.
	readErr := b.readLoop()
	b.mu.Lock()
	cancel()
	b.mu.Unlock()
	if readErr != nil && parent.Err() == nil {
		readErr = errors.Join(readErr, dev.Close())
	}
	s.Close()
	<-outputDone
	b.flows.Wait()
	s.Wait()
	link.Close()
	if parent.Err() != nil {
		return nil
	}
	if b.failure != nil {
		return b.failure
	}
	return readErr
}
