//go:build interop

package main

import (
	"bufio"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

// mobileLine is a mobile network behind the phone. Everything waits in one line,
// and a connection that finds it full has to stop.
type mobileLine struct {
	rate float64 // bytes per second
	base time.Duration
	line chan mobileData
	sent atomic.Int64 // of uploads
}

type mobileData struct {
	n    int
	done func()
}

func (m *mobileLine) run(ctx context.Context) {
	busy := time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		case d := <-m.line:
			// A timer of a loaded computer is late. The line makes up for that.
			if late := time.Now().Add(-50 * time.Millisecond); busy.Before(late) {
				busy = late
			}
			busy = busy.Add(time.Duration(float64(d.n) / m.rate * float64(time.Second)))
			time.Sleep(time.Until(busy))
			d.done()
		}
	}
}

// serve accepts connections whose data goes through the line.
func (m *mobileLine) serve(t *testing.T, one func(c *net.TCPConn)) string {
	l := localTCP(t)
	go func() {
		for {
			c, err := l.AcceptTCP()
			if err != nil {
				return
			}
			c.SetReadBuffer(32 << 10)
			go one(c)
		}
	}()
	return strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
}

func (m *mobileLine) upload(c *net.TCPConn) {
	b := make([]byte, 1400)
	for {
		n, err := c.Read(b)
		if n > 0 {
			m.line <- mobileData{n, func() { m.sent.Add(int64(n)) }}
		}
		if err != nil {
			return
		}
	}
}

// datagrams serves uploads over UDP. What finds the line full is lost.
func (m *mobileLine) datagrams(t *testing.T) string {
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	go func() {
		b := make([]byte, 2048)
		for {
			n, _, err := c.ReadFromUDP(b)
			if err != nil {
				return
			}
			select {
			case m.line <- mobileData{n, func() { m.sent.Add(int64(n)) }}:
			default:
			}
		}
	}()
	return strconv.Itoa(c.LocalAddr().(*net.UDPAddr).Port)
}

func (m *mobileLine) echo(c *net.TCPConn) {
	for {
		b := make([]byte, 64)
		if _, err := io.ReadFull(c, b); err != nil {
			return
		}
		m.line <- mobileData{100, func() { time.AfterFunc(m.base, func() { c.Write(b) }) }}
	}
}

func (m *mobileLine) dns(c *net.TCPConn) {
	for {
		var q [19]byte
		if _, err := io.ReadFull(c, q[:]); err != nil {
			return
		}
		answer := append(binary.BigEndian.AppendUint16(nil, 92), q[2], q[3], 0x81, 0x80)
		answer = append(answer, make([]byte, 88)...)
		m.line <- mobileData{71, func() { time.AfterFunc(m.base, func() { c.Write(answer) }) }}
	}
}

// Uploads that fill the mobile network must not hold up a small message. The
// phone's own code decides how fast they go.
func TestJavaPace(t *testing.T) {
	trip := func(udp, paced bool) (time.Duration, float64) {
		ctx, stop := context.WithCancel(context.Background())
		defer stop()
		m := &mobileLine{rate: 2.5e6, base: 30 * time.Millisecond, line: make(chan mobileData, 900)}
		go m.run(ctx)
		args := []string{"-ea", "-Dlimit=0", "-cp", os.Getenv("ZRELAY_TRANSPORT_CLASSES")}
		if paced {
			args = append(args, "-Ddns="+m.serve(t, m.dns))
		}
		cmd := exec.CommandContext(ctx, "java", append(args, "ai.twolab.relay.MuxFixture", m.serve(t, m.upload), m.serve(t, m.echo), m.datagrams(t))...)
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
		defer func() { in.Close(); stop(); cmd.Wait() }()
		var port, plain int
		if _, err = fmt.Fscan(bufio.NewReader(out), &port, &plain); err != nil {
			t.Fatal("fixture failed to start", err)
		}
		client := newMuxClient(ctx, relay{addr: "127.0.0.1:" + strconv.Itoa(port), udpSource: true}, 32768)
		defer client.Close()
		if udp {
			// Three times what the network takes, like an app without any control.
			s, err := client.openUDP(ctx, "1.1.1.1:3")
			if err != nil {
				t.Fatal(err)
			}
			go func() {
				for next := time.Now(); ctx.Err() == nil; next = next.Add(5 * time.Millisecond) {
					time.Sleep(time.Until(next))
					for range 32 {
						s.Write(make([]byte, 1200))
					}
				}
			}()
		}
		for range 4 {
			if udp {
				break
			}
			s, err := client.openTCP(ctx, "1.1.1.1:1")
			if err != nil {
				t.Fatal(err)
			}
			go func() {
				for {
					if _, err := s.Write(make([]byte, 16<<10)); err != nil {
						return
					}
				}
			}()
		}
		small, err := client.openTCP(ctx, "1.1.1.1:2")
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(6 * time.Second)
		before, started := m.sent.Load(), time.Now()
		var all []time.Duration
		for time.Since(started) < 8*time.Second {
			b, at := make([]byte, 64), time.Now()
			if _, err = small.Write(b); err != nil {
				t.Fatal(err)
			}
			if _, err = io.ReadFull(small, b); err != nil {
				t.Fatal(err)
			}
			all = append(all, time.Since(at))
			time.Sleep(20 * time.Millisecond)
		}
		slices.Sort(all)
		return all[len(all)/2], float64(m.sent.Load()-before) / time.Since(started).Seconds() / m.rate
	}
	for _, udp := range []bool{false, true} {
		// This network runs on the same computer. If that is too busy, uploads without
		// a limit do not fill it either, and the run says nothing.
		var free time.Duration
		var all float64
		for try := 0; all < .9; try++ {
			if try == 3 {
				t.Skipf("this computer is too busy: uploads without a limit use %.0f%%", 100*all)
			}
			free, all = trip(udp, false)
		}
		paced, share := trip(udp, true)
		t.Logf("UDP %v: a small message takes %v next to uploads without a limit that use %.0f%%, and %v with the limit, %.0f%%", udp, free.Round(time.Millisecond), 100*all, paced.Round(time.Millisecond), 100*share)
		if paced > free/2 || share < .7*all {
			t.Error("the uploads take too much or too little")
		}
	}
}
