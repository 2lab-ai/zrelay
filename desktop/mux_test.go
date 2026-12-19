package main

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"gvisor.dev/gvisor/pkg/tcpip/header"
)

func receiveMuxRequest(t *testing.T, phone *net.TCPListener) *net.TCPConn {
	t.Helper()
	phone.SetDeadline(time.Now().Add(3 * time.Second))
	c, err := phone.AcceptTCP()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	c.SetDeadline(time.Now().Add(4 * time.Second))
	want := "ZMUX /mux HTTP/1.1\r\nHost: " + phone.Addr().String() + "\r\n\r\n"
	b := make([]byte, len(want))
	if _, err := io.ReadFull(c, b); err != nil || string(b) != want {
		t.Fatalf("wrong mux handshake %q: %v", b, err)
	}
	return c
}

func acceptMuxCarrier(t *testing.T, phone *net.TCPListener) *net.TCPConn {
	t.Helper()
	c := receiveMuxRequest(t, phone)
	if _, err := io.WriteString(c, "HTTP/1.1 200 OK\r\nX-ZRelay-Mux: 1\r\nX-ZRelay-Capacity: 32768\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	return c
}

func expectMuxFrame(t *testing.T, c net.Conn, typ byte, id uint32, want string) {
	t.Helper()
	var h [7]byte
	if _, err := io.ReadFull(c, h[:]); err != nil {
		t.Fatal(err)
	}
	p := make([]byte, int(binary.BigEndian.Uint16(h[5:])))
	if _, err := io.ReadFull(c, p); err != nil {
		t.Fatal(err)
	}
	if h[0] != typ || binary.BigEndian.Uint32(h[1:]) != id || string(p) != want {
		t.Fatalf("unexpected mux frame %x %q", h, p)
	}
}

func sendMuxFrame(t *testing.T, c net.Conn, typ byte, id uint32, p string) {
	t.Helper()
	frame := binary.BigEndian.AppendUint32([]byte{typ}, id)
	frame = binary.BigEndian.AppendUint16(frame, uint16(len(p)))
	if _, err := c.Write(append(frame, p...)); err != nil {
		t.Fatal(err)
	}
}

func TestMuxPacketTCP(t *testing.T) {
	phone := localTCP(t)
	d := &memoryTUN{inbound: make(chan []byte, 16), outbound: make(chan []byte, 16), done: make(chan struct{})}
	t.Cleanup(func() { close(d.done) })
	startForward(t, func(ctx context.Context) error {
		return runPackets(ctx, d, relay{addr: phone.Addr().String(), muxCapacity: 32768})
	})
	d.inbound <- laptopTCP(header.TCPFlagSyn, 10, 0, "")
	c := acceptMuxCarrier(t, phone)
	expectMuxFrame(t, c, 1, 1, "\x01\x01\x01\x01\xff\xff")
	sendMuxFrame(t, c, 3, 1, "")
	syn := header.TCP(header.IPv4(d.receive(t)).Payload())
	if syn.Flags() != header.TCPFlagSyn|header.TCPFlagAck {
		t.Fatalf("SYN-ACK: %x", syn)
	}
	ack := syn.SequenceNumber() + 1
	d.inbound <- laptopTCP(header.TCPFlagAck, 11, ack, "")
	d.inbound <- laptopTCP(header.TCPFlagAck|header.TCPFlagPsh, 11, ack, "upload")
	expectMuxFrame(t, c, 4, 1, "upload")
	sendMuxFrame(t, c, 4, 1, "download")
	for {
		reply := header.TCP(header.IPv4(d.receive(t)).Payload())
		if len(reply.Payload()) == 0 && reply.Flags() == header.TCPFlagAck {
			continue
		}
		if string(reply.Payload()) != "download" {
			t.Fatalf("wrong reply %x", reply)
		}
		break
	}
	expectMuxFrame(t, c, 8, 1, "\x00\x00\x00\x08")
	d.inbound <- laptopTCP(header.TCPFlagAck|header.TCPFlagRst, 17, ack+8, "")
}

func openMuxForTest(t *testing.T, m *muxClient, phone *net.TCPListener, udp bool) (*muxStream, *net.TCPConn) {
	t.Helper()
	type result struct {
		s   *muxStream
		err error
	}
	done := make(chan result, 1)
	go func() { s, err := m.open(context.Background(), "1.1.1.1:443", udp); done <- result{s, err} }()
	c := acceptMuxCarrier(t, phone)
	typ := byte(1)
	if udp {
		typ = 2
	}
	expectMuxFrame(t, c, typ, 1, "\x01\x01\x01\x01\x01\xbb")
	sendMuxFrame(t, c, 3, 1, "")
	select {
	case r := <-done:
		if r.err != nil {
			t.Fatal(r.err)
		}
		return r.s, c
	case <-time.After(2 * time.Second):
		t.Fatal("stream did not become ready")
	}
	return nil, nil
}

func TestMuxHalfClose(t *testing.T) {
	phone := localTCP(t)
	client := newMuxClient(context.Background(), relay{addr: phone.Addr().String()}, 32768)
	defer client.Close()
	s, c := openMuxForTest(t, client, phone, false)
	s.SetDeadline(time.Now().Add(2 * time.Second))
	sendMuxFrame(t, c, 4, 1, "world")
	sendMuxFrame(t, c, 5, 1, "")
	got, err := io.ReadAll(s)
	if err != nil || string(got) != "world" {
		t.Fatal(string(got), err)
	}
	expectMuxFrame(t, c, 8, 1, "\x00\x00\x00\x05")
	if _, err := s.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	expectMuxFrame(t, c, 4, 1, "hello")
	if err := s.CloseWrite(); err != nil {
		t.Fatal(err)
	}
	expectMuxFrame(t, c, 5, 1, "")
	s.Close()
}

func TestMuxEmptyUDP(t *testing.T) {
	phone := localTCP(t)
	client := newMuxClient(context.Background(), relay{addr: phone.Addr().String()}, 32768)
	defer client.Close()
	s, c := openMuxForTest(t, client, phone, true)
	defer s.Close()
	if err := s.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if n, err := s.Write(nil); n != 0 || err != nil {
		t.Fatalf("empty datagram write: %d, %v", n, err)
	}
	expectMuxFrame(t, c, 4, 1, "")
	sendMuxFrame(t, c, 4, 1, "")
	sendMuxFrame(t, c, 4, 1, "next")
	var b [8]byte
	if n, err := s.Read(b[:]); n != 0 || err != nil {
		t.Fatalf("empty datagram read: %d, %v", n, err)
	}
	if n, err := s.Read(b[:]); n != 4 || err != nil || string(b[:n]) != "next" {
		t.Fatalf("next datagram read: %d, %v, %q", n, err, b[:n])
	}
}

func TestMuxCarrierIsolationAndRecovery(t *testing.T) {
	phone := localTCP(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	client := newMuxClient(ctx, relay{addr: phone.Addr().String()}, 32768)
	defer client.Close()
	failed, first := warmMuxLane(t, client, phone)
	live, second := openMuxForTest(t, client, phone, false)
	// This credit was never consumed. Only this carrier must be rejected.
	sendMuxFrame(t, first, 8, 1, "\x00\x00\x00\x01")
	var b [2]byte
	failed.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := failed.Read(b[:]); !errors.Is(err, errMuxProtocol) {
		t.Fatalf("invalid window: %v", err)
	}
	replacement, c := openMuxForTest(t, client, phone, false)
	for _, tc := range []struct {
		s    *muxStream
		c    *net.TCPConn
		body string
	}{{live, second, "ok"}, {replacement, c, "up"}} {
		if _, err := tc.s.Write([]byte(tc.body)); err != nil {
			t.Fatal(err)
		}
		expectMuxFrame(t, tc.c, 4, 1, tc.body)
	}
	cancel()
	if _, err := live.Read(b[:]); err == nil {
		t.Fatal("read survived parent cancellation")
	}
	if _, err := client.openTCP(context.Background(), "1.1.1.1:443"); err == nil {
		t.Fatal("started stream after cancellation")
	}
}

func TestMuxCreditAndDeadline(t *testing.T) {
	phone := localTCP(t)
	client := newMuxClient(context.Background(), relay{addr: phone.Addr().String()}, 32768)
	defer client.Close()
	s, c := openMuxForTest(t, client, phone, false)
	defer s.Close()
	chunk := strings.Repeat("x", 16384)
	if n, err := s.Write([]byte(strings.Repeat(chunk, 4))); n != 65536 || err != nil {
		t.Fatal(n, err)
	}
	for range 4 {
		expectMuxFrame(t, c, 4, 1, chunk)
	}
	s.SetWriteDeadline(time.Now().Add(25 * time.Millisecond))
	if n, err := s.Write([]byte("pending")); n != 0 || !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("write without credit: %d, %v", n, err)
	}
	s.SetWriteDeadline(time.Now().Add(2 * time.Second))
	sendMuxFrame(t, c, 8, 1, "\x00\x00\x00\x02")
	if n, err := s.Write([]byte("go")); n != 2 || err != nil {
		t.Fatal(n, err)
	}
	expectMuxFrame(t, c, 4, 1, "go")
}

func TestMuxNegotiationRejectsInvalidValues(t *testing.T) {
	for _, v := range []string{"", "1", "15", "32769", "032768", "32768, 32768"} {
		h := make(http.Header)
		h.Set("X-ZRelay-Mux", "1")
		h.Set("X-ZRelay-Capacity", v)
		if _, err := muxAdvertisement(h); err == nil {
			t.Fatalf("invalid limit %q allowed", v)
		}
	}
	h := make(http.Header)
	h.Set("X-ZRelay-Capacity", "32768")
	if n, err := muxAdvertisement(h); err != nil || n != 0 {
		t.Fatal("direct phone incorrectly negotiated mux")
	}
	h.Set("X-ZRelay-Mux", "1")
	h.Add("X-ZRelay-Mux", "1")
	if _, err := muxAdvertisement(h); err == nil {
		t.Fatal("duplicate capability accepted")
	}
}

func TestMuxCarrierEOFIsNotStreamFIN(t *testing.T) {
	for _, tc := range []struct{ name, tail string }{
		{"between frames", ""},
		{"partial header", "\x04\x00"},
		{"missing body", "\x04\x00\x00\x00\x01\x00\x05"},
		{"partial body", "\x04\x00\x00\x00\x01\x00\x05ab"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			phone := localTCP(t)
			client := newMuxClient(context.Background(), relay{addr: phone.Addr().String()}, 32768)
			defer client.Close()
			s, c := openMuxForTest(t, client, phone, false)
			s.SetDeadline(time.Now().Add(2 * time.Second))
			sendMuxFrame(t, c, 4, 1, "abc")
			var prefix [3]byte
			if _, err := io.ReadFull(s, prefix[:]); err != nil || string(prefix[:]) != "abc" {
				t.Fatal("prefix", err)
			}
			if _, err := io.WriteString(c, tc.tail); err != nil {
				t.Fatal(err)
			}
			if err := c.CloseWrite(); err != nil {
				t.Fatal(err)
			}
			if n, err := io.Copy(io.Discard, s); n != 0 || !errors.Is(err, io.ErrUnexpectedEOF) {
				t.Fatalf("truncated download reported %d bytes, %v", n, err)
			}
		})
	}
}

