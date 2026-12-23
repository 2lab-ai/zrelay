//go:build go1.25

package main

import (
	"bufio"
	"cmp"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

// cellPhone answers one carrier like the phone does, and sends what it gets
// over a mobile network. That network has one queue for everything: a TCP
// upload fills it as far as its window goes, and whoever comes later waits.
type cellPhone struct {
	t       *testing.T
	mu      sync.Mutex
	rate    float64                             // bytes per second
	base    time.Duration                       // round trip without a queue
	near    time.Duration                       // of somebody on the way who opens connections, if any
	room    int                                 // bytes that fit in the queue, TCP leaves some of it free
	window  int                                 // bytes of one TCP upload in the queue
	memory  int                                 // bytes of one TCP upload that the phone takes
	deaf    bool                                // no answer to DNS queries
	pause   func() (every, lasts time.Duration) // the radio stops now and then
	queue   []cellData
	waiting int // bytes in the queue
	tcp     map[cellStream]*cellUpload
	ports   map[cellStream]uint16
	sent    map[uint16]int // bytes that left, per destination port
	lost    map[uint16]int
	opened  map[uint16]int
	change  chan struct{}
}

type cellStream struct {
	c  *cellCarrier
	id uint32
}

type cellCarrier struct {
	mu   sync.Mutex
	conn net.Conn
}

type cellUpload struct {
	stored, queued, owed int
	asked                []byte // for the DNS server, not yet complete
}

type cellData struct {
	s    cellStream
	n    int
	echo bool
	body []byte
}

func (c *cellCarrier) frame(typ byte, id uint32, body []byte) {
	b := append(binary.BigEndian.AppendUint32([]byte{typ}, id), byte(len(body)>>8), byte(len(body)))
	c.mu.Lock()
	defer c.mu.Unlock()
	c.conn.Write(append(b, body...))
}

func newCellPhone(t *testing.T, rate float64) *cellPhone {
	return &cellPhone{t: t, rate: rate, base: 30 * time.Millisecond, room: int(rate / 2), window: 512 << 10, memory: 2 << 20,
		tcp: map[cellStream]*cellUpload{}, ports: map[cellStream]uint16{}, sent: map[uint16]int{}, lost: map[uint16]int{}, opened: map[uint16]int{}, change: make(chan struct{}, 1)}
}

func (p *cellPhone) wake() {
	select {
	case p.change <- struct{}{}:
	default:
	}
}

func (p *cellPhone) serve(conn net.Conn) {
	c := &cellCarrier{conn: conn}
	var h [muxHeader]byte
	for {
		if _, err := io.ReadFull(conn, h[:]); err != nil {
			return
		}
		b := make([]byte, binary.BigEndian.Uint16(h[5:]))
		if _, err := io.ReadFull(conn, b); err != nil {
			return
		}
		s := cellStream{c, binary.BigEndian.Uint32(h[1:])}
		p.mu.Lock()
		switch h[0] {
		case muxOpenTCP:
			// Phones send the first packet of a connection ahead of the line.
			p.tcp[s] = &cellUpload{}
			p.ports[s] = binary.BigEndian.Uint16(b[4:])
			p.opened[p.ports[s]]++
			time.AfterFunc(cmp.Or(p.near, p.base), func() { c.frame(muxReady, s.id, nil) })
			p.mu.Unlock()
			continue
		case muxOpenUDP, muxOpenUDPSource:
			p.ports[s] = binary.BigEndian.Uint16(b[4:])
			p.opened[p.ports[s]]++
			p.mu.Unlock()
			c.frame(muxReady, s.id, nil)
			continue
		case muxReset:
			delete(p.tcp, s)
			delete(p.ports, s)
		case muxData:
			if up := p.tcp[s]; up != nil && p.ports[s] == 53 {
				up.owed += len(b)
				p.creditLocked(s, up)
				up.asked = append(up.asked, b...)
				p.queue = append(p.queue, cellData{s, len(b), true, p.dnsLocked(up)})
				p.waiting += len(b)
			} else if up != nil {
				up.stored += len(b)
				up.owed += len(b)
				p.creditLocked(s, up)
			} else if port, ok := p.ports[s]; ok {
				if p.waiting+len(b) > p.room {
					p.lost[port] += len(b)
				} else {
					p.queue = append(p.queue, cellData{s, len(b), true, b[:min(len(b), 64)]})
					p.waiting += len(b)
				}
			}
		}
		p.mu.Unlock()
		p.wake()
	}
}

// dnsLocked answers the complete questions like a DNS server does over TCP. It
// knows the start of authority of the root, and nothing else.
func (p *cellPhone) dnsLocked(up *cellUpload) (reply []byte) {
	for len(up.asked) >= 2 {
		n := 2 + int(binary.BigEndian.Uint16(up.asked))
		if len(up.asked) < n {
			break
		}
		q := up.asked[2:n]
		up.asked = up.asked[n:]
		if want := "\x01\x00\x00\x01\x00\x00\x00\x00\x00\x00\x00\x00\x06\x00\x01"; len(q) < 2 || string(q[2:]) != want {
			p.t.Errorf("not a question for the DNS root: %x", q)
			return nil
		}
		answer := append([]byte{q[0], q[1], 0x81, 0x80}, make([]byte, 88)...)
		reply = append(binary.BigEndian.AppendUint16(reply, uint16(len(answer))), answer...)
	}
	return reply
}

// The phone gives credit back as soon as its own memory takes the data.
func (p *cellPhone) creditLocked(s cellStream, up *cellUpload) {
	if up.owed > 0 && up.stored <= p.memory {
		credit := binary.BigEndian.AppendUint32(nil, uint32(up.owed))
		up.owed = 0
		go s.c.frame(muxWindow, s.id, credit)
	}
}

// send moves the queue to the mobile network until the test ends.
func (p *cellPhone) send(ctx context.Context) {
	var stop time.Time
	for ctx.Err() == nil {
		p.mu.Lock()
		if p.pause != nil {
			every, lasts := p.pause()
			if now := time.Now(); stop.IsZero() {
				stop = now.Add(every)
			} else if now.After(stop) {
				p.mu.Unlock()
				time.Sleep(lasts)
				p.mu.Lock()
				stop = time.Now().Add(every)
			}
		}
		for s, up := range p.tcp {
			for up.stored > up.queued && up.queued < p.window && p.waiting < p.room*4/5 {
				n := min(1400, up.stored-up.queued)
				up.queued += n
				p.waiting += n
				p.queue = append(p.queue, cellData{s: s, n: n})
			}
		}
		if len(p.queue) == 0 {
			p.mu.Unlock()
			select {
			case <-p.change:
			case <-ctx.Done():
			}
			continue
		}
		d := p.queue[0]
		p.queue = p.queue[1:]
		took := time.Duration(float64(d.n) / p.rate * float64(time.Second))
		p.mu.Unlock()
		time.Sleep(took)
		p.mu.Lock()
		p.waiting -= d.n
		port := p.ports[d.s]
		p.sent[port] += d.n
		if up := p.tcp[d.s]; up != nil && !d.echo {
			up.stored -= d.n
			up.queued -= d.n
			p.creditLocked(d.s, up)
		}
		wait := p.base
		silent := port == 53 && p.deaf
		p.mu.Unlock()
		if len(d.body) > 0 && !silent {
			time.AfterFunc(wait, func() { d.s.c.frame(muxData, d.s.id, d.body) })
		}
	}
}

func (p *cellPhone) with(f func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	f()
}

// cellLab is a laptop on such a phone.
type cellLab struct {
	*testing.T
	ctx    context.Context
	client *muxClient
	phone  *cellPhone
}

func inCell(t *testing.T, rate float64, test func(l *cellLab)) {
	synctest.Test(t, func(t *testing.T) {
		ctx, stop := context.WithCancel(context.Background())
		p := newCellPhone(t, rate)
		m := newMuxClient(ctx, relay{udpSource: true}, muxMaxFlows)
		m.steady = true
		for i := range m.lanes {
			conn, peer := net.Pipe()
			c := &muxCarrier{client: m, udpSource: true, conn: conn, stopHook: func() bool { return true },
				streams: make(map[uint32]*muxStream), wake: make(chan struct{}, 1), done: make(chan struct{})}
			m.lanes[i].carrier = c
			go p.serve(peer)
			go c.writeLoop()
			go c.readLoop(bufio.NewReader(conn))
		}
		go p.send(ctx)
		test(&cellLab{t, ctx, m, p})
		stop()
		m.Close()
		time.Sleep(time.Minute) // Everything that still sleeps ends here.
	})
}

// upload sends on one TCP connection as fast as it is allowed to.
func (l *cellLab) upload(port int) *muxStream {
	l.Helper()
	s, err := l.client.openTCP(l.ctx, fmt.Sprintf("192.0.2.1:%d", port))
	if err != nil {
		l.Fatal(err)
	}
	go func() {
		b := make([]byte, 64<<10)
		for {
			if _, err := s.Write(b); err != nil {
				return
			}
		}
	}()
	return s
}

// tunnel is a VPN with a TCP upload inside: one UDP flow that speeds up until
// it loses something, then slows down.
func (l *cellLab) tunnel(port int) (trips func() []time.Duration) {
	l.Helper()
	s, err := l.client.openUDPFrom(l.ctx, fmt.Sprintf("192.0.2.2:%d", port), 41641)
	if err != nil {
		l.Fatal(err)
	}
	var mu sync.Mutex
	window, flying, next, seen := 10.0, 0, uint32(0), uint32(0)
	left, all := map[uint32]time.Time{}, []time.Duration{}
	slowed := time.Now()
	more := make(chan struct{}, 1)
	go func() {
		for {
			b, err := s.readPacket(maxDatagram)
			if err != nil {
				return
			}
			n := binary.BigEndian.Uint32(b)
			mu.Lock()
			all = append(all, time.Since(left[n]))
			if missing := int(int32(n - seen)); missing > 0 && time.Since(slowed) > 100*time.Millisecond {
				window, slowed = max(window*0.7, 4), time.Now()
			}
			flying = max(flying-1-max(int(int32(n-seen)), 0), 0)
			seen = max(seen, n+1)
			window += 1 / window
			mu.Unlock()
			select {
			case more <- struct{}{}:
			default:
			}
		}
	}()
	go func() {
		for l.ctx.Err() == nil {
			mu.Lock()
			open := flying < int(window)
			if open {
				flying++
				left[next] = time.Now()
			}
			mu.Unlock()
			if !open {
				select {
				case <-more:
				case <-time.After(time.Second):
					mu.Lock()
					flying, window = 0, 4
					mu.Unlock()
				case <-l.ctx.Done():
				}
				continue
			}
			if _, err := s.Write(append(binary.BigEndian.AppendUint32(nil, next), make([]byte, 1296)...)); err != nil {
				return
			}
			next++
		}
	}()
	return func() []time.Duration {
		mu.Lock()
		defer mu.Unlock()
		some := all
		all = nil
		slices.Sort(some)
		return some
	}
}

// replies measures round trips of small datagrams on a flow of their own. It
// sends every 50 ms, also while an answer is late.
func (l *cellLab) replies(lasts time.Duration) []time.Duration {
	l.Helper()
	s, err := l.client.openUDPFrom(l.ctx, "192.0.2.3:3478", 50000)
	if err != nil {
		l.Fatal(err)
	}
	const gap = 50 * time.Millisecond
	all := make([]time.Duration, int(lasts/gap))
	started := time.Now()
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			b, err := s.readPacket(maxDatagram)
			if err != nil {
				return
			}
			i := binary.BigEndian.Uint32(b)
			all[i] = time.Since(started.Add(time.Duration(i) * gap))
		}
	}()
	for i := range all {
		if _, err := s.Write(datagram(i, 40)); err != nil {
			l.Fatal(err)
		}
		time.Sleep(gap)
	}
	time.Sleep(3 * time.Second)
	s.Close()
	<-done
	for i := range all {
		if all[i] == 0 {
			all[i] = 3 * time.Second // lost
		}
	}
	slices.Sort(all)
	return all
}

