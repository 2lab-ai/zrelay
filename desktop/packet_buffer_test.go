package main

import (
	"bytes"
	"testing"

	"gvisor.dev/gvisor/pkg/buffer"
	"gvisor.dev/gvisor/pkg/tcpip/stack"
)

func TestPacketOwnership(t *testing.T) {
	src := []byte{5, 6, 7}
	pkt := inboundPacket(src)
	defer pkt.DecRef()
	clear(src) // The TUN reader immediately reuses its input.
	dst := copyPacket(nil, pkt)
	if !bytes.Equal(dst[packetOffset:], []byte{5, 6, 7}) {
		t.Fatal("TUN input was not copied into stack storage")
	}
	clear(dst)
	if !bytes.Equal(copyPacket(dst, pkt)[packetOffset:], []byte{5, 6, 7}) {
		t.Fatal("TUN output aliases the packet")
	}
}

func TestPacketViewCopy(t *testing.T) {
	var dst []byte
	for _, size := range []int{tunnelMTU * 2, 0, 13, tunnelMTU} {
		pkt := stack.NewPacketBuffer(stack.PacketBufferOptions{
			ReserveHeaderBytes: 100,
			Payload:            buffer.MakeWithData([]byte{1, 2, 3}),
		})
		tail := buffer.MakeWithData(bytes.Repeat([]byte{4}, size))
		pkt.Data().MergeBuffer(&tail)
		if size > 0 {
			copy(pkt.TransportHeader().Push(2), []byte{7, 8})
			copy(pkt.NetworkHeader().Push(2), []byte{9, 10})
		}
		want := pkt.ToView()
		dst = copyPacket(dst, pkt)
		pkt.DecRef()
		if !bytes.Equal(dst[:packetOffset], make([]byte, packetOffset)) ||
			!bytes.Equal(dst[packetOffset:], want.AsSlice()) {
			t.Fatalf("unexpected headroom, header or payload for tail length %d", size)
		}
		want.Release()
		dst[0] = 1 // Device wrote a native header.
	}
}

// Isolate TUN packet ownership and framing from network and device latency.
func BenchmarkPacketInbound(b *testing.B) {
	src := make([]byte, tunnelMTU)
	b.SetBytes(int64(len(src)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		pkt := inboundPacket(src)
		pkt.DecRef()
	}
}

func BenchmarkPacketOutbound(b *testing.B) {
	pkt := stack.NewPacketBuffer(stack.PacketBufferOptions{
		ReserveHeaderBytes: 100,
		Payload:            buffer.MakeWithData(make([]byte, tunnelMTU-40)),
	})
	defer pkt.DecRef()
	pkt.TransportHeader().Push(20)
	pkt.NetworkHeader().Push(20)
	var dst []byte
	b.SetBytes(int64(pkt.Size()))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		dst = copyPacket(dst, pkt)
	}
	if len(dst) != tunnelMTU+packetOffset {
		b.Fatal("wrong wire length")
	}
}
