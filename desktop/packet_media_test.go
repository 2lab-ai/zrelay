package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"

	"golang.zx2c4.com/wireguard/tun"
	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/adapters/gonet"
	"gvisor.dev/gvisor/pkg/tcpip/header"
	"gvisor.dev/gvisor/pkg/tcpip/link/channel"
	"gvisor.dev/gvisor/pkg/tcpip/network/ipv4"
	"gvisor.dev/gvisor/pkg/tcpip/network/ipv6"
	"gvisor.dev/gvisor/pkg/tcpip/stack"
	"gvisor.dev/gvisor/pkg/tcpip/transport/tcp"
	"gvisor.dev/gvisor/pkg/tcpip/transport/udp"
)

func TestPacketFlowHeadroom(t *testing.T) {
	kinds := []struct {
		protocol tcpip.TransportProtocolNumber
		port     uint16
	}{{udp.ProtocolNumber, 53}, {udp.ProtocolNumber, 443}, {tcp.ProtocolNumber, 443}}
	for i, hot := range kinds {
		var slots packetFlows
		var release func()
		for range packetFlowLimit - 2*packetFlowReserve {
			release = slots.acquire(hot.protocol, hot.port)
			if release == nil {
				t.Fatal("rejected flow below shared limit", hot)
			}
		}
		if slots.acquire(hot.protocol, hot.port) != nil {
			t.Fatal("no room for other protocols", hot)
		}
		for j, other := range kinds {
			if i == j {
				continue
			}
			for range packetFlowReserve {
				if slots.acquire(other.protocol, other.port) == nil {
					t.Fatal("starved", other, "during burst", hot)
				}
			}
		}
		for _, kind := range kinds {
			if slots.acquire(kind.protocol, kind.port) != nil {
				t.Fatal("exceeded total limit", kind)
			}
		}
		release()
		if slots.acquire(tcp.ProtocolNumber, 53) == nil {
			t.Fatal("released slot unavailable for DNS over TCP")
		}
	}
}

// Answer CONNECT on loopback and hand the same socket to a TLS test origin.
// No OS routes, DNS or external sites are used.
type mediaPhone struct {
	net.Listener
	dest string
}

func (p mediaPhone) Accept() (net.Conn, error) {
	c, err := p.Listener.Accept()
	if err != nil {
		return nil, err
	}
	c.SetDeadline(time.Now().Add(5 * time.Second))
	want := fmt.Sprintf("CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", p.dest, p.dest)
	b := make([]byte, len(want))
	if _, err := io.ReadFull(c, b); err != nil || string(b) != want {
		c.Close()
		return nil, fmt.Errorf("bad CONNECT %q: %v", b, err)
	}
	if _, err := io.WriteString(c, "HTTP/1.1 200 OK\r\n\r\n"); err != nil {
		c.Close()
		return nil, err
	}
	return c, nil
}

// The client end is an independent TCP/IP stack. As with a real TUN, close
// the device after the packet loop exits to interrupt the last pending read.
type mediaTUN struct {
	tun.Device
	ep       *channel.Endpoint
	ctx      context.Context
	protocol tcpip.NetworkProtocolNumber
}

func (*mediaTUN) BatchSize() int { return 1 }

func (d *mediaTUN) Read(buf [][]byte, sizes []int, offset int) (int, error) {
	pkt := d.ep.ReadContext(d.ctx)
	if pkt == nil {
		return 0, io.EOF
	}
	defer pkt.DecRef()
	data := pkt.ToView()
	defer data.Release()
	sizes[0] = copy(buf[0][offset:], data.AsSlice())
	return 1, nil
}

func (d *mediaTUN) Write(buf [][]byte, offset int) (int, error) {
	pkt := inboundPacket(buf[0][offset:])
	d.ep.InjectInbound(d.protocol, pkt)
	pkt.DecRef()
	return 1, nil
}

func mediaClient(t *testing.T, addr netip.Addr, phone string) (*stack.Stack, tcpip.NetworkProtocolNumber) {
	t.Helper()
	s := stack.New(stack.Options{
		NetworkProtocols:   []stack.NetworkProtocolFactory{ipv4.NewProtocol, ipv6.NewProtocol},
		TransportProtocols: []stack.TransportProtocolFactory{tcp.NewProtocol, udp.NewProtocol},
	})
	ep := channel.New(512, tunnelMTU, "")
	t.Cleanup(ep.Close)
	t.Cleanup(s.Destroy)
	proto, src, subnet := header.IPv4ProtocolNumber, "198.18.0.1", header.IPv4EmptySubnet
	if addr.Is6() {
		proto, src, subnet = header.IPv6ProtocolNumber, "fd7a:7265:6c61:7900::1", header.IPv6EmptySubnet
	}
	address := tcpip.AddrFromSlice(netip.MustParseAddr(src).AsSlice())
	if err := s.CreateNIC(1, ep); err != nil {
		t.Fatal(err)
	}
	if err := s.AddProtocolAddress(1, tcpip.ProtocolAddress{Protocol: proto, AddressWithPrefix: address.WithPrefix()}, stack.AddressProperties{}); err != nil {
		t.Fatal(err)
	}
	s.SetRouteTable([]tcpip.Route{{Destination: subnet, NIC: 1}})
	reads, closeDevice := context.WithCancel(context.Background())
	t.Cleanup(closeDevice)
	startForward(t, func(ctx context.Context) error {
		return runPackets(ctx, &mediaTUN{ep: ep, ctx: reads, protocol: proto}, relay{addr: phone})
	})
	return s, proto
}

