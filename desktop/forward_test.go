package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type testCloser func()

func (close testCloser) Close() error { close(); return nil }

func TestCloseOnCancel(t *testing.T) {
	for _, cancelFirst := range []bool{true, false} {
		ctx, cancel := context.WithCancel(context.Background())
		var calls atomic.Int32
		closed := make(chan struct{}, 1)
		finish := closeOnCancel(ctx, testCloser(func() {
			calls.Add(1)
			closed <- struct{}{}
		}))
		if cancelFirst {
			cancel()
			select {
			case <-closed:
			case <-time.After(time.Second):
				t.Fatal("cancellation did not close socket")
			}
		}
		finish()
		cancel()
		if calls.Load() != 1 {
			t.Fatal("socket close count", calls.Load())
		}
	}
}

func TestRelayAddresses(t *testing.T) {
	links := linkTable{{}: {IP: net.IPv4(192, 168, 49, 2), Mask: net.CIDRMask(24, 32)}}
	for _, bad := range []string{"1.1.1.1:8787", "localhost:8787", "127.0.0.1:8787", "192.168.49.2:8787", "192.168.49.255:8787", "192.168.48.1:8787", "192.168.49.1:80"} {
		if _, err := phoneRelay(bad, links); err == nil {
			t.Error(bad)
		}
	}
	if _, err := phoneRelay("192.168.49.1:8787", links); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"0=a.com:1", "1=a.com:0", "65536=a.com:1", "1=a.com:65536", "1=127.0.0.1:22", "1=127.1:22", "1=abc@a.com:22", "1=a.com/path:22", "1=[::1]:22", "1=a.com:22\r\nHost: a.com:22", "1=a.com\r\nX:22", "1=[a.com]:22"} {
		if _, _, err := mapping(bad); err == nil {
			t.Error(bad)
		}
	}
	for _, ok := range []string{"1=example.org:65535", "65535=[2606:4700:4700::1111]:1", "5353=1.1.1.1:53"} {
		if _, _, err := mapping(ok); err != nil {
			t.Error(err)
		}
	}
}

func localTCP(t *testing.T) *net.TCPListener {
	l, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	return l
}

func acceptRelay(t *testing.T, l *net.TCPListener, method, dest string) *net.TCPConn {
	l.SetDeadline(time.Now().Add(3 * time.Second))
	c, err := l.AcceptTCP()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	c.SetDeadline(time.Now().Add(3 * time.Second))
	want := fmt.Sprintf("%s %s HTTP/1.1\r\nHost: %s\r\n\r\n", method, dest, dest)
	b := make([]byte, len(want))
	if _, err := io.ReadFull(c, b); err != nil || string(b) != want {
		t.Fatalf("%q %v", b, err)
	}
	return c
}

func startForward(t *testing.T, fn func(context.Context) error) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- fn(ctx) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(time.Second):
			t.Error("blocked during shutdown")
		}
	})
}

func TestForwardTCP(t *testing.T) {
	phone, l := localTCP(t), localTCP(t)
	r := relay{addr: phone.Addr().String()}
	startForward(t, func(ctx context.Context) error { return r.serveTCP(ctx, l, "example.org:22") })
	client, err := net.DialTCP("tcp4", nil, l.Addr().(*net.TCPAddr))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	client.SetDeadline(time.Now().Add(3 * time.Second))
	client.Write([]byte("request"))
	client.CloseWrite()
	c := acceptRelay(t, phone, "CONNECT", "example.org:22")
	io.WriteString(c, "HTTP/1.1 200 Connection Established\r\n\r\nhello")
	if b, err := io.ReadAll(c); err != nil || string(b) != "request" {
		t.Fatal(string(b), err)
	}
	io.WriteString(c, strings.Repeat("!", 10000))
	c.CloseWrite()
	if b, err := io.ReadAll(client); err != nil || string(b) != "hello"+strings.Repeat("!", 10000) {
		t.Fatal(len(b), err)
	}
}

func TestForwardUDP(t *testing.T) {
	phone := localTCP(t)
	l, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	r := relay{addr: phone.Addr().String()}
	startForward(t, func(ctx context.Context) error { return r.serveUDP(ctx, l, "example.org:53") })
	for i := byte(1); i <= 2; i++ {
		client, err := net.DialUDP("udp4", nil, l.LocalAddr().(*net.UDPAddr))
		if err != nil {
			t.Fatal(err)
		}
		defer client.Close()
		client.SetDeadline(time.Now().Add(3 * time.Second))
		client.Write([]byte{i})
		client.Write(nil)
		c := acceptRelay(t, phone, "ZUDP", "example.org:53")
		io.WriteString(c, "HTTP/1.1 200 OK\r\n\r\n")
		b := make([]byte, 5)
		if _, err := io.ReadFull(c, b); err != nil || !bytes.Equal(b, []byte{0, 1, i, 0, 0}) {
			t.Fatal(b, err)
		}
		c.Write([]byte{0, 0, 0, 1, i, 0, 1, i + 1})
		for _, want := range [][]byte{{}, {i}, {i + 1}} {
			n, err := client.Read(b)
			if err != nil || !bytes.Equal(b[:n], want) {
				t.Fatal(b, n, err)
			}
		}
		// Exercise Connect's reply socket independently of the client's send limit.
		frame := bytes.Repeat([]byte{i}, 2+maxDatagram)
		binary.BigEndian.PutUint16(frame, maxDatagram)
		if _, err := c.Write(frame); err != nil {
			t.Fatal(err)
		}
		var reply [maxDatagram]byte
		if n, err := client.Read(reply[:]); err != nil || !bytes.Equal(reply[:n], frame[2:]) {
			t.Fatalf("max UDP reply: got %d bytes, %v", n, err)
		}
	}
}

