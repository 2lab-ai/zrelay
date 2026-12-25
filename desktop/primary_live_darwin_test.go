package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
	"golang.zx2c4.com/wireguard/tun"
)

// TestMacPrimaryLive is for a disposable hosted runner only. It intentionally
// keeps all ordinary Internet traffic on the runner's existing gateway. Only
// the documentation address below goes through the test utun.
func TestMacPrimaryLive(t *testing.T) {
	if os.Getenv("ZRELAY_TEST_PRIMARY") != "1" {
		t.Skip("requires a disposable macOS runner")
	}
	if os.Geteuid() != 0 {
		t.Fatal("live primary test requires root")
	}
	const probe = "203.0.113.7"
	const peer = "198.18.0.2"
	// A route get lookup for 0.0.0.0 can return the lower /1, so inspect
	// the actual unscoped gateway default, as used by Tailscale on Darwin.
	type gateway struct{ device, ip string }
	current := func() gateway {
		table, err := macRunTool(macNetstat, "-rn", "-f", "inet")
		if err != nil {
			t.Error(err)
			return gateway{}
		}
		var result gateway
		for _, row := range strings.Split(table, "\n") {
			f := strings.Fields(row)
			if len(f) < 4 || f[0] != "default" || strings.Contains(f[2], "I") {
				continue
			}
			if result.device != "" || !strings.Contains(f[2], "G") {
				return gateway{}
			}
			result = gateway{f[3], f[1]}
		}
		return result
	}
	old := current()
	addr, err := netip.ParseAddr(old.ip)
	if err != nil || !addr.Is4() || !strings.HasPrefix(old.device, "en") {
		t.Fatal("expected one physical IPv4 gateway")
	}
	if owners, err := macRouteTable(macRunTool); err != nil || len(owners) != 0 {
		t.Fatal("unexpected routes on disposable runner")
	}
	check := func(dst, dev, gw string) {
		t.Helper()
		out, err := macRunTool(macRoute, "-n", "get", "-inet", dst)
		f := networkFields(out)
		if err != nil || f["interface"] != dev || (gw != "" && f["gateway"] != gw) {
			t.Fatalf("expected %s route, gateway check=%t, error=%v", dev, gw != "", err)
		}
	}
	check(old.ip, old.device, "")
	adapter, err := tun.CreateTUN("utun", tunnelMTU)
	if err != nil {
		t.Fatal(err)
	}
	device := quickDevice(adapter)
	defer device.Close()
	device.(*utunDevice).allow(utunPackets)
	raw, err := adapter.File().SyscallConn()
	if err != nil {
		t.Fatal(err)
	}
	raw.Control(func(fd uintptr) {
		if n, err := unix.GetsockoptInt(int(fd), sysprotoControl, utunMaxPendingPackets); err != nil || n != utunPackets {
			t.Errorf("%d packets may wait for a read: %v", n, err)
		}
	})
	name, err := device.Name()
	if err != nil || !macUTUN.MatchString(name) {
		t.Fatal("invalid temporary tunnel")
	}
	if _, err := macRunTool(macIfconfig, name, "inet", macV4, peer, "netmask", "255.255.255.255", "up"); err != nil {
		t.Fatal(err)
	}
	protect := []string{"0.0.0.0/1", "128.0.0.0/1"}
	for _, dst := range protect {
		out, err := macRunTool(macRoute, "-n", "add", "-inet", dst, old.ip)
		if err != nil || !strings.HasSuffix(out, ": gateway "+old.ip) {
			t.Fatalf("cannot protect %s: %v", dst, err)
		}
		defer func() {
			// If restoration failed, leave the runner's control channel
			// protected until the hosted VM is discarded.
			if current() != old {
				t.Error("physical default not restored, preserving runner route")
				return
			}
			owners, err := macRouteTable(macRunTool)
			if err != nil || owners[dst] != old.device {
				t.Error("unexpected runner route owner")
				return
			}
			if _, err := macRunTool(macRoute, "-n", "delete", "-inet", dst, old.ip); err != nil {
				t.Error(err)
			}
		}()
	}
	checkRunner := func() {
		t.Helper()
		owners, err := macRouteTable(macRunTool)
		if err != nil || owners[protect[0]] != old.device || owners[protect[1]] != old.device {
			t.Fatal("runner gateway routes missing")
		}
		check("1.1.1.1", old.device, old.ip)
		check("192.0.2.7", old.device, old.ip)
		check(old.ip, old.device, "")
	}
	checkRunner()
	out, err := macRunTool(macRoute, "-n", "add", "-inet", "-host", probe, "-interface", name)
	if err != nil || !strings.HasSuffix(out, ": gateway "+name) {
		t.Fatalf("cannot route test address: %v", err)
	}
	defer macRunTool(macRoute, "-n", "delete", "-inet", "-host", probe, "-interface", name)
	check(probe, name, "")
	t.Log("runner routes protected, test destination isolated")
	// Keep the simulated cellular uplink independent of the Mac DNS
	// transition. Only raw TCP is prepared here. The Tailscale client
	// initiates and authenticates TLS after the route change.
	var uplink net.Conn
	if os.Getenv("ZRELAY_TEST_CONTROL_KEY") == "1" {
		uplink, err = net.DialTimeout("tcp4", "controlplane.tailscale.com:443", 6*time.Second)
		if err != nil {
			t.Fatal("control uplink before route change", err)
		}
		defer uplink.Close()
		t.Log("separate phone uplink ready")
	}
	releaseDNS, err := macTemporaryDNS(name)
	if err != nil {
		t.Fatal("temporary DNS before primary", err)
	}
	defer func() {
		if e := releaseDNS(); e != nil {
			t.Error(e)
		}
	}()

	stop, err := macStartPrimary(context.Background(), name, old.device, old.ip)
	defer func() {
		if stop != nil {
			if e := stop(); e != nil {
				t.Error(e)
			}
		}
		end := time.Now().Add(5 * time.Second)
		for current() != old {
			if time.Now().After(end) {
				t.Error("gateway restoration timed out")
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Log("physical default restored")
	}()
	if err != nil || stop == nil {
		t.Fatalf("temporary primary failed: %v, original gateway still active=%t", err, current() == old)
	}
	if current() != (gateway{name, peer}) {
		t.Fatal("no unscoped gateway default through utun peer")
	}
	checkRunner()
	check(probe, name, "")
	t.Log("gateway default on utun, LAN and ordinary traffic stayed on runner NIC")
	if !macWaitDNS(context.Background()) {
		t.Fatal("resolver lost during default transition")
	}
	t.Log("temporary DNS remains active")
	liveBoundPacket(t, device, probe)
	if os.Getenv("ZRELAY_TEST_SYSTEMDIAL") == "1" {
		liveSystemDial(t, device, name, probe, uplink)
	}
}

// Accept only the synthetic destination. The optional external check maps
// its second connection to the fixed public Tailscale key endpoint. TLS
// stays between the unprivileged test client and Tailscale.
func liveSystemDial(t *testing.T, device tun.Device, name, probe string, remote net.Conn) {
	t.Helper()
	phone := localTCP(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = runPackets(ctx, device, relay{addr: phone.Addr().String()}) }()
	fmt.Println("READY-SYSTEMDIAL " + name)
	phone.SetDeadline(time.Now().Add(11 * time.Second))
	conn, err := phone.AcceptTCP()
	if err != nil {
		t.Fatal("no CONNECT from Tailscale probe")
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(3 * time.Second))
	expect := func(want string) {
		t.Helper()
		b := make([]byte, len(want))
		if _, err := io.ReadFull(conn, b); err != nil || string(b) != want {
			t.Fatal("incorrect local test exchange")
		}
	}
	dest := probe + ":443"
	expect("CONNECT " + dest + " HTTP/1.1\r\nHost: " + dest + "\r\n\r\n")
	if _, err := io.WriteString(conn, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	expect("hello")
	if _, err := io.WriteString(conn, "world"); err != nil {
		t.Fatal(err)
	}
	if err := conn.CloseWrite(); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Read(make([]byte, 1)); err != io.EOF {
		t.Fatal("test peer did not finish")
	}
	t.Log("Connect relayed the TCP exchange to the phone simulator")
	if remote != nil {
		phone.SetDeadline(time.Now().Add(4 * time.Second))
		secure, err := phone.AcceptTCP()
		if err != nil {
			t.Fatal("no second CONNECT for public key check")
		}
		defer secure.Close()
		deadline := time.Now().Add(10 * time.Second)
		secure.SetDeadline(deadline)
		expected := "CONNECT " + dest + " HTTP/1.1\r\nHost: " + dest + "\r\n\r\n"
		buf := make([]byte, len(expected))
		if _, err := io.ReadFull(secure, buf); err != nil || string(buf) != expected {
			t.Fatal("unexpected key request destination")
		}
		remote.SetDeadline(deadline)
		if _, err = io.WriteString(secure, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
			t.Fatal(err)
		}
		if err := bridgeTCP(secure, remote.(*net.TCPConn), bufio.NewReader(remote)); err != nil {
			t.Log("control connection ended", err)
		}
	}
}

func liveBoundPacket(t *testing.T, device tun.Device, probe string) {
	t.Helper()
	name, err := device.Name()
	if err != nil {
		t.Fatal(err)
	}
	iface, err := net.InterfaceByName(name)
	if err != nil {
		t.Fatal(err)
	}
	fd, err := unix.Socket(unix.AF_INET, unix.SOCK_DGRAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)
	if err = unix.SetsockoptInt(fd, unix.IPPROTO_IP, unix.IP_BOUND_IF, iface.Index); err != nil {
		t.Fatal(err)
	}
	dst := netip.MustParseAddr(probe).As4()
	const token = "zrelay-primary-check"
	if err = unix.Sendto(fd, []byte(token), 0, &unix.SockaddrInet4{Port: 443, Addr: dst}); err != nil {
		t.Fatal(err)
	}
	result := make(chan error, 1)
	go func() {
		buf := make([]byte, 65539)
		sizes := make([]int, 1)
		for {
			n, err := device.Read([][]byte{buf}, sizes, 4)
			if err != nil {
				result <- err
				return
			}
			if n == 0 || sizes[0] < 28 {
				continue
			}
			p := buf[4 : 4+sizes[0]]
			if p[0] == 0x45 && p[9] == 17 && [4]byte(p[12:16]) == netip.MustParseAddr(macV4).As4() && [4]byte(p[16:20]) == dst && string(p[28:]) == token {
				result <- nil
				return
			}
		}
	}()
	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
		t.Log("IP_BOUND_IF datagram observed on utun")
	case <-time.After(2 * time.Second):
		t.Fatal("bound packet missing from utun")
	}
}
