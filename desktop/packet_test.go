package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/netip"
	"testing"
	"time"

	"golang.zx2c4.com/wireguard/tun"
	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/checksum"
	"gvisor.dev/gvisor/pkg/tcpip/header"
	"gvisor.dev/gvisor/pkg/tcpip/stack"
)

// Drive the same packet loop as a real TUN without touching OS routes or
// sending any packet to the test destinations. Only the phone uses loopback.
type memoryTUN struct {
	tun.Device
	inbound, outbound chan []byte
	done              chan struct{}
}

func (*memoryTUN) BatchSize() int { return 1 }
func (d *memoryTUN) Read(buf [][]byte, sizes []int, offset int) (int, error) {
	select {
	case p := <-d.inbound:
		sizes[0] = copy(buf[0][offset:], p)
		return 1, nil
	case <-d.done:
		return 0, io.EOF
	}
}
func (d *memoryTUN) Write(buf [][]byte, offset int) (int, error) {
	select {
	case d.outbound <- bytes.Clone(buf[0][offset:]):
		return 1, nil
	case <-d.done:
		return 0, io.EOF
	}
}

func runPackets(ctx context.Context, d tun.Device, r relay) error {
	return newPacketSession(ctx, r).run(d)
}

func packetLab(t *testing.T) (*memoryTUN, *net.TCPListener) {
	t.Helper()
	phone := localTCP(t)
	d := &memoryTUN{inbound: make(chan []byte, 16), outbound: make(chan []byte, 16), done: make(chan struct{})}
	t.Cleanup(func() { close(d.done) })
	startForward(t, func(ctx context.Context) error { return runPackets(ctx, d, relay{addr: phone.Addr().String()}) })
	return d, phone
}

func (d *memoryTUN) receive(t *testing.T) []byte {
	t.Helper()
	select {
	case b := <-d.outbound:
		return b
	case <-time.After(3 * time.Second):
		t.Fatal("no packet returned to TUN")
	}
	return nil
}

// Construct unfragmented packets with independent transport checksums.
func laptopPacket(dst string, protocol byte, payload []byte, checksumOffset int) []byte {
	addr := netip.MustParseAddr(dst)
	n := uint16(len(payload))
	var ip []byte
	var src netip.Addr
	if addr.Is4() {
		src = netip.MustParseAddr("198.18.0.1")
		ip = make([]byte, 20)
		ip[0], ip[8], ip[9] = 0x45, 64, protocol
		binary.BigEndian.PutUint16(ip[2:], 20+n)
		copy(ip[12:], src.AsSlice())
		copy(ip[16:], addr.AsSlice())
		binary.BigEndian.PutUint16(ip[10:], ^checksum.Checksum(ip, 0))
	} else {
		src = netip.MustParseAddr("fd7a:7265:6c61:7900::1")
		ip = make([]byte, 40)
		ip[0], ip[6], ip[7] = 0x60, protocol, 64
		binary.BigEndian.PutUint16(ip[4:], n)
		copy(ip[8:], src.AsSlice())
		copy(ip[24:], addr.AsSlice())
	}
	var pseudo uint16
	if protocol != 1 {
		pseudo = header.PseudoHeaderChecksum(tcpip.TransportProtocolNumber(protocol), tcpip.AddrFromSlice(src.AsSlice()), tcpip.AddrFromSlice(addr.AsSlice()), n)
	}
	binary.BigEndian.PutUint16(payload[checksumOffset:], ^checksum.Checksum(payload, pseudo))
	return append(ip, payload...)
}

func laptopTCP(flags header.TCPFlags, seq, ack uint32, body string) []byte {
	segment := append(make([]byte, 20), body...)
	header.TCP(segment).Encode(&header.TCPFields{SrcPort: 52600, DstPort: 65535, DataOffset: 20, Flags: flags, SeqNum: seq, AckNum: ack, WindowSize: 32768})
	return laptopPacket("1.1.1.1", 6, segment, 16)
}