func warmMuxLane(t *testing.T, client *muxClient, phone *net.TCPListener) (*muxStream, *net.TCPConn) {
	t.Helper()
	first, c := openMuxForTest(t, client, phone, false)
	for id := uint32(2); id <= 32; id++ {
		done := make(chan error, 1)
		go func() { _, err := client.openTCP(context.Background(), "1.1.1.1:443"); done <- err }()
		expectMuxFrame(t, c, 1, id, "\x01\x01\x01\x01\x01\xbb")
		sendMuxFrame(t, c, 3, id, "")
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	return first, c
}

func TestMuxNewLaneRefusal(t *testing.T) {
	for _, status := range []string{"503 Service Unavailable", "403 Forbidden", "200 OK"} {
		t.Run(status, func(t *testing.T) {
			phone := localTCP(t)
			client := newMuxClient(context.Background(), relay{addr: phone.Addr().String()}, 32768)
			defer client.Close()
			_, c := warmMuxLane(t, client, phone)
			done := make(chan error, 1)
			go func() {
				s, err := client.openTCP(context.Background(), "1.1.1.1:443")
				if err == nil {
					_, err = s.Write([]byte("new"))
				}
				done <- err
			}()
			extra := receiveMuxRequest(t, phone)
			if _, err := io.WriteString(extra, "HTTP/1.1 "+status+"\r\nContent-Length: 0\r\n\r\n"); err != nil {
				t.Fatal(err)
			}
			extra.Close()
			if status == "503 Service Unavailable" {
				expectMuxFrame(t, c, 1, 33, "\x01\x01\x01\x01\x01\xbb")
				sendMuxFrame(t, c, 3, 33, "")
				expectMuxFrame(t, c, 4, 33, "new")
				if err := <-done; err != nil {
					t.Fatal(err)
				}
			} else {
				select {
				case err := <-done:
					if !errors.Is(err, errMuxProtocol) {
						t.Fatalf("bad handshake: %v", err)
					}
				case <-time.After(time.Second):
					t.Fatal("retried a denied or malformed handshake")
				}
			}
		})
	}
}

func TestMuxControlBurstDoesNotDisconnectSiblings(t *testing.T) {
	// Keep the writer stopped while a consumer reads in single bytes and
	// other streams finish. Then let it drain over a real pipe.
	conn, peer := net.Pipe()
	defer peer.Close()
	client := newMuxClient(context.Background(), relay{}, 32768)
	defer client.Close()
	c := &muxCarrier{client: client, conn: conn, stopHook: func() bool { return true }, streams: make(map[uint32]*muxStream), wake: make(chan struct{}, 1), done: make(chan struct{})}
	defer c.stop(context.Canceled)
	add := func(id uint32) *muxStream {
		s := &muxStream{c: c, id: id, ready: true, recv: 65536, send: 65536}
		c.streams[id] = s
		client.live.Add(1)
		return s
	}
	reader, sibling := add(1), add(2)
	if !reader.frameLocked(muxData, make([]byte, 4096)) {
		t.Fatal("data rejected")
	}
	var b [1]byte
	for range 4096 {
		if _, err := io.ReadFull(reader, b[:]); err != nil {
			t.Fatal(err)
		}
	}
	for i := uint32(3); i < 3003; i++ {
		s := add(i)
		if i%2 == 0 {
			s.CloseWrite()
		} else {
			s.Close()
		}
	}
	peer.SetDeadline(time.Now().Add(5 * time.Second))
	go c.writeLoop()
	expectMuxFrame(t, peer, 8, 1, "\x00\x00\x10\x00")
	for i := uint32(3); i < 3003; i++ {
		typ := byte(6)
		if i%2 == 0 {
			typ = 5
		}
		expectMuxFrame(t, peer, typ, i, "")
	}
	sibling.SetDeadline(time.Now().Add(time.Second))
	if _, err := sibling.Write([]byte("ok")); err != nil {
		t.Fatal(err)
	}
	expectMuxFrame(t, peer, 4, 2, "ok")
}
