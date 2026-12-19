//go:build interop

package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// A bounded worker pool opens and exercises the streams. None of the first
// connections can be released to make room for a later one during the test.
func muxEach(t *testing.T, n int, work func(i int) error) {
	t.Helper()
	var next atomic.Int32
	var wg sync.WaitGroup
	failed := make(chan error, 1)
	for range min(n, 128) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for len(failed) == 0 {
				i := int(next.Add(1)) - 1
				if i >= n {
					return
				}
				if err := work(i); err != nil {
					select {
					case failed <- fmt.Errorf("stream %d: %w", i, err):
					default:
					}
					return
				}
			}
		}()
	}
	wg.Wait()
	select {
	case err := <-failed:
		t.Fatal(err)
	default:
	}
}

// Two independent destinations see the relay's actual UDP source endpoint.
func checkMuxUDPSource(t *testing.T, ctx context.Context, client *muxClient, base int, peers [2]*net.UDPConn) *muxStream {
	t.Helper()
	exchange := func(index int, port uint16, text string) (*muxStream, string) {
		t.Helper()
		c, err := client.openUDPFrom(ctx, fmt.Sprintf("1.1.1.1:%d", base+index), port)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		peer := peers[index]
		due := time.Now().Add(3 * time.Second)
		c.SetDeadline(due)
		peer.SetDeadline(due)
		if _, err = c.Write([]byte(text)); err != nil {
			t.Fatal(err)
		}
		var data [64]byte
		n, source, err := peer.ReadFromUDP(data[:])
		if err != nil || string(data[:n]) != text {
			t.Fatalf("source UDP payload %q: %v", data[:n], err)
		}
		reply := "echo " + text
		if _, err = peer.WriteToUDP([]byte(reply), source); err != nil {
			t.Fatal(err)
		}
		if n, err = c.Read(data[:]); err != nil || string(data[:n]) != reply {
			t.Fatalf("source UDP reply %q: %v", data[:n], err)
		}
		return c, source.String()
	}
	_, a := exchange(0, 0, "first")
	_, b := exchange(1, 0, "second")
	if a == b {
		t.Fatal("ordinary UDP destinations unexpectedly shared a source")
	}
	t.Log("ordinary UDP destinations used distinct source ports")
	c, first := exchange(0, 52500, "first")
	_, second := exchange(1, 52500, "second")
	if first != second {
		t.Fatal("one originating UDP socket used different source ports across destinations")
	}
	_, other := exchange(0, 52501, "other")
	if other == first {
		t.Fatal("distinct originating UDP sockets shared a source port")
	}
	t.Log("shared UDP source preserved across destinations, different source isolated")
	return c
}

