//go:build isolated && linux

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/metacubex/gvisor/pkg/tcpip/checksum"
	"golang.org/x/sys/unix"
	"golang.zx2c4.com/wireguard/tun"
)

// The kernel sees an ordinary public destination on the temporary TUN. The
// injected relay is allowed to connect only to the two loopback fixtures.
const isolatedPeer = "1.1.1.1"

type isolatedRelay struct {
	server, datagram string
}

func (r isolatedRelay) dialTCP(ctx context.Context, target netip.AddrPort) (net.Conn, error) {
	if target.String() != isolatedPeer+":22" {
		return nil, errors.New("unexpected TCP destination")
	}
	return (&net.Dialer{}).DialContext(ctx, "tcp4", r.server)
}

func (r isolatedRelay) openUDP(ctx context.Context, target netip.AddrPort) (net.Conn, error) {
	if target.String() != isolatedPeer+":5354" {
		return nil, errors.New("unexpected UDP destination")
	}
	return (&net.Dialer{}).DialContext(ctx, "udp4", r.datagram)
}

// Use a Linux datagram ping socket, never a raw socket. Linux assigns this
// socket its own identifier, so translate it back only after receiving and
// validating a real kernel echo reply from the isolated loopback interface.
func (r isolatedRelay) echo(ctx context.Context, target netip.Addr, request []byte) ([]byte, error) {
	if target.String() != isolatedPeer || len(request) < 8 || request[0] != 8 {
		return nil, errors.New("unexpected echo request")
	}
	fd, err := unix.Socket(unix.AF_INET, unix.SOCK_DGRAM|unix.SOCK_CLOEXEC, unix.IPPROTO_ICMP)
	if err != nil {
		return nil, err
	}
	defer unix.Close(fd)
	if err := unix.SetsockoptTimeval(fd, unix.SOL_SOCKET, unix.SO_RCVTIMEO, &unix.Timeval{Sec: 2}); err != nil {
		return nil, err
	}
	loop := [4]byte{127, 0, 0, 1}
	if err := unix.Sendto(fd, request, 0, &unix.SockaddrInet4{Addr: loop}); err != nil {
		return nil, err
	}
	buf := make([]byte, len(request)+1)
	n, from, err := unix.Recvfrom(fd, buf, 0)
	if err != nil {
		return nil, err
	}
	addr, ok := from.(*unix.SockaddrInet4)
	if !ok || addr.Addr != loop || n != len(request) || buf[0] != 0 || buf[1] != 0 ||
		checksum.Checksum(buf[:n], 0) != 0xffff || !bytes.Equal(buf[6:n], request[6:]) {
		return nil, errors.New("invalid kernel ping reply")
	}
	copy(buf[4:6], request[4:6])
	buf[2], buf[3] = 0, 0
	checksum.Put(buf[2:], ^checksum.Checksum(buf[:n], 0))
	return buf[:n], nil
}

func TestIsolatedLinuxTunnel(t *testing.T) {
	// No mutation before all three independent namespace checks succeed.
	host := os.Getenv("ZRELAY_PARENT_NETNS")
	here, err := os.Readlink("/proc/self/ns/net")
	if err != nil || !strings.HasPrefix(host, "net:[") || here == host {
		t.Fatal("run only via scripts/test-tun-isolated.sh in a fresh network namespace")
	}
	initNS, err := os.Readlink("/proc/1/ns/net")
	if err != nil || here == initNS {
		t.Fatal("refusing to use the initial network namespace")
	}
	adapters, err := net.Interfaces()
	if err != nil || len(adapters) != 1 || adapters[0].Name != "lo" ||
		adapters[0].Flags&net.FlagLoopback == 0 || adapters[0].Flags&net.FlagUp != 0 {
		t.Fatal("expected only a down loopback interface", adapters, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	ip, err := linuxTool("ip")
	if err != nil {
		t.Fatal(err)
	}
	ping, err := linuxTool("ping")
	if err != nil {
		t.Fatal(err)
	}
	command := func(path string, args ...string) {
		t.Helper()
		output, err := tunnelCommand(ctx, path, args...)
		if err != nil {
			t.Fatal(path, args, err)
		}
		if output != "" {
			t.Log(output)
		}
	}
	command(ip, "link", "set", "lo", "up")
	// ping_group_range is private to this newly created network namespace.
	gid := os.Getgid()
	if err := os.WriteFile("/proc/sys/net/ipv4/ping_group_range", []byte(fmt.Sprintf("%d %d\n", gid, gid)), 0); err != nil {
		t.Fatal(err)
	}
	const name = "zrltest0"
	raw, err := tun.CreateTUN(name, systemTunnelMTU)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		for range raw.Events() {
		}
	}()
	dev := newPacketTunnel(raw)
	defer dev.Close()
	for _, args := range linuxTunnelCommands(name) {
		command(ip, args...)
	}
	if err := tunnelRouteUses(isolatedPeer, tunnelSource4IP); err != nil {
		t.Fatal(err)
	}
	loop := net.IPv4(127, 0, 0, 1)
	server, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: loop})
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	udp, err := net.ListenUDP("udp4", &net.UDPAddr{IP: loop})
	if err != nil {
		t.Fatal(err)
	}
	defer udp.Close()
	relay := isolatedRelay{server.Addr().String(), udp.LocalAddr().String()}
	done := make(chan error, 1)
	go func() { done <- servePacketStack(ctx, dev, relay) }()
	defer func() {
		cancel()
		if err := dev.Close(); err != nil {
			t.Error(err)
		}
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(5 * time.Second):
			t.Error("TUN teardown timed out")
		}
	}()
	command(ping, "-4", "-n", "-c", "1", "-W", "4", isolatedPeer)
	testIsolatedDatagram(t, udp)
	testIsolatedSSH(t, server)
}

