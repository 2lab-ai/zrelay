package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"net"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/metacubex/gvisor/pkg/tcpip/checksum"
)

// Build both protocol families without configuring an OS interface, a route,
// a DNS service, or a network connection.
func testStackPacket(dst netip.Addr, protocol byte, segment []byte) []byte {
	start := 20
	if dst.Is6() {
		start = 40
	}
	p := make([]byte, start+len(segment))
	if dst.Is4() {
		p[0], p[8], p[9] = 0x45, 64, protocol
		binary.BigEndian.PutUint16(p[2:], uint16(len(p)))
		copy(p[12:], stackLocal4.AsSlice())
		copy(p[16:], dst.AsSlice())
		checksum.Put(p[10:], ^checksum.Checksum(p[:20], 0))
	} else {
		p[0], p[6], p[7] = 0x60, protocol, 64
		binary.BigEndian.PutUint16(p[4:], uint16(len(segment)))
		copy(p[8:], stackLocal6.AsSlice())
		copy(p[24:], dst.AsSlice())
	}
	copy(p[start:], segment)
	s := p[start:]
	if protocol == 1 {
		checksum.Put(s[2:], ^checksum.Checksum(s, 0))
		return p
	}
	offset := 16
	if protocol == 17 {
		binary.BigEndian.PutUint16(s[4:], uint16(len(s)))
		offset = 6
	}
	sum := checksum.Checksum(p[start-2*len(dst.AsSlice()):start], 0)
	pseudo := []byte{0, protocol, byte(len(s) >> 8), byte(len(s))}
	sum = checksum.Checksum(s, checksum.Checksum(pseudo, sum))
	if sum == 0xffff {
		sum = 0
	}
	checksum.Put(s[offset:], ^sum)
	return p
}

func TestStackRejectsForgedPackets(t *testing.T) {
	for _, ip := range []string{
		"0.2.3.4", "127.0.0.1", "10.2.3.4", "100.64.1.1", "169.254.169.254",
		"172.16.0.1", "192.0.0.4", "192.168.49.1", "192.0.2.1", "198.18.0.1",
		"198.51.100.9", "203.0.113.1", "224.0.0.1", "240.2.3.4", "::1", "::",
		"::ffff:1.1.1.1", "2001:db8::1", "2002:0a00:1::", "64:ff9b::a00:1",
		"fe80::1", "fc00::1", "ff02::1", "3fff::1",
	} {
		if stackPublicIP(netip.MustParseAddr(ip)) {
			t.Errorf("allowed reserved address %s", ip)
		}
	}
	for _, ip := range []string{"1.1.1.1", "2606:4700:4700::1111"} {
		dst := netip.MustParseAddr(ip)
		packet := testStackPacket(dst, 17, []byte{50, 70, 0, 53, 0, 0, 0, 0, 42})
		if p, ok := inspectStackPacket(packet); !ok || p.target != dst || p.echo {
			t.Fatal("valid packet rejected", ip)
		}
		for i := range packet {
			if _, ok := inspectStackPacket(packet[:i]); ok {
				t.Fatal("accepted truncated packet", i)
			}
		}
		packet[len(packet)-1]++
		if _, ok := inspectStackPacket(packet); ok {
			t.Fatal("accepted bad payload checksum")
		}
		packet[len(packet)-1]--
		packet[len(packet)-2], packet[len(packet)-3] = 0, 0
		if _, ok := inspectStackPacket(packet); ok != dst.Is4() {
			t.Fatal("wrong zero UDP checksum policy")
		}
		if dst.Is4() {
			packet[12]++
			packet[10], packet[11] = 0, 0
			checksum.Put(packet[10:], ^checksum.Checksum(packet[:20], 0))
			if _, ok := inspectStackPacket(packet); ok {
				t.Fatal("accepted packet from another host")
			}
		}
	}
}

type stackTestDevice struct {
	in, out chan []byte
	closed  chan struct{}
	once    sync.Once
}

func (d *stackTestDevice) Close() error {
	d.once.Do(func() { close(d.closed) })
	return nil
}

func (d *stackTestDevice) Read(p []byte) (int, error) {
	select {
	case <-d.closed:
		return 0, io.EOF
	case packet := <-d.in:
		return copy(p, packet), nil
	}
}

func (d *stackTestDevice) Write(p []byte) (int, error) {
	select {
	case <-d.closed:
		return 0, io.ErrClosedPipe
	case d.out <- bytes.Clone(p):
		return len(p), nil
	}
}