func middle(all []time.Duration) time.Duration { return all[len(all)/2] }
func most(all []time.Duration) time.Duration   { return all[len(all)*9/10] }

// moved returns how much of the network one destination got while f ran.
func (l *cellLab) moved(port uint16, f func()) (share float64) {
	var before int
	started := time.Now()
	l.phone.with(func() { before = l.phone.sent[port] })
	f()
	l.phone.with(func() { share = float64(l.phone.sent[port]-before) / time.Since(started).Seconds() / l.phone.rate })
	return share
}

// check compares what a small flow of its own and the uploads get.
func (l *cellLab) check(what string, port uint16, lasts, half, tenth time.Duration, least float64) {
	l.Helper()
	var all []time.Duration
	share := l.moved(port, func() { all = l.replies(lasts) })
	l.Logf("%s: round trip %v, 90%% within %v, upload uses %.0f%%", what, middle(all).Round(time.Millisecond), most(all).Round(time.Millisecond), 100*share)
	if middle(all) > half || most(all) > tenth {
		l.Errorf("%s: a small flow takes %v, 90%% within %v", what, middle(all), most(all))
	}
	if share < least {
		l.Errorf("%s: the upload gets only %.0f%% of the network", what, 100*share)
	}
}

const mbit = 1e6 / 8

