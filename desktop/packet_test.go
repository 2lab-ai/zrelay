package main

import (
	"bytes"
	"context"
	"encoding/binary"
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
			if len(reply) != len(wire) || len(reply) > tunnelMTU {
				t.Fatalf("want a single %d-byte packet, received %d bytes with MTU %d", len(wire), len(reply), tunnelMTU)
			}
			udp := header.UDP(reply[len(reply)-len(packet):])
			if udp.SourcePort() != 41641 || udp.DestinationPort() != 41641 || int(udp.Length()) != len(packet) || !bytes.Equal(udp.Payload(), payload) {
				t.Fatal("UDP reply did not preserve the datagram")
			}
		})
	}
}

// Linux takes several packets at a time and answers with a number of bytes.
type batchTUN struct {
	*memoryTUN
	writes chan int
}

func (*batchTUN) BatchSize() int { return 8 }
func (d *batchTUN) Write(bufs [][]byte, offset int) (int, error) {
	total := 0
	for _, b := range bufs {
		if _, err := d.memoryTUN.Write([][]byte{b}, offset); err != nil {
			return total, err
		}
		total += len(b) - offset
	}
	d.writes <- len(bufs)
	return total, nil
}

// Packets that wait for the laptop go out together, in order, and all of them count.
func TestPacketWritesTogether(t *testing.T) {
	const packets = 100
	phone := localTCP(t)
	d := &batchTUN{&memoryTUN{inbound: make(chan []byte, 16), outbound: make(chan []byte), done: make(chan struct{})}, make(chan int, packets)}
	t.Cleanup(func() { close(d.done) })
	var session *packetSession
	ready := make(chan struct{})
	startForward(t, func(ctx context.Context) error {
		session = newPacketSession(ctx, relay{addr: phone.Addr().String()})
		close(ready)
		return session.run(d)
	})
	<-ready
	request := append(make([]byte, 8), 1)
	header.UDP(request).Encode(&header.UDPFields{SrcPort: 52600, DstPort: 9, Length: uint16(len(request))})
	d.inbound <- laptopPacket("1.1.1.1", 17, request, 6)
	c := acceptRelay(t, phone, "ZUDP", "1.1.1.1:9")
	io.WriteString(c, "HTTP/1.1 200 OK\r\n\r\n")
	for i := range packets {
		c.Write([]byte{0, 1, byte(i)})
	}
	time.Sleep(200 * time.Millisecond) // The laptop takes nothing for a while.
	size := 0
	for i := range packets {
		b := d.receive(t)
		size += len(b)
		if got := header.UDP(header.IPv4(b).Payload()).Payload(); len(got) != 1 || got[0] != byte(i) {
			t.Fatalf("packet %d carries %x", i, got)
		}
	}
	sum, most := 0, 0
	for sum < packets {
		n := <-d.writes
		sum, most = sum+n, max(most, n)
	}
	if most != 8 {
		t.Errorf("at most %d packets at a time", most)
	}
	if down := session.down.Load(); down != uint64(size) {
		t.Errorf("counted %d of %d bytes", down, size)
	}
}