func TestPacketMedia(t *testing.T) {
	for _, dst := range []string{"1.1.1.1", "2606:4700:4700::1111"} {
		t.Run(dst, func(t *testing.T) {
			target := netip.MustParseAddr(dst)
			playlist := []byte("#EXTM3U\n#EXT-X-TARGETDURATION:2\n#EXTINF:2,\nseg.m4s\n")
			segment := bytes.Repeat([]byte{1, 5, 19, 0, 255}, 40000)
			origin := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/live.m3u8" {
					w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
					w.Write(playlist)
					return
				}
				http.ServeContent(w, r, "seg.m4s", time.Time{}, bytes.NewReader(segment))
			}))
			origin.Listener = mediaPhone{origin.Listener, net.JoinHostPort(dst, "443")}
			origin.EnableHTTP2 = true
			origin.StartTLS()
			defer origin.Close()
			laptop, proto := mediaClient(t, target, origin.Listener.Addr().String())
			client := origin.Client()
			client.Timeout = 5 * time.Second
			client.Transport.(*http.Transport).DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
				return gonet.DialContextTCP(ctx, laptop, tcpip.FullAddress{NIC: 1, Addr: tcpip.AddrFromSlice(target.AsSlice()), Port: 443}, proto)
			}
			defer client.CloseIdleConnections()
			for _, tc := range []struct {
				path, span string
				status     int
				body       []byte
			}{
				{"/live.m3u8", "", 200, playlist},
				{"/seg.m4s", "bytes=0-65535", 206, segment[:65536]},
				{"/seg.m4s", "bytes=65536-", 206, segment[65536:]},
			} {
				req, err := http.NewRequest(http.MethodGet, origin.URL+tc.path, nil)
				if err != nil {
					t.Fatal(err)
				}
				if tc.span != "" {
					req.Header.Set("Range", tc.span)
				}
				resp, err := client.Do(req)
				if err != nil {
					t.Fatal(err)
				}
				data, err := io.ReadAll(resp.Body)
				resp.Body.Close()
				if err != nil || resp.StatusCode != tc.status || resp.ProtoMajor != 2 || !bytes.Equal(data, tc.body) {
					t.Fatalf("media %q %q: %s %d, got %d bytes: %v", tc.path, tc.span, resp.Proto, resp.StatusCode, len(data), err)
				}
			}
		})
	}
}

// Exercise a UDP/443 datagram larger than the tunnel MTU in both directions.
// The bytes are synthetic, with no assumptions about the origin's protocol.
func TestPacketLargeDatagram(t *testing.T) {
	for _, dst := range []string{"1.1.1.1", "2606:4700:4700::1111"} {
		t.Run(dst, func(t *testing.T) {
			phone := localTCP(t)
			target := netip.MustParseAddr(dst)
			laptop, proto := mediaClient(t, target, phone.Addr().String())
			peer := tcpip.FullAddress{NIC: 1, Addr: tcpip.AddrFromSlice(target.AsSlice()), Port: 443}
			client, err := gonet.DialUDP(laptop, nil, &peer, proto)
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			client.SetDeadline(time.Now().Add(3 * time.Second))
			payload := bytes.Repeat([]byte{1, 2, 3, 4}, 1452/4)
			if _, err := client.Write(payload); err != nil {
				t.Fatal(err)
			}
			c := acceptRelay(t, phone, "ZUDP", net.JoinHostPort(dst, "443"))
			io.WriteString(c, "HTTP/1.1 200 OK\r\n\r\n")
			frame := make([]byte, len(payload)+2)
			if _, err := io.ReadFull(c, frame); err != nil || int(binary.BigEndian.Uint16(frame)) != len(payload) || !bytes.Equal(frame[2:], payload) {
				t.Fatal("fragmented upload", err)
			}
			if _, err := c.Write(frame); err != nil {
				t.Fatal(err)
			}
			n, err := client.Read(frame)
			if err != nil || !bytes.Equal(frame[:n], payload) {
				t.Fatal("fragmented download", n, err)
			}
		})
	}
}
