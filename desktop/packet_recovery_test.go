package main

import (
	"bufio"
	"bytes"
	"io"
	"net"
	"testing"
	"time"

	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/header"
	"gvisor.dev/gvisor/pkg/waiter"
)

// A full endpoint can become writable immediately after the failed write.
// Nothing requires the endpoint to produce a second readiness notification.
type transientPressure struct {
	udpTestEndpoint
	queue     *waiter.Queue
	remaining int
}

func (e *transientPressure) Write(p tcpip.Payloader, opts tcpip.WriteOptions) (int64, tcpip.Error) {
	if e.remaining > 0 {
		e.remaining--
		e.queue.Notify(waiter.WritableEvents)
		return 0, &tcpip.ErrWouldBlock{}
	}
	return e.udpTestEndpoint.Write(p, opts)
}

func TestPacketUDPPressure(t *testing.T) {
	for blocks, want := range map[int]string{1: "ab", 2: "b"} {
		var q waiter.Queue
		var got bytes.Buffer
		ep := &transientPressure{udpTestEndpoint: udpTestEndpoint{out: &got}, queue: &q, remaining: blocks}
		in := bufio.NewReader(bytes.NewReader([]byte{0, 1, 'a', 0, 1, 'b'}))
		done := make(chan error, 1)
		go func() { done <- bridgeUDP(newUDPFlow(ep, &q), udpTestRelay{Writer: io.Discard}, in, time.Minute) }()
		select {
		case err := <-done:
			if err != io.EOF || got.String() != want {
				t.Fatalf("UDP delivery %q %v", got.String(), err)
			}
		case <-time.After(time.Second):
			q.Notify(waiter.WritableEvents)
			t.Fatal("UDP flow stalled waiting for a lost wakeup")
		}
	}
}

// A stalled UDP association and an unanswered setup must both disappear.
// Keep a TCP connection live through the reset, then reuse the same UDP tuple.
func TestPacketUDPReset(t *testing.T) {
	var u packetUDP
	u.reset()
	d, phone := packetLabWithUDP(t, &u)
	d.inbound <- laptopTCP(header.TCPFlagSyn, 10, 0, "")
	stream := acceptRelay(t, phone, "CONNECT", "1.1.1.1:65535")
	io.WriteString(stream, "HTTP/1.1 200 OK\r\n\r\n")
	syn := header.TCP(header.IPv4(d.receive(t)).Payload())
	ack := syn.SequenceNumber() + 1
	d.inbound <- laptopTCP(header.TCPFlagAck, 11, ack, "")
	send := func(port uint16, b byte) {
		p := append(make([]byte, 8), b)
		header.UDP(p).Encode(&header.UDPFields{SrcPort: port, DstPort: 41641, Length: uint16(len(p))})
		d.inbound <- laptopPacket("1.1.1.1", 17, p, 6)
	}
	establish := func(b byte) *net.TCPConn {
		send(50001, b)
		c := acceptRelay(t, phone, "ZUDP", "1.1.1.1:41641")
		io.WriteString(c, "HTTP/1.1 200 OK\r\n\r\n")
		var body [3]byte
		if _, err := io.ReadFull(c, body[:]); err != nil || body != [3]byte{0, 1, b} {
			t.Fatalf("unexpected UDP frame %v %v", body, err)
		}
		return c
	}
	stalled := establish(1)
	send(50002, 2)
	pending := acceptRelay(t, phone, "ZUDP", "1.1.1.1:41641")
	reset := make(chan struct{})
	go func() { u.reset(); close(reset) }()
	select {
	case <-reset:
	case <-time.After(time.Second):
		t.Fatal("reset blocked on phone")
	}
	for _, c := range []*net.TCPConn{stalled, pending} {
		var b [1]byte
		if n, err := c.Read(b[:]); n != 0 || err != io.EOF {
			t.Fatalf("stale association remains %d %v", n, err)
		}
	}
	fresh := establish(3)
	if _, err := fresh.Write([]byte{0, 1, 4}); err != nil {
		t.Fatal(err)
	}
	response := header.UDP(header.IPv4(d.receive(t)).Payload())
	if !bytes.Equal(response.Payload(), []byte{4}) || response.DestinationPort() != 50001 {
		t.Fatal("fresh UDP reply missing")
	}
	d.inbound <- laptopTCP(header.TCPFlagAck|header.TCPFlagPsh, 11, ack, "ok")
	var body [2]byte
	if _, err := io.ReadFull(stream, body[:]); err != nil || string(body[:]) != "ok" {
		t.Fatal("reset interrupted TCP", err)
	}
	d.inbound <- laptopTCP(header.TCPFlagAck|header.TCPFlagRst, 13, ack, "")
}

// The phone can still send frames while its upload reader is stuck.
// Keep sending in that direction, without ever reading the queued upload.
func TestPacketUDPBlockedUpload(t *testing.T) {
	remote, phone := net.Pipe()
	defer phone.Close()
	var q waiter.Queue
	ep := &udpTestEndpoint{packets: [][]byte{{1}}}
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		_ = bridgeUDP(newUDPFlow(ep, &q), remote, bufio.NewReader(remote), 150*time.Millisecond)
	}()
	deadline := time.Now().Add(time.Second)
	phone.SetWriteDeadline(deadline)
	sent := 0
	for time.Now().Before(deadline) {
		if _, err := phone.Write([]byte{0, 1, 2}); err != nil {
			break
		}
		sent++
		select {
		case <-finished:
			return
		case <-time.After(10 * time.Millisecond):
		}
	}
	select {
	case <-finished:
	case <-time.After(50 * time.Millisecond):
		t.Fatalf("blocked upload outlived its deadline after %d incoming frames", sent)
	}
}

// A steady upload may last longer than the idle interval without receiving
// any datagrams. A peer that reads each frame in time stays connected.
func TestPacketUDPOneWay(t *testing.T) {
	remote, phone := net.Pipe()
	defer phone.Close()
	phone.SetReadDeadline(time.Now().Add(3 * time.Second))
	var q waiter.Queue
	var ep udpTestEndpoint
	const n = 12
	for i := range n {
		ep.packets = append(ep.packets, []byte{byte(i)})
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = bridgeUDP(newUDPFlow(&ep, &q), remote, bufio.NewReader(remote), 200*time.Millisecond)
	}()
	for i := range n {
		var got [3]byte
		if _, err := io.ReadFull(phone, got[:]); err != nil || got != [3]byte{0, 1, byte(i)} {
			t.Fatalf("one-way frame %d = %v, %v", i, got, err)
		}
		time.Sleep(25 * time.Millisecond)
	}
	<-done
}
