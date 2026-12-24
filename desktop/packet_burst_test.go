package main

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"sync"
	"testing"
	"time"

	"gvisor.dev/gvisor/pkg/buffer"
	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/adapters/gonet"
	"gvisor.dev/gvisor/pkg/tcpip/header"
	"gvisor.dev/gvisor/pkg/tcpip/link/channel"
	"gvisor.dev/gvisor/pkg/tcpip/network/ipv4"
	"gvisor.dev/gvisor/pkg/tcpip/stack"
	"gvisor.dev/gvisor/pkg/tcpip/transport/tcp"
)

// laptopDownloads opens connections through the packet loop, with packets of up to
// mtu bytes. The phone sends
// size bytes on each. take gets every packet for the laptop and reports whether
// it arrives. The result is the time until the last download ends.
func laptopDownloads(t *testing.T, mtu uint32, connections, size int, limit time.Duration, take func(packet []byte) bool) time.Duration {
	t.Helper()
	if raceDetector {
		// The TCP stack never sleeps then, and moves less than 1 MB per second.
		t.Skip("too slow with the race detector")
	}
	d, phone := packetLab(t)
	go func() {
		for {
			c, err := phone.AcceptTCP()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				if _, err := http.ReadRequest(bufio.NewReader(c)); err == nil {
					io.WriteString(c, "HTTP/1.1 200 OK\r\n\r\n")
					c.Write(make([]byte, size))
				}
			}()
		}
	}()
	ctx, stop := context.WithCancel(context.Background())
	s := stack.New(stack.Options{NetworkProtocols: []stack.NetworkProtocolFactory{ipv4.NewProtocol}, TransportProtocols: []stack.TransportProtocolFactory{tcp.NewProtocol}})
	ep := channel.New(1<<14, mtu, "")
	t.Cleanup(func() { stop(); s.Destroy(); ep.Close() })
	if err := s.CreateNIC(1, ep); err != nil {
		t.Fatal(err)
	}
	s.AddProtocolAddress(1, tcpip.ProtocolAddress{Protocol: ipv4.ProtocolNumber, AddressWithPrefix: tcpip.AddrFrom4([4]byte{198, 18, 0, 1}).WithPrefix()}, stack.AddressProperties{})
	s.SetRouteTable([]tcpip.Route{{Destination: header.IPv4EmptySubnet, NIC: 1}})
	go func() {
		for {
			pkt := ep.ReadContext(ctx)
			if pkt == nil {
				return
			}
			b := pkt.ToView()
			select {
			case d.inbound <- append([]byte(nil), b.AsSlice()...):
			case <-ctx.Done():
				return
			}
			b.Release()
			pkt.DecRef()
		}
	}()
	go func() {
		for {
			select {
			case b := <-d.outbound:
				if !take(b) {
					continue
				}
				pkt := stack.NewPacketBuffer(stack.PacketBufferOptions{Payload: buffer.MakeWithData(b)})
				ep.InjectInbound(header.IPv4ProtocolNumber, pkt)
				pkt.DecRef()
			case <-ctx.Done():
				return
			}
		}
	}()
	started := time.Now()
	dial, cancel := context.WithDeadline(ctx, started.Add(limit))
	defer cancel()
	var all sync.WaitGroup
	for i := range connections {
		all.Add(1)
		go func() {
			defer all.Done()
			c, err := gonet.DialContextTCP(dial, s, tcpip.FullAddress{NIC: 1, Addr: tcpip.AddrFrom4([4]byte{1, 1, 1, 1}), Port: 443}, ipv4.ProtocolNumber)
			if err != nil {
				t.Errorf("connection %d: %v", i, err)
				return
			}
			defer c.Close()
			c.SetReadDeadline(started.Add(limit))
			if n, err := io.Copy(io.Discard, c); err != nil || n != int64(size) {
				t.Errorf("connection %d: %d of %d bytes in %v, %v", i, n, size, time.Since(started).Round(time.Millisecond), err)
			}
		}()
	}
	all.Wait()
	return time.Since(started)
}

// The laptop uses small packets too, after a router told it so.
var laptopMTUs = []uint32{tunnelMTU, datagramMTU}

// A laptop that is busy for a moment takes no packets. None may get lost then.
func TestPacketBurst(t *testing.T) {
	for _, mtu := range laptopMTUs {
		next := map[uint16]uint32{}
		holes, passed := 0, 0
		took := laptopDownloads(t, mtu, 32, 512<<10, time.Minute, func(packet []byte) bool {
			const pause = 4 << 20
			if passed/pause != (passed+len(packet))/pause {
				time.Sleep(100 * time.Millisecond)
			}
			passed += len(packet)
			segment := header.TCP(header.IPv4(packet).Payload())
			if n := uint32(len(segment.Payload())); n > 0 {
				port, from := segment.DestinationPort(), segment.SequenceNumber()
				if last, ok := next[port]; ok && int32(from-last) > 0 {
					holes++
				}
				if last, ok := next[port]; !ok || int32(from+n-last) > 0 {
					next[port] = from + n
				}
			}
			return true
		})
		t.Logf("32 downloads in %v with packets of %d bytes", took.Round(time.Millisecond), mtu)
		if holes != 0 {
			t.Errorf("packets are missing in %d places", holes)
		}
	}
}

// Packets that get lost together must not hold up a connection for long.
func TestPacketLossRecovers(t *testing.T) {
	const size, first, lost = 4 << 20, 1 << 20, 128 << 10
	for _, mtu := range laptopMTUs {
		usual := laptopDownloads(t, mtu, 1, size, time.Minute, func([]byte) bool { return true })
		for _, gap := range []time.Duration{0, 50, 300} {
			var until time.Time
			var newest uint32
			passed, gone := 0, 0
			took := laptopDownloads(t, mtu, 1, size, 3*usual+3*time.Second, func(packet []byte) bool {
				segment := header.TCP(header.IPv4(packet).Payload())
				fresh := passed == 0 || int32(segment.SequenceNumber()-newest) > 0
				if fresh {
					newest = segment.SequenceNumber()
				}
				if passed < first {
					passed += len(packet)
					if passed >= first {
						until = time.Now().Add(gap * time.Millisecond)
					}
					return true
				}
				if (gone >= lost || !fresh) && !time.Now().Before(until) {
					return true
				}
				gone += len(packet)
				return false
			})
			t.Logf("%v with %d KB lost in at least %d ms, usually %v, packets of %d bytes", took.Round(time.Millisecond), gone>>10, gap, usual.Round(time.Millisecond), mtu)
		}
	}
}
