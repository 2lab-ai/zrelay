package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/netip"
	"sync"
	"testing"
)

// No TUN, privileges, network traffic or route changes in the host suite.
type fakeTunnelPackets struct {
	readCalls, closeCalls int
	payload               []byte
}

func (*fakeTunnelPackets) BatchSize() int { return 2 }

func (f *fakeTunnelPackets) Read(bufs [][]byte, sizes []int, offset int) (int, error) {
	f.readCalls++
	if f.readCalls > 1 {
		return 0, io.EOF
	}
	if offset < 4 {
		return 0, errors.New("no packet header space")
	}
	for i := 0; i < 2; i++ {
		bufs[i][offset-1] = 0xff
		sizes[i] = copy(bufs[i][offset:], []byte{byte(0x40 + 0x20*i), 1, 2, 3})
	}
	return 2, nil
}

func (f *fakeTunnelPackets) Write(bufs [][]byte, offset int) (int, error) {
	f.payload = append([]byte(nil), bufs[0][offset:]...)
	bufs[0][offset] = 0
	if len(f.payload) == systemTunnelMTU {
		return len(f.payload) + 10, nil
	}
	return 1, nil
}

func (f *fakeTunnelPackets) Close() error {
	f.closeCalls++
	return nil
}

func TestTunnelPacketFraming(t *testing.T) {
	fake := new(fakeTunnelPackets)
	d := newPacketTunnel(fake)
	defer d.Close()
	for _, first := range []byte{0x40, 0x60} {
		var buf [systemTunnelMTU]byte
		n, err := d.Read(buf[:])
		if err != nil || n != 4 || !bytes.Equal(buf[:n], []byte{first, 1, 2, 3}) || fake.readCalls != 1 {
			t.Fatalf("packet framing: n=%d err=%v", n, err)
		}
	}
	if _, err := d.Read(make([]byte, 4)); !errors.Is(err, io.EOF) {
		t.Fatal(err)
	}
	for _, size := range []int{64, systemTunnelMTU, 32} {
		payload := bytes.Repeat([]byte{0x45}, size)
		n, err := d.Write(payload)
		if err != nil || n != size || !bytes.Equal(payload, fake.payload) {
			t.Fatalf("packet write: n=%d err=%v", n, err)
		}
	}
	if _, err := d.Write(make([]byte, systemTunnelMTU+1)); !errors.Is(err, io.ErrShortWrite) {
		t.Fatal("oversized packet accepted")
	}
}

func TestTunnelCloseRestoresOnlyOnce(t *testing.T) {
	fake := new(fakeTunnelPackets)
	d := newPacketTunnel(fake)
	want := errors.New("restore failed")
	restores := 0
	d.restore = func() error {
		restores++
		if fake.closeCalls != 0 {
			t.Error("device disappeared before DNS restoration")
		}
		return want
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if !errors.Is(d.Close(), want) {
				t.Error("lost cleanup error")
			}
		}()
	}
	wg.Wait()
	if restores != 1 || fake.closeCalls != 1 {
		t.Fatalf("restores=%d closes=%d", restores, fake.closeCalls)
	}
	if _, err := d.Read(make([]byte, systemTunnelMTU)); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatal("packet read after close")
	}
	if _, err := d.Write([]byte{0x45}); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatal("packet write after close")
	}
}

func TestTunnelRoutePlan(t *testing.T) {
	if systemTunnelSetup.preflight == nil || systemTunnelSetup.configure == nil {
		t.Fatal("native full-device support missing")
	}
	for _, host := range []string{"1.1.1.1", "208.67.222.222", "2606:4700:4700::1111", "8001::1"} {
		covers := 0
		for _, cidr := range tunnelPrefixes {
			prefix := netip.MustParsePrefix(cidr)
			if prefix.Bits() != 1 {
				t.Fatal("route could shadow connected AP subnet", cidr)
			}
			if prefix.Contains(netip.MustParseAddr(host)) {
				covers++
			}
		}
		if covers != 1 {
			t.Fatal("route coverage", host, covers)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := openSystemTunnel(ctx, phone{}, netip.Addr{}); !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled request should never open a device")
	}
}
