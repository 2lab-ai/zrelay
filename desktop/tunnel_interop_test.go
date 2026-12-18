//go:build interop

package main

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"strconv"
	"testing"
	"time"
)

// No route edits or virtual adapters. The Java fixture checks every target and
// maps it to loopback behind the production TCP and datagram listeners.
func TestJavaTunnel(t *testing.T) {
	classes := os.Getenv("ZRELAY_TUNNEL_CLASSES")
	if classes == "" {
		t.Fatal("run scripts/test-tunnel.sh to compile the Android relay fixture")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "java", "-ea", "-cp", classes, "ai.twolab.relay.TunnelFixture")
	cmd.Stderr = os.Stderr
	input, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		input.Close()
		if t.Failed() {
			cancel()
		}
		if err := cmd.Wait(); err != nil && !t.Failed() {
			t.Errorf("Java relay shutdown: %v", err)
		}
	}()
	lines := bufio.NewScanner(output)
	if !lines.Scan() {
		t.Fatalf("Java relay did not return a port: %v", lines.Err())
	}
	port, err := strconv.Atoi(lines.Text())
	if err != nil || port < 1 || port > 65535 {
		t.Fatal("invalid Java listener port")
	}
	p := phone{host: "127.0.0.1", port: port, link: linkID{address: "127.0.0.1"}}
	cookie, err := fetchCookie(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	r := &tunnelRelay{
		local:  net.IPv4(127, 0, 0, 1),
		peer:   netip.MustParseAddrPort("127.0.0.1:" + lines.Text()),
		cookie: cookie,
		flows:  make(map[uint32]*tunnelFlow),
		closed: make(chan struct{}),
	}
	if err := r.listen(); err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	stream, err := r.dialTCP(ctx, netip.MustParseAddrPort("1.1.1.1:22"))
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	if err := stream.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	expect := func(want string) {
		t.Helper()
		b := make([]byte, len(want))
		if _, err := io.ReadFull(stream, b); err != nil || string(b) != want {
			t.Fatalf("TCP read %q, expected %q: %v", b, want, err)
		}
	}
	expect("SSH-2.0-Fixture\r\n")
	if _, err := io.WriteString(stream, "SSH-2.0-Connect\r\n"); err != nil {
		t.Fatal(err)
	}
	expect("ok")
	udp, err := r.openUDP(ctx, netip.MustParseAddrPort("1.1.1.1:53"))
	if err != nil {
		t.Fatal(err)
	}
	defer udp.Close()
	if err := udp.SetDeadline(time.Now().Add(4 * time.Second)); err != nil {
		t.Fatal(err)
	}
	payload := []byte{0, 255, 1, 9, 0, 42}
	if n, err := udp.Write(payload); err != nil || n != len(payload) {
		t.Fatalf("UDP write %d: %v", n, err)
	}
	buf := make([]byte, 256)
	if n, err := udp.Read(buf); err != nil || !bytes.Equal(buf[:n], payload) {
		t.Fatalf("UDP round trip %d: %v", n, err)
	}
	// Known checksums for the echo request and reply with the same ID,
	// sequence and payload. The Java relay validates both checksums.
	ping := []byte{8, 0, 0x07, 0x17, 0x12, 0x34, 0, 7, 0xde, 0xad}
	pong := []byte{0, 0, 0x0f, 0x17, 0x12, 0x34, 0, 7, 0xde, 0xad}
	reply, err := r.echo(ctx, netip.MustParseAddr("1.1.1.1"), ping)
	if err != nil || !bytes.Equal(reply, pong) {
		t.Fatalf("ICMP round trip %x: %v", reply, err)
	}
}