// Uploads that fill the mobile network must not hold up anything else, and
// must still get almost all of it.
func TestUploadLeavesRoomForOthers(t *testing.T) {
	for speed, some := range map[float64][]int{4: {1, 4, 8}, 20: {1, 4, 8}, 60: {1, 4, 8}} {
		for _, uploads := range some {
			t.Run(fmt.Sprintf("%.0f Mbit/s, %d uploads", speed, uploads), func(t *testing.T) {
				inCell(t, speed*mbit, func(l *cellLab) {
					for range uploads {
						l.upload(443)
					}
					time.Sleep(10 * time.Second)
					l.check("steady", 443, 20*time.Second, 90*time.Millisecond, 160*time.Millisecond, .85)
				})
			})
		}
	}
}

// The uploads run already when the watch begins, and the line on the phone is
// long, up to several seconds. That length must not pass for the normal round
// trip, nor for a server that does not answer. The questions must not fall in
// step with the pieces of the uploads either.
func TestUploadRunsAlready(t *testing.T) {
	for speed, room := range map[float64]int{1.5: 1 << 20, 20: 1 << 20} {
		for _, uploads := range []int{1, 12} {
			inCell(t, speed*mbit, func(l *cellLab) {
				l.phone.room = room
				u := &l.client.upload
				u.mu.Lock()
				u.blind = time.Now().Add(10 * time.Second)
				u.mu.Unlock()
				l.phone.memory = 256 << 10
				for range uploads {
					l.upload(443)
				}
				time.Sleep(50 * time.Second)
				l.check(fmt.Sprintf("%.1f Mbit/s, %d uploads", speed, uploads), 443, 30*time.Second, 200*time.Millisecond, 300*time.Millisecond, .85)
			})
		}
	}
}

