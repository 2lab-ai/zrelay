package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

const sampleStats = `{"v":1,"phoneUs":12500,"via":"mux","active":6,"pending":2,"dns":1,"limit":32768,"busy":7,"lanes":2,"iface":"utun3","link":"en0","primary":true,"up":2000,"down":5000,"tcp":4,"udp":2,"udpShared":true}`

func helperStatsPeer(t *testing.T, requested bool) func(string, string, string) error {
	t.Helper()
	return func(exe, port, hash string) error {
		c, err := net.DialTimeout("tcp4", "127.0.0.1:"+port, 2*time.Second)
		if err != nil {
			return err
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(4 * time.Second))
		fmt.Fprintln(c, hash)
		in := bufio.NewReader(c)
		b, err := in.ReadBytes('\n')
		if err != nil {
			return err
		}
		var req struct{ UI bool }
		if json.Unmarshal(b, &req) != nil || req.UI != requested {
			t.Error("wrong UI opt-in on helper request")
		}
		fmt.Fprintln(c, "linkstats\t"+sampleStats)
		fmt.Fprintln(c, "ready")
		for _, bad := range []string{
			strings.Replace(sampleStats, "en0", "192.0.2.3", 1),
			strings.Replace(sampleStats, "utun3", "utun3\\nsecret", 1),
			strings.Replace(sampleStats, "12500", "-2", 1),
			strings.Replace(sampleStats, "32768", "32769", 1),
			strings.Replace(sampleStats, `"active":6`, `"active":5`, 1),
			strings.TrimSuffix(sampleStats, "}") + `,"secret":"hidden"}`,
			strings.Repeat("x", 1024),
		} {
			fmt.Fprintln(c, "linkstats\t"+bad)
		}
		fmt.Fprintln(c, "linkstats\t"+sampleStats)
		if _, err := in.ReadByte(); err != io.EOF {
			return fmt.Errorf("expected shutdown, got %v", err)
		}
		fmt.Fprintln(c, "linkstats\t"+sampleStats)
		_, err = fmt.Fprintln(c, "stopped")
		return err
	}
}

func TestHelperStatsOnlyAfterReady(t *testing.T) {
	p := verifiedTestPeer()
	ev := make(chan string, 16)
	events := uiEvents(func(k, v string) {
		var b strings.Builder
		uiStream(&b).emit(k, v)
		ev <- b.String()
	})
	stop, err := startNetworkHelper(context.Background(), p, helperStatsPeer(t, true), events.helperEvent(p))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"@zrelay\ttunnel\t" + p.host + "\n", "@zrelay\tlinkstats\t" + sampleStats + "\n"} {
		select {
		case got := <-ev:
			if got != want {
				t.Errorf("wrong event %q", got)
			}
		case <-time.After(2 * time.Second):
			t.Error("missing UI event")
		}
	}
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ev:
		t.Fatal("leaked unvalidated or detached event")
	default:
	}
}

func TestHelperStatsDetach(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		t.Run(fmt.Sprint(enabled), func(t *testing.T) {
			p := verifiedTestPeer()
			sent, blocked := make(chan struct{}), make(chan struct{})
			defer close(blocked)
			var ui uiEvents
			if enabled {
				ui = func(k, v string) {
					if k == "linkstats" {
						close(sent)
						<-blocked
					}
				}
			}
			events := ui.helperEvent(p)
			events.state = func(ready bool) {
				if ready && !enabled {
					close(sent)
				}
			}
			stop, err := startNetworkHelper(context.Background(), p, helperStatsPeer(t, enabled), events)
			if err != nil {
				t.Fatal(err)
			}
			select {
			case <-sent:
			case <-time.After(time.Second):
				t.Error("helper did not become ready")
			}
			done := make(chan error, 1)
			go func() { done <- stop() }()
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(time.Second):
				t.Fatal("UI delayed network teardown")
			}
		})
	}
}

func TestLinkStatsFlowBudget(t *testing.T) {
	ctx := context.Background()
	s := newPacketSession(ctx, relay{})
	p := s.flows
	now := time.Now()
	tcp := p.acquire(ctx, regularTCP, now)
	dns := p.acquire(ctx, dnsTCP, now)
	udp := p.acquire(ctx, regularUDP, now)
	lookup := p.acquire(ctx, dnsFlow, now)
	tcp.connected(nil)
	lookup.connected(nil)
	got := s.snapshot()
	if got.Active != 4 || got.Pending != 2 || got.TCP != 2 || got.UDP != 2 || got.DNS != 2 || got.Limit != 128 || got.Busy != 0 || got.Via != "direct" || got.Lanes != 0 || got.UDPShared {
		t.Fatalf("mixed traffic %+v", got)
	}
	udp.release(errRelayBusy)
	if p.acquire(ctx, regularUDP, now) != nil {
		t.Fatal("admitted during backoff")
	}
	tcp.release(nil)
	dns.release(nil)
	lookup.release(nil)
	got = s.snapshot()
	if got.Active != 0 || got.Pending != 0 || got.TCP != 0 || got.UDP != 0 || got.DNS != 0 || got.Busy != 2 {
		t.Fatalf("released flows %+v", got)
	}
}

func TestLinkStatsTUNBytes(t *testing.T) {
	phone := localTCP(t)
	d := &memoryTUN{inbound: make(chan []byte, 1), outbound: make(chan []byte, 1), done: make(chan struct{})}
	t.Cleanup(func() { close(d.done) })
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := newPacketSession(ctx, relay{addr: phone.Addr().String(), muxCapacity: 32768})
	startForward(t, func(run context.Context) error { stop := context.AfterFunc(run, cancel); defer stop(); return s.run(d) })
	d.inbound <- pressureDatagram(51800, 53, "abc")
	c := acceptMuxCarrier(t, phone)
	expectMuxFrame(t, c, 2, 1, "\x01\x01\x01\x01\x00\x35")
	if got := s.snapshot(); got.Active != 1 || got.Pending != 1 || got.UDP != 1 || got.DNS != 1 || got.Up != 31 || got.Down != 0 || got.Lanes != 1 || got.Via != "mux" || got.Limit != 32768 {
		t.Fatalf("open %+v", got)
	}
	sendMuxFrame(t, c, 3, 1, "")
	expectMuxFrame(t, c, 4, 1, "abc")
	sendMuxFrame(t, c, 4, 1, "reply")
	d.receive(t)
	deadline := time.Now().Add(time.Second)
	for got := s.snapshot(); got.Down != 33 || got.Pending != 0; got = s.snapshot() {
		if time.Now().After(deadline) {
			t.Fatalf("reply %+v", got)
		}
		time.Sleep(time.Millisecond)
	}
	c.Close()
	for got := s.snapshot(); got.Lanes != 0 || got.Active != 0; got = s.snapshot() {
		if time.Now().After(deadline) {
			t.Fatalf("closed carrier %+v", got)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestLinkStatsBoundedWriter(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	var sample linkStats
	if err := json.Unmarshal([]byte(sampleStats), &sample); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- sample.writeTo(a) }()
	row, err := bufio.NewReader(b).ReadString('\n')
	if err != nil || row != "linkstats\t"+sampleStats+"\n" {
		t.Fatalf("wrong control data %v", err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	go func() { done <- sample.writeTo(a) }()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("stalled pipe accepted a sample")
		}
	case <-time.After(time.Second):
		t.Fatal("stalled parent blocked cleanup")
	}
}