func TestPacketTCP(t *testing.T) {
	d, phone := packetLab(t)
	d.inbound <- laptopTCP(header.TCPFlagSyn, 10, 0, "")
	c := acceptRelay(t, phone, "CONNECT", "1.1.1.1:65535")
	io.WriteString(c, "HTTP/1.1 200 OK\r\n\r\n")
	syn := header.TCP(header.IPv4(d.receive(t)).Payload())
	if syn.Flags() != header.TCPFlagSyn|header.TCPFlagAck || syn.AckNumber() != 11 || syn.SourcePort() != 65535 || syn.DestinationPort() != 52600 {
		t.Fatalf("bad SYN-ACK %x", syn)
	}
	ack := syn.SequenceNumber() + 1
	d.inbound <- laptopTCP(header.TCPFlagAck, 11, ack, "")
	d.inbound <- laptopTCP(header.TCPFlagAck|header.TCPFlagPsh, 11, ack, "upload")
	b := make([]byte, 6)
	if _, err := io.ReadFull(c, b); err != nil || string(b) != "upload" {
		t.Fatalf("TCP upload: %q %v", b, err)
	}
	io.WriteString(c, "download")
	for {
		reply := header.TCP(header.IPv4(d.receive(t)).Payload())
		if len(reply.Payload()) == 0 && reply.Flags() == header.TCPFlagAck {
			continue
		}
		if string(reply.Payload()) != "download" || reply.AckNumber() != 17 {
			t.Fatalf("TCP reply: %x", reply)
		}
		d.inbound <- laptopTCP(header.TCPFlagAck|header.TCPFlagRst, 17, ack+8, "")
		if _, err := io.ReadAll(c); err != nil {
			t.Fatalf("reset failed to close tunnel: %v", err)
		}
		break
	}
}

func TestPacketTCPDenied(t *testing.T) {
	d, phone := packetLab(t)
	d.inbound <- laptopTCP(header.TCPFlagSyn, 10, 0, "")
	c := acceptRelay(t, phone, "CONNECT", "1.1.1.1:65535")
	io.WriteString(c, "HTTP/1.1 403 Forbidden\r\n\r\n")
	if reply := header.TCP(header.IPv4(d.receive(t)).Payload()); reply.Flags()&header.TCPFlagRst == 0 {
		t.Fatalf("denied connection was acknowledged: %x", reply)
	}
}

func TestPacketUDP(t *testing.T) {
	d, phone := packetLab(t)
	var c *net.TCPConn
	for _, payload := range [][]byte{{0, 1, 255}, {}, bytes.Repeat([]byte{42}, 1232)} {
		packet := append(make([]byte, 8), payload...)
		header.UDP(packet).Encode(&header.UDPFields{SrcPort: 52600, DstPort: 1, Length: uint16(len(packet))})
		d.inbound <- laptopPacket("2606:4700:4700::1111", 17, packet, 6)
		if c == nil {
			c = acceptRelay(t, phone, "ZUDP", "[2606:4700:4700::1111]:1")
			io.WriteString(c, "HTTP/1.1 200 OK\r\n\r\n")
		}
		frame := make([]byte, 2+len(payload))
		if _, err := io.ReadFull(c, frame); err != nil || int(binary.BigEndian.Uint16(frame)) != len(payload) || !bytes.Equal(frame[2:], payload) {
			t.Fatalf("UDP upload %d bytes: %v", len(payload), err)
		}
		c.Write(frame)
		reply := header.UDP(header.IPv6(d.receive(t)).Payload())
		if reply.SourcePort() != 1 || reply.DestinationPort() != 52600 || !bytes.Equal(reply.Payload(), payload) {
			t.Fatalf("UDP reply: %d bytes", len(reply))
		}
	}
}

func TestPacketEcho(t *testing.T) {
	d, phone := packetLab(t)
	for _, tc := range []struct {
		dst                  string
		protocol, kind, want byte
		offset               int
	}{
		{"1.1.1.1", 1, 8, 0, 20},
		{"2606:4700:4700::1111", 58, 128, 129, 40},
	} {
		req := laptopPacket(tc.dst, tc.protocol, []byte{tc.kind, 0, 0, 0, 1, 2, 3, 4, 5, 6, 7}, 2)
		d.inbound <- req
		c := acceptRelay(t, phone, "ZPING", net.JoinHostPort(tc.dst, "0"))
		io.WriteString(c, "HTTP/1.1 200 OK\r\nX-ZRelay-RTT-Us: 21000\r\n\r\n")
		p := d.receive(t)
		n := netip.MustParseAddr(tc.dst).BitLen() / 8
		off := tc.offset
		if len(p) != len(req) || p[off] != tc.want || !bytes.Equal(p[off+4:], req[off+4:]) ||
			!bytes.Equal(p[off-2*n:off-n], req[off-n:off]) || !bytes.Equal(p[off-n:off], req[off-2*n:off-n]) {
			t.Fatalf("bad Echo reply %x", p)
		}
		var pseudo uint16
		if off == 40 {
			ip := header.IPv6(p)
			pseudo = header.PseudoHeaderChecksum(58, ip.SourceAddress(), ip.DestinationAddress(), uint16(len(p)-off))
		} else if checksum.Checksum(p[:20], 0) != 0xffff {
			t.Fatal("IPv4 checksum")
		}
		if checksum.Checksum(p[off:], pseudo) != 0xffff {
			t.Fatal("Echo checksum")
		}
		req[off+4] ^= 1
		if _, candidate := echoPacket(req); candidate != nil {
			t.Fatal("accepted corrupted Echo")
		}
	}
}