// The network gets slower and faster, for example when the phone moves. Some
// phones store megabytes of every upload, which have to leave first.
func TestUploadFollowsTheNetwork(t *testing.T) {
	for memory, tenth := range map[int]time.Duration{128 << 10: 350 * time.Millisecond, 2 << 20: 400 * time.Millisecond} {
		inCell(t, 20*mbit, func(l *cellLab) {
			l.phone.memory = memory
			for range 4 {
				l.upload(443)
			}
			time.Sleep(10 * time.Second)
			for _, speed := range []float64{6, 40, 4, 20} {
				l.phone.with(func() { l.phone.rate, l.phone.room = speed*mbit, int(speed*mbit/2) })
				time.Sleep(10*time.Second + time.Duration(float64(4*memory)/speed/mbit*1.5*float64(time.Second)))
				l.check(fmt.Sprintf("%d KB stored, %.0f Mbit/s", memory>>10, speed), 443, 15*time.Second, 100*time.Millisecond, tenth, .7)
			}
		})
	}
}

// A radio that stops for a moment now and then makes single answers late. That
// must not end in a crawl, and the data that piled up must not stay.
func TestUploadOnAnUnsteadyRadio(t *testing.T) {
	var all []time.Duration
	var share float64
	const runs = 6
	for seed := range uint64(runs) {
		inCell(t, 20*mbit, func(l *cellLab) {
			r := rand.New(rand.NewPCG(seed, 0))
			l.phone.with(func() {
				l.phone.pause = func() (every, lasts time.Duration) {
					return time.Duration(r.ExpFloat64() * float64(800*time.Millisecond)), time.Duration(50+r.IntN(300)) * time.Millisecond
				}
			})
			for range 3 {
				l.upload(443)
			}
			time.Sleep(10 * time.Second)
			share += l.moved(443, func() { all = append(all, l.replies(40*time.Second)...) }) / runs
		})
	}
	slices.Sort(all)
	t.Logf("round trip %v, 90%% within %v, upload uses %.0f%%", middle(all), most(all), 100*share)
	if middle(all) > 120*time.Millisecond || most(all) > 450*time.Millisecond || share < .5 {
		t.Errorf("a small flow takes %v, 90%% within %v, and the upload gets %.0f%% of the network", middle(all), most(all), 100*share)
	}
}