func TestForwardDenied(t *testing.T) {
	for _, status := range []string{"302 Found", "403 Forbidden", "200 OK\r\nX: " + strings.Repeat("a", 9000)} {
		phone := localTCP(t)
		r := relay{addr: phone.Addr().String()}
		result := make(chan error, 1)
		go func() {
			result <- r.tunnel(context.Background(), "CONNECT", "example.org:22", func(*net.TCPConn, *bufio.Reader, http.Header) error { return nil })
		}()
		c := acceptRelay(t, phone, "CONNECT", "example.org:22")
		fmt.Fprintf(c, "HTTP/1.1 %s\r\n\r\n", status)
		c.Close()
		if <-result == nil {
			t.Fatal("invalid reply accepted")
		}
	}
}

func TestRelayPing(t *testing.T) {
	const header = "\r\nX-ZRelay-RTT-Us: "
	for _, reply := range []string{"200 OK" + header + "12345", "200 OK", "200 OK" + header + "-1", "200 OK" + header + "2" + header + "3", "200 OK" + header + "9999999999999999", "200 OK" + header + "2000000", "403 Forbidden", "502 Bad Gateway", "504 Gateway Timeout" + header + "1"} {
		phone := localTCP(t)
		r := relay{addr: phone.Addr().String()}
		type pingResult struct {
			d   time.Duration
			err error
		}
		result := make(chan pingResult, 1)
		go func() {
			d, err := r.ping(context.Background(), "2606:4700:4700::1111")
			result <- pingResult{d, err}
		}()
		c := acceptRelay(t, phone, "ZPING", "[2606:4700:4700::1111]:0")
		fmt.Fprintf(c, "HTTP/1.1 %s\r\nContent-Length: 0\r\n\r\n", reply)
		c.Close()
		got := <-result
		if reply == "200 OK"+header+"12345" {
			if got.err != nil || got.d != 12345*time.Microsecond {
				t.Fatal(got)
			}
		} else if got.err == nil || got.d != 0 {
			t.Fatal("false success", reply)
		}
	}
}

func TestCancelPendingPing(t *testing.T) {
	phone := localTCP(t)
	r := relay{addr: phone.Addr().String()}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := r.ping(ctx, "example.org")
		done <- err
	}()
	acceptRelay(t, phone, "ZPING", "example.org:0")
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("false success")
		}
	case <-time.After(time.Second):
		t.Fatal("cancellation did not close handshake")
	}
}

func TestForwardTCPServerFINFirst(t *testing.T) {
	phone, l := localTCP(t), localTCP(t)
	r := relay{addr: phone.Addr().String()}
	startForward(t, func(ctx context.Context) error { return r.serveTCP(ctx, l, "example.org:65535") })
	client, err := net.DialTCP("tcp4", nil, l.Addr().(*net.TCPAddr))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	client.SetDeadline(time.Now().Add(3 * time.Second))
	c := acceptRelay(t, phone, "CONNECT", "example.org:65535")
	io.WriteString(c, "HTTP/1.1 200 Connection Established\r\n\r\nhello")
	c.CloseWrite()
	if b, err := io.ReadAll(client); err != nil || string(b) != "hello" {
		t.Fatal(string(b), err)
	}
	final := bytes.Repeat([]byte("final"), 20000)
	if _, err := client.Write(final); err != nil {
		t.Fatal(err)
	}
	if err := client.CloseWrite(); err != nil {
		t.Fatal(err)
	}
	if b, err := io.ReadAll(c); err != nil || !bytes.Equal(b, final) {
		t.Fatalf("upload after server FIN: got %d bytes, %v", len(b), err)
	}
}

func TestNumericUDPHandshakeStall(t *testing.T) {
	phone := localTCP(t)
	r := relay{addr: phone.Addr().String()}
	const dst = "1.1.1.1:41641"
	result := make(chan error, 1)
	try := func() {
		result <- r.tunnel(context.Background(), "ZUDP", dst, func(c *net.TCPConn, _ *bufio.Reader, _ http.Header) error {
			_, err := c.Write([]byte{0, 1, 42})
			return err
		})
	}
	start := time.Now()
	go try()
	old := acceptRelay(t, phone, "ZUDP", dst)
	old.SetDeadline(time.Now().Add(6 * time.Second))
	select {
	case err := <-result:
		elapsed := time.Since(start)
		if err == nil || elapsed < numericUDPSetup-100*time.Millisecond {
			t.Fatal("unexpected handshake result", elapsed, err)
		}
		t.Log("abandoned unresponsive phone handshake after", elapsed)
	case <-time.After(5 * time.Second):
		t.Fatal("numeric UDP flow held stale datagrams")
	}
	var b [3]byte
	if n, err := old.Read(b[:]); n != 0 || err == nil {
		t.Fatal("late packet", n, err)
	}
	go try()
	next := acceptRelay(t, phone, "ZUDP", dst)
	io.WriteString(next, "HTTP/1.1 200 OK\r\n\r\n")
	if _, err := io.ReadFull(next, b[:]); err != nil || b != [3]byte{0, 1, 42} {
		t.Fatal("clean association", b, err)
	}
	if err := <-result; err != nil {
		t.Fatal(err)
	}
}