type stackTestRelay struct {
	targets chan netip.AddrPort
}

func (r *stackTestRelay) dialTCP(ctx context.Context, dst netip.AddrPort) (net.Conn, error) {
	r.targets <- dst
	a, b := net.Pipe()
	go func() {
		defer b.Close()
		io.Copy(b, b)
	}()
	return a, nil
}

func (r *stackTestRelay) openUDP(ctx context.Context, dst netip.AddrPort) (net.Conn, error) {
	return r.dialTCP(ctx, dst)
}

func (r *stackTestRelay) echo(ctx context.Context, dst netip.Addr, data []byte) ([]byte, error) {
	r.targets <- netip.AddrPortFrom(dst, 0)
	reply := bytes.Clone(data)
	reply[0], reply[2], reply[3] = 0, 0, 0
	checksum.Put(reply[2:], ^checksum.Checksum(reply, 0))
	return reply, nil
}

func testStackHarness(t *testing.T) (*stackTestDevice, *stackTestRelay) {
	t.Helper()
	d := &stackTestDevice{in: make(chan []byte, 8), out: make(chan []byte, 8), closed: make(chan struct{})}
	r := &stackTestRelay{targets: make(chan netip.AddrPort, 16)}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- servePacketStack(ctx, d, r) }()
	t.Cleanup(func() {
		cancel()
		d.Close()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(3 * time.Second):
			t.Error("packet stack failed to stop")
		}
	})
	return d, r
}

func testStackNext[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case result := <-ch:
		return result
	case <-time.After(3 * time.Second):
		t.Fatal("packet stack timeout")
		var zero T
		return zero
	}
}

func TestStackUDPAndEcho(t *testing.T) {
	d, r := testStackHarness(t)
	for _, ip := range []string{"1.1.1.1", "2606:4700:4700::1111"} {
		dst := netip.MustParseAddr(ip)
		query := testStackPacket(dst, 17, []byte{50, 70, 0, 53, 0, 0, 0, 0, 1, 2, 3})
		d.in <- query
		d.in <- query
		if got := testStackNext(t, r.targets); got != netip.AddrPortFrom(dst, 53) {
			t.Fatal("wrong DNS destination or duplicate UDP session", got)
		}
		for i := 0; i < 2; i++ {
			p := testStackNext(t, d.out)
			if len(p) != len(query) {
				t.Fatalf("unexpected DNS reply length %d", len(p))
			}
			h, width := len(p)-11, dst.BitLen()/8
			if !bytes.Equal(p[h-width*2:h-width], dst.AsSlice()) ||
				!bytes.Equal(p[h-width:h], query[h-width*2:h-width]) ||
				!bytes.Equal(p[h:h+4], []byte{0, 53, 50, 70}) ||
				!bytes.Equal(p[h+8:], []byte{1, 2, 3}) {
				t.Fatal("wrong DNS response", p)
			}
			// Exchanging addresses preserves header and transport checksums.
			copy(p[h-width*2:h], query[h-width*2:h])
			if _, ok := inspectStackPacket(p); !ok {
				t.Fatal("invalid response checksum")
			}
		}
	}
	dst := netip.MustParseAddr("8.8.8.8")
	ping := testStackPacket(dst, 1, []byte{8, 0, 0, 0, 1, 2, 0, 1, 42})
	d.in <- ping
	if got := testStackNext(t, r.targets); got != netip.AddrPortFrom(dst, 0) {
		t.Fatal("echo did not reach relay")
	}
	reply := testStackNext(t, d.out)
	if len(reply) != len(ping) || reply[20] != 0 || !bytes.Equal(reply[24:], ping[24:]) ||
		!bytes.Equal(reply[12:16], dst.AsSlice()) || checksum.Checksum(reply[20:], 0) != 0xffff ||
		checksum.Checksum(reply[:20], 0) != 0xffff {
		t.Fatal("bad echo reply")
	}
	bad := bytes.Clone(reply[20:])
	bad[4]++
	bad[2], bad[3] = 0, 0
	checksum.Put(bad[2:], ^checksum.Checksum(bad, 0))
	if stackEchoReply(ping, bad) {
		t.Fatal("accepted reply with another identifier")
	}
}

