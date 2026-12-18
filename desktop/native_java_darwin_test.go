package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"golang.zx2c4.com/wireguard/tun"
	"io"
	"net"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Use an isolated point-to-point link. Test Java echo origins and the preapproved
// phone gate run separately on the loopback interface without privilege.
func TestMacJavaUtun(t *testing.T) {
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
	const v4 = "192.0.2.82"
	const v6 = "2001:db8:92::82"
	for _, args := range [][]string{{iface, "inet", "198.18.0.1", v4, "netmask", "255.255.255.255", "up"}, {iface, "inet6", "2001:db8:92::1/64", "alias"}} {
		if s, err := exec.Command(macIfconfig, args...).CombinedOutput(); err != nil {
			t.Fatalf("ifconfig %v %s", err, s)
		}
	}
	time.Sleep(1500 * time.Millisecond)
	ip := "127.0.0.1"
	addr := os.Getenv("LOCAL_JAVA_PROXY")
	host, port, err := net.SplitHostPort(addr)
	if err != nil || host != ip || portNumber(port) == 0 {
		t.Fatal("non-local relay")
	}
	startForward(t, func(ctx context.Context) error { return runPackets(ctx, d, relay{addr: addr}) })
	for _, c := range []struct{ fam, dst, pcmd string }{{"-inet", v4, "/sbin/ping"}, {"-inet6", v6, "/sbin/ping6"}} {
		check := func() {
			s, err := exec.Command(macRoute, "-n", "get", c.fam, c.dst).CombinedOutput()
			if err != nil || !strings.Contains(string(s), "interface: "+iface+"\n") {
				t.Fatalf("Missing isolated route to %s on %s", c.dst, iface)
			}
		}
		check()
		t.Logf("native %s mtu %d isolated peer %s", iface, tunnelMTU, c.dst)
		for _, test := range []struct {
			proto, port string
			length      int
		}{{"tcp", "22", 32768}, {"udp", "443", 1312}} {
			check()
			conn, err := net.DialTimeout(test.proto, net.JoinHostPort(c.dst, test.port), 4*time.Second)
			if err != nil {
				t.Fatal(err)
			}
			conn.SetDeadline(time.Now().Add(4 * time.Second))
			msg := make([]byte, test.length)
			if _, err = rand.Read(msg); err != nil {
				t.Fatal(err)
			}
			if _, err = conn.Write(msg); err != nil {
				t.Fatal(err)
			}
			data := make([]byte, len(msg))
			if _, err = io.ReadFull(conn, data); err != nil || !bytes.Equal(msg, data) {
				t.Fatal("loopback origin mismatch", c.dst, test.proto, err)
			}
			conn.Close()
			t.Logf("PASS %s %s port %s: %d random bytes echoed via macOS utun, Connect and Java LocalProxy", c.fam, test.proto, test.port, len(msg))
		}
		check()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		out, err := exec.CommandContext(ctx, c.pcmd, "-n", "-c", "1", c.dst).CombinedOutput()
		cancel()
		if err != nil {
			t.Fatalf("%s: %v %s", c.pcmd, err, out)
		}
		t.Logf("PASS %s via macOS utun and Java LocalProxy with a test echo responder", c.pcmd)
	}
}