func TestPacketEchoTimeout(t *testing.T) {
	d, phone := packetLab(t)
	d.inbound <- laptopPacket("1.1.1.1", 1, []byte{8, 0, 0, 0, 1, 2, 3, 4}, 2)
	c := acceptRelay(t, phone, "ZPING", "1.1.1.1:0")
	io.WriteString(c, "HTTP/1.1 504 Gateway Timeout\r\n\r\n")
	if _, err := io.ReadAll(c); err != nil {
		t.Fatal(err)
	}
	select {
	case reply := <-d.outbound:
		t.Fatalf("false Echo reply %x", reply)
	case <-time.After(50 * time.Millisecond):
	}
}

func TestPacketPrivateTargets(t *testing.T) {
	for _, dst := range []string{"192.168.49.1", "127.0.0.1", "::1", "fd00::10", "fe80::1"} {
		addr := netip.MustParseAddr(dst)
		id := stack.TransportEndpointID{LocalAddress: tcpip.AddrFromSlice(addr.AsSlice()), LocalPort: 443}
		if _, ok := flowTarget(id); ok {
			t.Fatal("forwarded", dst)
		}
		protocol, kind := byte(1), byte(8)
		if addr.Is6() {
			protocol, kind = 58, 128
		}
		if _, p := echoPacket(laptopPacket(dst, protocol, []byte{kind, 0, 0, 0, 1, 2, 3, 4}, 2)); p != nil {
			t.Fatal("accepted private Echo", dst)
		}
	}
}

// A full-size Tailscale packet (1280 bytes) and WireGuard's 32 bytes of
// overhead must fit in a single UDP datagram on the laptop's virtual link.
func TestPacketWireGuardMTU(t *testing.T) {
	for _, dst := range []string{"1.1.1.1", "2606:4700:4700::1111"} {
		t.Run(dst, func(t *testing.T) {
			d, phone := packetLab(t)
			payload := bytes.Repeat([]byte{0, 1, 2, 3}, (1280+32)/4)
			packet := append(make([]byte, 8), payload...)
			header.UDP(packet).Encode(&header.UDPFields{SrcPort: 41641, DstPort: 41641, Length: uint16(len(packet))})
			wire := laptopPacket(dst, 17, packet, 6)
			d.inbound <- wire
			c := acceptRelay(t, phone, "ZUDP", net.JoinHostPort(dst, "41641"))
			if _, err := io.WriteString(c, "HTTP/1.1 200 OK\r\n\r\n"); err != nil {
				t.Fatal(err)
			}
			frame := make([]byte, len(payload)+2)
			if _, err := io.ReadFull(c, frame); err != nil || int(binary.BigEndian.Uint16(frame)) != len(payload) || !bytes.Equal(frame[2:], payload) {
				t.Fatalf("UDP upload: %v", err)
			}
			if _, err := c.Write(frame); err != nil {
				t.Fatal(err)
			}
			reply := d.receive(t)
			if len(reply) != len(wire) || len(reply) > datagramMTU {
				t.Fatalf("want a single %d-byte packet, received %d bytes, more than %d", len(wire), len(reply), datagramMTU)
			}
			udp := header.UDP(reply[len(reply)-len(packet):])
			if udp.SourcePort() != 41641 || udp.DestinationPort() != 41641 || int(udp.Length()) != len(packet) || !bytes.Equal(udp.Payload(), payload) {
				t.Fatal("UDP reply did not preserve the datagram")
			}
		})
	}
}

