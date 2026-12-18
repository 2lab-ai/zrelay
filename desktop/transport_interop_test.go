//go:build interop

package main

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"net"
	"os"
	"os/exec"
	"testing"
	"time"
)

// Run both Connect listeners against the phone's Java parser, framing and socket pumps.
func TestJavaTransport(t *testing.T) {
	ctx, stop := context.WithTimeout(context.Background(), 15*time.Second)
	defer stop()
	cmd := exec.CommandContext(ctx, "java", "-ea", "-cp", os.Getenv("ZRELAY_TRANSPORT_CLASSES"), "ai.twolab.relay.TransportFixture")
	cmd.Stderr = os.Stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { stop(); cmd.Wait() }()
	lines := bufio.NewScanner(stdout)
	if !lines.Scan() {
		t.Fatal("Java relay failed to start", lines.Err())
	}
	r := relay{addr: lines.Text()}
	if rtt, err := r.ping(ctx, "echo.invalid"); err != nil || rtt != 12500*time.Microsecond {
		t.Fatalf("ICMP relay header: %v, %v", rtt, err)
	}

	l := localTCP(t)
	startForward(t, func(ctx context.Context) error { return r.serveTCP(ctx, l, "echo.invalid:1") })
	tcp, err := net.DialTimeout("tcp4", l.Addr().String(), 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer tcp.Close()
	tcp.SetDeadline(time.Now().Add(4 * time.Second))
	want := bytes.Repeat([]byte{0, 255, 13, 10}, 20000)
	if _, err = tcp.Write(want); err != nil {
		t.Fatal(err)
	}
	if err = tcp.(*net.TCPConn).CloseWrite(); err != nil {
		t.Fatal(err)
	}
	if data, err := io.ReadAll(tcp); err != nil || !bytes.Equal(data, want) {
		t.Fatalf("TCP received %d bytes, %v", len(data), err)
	}

	u, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	startForward(t, func(ctx context.Context) error { return r.serveUDP(ctx, u, "echo.invalid:65535") })
	udp, err := net.DialUDP("udp4", nil, u.LocalAddr().(*net.UDPAddr))
	if err != nil {
		t.Fatal(err)
	}
	defer udp.Close()
	if err := prepareUDPSender(udp); err != nil {
		t.Fatal(err)
	}
	udp.SetDeadline(time.Now().Add(4 * time.Second))
	var buf [65507]byte
	for _, n := range []int{0, 1, len(buf), 0, 3} {
		if _, err = udp.Write(want[:n]); err != nil {
			t.Fatal(err)
		}
		if got, err := udp.Read(buf[:]); err != nil || !bytes.Equal(buf[:got], want[:n]) {
			t.Fatalf("UDP sent %d, received %d bytes, %v", n, got, err)
		}
	}
}
