package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os/exec"
	"strings"
	"sync"
	"time"

	"golang.zx2c4.com/wireguard/tun"
)

const (
	tunnelSource4IP = "198.18.0.1"
	tunnelSource6IP = "fd8c:2eaf:3d17::1"
	systemTunnelMTU = 1280
	tunnelHeadroom  = 16 // Darwin address family or Linux virtio header.
)

// Two more-specific routes per family leave the existing default routes
// and the Wi-Fi link's connected subnet intact. The kernel drops these routes
// when the temporary interface is destroyed. Never flush a routing table.
var tunnelPrefixes = [...]string{"0.0.0.0/1", "128.0.0.0/1", "::/1", "8000::/1"}

type tunnelSetup struct {
	preflight func(context.Context, phone) (string, error)
	configure func(context.Context, string, phone, netip.Addr) (func() error, error)
}

// Platform files register functions only. Privileged operations begin when
// the interactive full-device mode explicitly calls openSystemTunnel.
var systemTunnelSetup tunnelSetup

func tunnelCommand(parent context.Context, path string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.WaitDelay = time.Second
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%s: %w (%s)", path, err, strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}

func tunnelName() (string, error) {
	var token [6]byte
	if _, err := rand.Read(token[:]); err != nil {
		return "", err
	}
	return fmt.Sprintf("zrl%x", token), nil
}

// UDP connect selects a source address without transmitting a packet.
func tunnelRouteUses(target, source string) error {
	conn, err := net.DialUDP("udp", nil, &net.UDPAddr{IP: net.ParseIP(target), Port: 53})
	if err != nil {
		return err
	}
	defer conn.Close()
	if !conn.LocalAddr().(*net.UDPAddr).IP.Equal(net.ParseIP(source)) {
		return errors.New(msg("A conflicting route is active. Disconnect other VPNs and retry.", "다른 경로가 사용 중입니다. 다른 VPN 연결을 끊고 다시 시도하세요."))
	}
	return nil
}

func openSystemTunnel(ctx context.Context, p phone, dns netip.Addr) (io.ReadWriteCloser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if systemTunnelSetup.preflight == nil {
		return nil, errors.New("full-device mode is unavailable on this system")
	}
	if !dns.Is4() || !dns.IsGlobalUnicast() || dns.IsPrivate() || !networks().contains(p) {
		return nil, errors.New(msg("Check the DNS IPv4 address and the paired Wi-Fi link.", "DNS IPv4 주소와 등록한 Wi-Fi 연결을 확인하세요."))
	}
	if err := tunnelRouteUses(p.host, p.link.address); err != nil {
		return nil, err
	}
	name, err := systemTunnelSetup.preflight(ctx, p)
	if err != nil {
		return nil, err
	}
	device, err := tun.CreateTUN(name, systemTunnelMTU)
	if err != nil {
		return nil, fmt.Errorf("create TUN: %w", err)
	}
	d := newPacketTunnel(device)
	go func() {
		for range device.Events() {
		}
	}()
	if actual, e := device.Name(); e != nil {
		err = e
	} else {
		d.restore, err = systemTunnelSetup.configure(ctx, actual, p, dns)
	}
	if err == nil {
		err = tunnelRouteUses(p.host, p.link.address)
	}
	if err == nil {
		err = tunnelRouteUses(dns.String(), tunnelSource4IP)
	}
	if err == nil {
		err = tunnelRouteUses("2606:4700:4700::1111", tunnelSource6IP)
	}
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		return nil, errors.Join(err, d.Close())
	}
	go func() {
		select {
		case <-ctx.Done():
			_ = d.Close()
		case <-d.done:
		}
	}()
	return d, nil
}

type tunnelPackets interface {
	io.Closer
	BatchSize() int
	Read([][]byte, []int, int) (int, error)
	Write([][]byte, int) (int, error)
}

// Keep one batch for Linux segmentation offload. A read of this wrapper
// returns one complete IP packet, never a virtio or utun header.
type packetTunnel struct {
	device  tunnelPackets
	restore func() error
	done    chan struct{}
	once    sync.Once
	err     error

	reader, writer sync.Mutex
	in, out        [][]byte
	sizes          []int
	next, count    int
}

func newPacketTunnel(device tunnelPackets) *packetTunnel {
	n := device.BatchSize()
	d := &packetTunnel{
		device: device, done: make(chan struct{}), sizes: make([]int, n),
		in: make([][]byte, n), out: [][]byte{make([]byte, systemTunnelMTU+tunnelHeadroom)},
	}
	for i := range d.in {
		d.in[i] = make([]byte, systemTunnelMTU+tunnelHeadroom)
	}
	return d
}

func (d *packetTunnel) Read(dst []byte) (int, error) {
	d.reader.Lock()
	defer d.reader.Unlock()
	select {
	case <-d.done:
		return 0, io.ErrClosedPipe
	default:
	}
	for d.next == d.count {
		n, err := d.device.Read(d.in, d.sizes, tunnelHeadroom)
		if err != nil {
			return 0, err
		}
		if n < 1 || n > len(d.in) {
			return 0, io.ErrNoProgress
		}
		d.next, d.count = 0, n
	}
	i := d.next
	d.next++
	n := d.sizes[i]
	if n <= 0 || n > systemTunnelMTU || n > len(dst) {
		return 0, io.ErrShortBuffer
	}
	return copy(dst, d.in[i][tunnelHeadroom:tunnelHeadroom+n]), nil
}

func (d *packetTunnel) Write(src []byte) (int, error) {
	if len(src) == 0 || len(src) > systemTunnelMTU {
		return 0, io.ErrShortWrite
	}
	d.writer.Lock()
	defer d.writer.Unlock()
	select {
	case <-d.done:
		return 0, io.ErrClosedPipe
	default:
	}
	buf := d.out[0][:tunnelHeadroom+len(src)]
	copy(buf[tunnelHeadroom:], src)
	d.out[0] = buf
	n, err := d.device.Write(d.out, tunnelHeadroom)
	if err != nil {
		return 0, err
	}
	// Device writes are atomic. Wintun counts packets and Unix backends can
	// count native bytes, including their platform-specific header.
	if n < 1 {
		return 0, io.ErrShortWrite
	}
	return len(src), nil
}

func (d *packetTunnel) Close() error {
	d.once.Do(func() {
		close(d.done)
		if d.restore != nil {
			d.err = d.restore()
		}
		d.err = errors.Join(d.err, d.device.Close())
	})
	return d.err
}
