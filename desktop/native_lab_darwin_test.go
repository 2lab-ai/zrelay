package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"golang.zx2c4.com/wireguard/tun"
	"io"
	"net"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// An isolated point-to-point peer in TEST-NET-1. The fixture never edits
// default routes or DNS and never connects to any actual remote server.
func TestMacNativeUtun(t *testing.T) {
	const dst = "192.0.2.82"
	d, err := tun.CreateTUN("utun", tunnelMTU)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	iface, err := d.Name()
	if err != nil || !macUTUN.MatchString(iface) {
		t.Fatal(iface, err)
	}
	go func() {
		for range d.Events() {
		}
	}()
	if s, err := exec.Command(macIfconfig, iface, "inet", "198.18.0.1", dst, "netmask", "255.255.255.255", "up").CombinedOutput(); err != nil {
		t.Fatalf("ifconfig %v %s", err, s)
	}
	check := func() {
		s, err := exec.Command(macRoute, "-n", "get", "-inet", dst).CombinedOutput()
		if err != nil || !strings.Contains(string(s), "interface: "+iface+"\n") {
			t.Fatalf("Missing isolated TEST-NET route on %s", iface)
		}
	}
	check()
	t.Logf("native device %s mtu %d isolated peer %s", iface, tunnelMTU, dst)
	phone := localTCP(t)
	startForward(t, func(ctx context.Context) error { return runPackets(ctx, d, relay{addr: phone.Addr().String()}) })
	for _, item := range []struct {
		proto, method, port string
		n                   int
	}{{"tcp4", "CONNECT", "22", 32768}, {"udp4", "ZUDP", "443", 1312}} {
		check()
		dest := net.JoinHostPort(dst, item.port)
		msg := make([]byte, item.n)
		if _, err := rand.Read(msg); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() {
			conn, err := net.DialTimeout(item.proto, dest, 5*time.Second)
			if err != nil {
				done <- err
				return
			}
			defer conn.Close()
			conn.SetDeadline(time.Now().Add(5 * time.Second))
			if _, err = conn.Write(msg); err != nil {
				done <- err
				return
			}
			resp := make([]byte, len(msg))
			if _, err = io.ReadFull(conn, resp); err == nil && !bytes.Equal(resp, msg) {
				err = io.ErrUnexpectedEOF
			}
			done <- err
		}()
		bridge := acceptRelay(t, phone, item.method, dest)
		io.WriteString(bridge, "HTTP/1.1 200 OK\r\n\r\n")
		extra := 0
		if item.method == "ZUDP" {
			extra = 2
		}
		frame := make([]byte, len(msg)+extra)
		_, err = io.ReadFull(bridge, frame)
		if err != nil || !bytes.Equal(frame[extra:], msg) || (extra != 0 && int(binary.BigEndian.Uint16(frame)) != len(msg)) {
			t.Fatalf("relay payload %s %v", item.method, err)
		}
		if _, err = bridge.Write(frame); err != nil {
			t.Fatal(err)
		}
		if err = <-done; err != nil {
			t.Fatal(err)
		}
		bridge.Close()
		t.Logf("PASS %s port %s %d random bytes matched at loopback relay and macOS client", item.proto, item.port, len(msg))
	}
	check()
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	ping := exec.CommandContext(ctx, "/sbin/ping", "-n", "-c", "1", "-W", "3000", dst)
	reply := make(chan error, 1)
	go func() { reply <- ping.Run() }()
	c := acceptRelay(t, phone, "ZPING", dst+":0")
	io.WriteString(c, "HTTP/1.1 200 OK\r\nX-ZRelay-RTT-Us: 15000\r\n\r\n")
	c.Close()
	if err = <-reply; err != nil {
		t.Fatal(err)
	}
	t.Log("PASS macOS /sbin/ping via native utun and loopback phone response")
}