// TCP may use larger packets than a datagram. An app that must not split its
// datagrams has to learn the size that fits, all others arrive whole.
func TestPacketDatagramSize(t *testing.T) {
	const v4, v6 = "1.1.1.1", "2606:4700:4700::1111"
	datagram := func(dst string, size int, whole bool) []byte {
		head := 28
		if dst == v6 {
			head = 48
		}
		packet := append(make([]byte, 8), bytes.Repeat([]byte{7}, size-head)...)
		header.UDP(packet).Encode(&header.UDPFields{SrcPort: 52600, DstPort: 443, Length: uint16(len(packet))})
		b := laptopPacket(dst, 17, packet, 6)
		if whole {
			ip := header.IPv4(b)
			ip.SetFlagsFragmentOffset(header.IPv4FlagDontFragment, 0)
			ip.SetChecksum(0)
			ip.SetChecksum(^ip.CalculateChecksum())
		}
		return b
	}
	for _, tc := range []struct {
		dst   string
		size  int
		whole bool
		fits  bool
	}{
		{v4, datagramMTU, true, true},
		{v4, datagramMTU + 1, true, false},
		{v4, datagramMTU + 1, false, true},
		{v4, 9000, false, true},
		{v6, datagramMTU, false, true},
		{v6, datagramMTU + 1, false, false},
		{v6, 9000, false, false},
	} {
		if tc.size > tunnelMTU {
			continue // The laptop splits it.
		}
		t.Run(fmt.Sprint(tc.dst, " ", tc.size, " ", tc.whole), func(t *testing.T) {
			d, phone := packetLab(t)
			sent := datagram(tc.dst, tc.size, tc.whole)
			d.inbound <- sent
			if tc.fits {
				c := acceptRelay(t, phone, "ZUDP", net.JoinHostPort(tc.dst, "443"))
				io.WriteString(c, "HTTP/1.1 200 OK\r\n\r\n")
				size := make([]byte, 2)
				if _, err := io.ReadFull(c, size); err != nil {
					t.Fatal(err)
				}
				head := len(sent) - int(binary.BigEndian.Uint16(size))
				if head != 28 && head != 48 {
					t.Fatalf("%d of %d bytes arrived", len(sent)-head, len(sent))
				}
				return
			}
			p := d.receive(t)
			src, dst := netip.MustParseAddr(tc.dst), netip.MustParseAddr("198.18.0.1")
			if src.Is4() {
				ip := header.IPv4(p)
				m := header.ICMPv4(ip.Payload())
				if !ip.IsValid(len(p)) || !ip.IsChecksumValid() || ip.TransportProtocol() != header.ICMPv4ProtocolNumber || m.Type() != header.ICMPv4DstUnreachable || m.Code() != header.ICMPv4FragmentationNeeded || m.MTU() != datagramMTU || checksum.Checksum(m, 0) != 0xffff || !bytes.Equal(m.Payload(), sent[:28]) {
					t.Fatalf("answer %x", p)
				}
				if ip.SourceAddress() != tcpip.AddrFromSlice(src.AsSlice()) || ip.DestinationAddress() != tcpip.AddrFromSlice(dst.AsSlice()) {
					t.Fatalf("answer from %v to %v", ip.SourceAddress(), ip.DestinationAddress())
				}
			} else {
				ip := header.IPv6(p)
				m := header.ICMPv6(ip.Payload())
				sum := header.PseudoHeaderChecksum(header.ICMPv6ProtocolNumber, ip.SourceAddress(), ip.DestinationAddress(), uint16(len(m)))
				if !ip.IsValid(len(p)) || len(p) > header.IPv6MinimumMTU || ip.TransportProtocol() != header.ICMPv6ProtocolNumber || m.Type() != header.ICMPv6PacketTooBig || m.MTU() != datagramMTU || checksum.Checksum(m, sum) != 0xffff || !bytes.Equal(m.Payload(), sent[:len(m)-8]) {
					t.Fatalf("answer %x", p)
				}
				if ip.SourceAddress() != header.IPv6(sent).DestinationAddress() || ip.DestinationAddress() != header.IPv6(sent).SourceAddress() {
					t.Fatalf("answer from %v to %v", ip.SourceAddress(), ip.DestinationAddress())
				}
			}
			// The next one fits, and nothing of the large one went on.
			d.inbound <- datagram(tc.dst, 100, false)
			acceptRelay(t, phone, "ZUDP", net.JoinHostPort(tc.dst, "443"))
		})
	}
}
