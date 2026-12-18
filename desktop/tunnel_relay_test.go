package main

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"os"
	"testing"
	"time"
)

func tunnelTestPair(t testing.TB) (*tunnelRelay, *net.UDPConn) {
	t.Helper()
	loop := net.IPv4(127, 0, 0, 1)
	peer, err := net.ListenUDP("udp4", &net.UDPAddr{IP: loop})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { peer.Close() })
	r := &tunnelRelay{
		local: loop, peer: peer.LocalAddr().(*net.UDPAddr).AddrPort(),
		cookie: [16]byte{11, 23, 31}, flows: make(map[uint32]*tunnelFlow), closed: make(chan struct{}),
	}
	if err := r.listen(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close() })
	return r, peer
}

func TestTunnelDemultiplex(t *testing.T) {
	r, peer := tunnelTestPair(t)
	ctx := context.Background()
	if _, err := r.openUDP(ctx, netip.MustParseAddrPort("192.168.49.1:22")); err == nil {
		t.Fatal("accepted local destination")
	}
	limit := time.Now().Add(3 * time.Second)
	peer.SetDeadline(limit)
	var data [2][128]byte
	var clients [2]net.Conn
	var addr *net.UDPAddr
	for i := range clients {
		c, err := r.openUDP(ctx, netip.MustParseAddrPort("1.1.1.1:65535"))
		if err != nil {
			t.Fatal(err)
		}
		clients[i] = c
		c.SetDeadline(limit)
		if _, err := c.Write([]byte{byte(i)}); err != nil {
			t.Fatal(err)
		}
		n, from, err := peer.ReadFromUDP(data[i][:])
		if err != nil || n != 29 {
			t.Fatal(n, err)
		}
		addr = from
	}
	for _, index := range []int{0, 16, 17, 18, 22, 24} {
		packet := data[0]
		packet[index] ^= 64
		packet[28] = 0xff
		if _, err := peer.WriteToUDP(packet[:29], addr); err != nil {
			t.Fatal(err)
		}
	}
	for i := 1; i >= 0; i-- {
		if _, err := peer.WriteToUDP(data[i][:29], addr); err != nil {
			t.Fatal(err)
		}
	}
	var got [1]byte
	for i, client := range clients {
		if n, err := client.Read(got[:]); err != nil || n != 1 || got[0] != byte(i) {
			t.Fatal("wrong response or misrouted flow", got, err)
		}
	}
	clients[0].SetReadDeadline(time.Now().Add(10 * time.Millisecond))
	if _, err := clients[0].Read(got[:]); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatal("expected deadline", err)
	}
	r.Close()
	if _, err := clients[1].Read(got[:]); !errors.Is(err, net.ErrClosed) {
		t.Fatal("expected closed flow", err)
	}
}

func BenchmarkTunnelUDPWrite(b *testing.B) {
	r, peer := tunnelTestPair(b)
	c, err := r.openUDP(context.Background(), netip.MustParseAddrPort("1.1.1.1:443"))
	if err != nil {
		b.Fatal(err)
	}
	go func() {
		var data [1500]byte
		for {
			if _, _, err := peer.ReadFromUDPAddrPort(data[:]); err != nil {
				return
			}
		}
	}()
	var data [1200]byte
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := c.Write(data[:]); err != nil {
			b.Fatal(err)
		}
	}
}