func TestStackTCPHandshake(t *testing.T) {
	d, r := testStackHarness(t)
	for _, ip := range []string{"1.1.1.1", "2606:4700:4700::1111"} {
		dst := netip.MustParseAddr(ip)
		h := 20
		if dst.Is6() {
			h = 40
		}
		seg := make([]byte, 20)
		copy(seg, []byte{90, 7, 0, 22})
		binary.BigEndian.PutUint32(seg[4:], 123)
		seg[12], seg[13], seg[14] = 0x50, 2, 0x7f
		d.in <- testStackPacket(dst, 6, seg)
		if got := testStackNext(t, r.targets); got != netip.AddrPortFrom(dst, 22) {
			t.Fatal("wrong SSH destination", got)
		}
		synAck := testStackNext(t, d.out)
		if len(synAck) < h+20 || synAck[h+13]&0x12 != 0x12 || binary.BigEndian.Uint32(synAck[h+8:]) != 124 {
			t.Fatal("invalid SYN-ACK", synAck)
		}
		binary.BigEndian.PutUint32(seg[4:], 124)
		binary.BigEndian.PutUint32(seg[8:], binary.BigEndian.Uint32(synAck[h+4:])+1)
		seg[13] = 0x10
		d.in <- testStackPacket(dst, 6, seg)
		seg[13] = 0x18
		payload := []byte("SSH-2.0-Test\r\n")
		d.in <- testStackPacket(dst, 6, append(seg, payload...))
		for {
			p := testStackNext(t, d.out)
			if len(p) < h+20 {
				t.Fatal("short TCP response")
			}
			start := h + int(p[h+12]>>4)*4
			if len(p) == start {
				continue
			}
			if start > len(p) || !bytes.Equal(p[start:], payload) {
				t.Fatal("wrong SSH reply")
			}
			break
		}
		// Acknowledge before creating a flow in the other address family.
		binary.BigEndian.PutUint32(seg[4:], 124+uint32(len(payload)))
		binary.BigEndian.PutUint32(seg[8:], binary.BigEndian.Uint32(seg[8:])+uint32(len(payload)))
		seg[13] = 0x10
		d.in <- testStackPacket(dst, 6, seg)
	}
}

// Pair independent read/write pipes so EOF in one direction is a genuine
// half-close. The remote sends its entire response after receiving FIN.
type stackHalfTestConn struct {
	net.Conn
	input net.Conn
}

func (c stackHalfTestConn) Read(dst []byte) (int, error) { return c.input.Read(dst) }
func (c stackHalfTestConn) CloseWrite() error            { return c.Conn.Close() }
func (c stackHalfTestConn) Close() error {
	c.input.Close()
	return c.Conn.Close()
}

func TestStackHalfCloseAndIdle(t *testing.T) {
	client, toRemote := net.Pipe()
	fromRemote, response := net.Pipe()
	server, toLocal := net.Pipe()
	fromLocal, request := net.Pipe()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		bridgeStackFlow(ctx, stackHalfTestConn{fromRemote, toRemote}, stackHalfTestConn{fromLocal, toLocal}, false, stackTCPIdle)
	}()
	defer response.Close()
	defer request.Close()
	if _, err := client.Write([]byte("request")); err != nil {
		t.Fatal(err)
	}
	client.Close()
	if data, err := io.ReadAll(request); err != nil || string(data) != "request" {
		t.Fatal("missing request or FIN", err)
	}
	if _, err := server.Write([]byte("response")); err != nil {
		t.Fatal(err)
	}
	server.Close()
	if data, err := io.ReadAll(response); err != nil || string(data) != "response" {
		t.Fatal("missing response after FIN", err)
	}
	testStackNext(t, done)
	a, aPeer := net.Pipe()
	b, bPeer := net.Pipe()
	defer aPeer.Close()
	defer bPeer.Close()
	bridgeStackFlow(ctx, a, b, true, 10*time.Millisecond)
	if ctx.Err() != nil {
		t.Fatal("idle expiry did not close both directions")
	}
}

func BenchmarkStackPacketCheck(b *testing.B) {
	seg := make([]byte, systemTunnelMTU-40)
	copy(seg, []byte{50, 70, 1, 187})
	p := testStackPacket(netip.MustParseAddr("2606:4700:4700::1111"), 17, seg)
	b.SetBytes(int64(len(p)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, ok := inspectStackPacket(p); !ok {
			b.Fatal("bad packet")
		}
	}
}