func TestJavaMux(t *testing.T) {
	n := 64
	if os.Getenv("ZRELAY_MUX_SCALE") == "1" {
		n = 30000
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	var active atomic.Int32
	// Separate destination ports avoid exhausting one ephemeral port range.
	args := []string{"-ea", "-cp", os.Getenv("ZRELAY_TRANSPORT_CLASSES"), "ai.twolab.relay.MuxFixture"}
	const origins = 8
	for range origins {
		listener := localTCP(t)
		args = append(args, strconv.Itoa(listener.Addr().(*net.TCPAddr).Port))
		go func() {
			for {
				peer, err := listener.AcceptTCP()
				if err != nil {
					return
				}
				active.Add(1)
				go func() {
					defer active.Add(-1)
					defer peer.Close()
					// A small buffer per origin keeps the loopback fixture bounded.
					var buf [256]byte
					io.CopyBuffer(struct{ io.Writer }{peer}, struct{ io.Reader }{peer}, buf[:])
				}()
			}
		}()
	}
	udp, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer udp.Close()
	if err = prepareUDPSender(udp); err != nil {
		t.Fatal(err)
	}
	args = append(args, strconv.Itoa(udp.LocalAddr().(*net.UDPAddr).Port))
	go func() {
		var p [65507]byte
		for {
			got, peer, e := udp.ReadFromUDP(p[:])
			if e != nil {
				return
			}
			if _, e = udp.WriteToUDP(p[:got], peer); e != nil {
				return
			}
		}
	}()
	var peers [2]*net.UDPConn
	for i := range peers {
		p, e := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
		if e != nil {
			t.Fatal(e)
		}
		defer p.Close()
		peers[i] = p
		args = append(args, strconv.Itoa(p.LocalAddr().(*net.UDPAddr).Port))
	}
	cmd := exec.CommandContext(ctx, "java", args...)
	cmd.Stderr = os.Stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { in.Close(); cancel(); cmd.Wait() }()
	reader := bufio.NewReader(out)
	var primary, plain int
	if _, err = fmt.Fscan(reader, &primary, &plain); err != nil {
		t.Fatal("fixture failed to start", err)
	}
	command := func(name string) int64 {
		t.Helper()
		if _, e := fmt.Fprintln(in, name); e != nil {
			t.Fatal(e)
		}
		var value int64
		if _, e := fmt.Fscan(reader, &value); e != nil {
			t.Fatal(name, e)
		}
		return value
	}
	status := func(port int) (int, bool) {
		p := phone{host: "127.0.0.1", port: port, full: true, link: linkID{address: "127.0.0.1"}}
		return relayStatus(ctx, p)
	}
	local := func(port int) relay { return relay{addr: net.JoinHostPort("127.0.0.1", strconv.Itoa(port))} }
	if limit, ok := status(plain); !ok || limit != 0 {
		t.Fatalf("expected approved direct mode, got %d, %v", limit, ok)
	}
	if err = local(plain).tunnel(ctx, "CONNECT", "1.1.1.1:1", func(c *net.TCPConn, r *bufio.Reader, _ http.Header) error {
		c.SetDeadline(time.Now().Add(5 * time.Second))
		if _, e := c.Write([]byte{42}); e != nil {
			return e
		}
		got, e := r.ReadByte()
		if e != nil || got != 42 {
			return fmt.Errorf("direct echo: %d, %v", got, e)
		}
		return nil
	}); err != nil {
		t.Fatal("direct fallback", err)
	}
	await := func(want int) {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for int(active.Load()) != want {
			if time.Now().After(deadline) {
				t.Fatalf("live TCP origins %d, want %d", active.Load(), want)
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	// A peer can finish reading the payload before the sender posts its byte
	// count. Never tolerate excess bytes or wait indefinitely for a deficit.
	awaitBytes := func(want int64) {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for {
			got := command("total")
			if got == want {
				return
			}
			if got > want || time.Now().After(deadline) {
				t.Fatalf("payload accounting=%d, want %d", got, want)
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	await(0)
	const directBytes = 2 // One byte each way on the fallback connection.
	awaitBytes(directBytes)
	p := phone{host: "127.0.0.1", port: primary, full: true, link: linkID{address: "127.0.0.1"}}
	limit, source, ok := relayCapabilities(ctx, p)
	// The phone may advertise less than its configured limit due to the
	// process descriptor budget. Hold all n origins plus the UDP and FIN tests.
	if !ok || limit < n+6 || limit > muxMaxFlows {
		t.Fatalf("negotiation: limit=%d, need %d–%d, approved=%v", limit, n+6, muxMaxFlows, ok)
	}
	r := local(primary)
	r.muxCapacity, r.udpSource = limit, source
	client := newMuxClient(ctx, r, limit)
	defer client.Close()
	tcp := make([]*muxStream, n)
	began := time.Now()
	muxEach(t, n, func(i int) error {
		c, e := client.openTCP(ctx, fmt.Sprintf("1.1.1.1:%d", 1+i%origins))
		if e == nil {
			tcp[i] = c
		}
		return e
	})
	await(n)
	t.Logf("concurrent TCP origins=%d, negotiated limit=%d, setup=%v", active.Load(), limit, time.Since(began).Round(time.Millisecond))
	if current, ok := status(primary); !ok || current != limit {
		t.Fatal("control path unavailable under load")
	}
	// Start the first byte only after every origin has accepted its socket.
	exchange := func(i int) error {
		c := tcp[i]
		c.SetDeadline(time.Now().Add(10 * time.Second))
		var payload, reply [16]byte
		binary.BigEndian.PutUint64(payload[:], uint64(i))
		binary.BigEndian.PutUint64(payload[8:], ^uint64(i))
		if _, e := c.Write(payload[:]); e != nil {
			return e
		}
		if _, e := io.ReadFull(c, reply[:]); e != nil {
			return e
		}
		if payload != reply {
			return fmt.Errorf("crossed payload %x", reply)
		}
		return nil
	}
	muxEach(t, n, exchange)
	await(n)
	awaitBytes(directBytes + int64(n)*32)
	t.Logf("verified %d unique echoes, %d TCP origins still open, elapsed=%v", n, active.Load(), time.Since(began).Round(time.Millisecond))
	datagrams, err := client.openUDP(ctx, fmt.Sprintf("1.1.1.1:%d", origins+1))
	if err != nil {
		t.Fatal(err)
	}
	defer datagrams.Close()
	datagrams.SetDeadline(time.Now().Add(8 * time.Second))
	var b [65507]byte
	for _, size := range []int{0, 1, 65507, 5} {
		want := bytes.Repeat([]byte{byte(size)}, size)
		if wrote, e := datagrams.Write(want); e != nil || wrote != size {
			t.Fatalf("UDP write %d: %d, %v", size, wrote, e)
		}
		if got, e := datagrams.Read(b[:]); e != nil || got != size || !bytes.Equal(b[:got], want) {
			t.Fatalf("UDP read %d: %d, %v", size, got, e)
		}
	}
	large, err := client.openTCP(ctx, "1.1.1.1:1")
	if err != nil {
		t.Fatal(err)
	}
	defer large.Close()
	large.SetDeadline(time.Now().Add(10 * time.Second))
	want := bytes.Repeat([]byte("flow control"), 20000)
	written := make(chan error, 1)
	go func() {
		_, e := large.Write(want)
		if e == nil {
			e = large.CloseWrite()
		}
		written <- e
	}()
	got, e := io.ReadAll(io.LimitReader(large, int64(len(want)+1)))
	if e != nil || !bytes.Equal(got, want) {
		t.Fatalf("TCP half-close: %d/%d bytes, %v", len(got), len(want), e)
	}
	if e = <-written; e != nil {
		t.Fatal(e)
	}
	await(n)
	if e = exchange(0); e != nil {
		t.Fatalf("existing stream failed: %v", e)
	}
	shared := checkMuxUDPSource(t, ctx, client, origins+2, peers)
	command("revoke")
	shared.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, e := shared.Read(b[:1]); e == nil || os.IsTimeout(e) {
		t.Fatalf("revoked shared UDP stream: %v", e)
	}
	await(0)
	if _, ok := status(primary); ok {
		t.Fatal("revoked phone reported approval")
	}
	for i, c := range tcp {
		c.SetReadDeadline(time.Now().Add(2 * time.Second))
		if _, e := c.Read(b[:1]); e == nil || os.IsTimeout(e) {
			t.Fatalf("revoked stream %d: %v", i, e)
		}
	}
	command("grant")
	if _, ok := status(primary); !ok {
		t.Fatal("fresh approval rejected")
	}
	fresh := newMuxClient(ctx, local(primary), limit)
	defer fresh.Close()
	tcp[0], err = fresh.openTCP(ctx, "1.1.1.1:1")
	if err != nil {
		t.Fatal(err)
	}
	if err = exchange(0); err != nil {
		t.Fatal("post-revocation round trip", err)
	}
	command("exhaust")
	if _, ok := status(primary); ok {
		t.Fatal("quota exhausted but approval still reported")
	}
	if c, e := fresh.openTCP(ctx, "1.1.1.1:1"); e == nil {
		c.Close()
		t.Fatal("quota bypass")
	}
	await(0)
	t.Log("direct fallback, UDP, bidirectional credit, FIN, revocation, fresh approval and quota passed")
}