func testIsolatedDatagram(t *testing.T, server *net.UDPConn) {
	t.Helper()
	limit := time.Now().Add(5 * time.Second)
	client, err := net.DialUDP("udp4", nil, &net.UDPAddr{IP: net.ParseIP(isolatedPeer), Port: 5354})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	client.SetDeadline(limit)
	server.SetDeadline(limit)
	query := []byte("zRelay datagram")
	if _, err := client.Write(query); err != nil {
		t.Fatal(err)
	}
	var buf [128]byte
	n, addr, err := server.ReadFromUDP(buf[:])
	if err != nil || !addr.IP.IsLoopback() || !bytes.Equal(buf[:n], query) {
		t.Fatal("UDP request", err)
	}
	if _, err := server.WriteToUDP(buf[:n], addr); err != nil {
		t.Fatal(err)
	}
	n, err = client.Read(buf[:])
	if err != nil || !bytes.Equal(buf[:n], query) {
		t.Fatal("UDP response", err)
	}
	t.Log("UDP round trip via TUN and a loopback datagram socket")
}

func testIsolatedSSH(t *testing.T, server *net.TCPListener) {
	t.Helper()
	limit := time.Now().Add(12 * time.Second)
	server.SetDeadline(limit)
	client, err := net.DialTimeout("tcp4", isolatedPeer+":22", time.Until(limit))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	client.SetDeadline(limit)
	peer, err := server.AcceptTCP()
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	peer.SetDeadline(limit)
	const banner = "SSH-2.0-zRelayLoopback\r\n"
	if _, err := io.WriteString(peer, banner); err != nil {
		t.Fatal(err)
	}
	var line [len(banner)]byte
	if _, err := io.ReadFull(client, line[:]); err != nil || string(line[:]) != banner {
		t.Fatal("SSH server identification", err)
	}
	const hello = "SSH-2.0-zRelayClient\r\n"
	if _, err := io.WriteString(client, hello); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadFull(peer, line[:len(hello)]); err != nil || string(line[:len(hello)]) != hello {
		t.Fatal("SSH client identification", err)
	}
	// Span many TUN reads and Linux offload batches in both directions.
	payload := bytes.Repeat([]byte("0123456789abcdef"), 128*1024)
	copyStream := func(dst, src net.Conn) {
		t.Helper()
		sent := make(chan error, 1)
		go func() {
			_, err := io.Copy(src, bytes.NewReader(payload))
			sent <- err
		}()
		out := make([]byte, len(payload))
		if n, err := io.ReadFull(dst, out); err != nil || !bytes.Equal(payload, out) {
			t.Fatal("bulk TCP payload mismatch", n, err)
		}
		if err := <-sent; err != nil {
			t.Fatal(err)
		}
	}
	copyStream(peer, client)
	copyStream(client, peer)
	if err := client.(*net.TCPConn).CloseWrite(); err != nil {
		t.Fatal(err)
	}
	if got, err := io.ReadAll(io.LimitReader(peer, 128)); err != nil || len(got) != 0 {
		t.Fatal("SSH client identification or FIN", err)
	}
	t.Log("TCP port 22 via TUN, SSH identification, 2 MiB in each direction and FIN")
}