// Everything inside a VPN is one flow. An app in there cannot pass the upload
// next to it, so the whole flow must not wait for long.
func TestUploadInsideVPN(t *testing.T) {
	for _, uploads := range []int{0, 3} {
		inCell(t, 20*mbit, func(l *cellLab) {
			trips := l.tunnel(41641)
			for range uploads {
				l.upload(443)
			}
			time.Sleep(10 * time.Second)
			trips()
			l.check("beside the VPN", 41641, 20*time.Second, 90*time.Millisecond, 150*time.Millisecond, .8/float64(1+uploads))
			if all := trips(); middle(all) > 110*time.Millisecond || most(all) > 170*time.Millisecond {
				t.Errorf("inside the VPN %v, 90%% within %v", middle(all), most(all))
			} else {
				t.Logf("inside the VPN %v, 90%% within %v", middle(all), most(all))
			}
		})
	}
}

// Apps that upload a little every few seconds fill the network as well, but
// every upload is over before a line gets noticed.
func TestUploadInShortBursts(t *testing.T) {
	inCell(t, 20*mbit, func(l *cellLab) {
		for range 3 {
			s, err := l.client.openTCP(l.ctx, "192.0.2.1:443")
			if err != nil {
				t.Fatal(err)
			}
			go func() {
				for l.ctx.Err() == nil {
					s.Write(make([]byte, 2<<20))
					time.Sleep(2 * time.Second)
				}
			}()
		}
		time.Sleep(20 * time.Second)
		l.check("bursts", 443, 30*time.Second, 60*time.Millisecond, 150*time.Millisecond, .5)
	})
}

// Round trips get longer for a reason that has nothing to do with this laptop.
// Sending less does not help then, so it must not go on.
func TestUploadIsNotTheReason(t *testing.T) {
	for _, uploads := range []int{1, 8} {
		inCell(t, 20*mbit, func(l *cellLab) {
			for range uploads {
				l.upload(443)
			}
			time.Sleep(20 * time.Second)
			l.phone.with(func() { l.phone.base = 250 * time.Millisecond })
			time.Sleep(50 * time.Second)
			l.check(fmt.Sprintf("far away, %d uploads", uploads), 443, 20*time.Second, 320*time.Millisecond, 400*time.Millisecond, .8)
		})
	}
}

