//go:build go1.25

package main

import (
	"context"
	"encoding/binary"
	"math"
	"math/rand/v2"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

// creditLab is a phone that sends as fast as its credit allows, and the Wi-Fi
// between it and the laptop. All streams share one line there.
type creditLab struct {
	*testing.T
	c      *muxCarrier
	trip   time.Duration
	speed  float64 // bytes per second
	air    sync.Mutex
	busy   time.Time
	line   time.Duration // the longest line lately
	credit map[uint32]*int
	got    map[uint32]*int

	random *rand.Rand
	shake  time.Duration // the mean of a delay that changes every 200 ms
	extra  time.Duration
	drawn  time.Time
	last   time.Time
	cell   float64 // mean bytes per second of a mobile network that falters, or zero
	ready  float64 // bytes that it delivered
	ticked time.Time
	pause  time.Time
}

func inCreditLab(t *testing.T, large bool, trip time.Duration, speed float64, test func(l *creditLab)) {
	synctest.Test(t, func(t *testing.T) {
		m := newMuxClient(context.Background(), relay{}, muxMaxFlows)
		c := &muxCarrier{client: m, large: large, stopHook: func() bool { return true }, streams: make(map[uint32]*muxStream), wake: make(chan struct{}, 1), done: make(chan struct{})}
		test(&creditLab{T: t, c: c, trip: trip, speed: speed, credit: map[uint32]*int{}, got: map[uint32]*int{}, random: rand.New(rand.NewPCG(1, 1))})
		time.Sleep(time.Minute)
	})
}

func creditWindow(s *muxStream) int { return s.c.client.credit.window(time.Now(), &s.flow) }

func (l *creditLab) stream() *muxStream {
	// Credit for earlier streams can still be on its way.
	l.c.mu.Lock()
	defer l.c.mu.Unlock()
	l.c.lastID++
	s := &muxStream{c: l.c, id: l.c.lastID, ready: true, send: muxCredit, recv: muxCredit}
	l.c.streams[s.id] = s
	l.credit[s.id], l.got[s.id] = new(int), new(int)
	*l.credit[s.id] = muxCredit
	return s
}

// collect hands credit and questions to the phone after half a round trip.
func (l *creditLab) collect() {
	for _, f := range l.c.urgent {
		id := binary.BigEndian.Uint32(f[1:])
		if f[0] == muxAsk {
			time.AfterFunc(l.trip/2, func() {
				l.pass(muxHeader, func() { l.c.client.credit.answer(time.Now(), id) })
			})
			continue
		}
		n := int(binary.BigEndian.Uint32(f[muxHeader:]))
		time.AfterFunc(l.trip/2, func() {
			l.c.mu.Lock()
			*l.credit[id] += n
			l.c.mu.Unlock()
		})
	}
	l.c.urgent, l.c.windows = nil, nil
	l.c.frames, l.c.queued = 0, 0
}

func (l *creditLab) change(trip time.Duration, speed float64) {
	l.air.Lock()
	defer l.air.Unlock()
	l.trip, l.speed = trip, speed
}

// longest is the longest line since the last call.
func (l *creditLab) longest() time.Duration {
	l.air.Lock()
	defer l.air.Unlock()
	line := l.line
	l.line = 0
	return line
}

// send puts data of a stream into the line.
func (l *creditLab) send(s *muxStream, n int) {
	l.pass(n, func() {
		l.c.mu.Lock()
		defer l.c.mu.Unlock()
		if !s.frameLocked(muxData, make([]byte, n)) {
			l.Error("the phone sent more than its credit")
		}
	})
}

// pass calls f when n more bytes got through the line.
func (l *creditLab) pass(n int, f func()) {
	l.air.Lock()
	defer l.air.Unlock()
	now := time.Now()
	if l.busy.Before(now) {
		l.busy = now
	}
	l.line = max(l.line, l.busy.Sub(now))
	l.busy = l.busy.Add(time.Duration(float64(n) / l.speed * float64(time.Second)))
	if now.Sub(l.drawn) > 200*time.Millisecond {
		l.drawn, l.extra = now, time.Duration(l.random.ExpFloat64()*float64(l.shake))
	}
	// Nothing overtakes.
	at := l.busy.Add(l.trip/2 + l.extra)
	if at.Before(l.last) {
		at = l.last
	}
	l.last = at
	time.AfterFunc(at.Sub(now), f)
}

// deliver lets the mobile network bring data to the phone. Its speed changes
// every 50 ms, and it stops now and then.
func (l *creditLab) deliver() {
	l.air.Lock()
	defer l.air.Unlock()
	for now := time.Now(); l.cell > 0 && now.Sub(l.ticked) >= 50*time.Millisecond; l.ticked = l.ticked.Add(50 * time.Millisecond) {
		if now.Sub(l.ticked) > time.Second {
			l.ticked = now
		}
		if l.random.Float64() < .01 {
			l.pause = l.ticked.Add(time.Duration(100+l.random.IntN(400)) * time.Millisecond)
		}
		if !l.ticked.Before(l.pause) {
			// A sender slows down once a second of its data waits.
			l.ready = min(l.ready+l.cell*math.Exp(l.random.NormFloat64()*.6-.18)*.05, l.cell)
		}
	}
}

// download lets the phone send for a while. It returns the bytes per second that
// readers of all streams took. The phone gets the data at the speed of site, if
// there is one.
func (l *creditLab) download(lasts time.Duration, reads bool, site float64, all ...*muxStream) float64 {
	total, started := 0, time.Now()
	l.longest()
	for time.Since(started) < lasts {
		l.deliver()
		l.c.mu.Lock()
		for _, s := range all {
			for n := min(*l.credit[s.id], muxTCPFrame); n > 0; n = min(*l.credit[s.id], muxTCPFrame) {
				if site > 0 && float64(*l.got[s.id]) > site*time.Since(started).Seconds() {
					break
				}
				if l.cell > 0 {
					if l.ready < float64(n) {
						break
					}
					l.ready -= float64(n)
				}
				*l.credit[s.id] -= n
				*l.got[s.id] += n
				l.send(s, n)
			}
		}
		l.c.mu.Unlock()
		for _, s := range all {
			for reads {
				l.c.mu.Lock()
				waits := s.bytes
				l.c.mu.Unlock()
				if waits == 0 {
					break
				}
				b, err := s.readPacket(muxTCPFrame)
				if err != nil {
					l.Fatal(err)
				}
				total += len(b)
			}
		}
		l.c.mu.Lock()
		l.collect()
		l.c.mu.Unlock()
		time.Sleep(200 * time.Microsecond)
	}
	return float64(total) / lasts.Seconds()
}

// A long way to the phone must not make a connection slow.
func TestMuxCreditFollowsTheWay(t *testing.T) {
	for _, trip := range []time.Duration{4, 30, 130} {
		var speed [2]float64
		for i, large := range []bool{false, true} {
			inCreditLab(t, large, trip*time.Millisecond, 200e6, func(l *creditLab) {
				speed[i] = l.download(8*time.Second, true, 0, l.stream())
			})
		}
		t.Logf("%d ms: %.1f MB/s with fixed credit, %.1f MB/s with growing credit", trip, speed[0]/1e6, speed[1]/1e6)
		if speed[1] < 8*speed[0] {
			t.Errorf("%d ms: only %.1f times as fast", trip, speed[1]/speed[0])
		}
	}
}

// Where the Wi-Fi is the limit, more credit only makes its line longer.
func TestMuxCreditMakesNoLine(t *testing.T) {
	for _, speed := range []float64{3e6, 10e6, 30e6} {
		for _, streams := range []int{1, 4} {
			var line [2]time.Duration
			var got [2]float64
			for i, large := range []bool{false, true} {
				inCreditLab(t, large, 8*time.Millisecond, speed, func(l *creditLab) {
					var all []*muxStream
					for range streams {
						all = append(all, l.stream())
					}
					l.download(5*time.Second, true, 0, all...)
					// The usual line, without the short trials.
					var lines []time.Duration
					for range 100 {
						got[i] += l.download(200*time.Millisecond, true, 0, all...) / 100
						lines = append(lines, l.longest())
					}
					slices.Sort(lines)
					line[i] = lines[len(lines)*3/4]
				})
			}
			t.Logf("%2.0f MB/s, %d streams: a line of %v and %.1f MB/s with fixed credit, %v and %.1f MB/s with growing credit", speed/1e6, streams, line[0].Round(time.Millisecond), got[0]/1e6, line[1].Round(time.Millisecond), got[1]/1e6)
			if line[1] > line[0]+25*time.Millisecond || got[1] < .9*got[0] || got[1] < .8*speed {
				t.Errorf("%.0f MB/s, %d streams: too long or too slow", speed/1e6, streams)
			}
		}
	}
}

// Real lines falter. That must not leave a connection with too little credit.
func TestMuxCreditStandsFaltering(t *testing.T) {
	for _, test := range []struct {
		trip, shake time.Duration
		wifi, cell  float64
	}{
		{5, 3, 40e6, 15e6},
		{5, 3, 80e6, 40e6},
		{5, 40, 40e6, 15e6},
		{130, 20, 40e6, 15e6},
	} {
		slowest := [2]float64{math.Inf(1), math.Inf(1)}
		for i, large := range []bool{false, true} {
			for seed := range uint64(4) {
				inCreditLab(t, large, test.trip*time.Millisecond, test.wifi, func(l *creditLab) {
					l.random, l.shake, l.cell = rand.New(rand.NewPCG(seed, 1)), test.shake*time.Millisecond, test.cell
					s := l.stream()
					l.download(3*time.Second, true, 0, s)
					for range 6 {
						slowest[i] = min(slowest[i], l.download(5*time.Second, true, 0, s))
					}
				})
			}
		}
		t.Logf("%d ms +- %d ms, a mobile network with %.0f MB/s: at least %.1f MB/s with fixed credit, %.1f MB/s with growing credit", test.trip, test.shake, test.cell/1e6, slowest[0]/1e6, slowest[1]/1e6)
		if slowest[1] < .6*test.cell || slowest[1] < slowest[0] {
			t.Error("too slow")
		}
	}
}

// The way to the phone changes when it moves or saves power.
func TestMuxCreditFollowsChanges(t *testing.T) {
	inCreditLab(t, true, 5*time.Millisecond, 60e6, func(l *creditLab) {
		l.shake = 3 * time.Millisecond
		s := l.stream()
		l.download(10*time.Second, true, 0, s)
		l.change(130*time.Millisecond, 60e6)
		l.download(2*time.Second, true, 0, s)
		far, wide := l.download(5*time.Second, true, 0, s), creditWindow(s)
		l.change(5*time.Millisecond, 60e6)
		l.download(2*time.Second, true, 0, s)
		near := l.download(5*time.Second, true, 0, s)
		t.Logf("%.1f MB/s with 130 ms and a window of %d KB, then %.1f MB/s with 5 ms", far/1e6, wide>>10, near/1e6)
		if far < 15e6 || near < 50e6 {
			t.Error("too slow")
		}
		l.change(5*time.Millisecond, 3e6)
		l.download(2*time.Second, true, 0, s)
		var lines []time.Duration
		slow := 0.
		for range 20 {
			slow += l.download(200*time.Millisecond, true, 0, s) / 20
			lines = append(lines, l.longest())
		}
		slices.Sort(lines)
		narrow := creditWindow(s)
		l.change(5*time.Millisecond, 60e6)
		l.download(2*time.Second, true, 0, s)
		fast := l.download(5*time.Second, true, 0, s)
		t.Logf("%.1f MB/s of a slow Wi-Fi, a line of %v and a window of %d KB, then %.1f MB/s", slow/1e6, lines[17].Round(time.Millisecond), narrow>>10, fast/1e6)
		if slow < 2.7e6 || lines[17] > 45*time.Millisecond || narrow > 128<<10 || fast < 50e6 {
			t.Error("too slow, or too long a line")
		}
	})
}

// A browser has many small streams next to a large one.
func TestMuxCreditGoesToFastStreams(t *testing.T) {
	inCreditLab(t, true, 30*time.Millisecond, 60e6, func(l *creditLab) {
		large := l.stream()
		l.download(3*time.Second, true, 0, large)
		alone := l.download(5*time.Second, true, 0, large)
		var small []*muxStream
		for range 20 {
			small = append(small, l.stream())
		}
		done := make(chan struct{})
		go func() {
			defer close(done)
			for range 100 {
				l.c.mu.Lock()
				for _, s := range small {
					if *l.credit[s.id] >= 2000 {
						*l.credit[s.id] -= 2000
						l.send(s, 2000)
					}
				}
				l.c.mu.Unlock()
				time.Sleep(50 * time.Millisecond)
				for _, s := range small {
					l.c.mu.Lock()
					waits := s.bytes
					l.c.mu.Unlock()
					if waits > 0 {
						s.readPacket(muxTCPFrame)
					}
				}
			}
		}()
		with := l.download(5*time.Second, true, 0, large)
		<-done
		t.Logf("%.1f MB/s alone, %.1f MB/s with 20 small streams", alone/1e6, with/1e6)
		if with < .9*alone {
			t.Error("too slow")
		}
	})
}

// A lost carrier takes its question along, and the next one may take another way.
func TestMuxCreditStartsOver(t *testing.T) {
	var tuner creditTuner
	var f creditFlow
	now := time.Now()
	tuner.join()
	for range 5 {
		ask := tuner.arrive(now, 1000, &f)
		now = now.Add(50 * time.Millisecond)
		tuner.answer(now, ask)
	}
	if tuner.way != 50*time.Millisecond {
		t.Fatalf("a round trip of %v", tuner.way)
	}
	tuner.join()
	lost := tuner.arrive(now, 1000, &f)
	tuner.leave()
	ask := tuner.arrive(now, 1000, &f)
	if lost == 0 || ask == 0 || ask == lost || tuner.way == 0 {
		t.Fatalf("the question %d after %d, and a round trip of %v", ask, lost, tuner.way)
	}
	tuner.leave()
	tuner.answer(now.Add(time.Second), ask)
	if f = (creditFlow{}); tuner.way != 0 || tuner.window(now, &f) != muxCredit {
		t.Errorf("a round trip of %v and a window of %d without a carrier", tuner.way, tuner.window(now, &f))
	}
}

// Credit costs memory, so it goes to streams that use it.
func TestMuxCreditIsBounded(t *testing.T) {
	inCreditLab(t, true, 130*time.Millisecond, 400e6, func(l *creditLab) {
		silent := l.stream()
		l.download(2*time.Second, false, 0, silent)
		if creditWindow(silent) != muxCredit || silent.bytes > muxCredit {
			t.Errorf("a stream without a reader has a window of %d and stores %d bytes", creditWindow(silent), silent.bytes)
		}
		all := []*muxStream{silent}
		var first, last float64
		for range 12 {
			s := l.stream()
			last = l.download(4*time.Second, true, 0, s)
			first = max(first, last)
			all = append(all, s)
			if l.c.spent > muxSpare || s.recv+s.bytes > muxCreditMost {
				t.Fatalf("window %d, all %d", s.recv+s.bytes, l.c.spent)
			}
		}
		t.Logf("%.1f MB/s, and %.1f MB/s after 11 others that rest", first/1e6, last/1e6)
		if last < 2e6 {
			t.Errorf("the last stream gets %.1f MB/s", last/1e6)
		}
		l.c.mu.Lock()
		for _, s := range all {
			s.retireLocked(errMuxReset, false)
		}
		if l.c.spent != 0 || l.c.buffered != 0 {
			t.Errorf("%d bytes of credit and %d of data left", l.c.spent, l.c.buffered)
		}
		l.c.mu.Unlock()
	})
	// The site is slow, not the way to the phone.
	inCreditLab(t, true, 30*time.Millisecond, 200e6, func(l *creditLab) {
		if s := l.stream(); l.download(20*time.Second, true, 500e3, s) < 450e3 || creditWindow(s) > 2*muxCredit {
			t.Errorf("a slow stream has a window of %d", creditWindow(s))
		}
	})
}
