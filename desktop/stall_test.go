package main

import (
	"context"
	"testing"
	"time"
)

func TestStallGuard(t *testing.T) {
	const slow, quick = 3 * time.Second, 40 * time.Millisecond
	type step struct {
		after   time.Duration
		samples int
		fastest time.Duration
		proof   time.Duration
		repeat  int
		rebuild bool // expected from the last repetition only
	}
	due := func(after time.Duration) step { return step{after, 4, slow, quick, 1, true} } // the path never recovered
	stalled := func(after time.Duration, rebuild bool) step { return step{after, 4, slow, quick, 3, rebuild} }
	for name, steps := range map[string][]step{
		"three checks":    {{0, 4, slow, quick, 2, false}, {0, 4, slow, quick, 1, true}},
		"too few samples": {{0, 3, slow, quick, 9, false}},
		"no samples":      {{0, 0, 0, quick, 9, false}},
		"one fast sample": {{0, 40, quick, quick, 9, false}},
		"at the limit":    {{0, 4, 2 * time.Second, quick, 9, false}},
		"slow phone":      {{0, 4, slow, 500 * time.Millisecond, 9, false}},
		"missed proof":    {{0, 4, slow, 0, 9, false}},
		"interrupted":     {{0, 4, slow, quick, 2, false}, {0, 4, quick, quick, 1, false}, {0, 4, slow, quick, 2, false}},
		"slow phone resets": {{0, 4, slow, quick, 2, false}, {0, 4, slow, time.Second, 1, false},
			{0, 4, slow, quick, 2, false}, {0, 4, slow, quick, 1, true}},
		"five minutes, then ten": {stalled(0, true), stalled(4*time.Minute, false), due(time.Minute),
			stalled(9*time.Minute, false), due(time.Minute)},
		"at most thirty minutes": {stalled(0, true), stalled(5*time.Minute, true), stalled(10*time.Minute, true), stalled(20*time.Minute, true),
			stalled(29*time.Minute, false), due(time.Minute), stalled(29*time.Minute, false), due(time.Minute)},
		"ten healthy minutes": {stalled(0, true), stalled(5*time.Minute, true), {time.Second, 4, quick, quick, 1, false},
			{stallHealthy, 4, quick, quick, 1, false}, stalled(time.Second, true), stalled(4*time.Minute, false), due(time.Minute)},
		"nine healthy minutes": {stalled(0, true), stalled(5*time.Minute, true), {time.Second, 4, quick, quick, 1, false},
			{9 * time.Minute, 4, quick, quick, 1, false}, stalled(time.Second, false)},
	} {
		t.Run(name, func(t *testing.T) {
			var g stallGuard
			now := time.Unix(1_700_000_000, 0)
			for i, s := range steps {
				now = now.Add(s.after)
				for n := 1; n <= s.repeat; n++ {
					got := g.check(now, s.samples, s.fastest, s.proof)
					if want := s.rebuild && n == s.repeat; got != want {
						t.Fatalf("step %d, check %d: rebuild=%t", i, n, got)
					}
				}
			}
		})
	}
}

func TestPathLogWindow(t *testing.T) {
	var l pathLog
	now := time.Unix(1_700_000_000, 0)
	want := func(at time.Time, samples int, fastest time.Duration) {
		t.Helper()
		if n, d := l.recent(at); n != samples || d != fastest {
			t.Fatalf("got %d samples, fastest %v", n, d)
		}
	}
	want(now, 0, 0)
	l.add(now, 40*time.Millisecond)
	l.add(now.Add(5*time.Second), 4*time.Second)
	l.add(now.Add(5*time.Second), 3*time.Second)
	want(now.Add(19*time.Second), 3, 40*time.Millisecond)
	want(now.Add(20*time.Second), 2, 3*time.Second)
	want(now.Add(25*time.Second), 0, 0)
	for range 100_000 {
		l.add(now.Add(40*time.Second), 5*time.Second)
	}
	want(now.Add(41*time.Second), 100_000, 5*time.Second)
	// A clock that moved back must not revive or invent samples.
	want(now.Add(30*time.Second), 0, 0)
}

// Only connections that apps open are timed. A refused destination, an
// ordinary UDP flow and later DNS replies say nothing new about the path.
func TestMuxPathSamples(t *testing.T) {
	const delay = 60 * time.Millisecond
	phone := localTCP(t)
	client := newMuxClient(context.Background(), relay{addr: phone.Addr().String()}, 32768)
	client.paths = new(pathLog)
	defer client.Close()
	count := func(want int) {
		t.Helper()
		end := time.Now().Add(time.Second)
		for {
			n, fastest := client.paths.recent(time.Now())
			if n == want && (n == 0 || fastest >= delay && fastest < 2*time.Second) {
				return
			}
			if n > want || time.Now().After(end) {
				t.Fatalf("%d samples, fastest %v, wanted %d", n, fastest, want)
			}
			time.Sleep(time.Millisecond)
		}
	}
	type result struct {
		s   *muxStream
		err error
	}
	open := func(dest string, udp bool) <-chan result {
		done := make(chan result, 1)
		go func() { s, err := client.open(context.Background(), dest, udp); done <- result{s, err} }()
		return done
	}
	opened := func(done <-chan result, refused bool) *muxStream {
		t.Helper()
		select {
		case r := <-done:
			if (r.err != nil) != refused {
				t.Fatal("open", r.err)
			}
			return r.s
		case <-time.After(2 * time.Second):
			t.Fatal("open is still waiting")
		}
		return nil
	}

	tcp := open("1.1.1.1:443", false)
	c := acceptMuxCarrier(t, phone)
	expectMuxFrame(t, c, muxOpenTCP, 1, "\x01\x01\x01\x01\x01\xbb")
	time.Sleep(delay)
	count(0)
	sendMuxFrame(t, c, muxReady, 1, "")
	opened(tcp, false)
	count(1)

	refused := open("1.1.1.1:444", false)
	expectMuxFrame(t, c, muxOpenTCP, 2, "\x01\x01\x01\x01\x01\xbc")
	time.Sleep(delay)
	sendMuxFrame(t, c, muxReset, 2, "")
	opened(refused, true)
	count(1)

	web := open("1.1.1.1:443", true)
	expectMuxFrame(t, c, muxOpenUDP, 3, "\x01\x01\x01\x01\x01\xbb")
	time.Sleep(delay)
	sendMuxFrame(t, c, muxReady, 3, "")
	udp := opened(web, false)
	if _, err := udp.Write([]byte("a")); err != nil {
		t.Fatal(err)
	}
	expectMuxFrame(t, c, muxData, 3, "a")
	time.Sleep(delay)
	sendMuxFrame(t, c, muxData, 3, "b")
	if _, err := udp.readPacket(9); err != nil {
		t.Fatal(err)
	}
	count(1)

	lookup := open("1.1.1.1:53", true)
	expectMuxFrame(t, c, muxOpenUDP, 4, "\x01\x01\x01\x01\x00\x35")
	sendMuxFrame(t, c, muxReady, 4, "")
	dns := opened(lookup, false)
	count(1)
	for range 2 {
		if _, err := dns.Write([]byte("q")); err != nil {
			t.Fatal(err)
		}
		expectMuxFrame(t, c, muxData, 4, "q")
	}
	time.Sleep(delay)
	count(1)
	for range 2 {
		sendMuxFrame(t, c, muxData, 4, "r")
		if _, err := dns.readPacket(9); err != nil {
			t.Fatal(err)
		}
	}
	count(2)
}