// Some mobile networks open every TCP connection themselves, much faster than
// the server answers. The rest of the round trip is not a line then.
func TestUploadThroughANearbyProxy(t *testing.T) {
	for base, lasts := range map[time.Duration]time.Duration{20: 2, 50: 2, 80: 2, 150: 12} {
		inCell(t, 20*mbit, func(l *cellLab) {
			l.phone.base, l.phone.near = base*time.Millisecond, 5*time.Millisecond
			for range 3 {
				l.upload(443)
			}
			time.Sleep(45 * time.Second)
			if share := l.moved(443, func() { time.Sleep(lasts * time.Minute) }); share < .8 {
				t.Errorf("%d ms: the upload gets only %.0f%% of the network", base, 100*share)
			} else {
				t.Logf("%d ms: upload uses %.0f%%", base, 100*share)
			}
		})
	}
}

// The phone uploads something of its own, for example photos, and does not hold
// back. The laptop cannot make that line shorter, so it must not give way to it
// for good.
func TestUploadNextToThePhone(t *testing.T) {
	inCell(t, 20*mbit, func(l *cellLab) {
		for range 3 {
			l.upload(443)
		}
		time.Sleep(20 * time.Second)
		own := cellStream{id: 1}
		l.phone.with(func() {
			l.phone.tcp[own] = &cellUpload{stored: 1 << 40}
			l.phone.ports[own] = 1
		})
		var all, least float64 = 0, 1
		for range 10 {
			share := l.moved(443, func() { time.Sleep(time.Minute) })
			all, least = all+share/10, min(least, share)
		}
		t.Logf("next to an upload of the phone: %.0f%% of the network, at least %.0f%% in a minute", 100*all, 100*least)
		if all < .25 || least < .08 {
			t.Errorf("the upload gets %.0f%% of the network, and only %.0f%% in one minute", 100*all, 100*least)
		}
	})
}

// The server answers questions fast and opens connections slowly. The slow time
// must not pass for the normal round trip.
func TestUploadToASlowOpener(t *testing.T) {
	inCell(t, 20*mbit, func(l *cellLab) {
		l.phone.near = 500 * time.Millisecond
		for range 4 {
			l.upload(443)
		}
		time.Sleep(15 * time.Second)
		l.check("slow opener", 443, 2*time.Minute, 90*time.Millisecond, 160*time.Millisecond, .85)
	})
}

// The radio is gone for a few seconds, as in an elevator. That must not start a
// row of new connections for the questions, and the speed comes back soon.
func TestUploadAfterABreak(t *testing.T) {
	for _, base := range []time.Duration{30 * time.Millisecond, 250 * time.Millisecond} {
		inCell(t, 20*mbit, func(l *cellLab) {
			l.phone.base = base
			for range 3 {
				l.upload(443)
			}
			time.Sleep(20 * time.Second)
			breaks := 0
			l.phone.with(func() {
				l.phone.pause = func() (every, lasts time.Duration) {
					if breaks++; breaks > 2 {
						return time.Hour, 0
					}
					return 0, 3500 * time.Millisecond
				}
			})
			time.Sleep(9 * time.Second)
			l.check("after a break", 443, 20*time.Second, base+90*time.Millisecond, base+300*time.Millisecond, .8)
			l.phone.with(func() {
				if n := l.phone.opened[53]; n > 2 {
					t.Errorf("%d connections for the questions", n)
				}
			})
		})
	}
}

// DNS servers end a connection whenever they like.
func TestUploadServerHangsUp(t *testing.T) {
	inCell(t, 20*mbit, func(l *cellLab) {
		for range 3 {
			l.upload(443)
		}
		go func() {
			for l.ctx.Err() == nil {
				time.Sleep(5 * time.Second)
				l.phone.with(func() {
					for s, port := range l.phone.ports {
						if port == 53 {
							delete(l.phone.ports, s)
							delete(l.phone.tcp, s)
							go s.c.frame(muxReset, s.id, nil)
						}
					}
				})
			}
		}()
		time.Sleep(10 * time.Second)
		l.check("hangs up", 443, 30*time.Second, 80*time.Millisecond, 150*time.Millisecond, .85)
		l.phone.with(func() {
			if n := l.phone.opened[53]; n > 12 {
				t.Errorf("%d connections for the questions", n)
			}
		})
	})
}

