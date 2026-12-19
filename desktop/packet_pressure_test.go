package main

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"net"
	"net/textproto"
	"os"
	"testing"
	"time"

	"gvisor.dev/gvisor/pkg/tcpip/header"
)

func pressureDatagram(src, dst uint16, payload string) []byte {
	b := append(make([]byte, 8), payload...)
	header.UDP(b).Encode(&header.UDPFields{SrcPort: src, DstPort: dst, Length: uint16(len(b))})
	return laptopPacket("1.1.1.1", 17, b, 6)
}

// Issue a burst from independent UDP clients. Leave their tunnels open,
// without assuming how many the relay admits or the order of their dials.
func relayUnderPressure(t *testing.T, request []byte, want string) (*memoryTUN, *net.TCPConn) {
	t.Helper()
	d, phone := packetLab(t)
	for i := range 120 {
		d.inbound <- pressureDatagram(uint16(50000+i), 443, "load")
	}
	d.inbound <- request
	deadline := time.Now().Add(3 * time.Second)
	phone.SetDeadline(deadline)
	for {
		c, err := phone.AcceptTCP()
		if err != nil {
			select {
			case b := <-d.outbound:
				t.Fatalf("local response before relay accepted %s: %x", want, b)
			default:
				t.Fatalf("%s never reached phone during UDP burst: %v", want, err)
			}
		}
		t.Cleanup(func() { c.Close() })
		c.SetDeadline(deadline)
		in := textproto.NewReader(bufio.NewReader(c))
		line, err := in.ReadLine()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := in.ReadMIMEHeader(); err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(c, "HTTP/1.1 200 OK\r\n\r\n"); err != nil {
			t.Fatal(err)
		}
		switch line {
		case want + " HTTP/1.1":
			return d, c
		case "ZUDP 1.1.1.1:443 HTTP/1.1":
		default:
			t.Fatalf("unexpected request: %q", line)
		}
	}
}

func finishPressureTCP(t *testing.T, d *memoryTUN, c *net.TCPConn) {
	t.Helper()
	syn := header.TCP(header.IPv4(d.receive(t)).Payload())
	if syn.Flags() != header.TCPFlagSyn|header.TCPFlagAck || syn.AckNumber() != 11 {
		t.Fatalf("expected SYN-ACK after relay accepted, got %x", syn)
	}
	ack := syn.SequenceNumber() + 1
	d.inbound <- laptopTCP(header.TCPFlagAck, 11, ack, "")
	d.inbound <- laptopTCP(header.TCPFlagAck|header.TCPFlagPsh, 11, ack, "ok")
	var b [2]byte
	if _, err := io.ReadFull(c, b[:]); err != nil || string(b[:]) != "ok" {
		t.Fatalf("TCP upload after pressure: %x %v", b, err)
	}
	d.inbound <- laptopTCP(header.TCPFlagAck|header.TCPFlagRst, 13, ack, "")
}

func TestPacketTCPDuringUDPBurst(t *testing.T) {
	d, c := relayUnderPressure(t, laptopTCP(header.TCPFlagSyn, 10, 0, ""), "CONNECT 1.1.1.1:65535")
	finishPressureTCP(t, d, c)
}

func TestPacketDNSDuringUDPBurst(t *testing.T) {
	d, c := relayUnderPressure(t, pressureDatagram(53000, 53, "query"), "ZUDP 1.1.1.1:53")
	var b [7]byte
	if _, err := io.ReadFull(c, b[:]); err != nil || string(b[:]) != "\x00\x05query" {
		t.Fatalf("DNS upload: %x %v", b, err)
	}
	if _, err := io.WriteString(c, "\x00\x05reply"); err != nil {
		t.Fatal(err)
	}
	reply := header.UDP(header.IPv4(d.receive(t)).Payload())
	if reply.SourcePort() != 53 || reply.DestinationPort() != 53000 || !bytes.Equal(reply.Payload(), []byte("reply")) {
		t.Fatalf("wrong DNS reply: %x", reply)
	}
}

