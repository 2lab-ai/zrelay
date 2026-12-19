package main

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"io"
	"net"
	"testing"
	"testing/iotest"
	"time"

	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/waiter"
)

type udpTestEndpoint struct {
	tcpip.Endpoint
	packets [][]byte
	out     io.Writer
}

func (e *udpTestEndpoint) Read(w io.Writer, _ tcpip.ReadOptions) (tcpip.ReadResult, tcpip.Error) {
	if len(e.packets) == 0 {
		return tcpip.ReadResult{}, &tcpip.ErrClosedForReceive{}
	}
	p := e.packets[0]
	e.packets = e.packets[1:]
	n, _ := w.Write(p)
	return tcpip.ReadResult{Count: n, Total: len(p)}, nil
}

func (e *udpTestEndpoint) Write(p tcpip.Payloader, _ tcpip.WriteOptions) (int64, tcpip.Error) {
	if e.out == nil {
		return int64(p.Len()), nil
	}
	n, _ := io.Copy(e.out, p)
	return n, nil
}

func (*udpTestEndpoint) Close() {}

type udpTestRelay struct {
	net.Conn
	io.Writer
}

func (r udpTestRelay) Write(b []byte) (int, error)    { return r.Writer.Write(b) }
func (udpTestRelay) SetReadDeadline(time.Time) error  { return nil }
func (udpTestRelay) SetWriteDeadline(time.Time) error { return nil }
func (udpTestRelay) Close() error                     { return nil }

func testUDPBridge(ep *udpTestEndpoint, out io.Writer, in *bufio.Reader) error {
	var queue waiter.Queue
	local := newUDPFlow(ep, &queue)
	return bridgeUDP(local, udpTestRelay{Writer: out}, in, time.Minute)
}

func TestPacketUDPFrameBoundaries(t *testing.T) {
	var packets [][]byte
	var wire, reply bytes.Buffer
	for _, n := range []int{0, 15, 16, 17, maxDatagram, 3, 0} {
		p := bytes.Repeat([]byte{byte(n)}, n)
		packets = append(packets, p)
		wire.Write(binary.BigEndian.AppendUint16(nil, uint16(n)))
		wire.Write(p)
		reply.Write(p)
	}
	// An oversized outgoing datagram is dropped, without truncation or
	// corruption of the next valid datagram.
	packets = append([][]byte{make([]byte, maxDatagram+1)}, packets...)
	var upload, download bytes.Buffer
	ep := &udpTestEndpoint{packets: packets, out: &download}
	in := bufio.NewReaderSize(iotest.HalfReader(bytes.NewReader(wire.Bytes())), 16)
	if err := testUDPBridge(ep, &upload, in); err != io.EOF {
		t.Fatal(err)
	}
	if !bytes.Equal(upload.Bytes(), wire.Bytes()) || !bytes.Equal(download.Bytes(), reply.Bytes()) {
		t.Fatal("UDP framing changed data across a short read or buffer resize")
	}
}

func TestPacketUDPFrameErrors(t *testing.T) {
	for _, data := range [][]byte{{0}, {0, 3}, {0, 3, 1}, {0, 32, 1}, {255, 255}} {
		in := bufio.NewReaderSize(bytes.NewReader(data), 16)
		err := readUDPFrames(in, func([]byte) error {
			t.Fatal("delivered a partial or oversized UDP datagram")
			return nil
		})
		if err == nil || err == io.EOF {
			t.Fatalf("malformed datagram %x treated as normal EOF", data)
		}
	}
	in := bufio.NewReader(bytes.NewReader([]byte{0, 0, 0, 1, 2}))
	calls := 0
	err := readUDPFrames(in, func(payload []byte) error {
		calls++
		if len(payload) != 0 {
			t.Fatal("lost empty datagram")
		}
		return io.ErrClosedPipe
	})
	if calls != 1 || err != io.ErrClosedPipe {
		t.Fatal("delivery failure was ignored")
	}
}

// One short flow, with a WireGuard-sized datagram in each direction. The
// HTTP handshake, its buffered reader and the network are outside the timer.
func BenchmarkPacketUDPFlow(b *testing.B) {
	frame := make([]byte, 2+1280+32)
	binary.BigEndian.PutUint16(frame, uint16(len(frame)-2))
	packets := [][]byte{frame[2:]}
	var src bytes.Reader
	in := bufio.NewReader(&src)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		src.Reset(frame)
		in.Reset(&src)
		if err := testUDPBridge(&udpTestEndpoint{packets: packets}, io.Discard, in); err != io.EOF {
			b.Fatal(err)
		}
	}
}