// Without an answer from the server there is nothing to go by, and an upload
// must not stay slow for it. A look now and then costs little.
func TestUploadWithoutAnswers(t *testing.T) {
	inCell(t, 20*mbit, func(l *cellLab) {
		l.phone.with(func() { l.phone.deaf = true })
		l.upload(443)
		time.Sleep(15 * time.Second)
		var before, after int
		l.phone.with(func() { before = l.phone.sent[53] })
		if share := l.moved(443, func() { time.Sleep(4 * time.Minute) }); share < .9 {
			t.Errorf("the upload gets only %.0f%% of the network", 100*share)
		}
		l.phone.with(func() { after = l.phone.sent[53] })
		if before == 0 || after-before > 4*before {
			t.Errorf("%d bytes of questions at first and %d later", before, after-before)
		}
	})
}

// On a slow network the uploads wait long on the laptop. The questions must not
// wait with them, or the laptop would take its own line for the one on the
// phone and slow down more and more.
func TestUploadOnASlowNetwork(t *testing.T) {
	for _, speed := range []float64{1.5, 3} {
		for _, uploads := range []int{1, 12, 40} {
			inCell(t, speed*mbit, func(l *cellLab) {
				l.phone.memory = 128 << 10
				for range uploads {
					l.upload(443)
				}
				time.Sleep(40 * time.Second)
				l.check(fmt.Sprintf("%.1f Mbit/s, %d uploads", speed, uploads), 443, time.Minute, 200*time.Millisecond, 330*time.Millisecond, .85)
			})
		}
	}
}

// The server stops to answer in the middle of an upload.
func TestUploadLosesTheServer(t *testing.T) {
	inCell(t, 20*mbit, func(l *cellLab) {
		l.upload(443)
		time.Sleep(10 * time.Second)
		l.phone.with(func() { l.phone.deaf = true })
		time.Sleep(30 * time.Second)
		if share := l.moved(443, func() { time.Sleep(time.Minute) }); share < .85 {
			t.Errorf("the upload gets only %.0f%% of the network", 100*share)
		}
	})
}

// A satellite needs most of a second for every round trip.
func TestUploadOverALongWay(t *testing.T) {
	inCell(t, 40*mbit, func(l *cellLab) {
		l.phone.base = 900 * time.Millisecond
		for range 4 {
			l.upload(443)
		}
		time.Sleep(30 * time.Second)
		l.check("satellite", 443, 20*time.Second, 1000*time.Millisecond, 1300*time.Millisecond, .7)
	})
}

// Nothing extra is sent for a laptop that uploads little.
func TestUploadIsNotWatchedWithoutNeed(t *testing.T) {
	inCell(t, 20*mbit, func(l *cellLab) {
		for range 200 {
			s, err := l.client.openTCP(l.ctx, "192.0.2.1:443")
			if err != nil {
				t.Fatal(err)
			}
			s.Write(make([]byte, 5000))
			time.Sleep(100 * time.Millisecond)
			s.Close()
		}
		l.phone.with(func() {
			if n := l.phone.sent[53]; n != 0 {
				t.Errorf("%d bytes of questions", n)
			}
		})
		s := l.upload(443)
		time.Sleep(5 * time.Second)
		s.Close()
		time.Sleep(uploadRest + 2*time.Second)
		var before, after int
		l.phone.with(func() { before = l.phone.sent[53] })
		time.Sleep(time.Minute)
		l.phone.with(func() { after = l.phone.sent[53] })
		if before == 0 || after != before {
			t.Errorf("%d bytes of questions during the upload, %d after it", before, after-before)
		}
	})
}