func TestPacketTCPBusyPhoneRecovers(t *testing.T) {
	d, phone := packetLab(t)
	syn := laptopTCP(header.TCPFlagSyn, 10, 0, "")
	d.inbound <- syn
	c := acceptRelay(t, phone, "CONNECT", "1.1.1.1:65535")
	if _, err := io.WriteString(c, "HTTP/1.1 503 Service Unavailable\r\nContent-Length: 0\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	c.Close()
	select {
	case b := <-d.outbound:
		t.Fatalf("busy phone caused premature TCP response: flags %v", header.TCP(header.IPv4(b).Payload()).Flags())
	case <-time.After(200 * time.Millisecond):
	}
	// The laptop retransmits the same SYN. The phone now has room.
	d.inbound <- syn
	c = acceptRelay(t, phone, "CONNECT", "1.1.1.1:65535")
	if _, err := io.WriteString(c, "HTTP/1.1 200 OK\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	finishPressureTCP(t, d, c)
}

func TestPacketTCPRecoversAfterLocalPressure(t *testing.T) {
	d, phone := packetLab(t)
	// With sixteen places on the phone, leave one for DNS and one for TCP.
	var held []*net.TCPConn
	for i := range 14 {
		d.inbound <- pressureDatagram(uint16(50000+i), 443, "u")
		c := acceptRelay(t, phone, "ZUDP", "1.1.1.1:443")
		held = append(held, c)
		if _, err := io.WriteString(c, "HTTP/1.1 200 OK\r\nX-ZRelay-Capacity: 16\r\n\r\n"); err != nil {
			t.Fatal(err)
		}
		var data [3]byte
		if _, err := io.ReadFull(c, data[:]); err != nil || string(data[:]) != "\x00\x01u" {
			t.Fatal("UDP setup", err)
		}
	}
	// Keep one real TCP session alive alongside the UDP traffic.
	segment := make([]byte, 20)
	header.TCP(segment).Encode(&header.TCPFields{SrcPort: 52601, DstPort: 443, DataOffset: 20, Flags: header.TCPFlagSyn, SeqNum: 10, WindowSize: 32768})
	d.inbound <- laptopPacket("1.1.1.1", 6, segment, 16)
	active := acceptRelay(t, phone, "CONNECT", "1.1.1.1:443")
	if _, err := io.WriteString(active, "HTTP/1.1 200 OK\r\nX-ZRelay-Capacity: 16\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	reply := header.TCP(header.IPv4(d.receive(t)).Payload())
	ack := reply.SequenceNumber() + 1
	segment = make([]byte, 20)
	header.TCP(segment).Encode(&header.TCPFields{SrcPort: 52601, DstPort: 443, DataOffset: 20, Flags: header.TCPFlagAck, SeqNum: 11, AckNum: ack, WindowSize: 32768})
	d.inbound <- laptopPacket("1.1.1.1", 6, segment, 16)
	syn := laptopTCP(header.TCPFlagSyn, 10, 0, "")
	d.inbound <- syn
	phone.SetDeadline(time.Now().Add(100 * time.Millisecond))
	if unexpected, err := phone.AcceptTCP(); err == nil {
		unexpected.Close()
		t.Fatal("new TCP dial took the last place reserved for DNS")
	} else if !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatal(err)
	}
	select {
	case b := <-d.outbound:
		t.Fatalf("local pressure produced a premature TCP response: %x", b)
	default:
	}
	held[0].Close()
	// A retransmission after teardown must reach the phone on this same TUN.
	d.inbound <- syn
	retry := time.AfterFunc(250*time.Millisecond, func() {
		select {
		case d.inbound <- syn:
		case <-d.done:
		}
	})
	defer retry.Stop()
	c := acceptRelay(t, phone, "CONNECT", "1.1.1.1:65535")
	if _, err := io.WriteString(c, "HTTP/1.1 200 OK\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	finishPressureTCP(t, d, c)

	// A new connection must not displace the existing stream.
	segment = append(make([]byte, 20), []byte("alive")...)
	header.TCP(segment).Encode(&header.TCPFields{SrcPort: 52601, DstPort: 443, DataOffset: 20, Flags: header.TCPFlagAck | header.TCPFlagPsh, SeqNum: 11, AckNum: ack, WindowSize: 32768})
	d.inbound <- laptopPacket("1.1.1.1", 6, segment, 16)
	var alive [5]byte
	if _, err := io.ReadFull(active, alive[:]); err != nil || string(alive[:]) != "alive" {
		t.Fatalf("established TCP stalled under pressure: %q %v", alive, err)
	}
}
