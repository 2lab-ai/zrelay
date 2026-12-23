package main

import (
	"context"
	"encoding/binary"
	"io"
	"math/rand/v2"
	"sync"
	"time"
)

// A phone takes data over Wi-Fi faster than the mobile network carries it away.
// The rest waits in the phone in one line, and everything that any app sends
// later waits behind it. uploadPace keeps the laptop just below the speed of
// the mobile network. The line is then here, where new and small flows pass it.
//
// Nothing reports that speed, and it changes all the time. Small questions to
// a server measure the line instead. They have to be ordinary data: phones send
// an ICMP Echo and the first packet of a TCP connection ahead of the line. The
// time to open the connection for the questions is therefore the round trip
// without a line, even if there is one.
type uploadPace struct {
	mu   sync.Mutex
	rate float64   // bytes per second, zero for no limit
	free time.Time // what was sent so far has left the phone, at that rate
	held bool      // data had to wait since the last look
	sent [uploadSlots]struct {
		slot int64
		n    int
	}

	watching bool
	begun    time.Time     // start of this watch
	busy     time.Time     // the last time that the upload was large enough for a line
	blind    time.Time     // no watch before this, because the server did not answer
	silent   time.Duration // length of that pause
	heard    time.Time     // the last answer, zero before the first one in this watch
	asked    [uploadAsked]uploadQuestion
	low      [6]time.Duration // shortest answer in each of the last periods
	period   int64
	open     time.Duration // to open the last connection for the questions, zero before the first one in this watch
	nearby   time.Time     // until then somebody nearer than the server may open connections
	near     time.Duration // length of that time

	ramp   bool      // no line has formed yet, so look for the speed in large steps
	good   float64   // highest speed that formed no line
	line   bool      // there is a line on the phone
	since  time.Time // start or end of the line
	cut    time.Time // the last time that the speed went down
	settle time.Time // it shows its effect after this
	grown  time.Time // the last small step up
}

type uploadQuestion struct {
	at   time.Time
	took time.Duration // zero without an answer
}

const (
	uploadTick      = 100 * time.Millisecond // between two questions at least
	uploadSlots     = 10                     // one second
	uploadAsked     = 30
	uploadPeriod    = 10 * time.Second
	uploadBusy      = 64 << 10              // bytes in one second. Less than this forms no line.
	uploadFirst     = 1 << 20               // bytes per second
	uploadLeast     = 80 << 10              // more than uploadBusy, so that an upload at this speed is watched
	uploadLong      = 60 * time.Millisecond // a line of this length is too long
	uploadShort     = 30 * time.Millisecond // up to this length there is room for more
	uploadSlack     = 5 * time.Millisecond  // a timer may be this late
	uploadDebt      = time.Second           // sent ahead of the line
	uploadSettle    = 1500 * time.Millisecond
	uploadGiveUp    = 30 * time.Second
	uploadNearby    = 5 * time.Minute
	uploadNearMost  = time.Hour
	uploadRenew     = 45 * time.Second // less than the periods of low together
	uploadQuiet     = 3 * time.Second  // without a connection for the questions
	uploadDead      = 10 * time.Second // without an answer
	uploadRest      = 5 * time.Second  // with less than uploadBusy
	uploadOld       = time.Minute      // what is known about the speed
	uploadBlind     = time.Minute
	uploadBlindMost = 16 * time.Minute
	uploadAge       = 60 * time.Millisecond // of a datagram in the line on the laptop
)

// reserve books n bytes from the line and returns when they may leave.
func (u *uploadPace) reserve(now time.Time, n int) time.Time {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.rate == 0 {
		return now
	}
	at := u.bookLocked(now, n)
	if at.After(now) {
		u.held = true
	}
	return at
}

// book counts n bytes that did not wait, or gives n unused bytes back.
func (u *uploadPace) book(now time.Time, n int) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.rate != 0 {
		u.bookLocked(now, n)
		// A burst of new flows must not stop the others for long.
		if most := now.Add(uploadDebt); u.free.After(most) {
			u.free = most
		}
	}
}

func (u *uploadPace) bookLocked(now time.Time, n int) time.Time {
	at := u.free
	if early := now.Add(-uploadSlack); at.Before(early) {
		at = early
	}
	u.free = at.Add(time.Duration(float64(n) / u.rate * float64(time.Second)))
	return at
}

// clear reports that all that was sent so far had time to leave.
func (u *uploadPace) clear(now time.Time) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.rate == 0 || !u.free.After(now)
}

// age is how long a datagram may wait on the laptop. An app inside a VPN sees
// that time in every round trip, because its data cannot pass the rest.
func (u *uploadPace) age() time.Duration {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.rate == 0 || !u.watching {
		return muxDatagramAge
	}
	return uploadAge
}

// left counts what the laptop sent. It reports true if somebody should start to
// watch the line.
func (u *uploadPace) left(now time.Time, n int) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	slot := now.UnixNano() / int64(uploadTick)
	s := &u.sent[uint64(slot)%uploadSlots]
	if s.slot != slot {
		s.slot, s.n = slot, 0
	}
	s.n += n
	if u.watching || now.Before(u.blind) || u.speedLocked(now) < uploadBusy {
		return false
	}
	if u.rate == 0 || now.Sub(u.busy) > uploadOld {
		u.ramp = true
		u.rate = max(u.rate, uploadFirst)
		u.good = u.rate
	}
	u.watching, u.heard, u.begun, u.busy = true, time.Time{}, now, now
	u.line, u.held, u.since, u.open = false, false, now, 0
	u.asked = [uploadAsked]uploadQuestion{}
	return true
}

// speedLocked is what left in the last second.
func (u *uploadPace) speedLocked(now time.Time) (sum float64) {
	slot := now.UnixNano() / int64(uploadTick)
	for _, s := range u.sent {
		if slot-s.slot < uploadSlots {
			sum += float64(s.n)
		}
	}
	return sum
}

func (u *uploadPace) ask(now time.Time) {
	u.mu.Lock()
	defer u.mu.Unlock()
	copy(u.asked[:], u.asked[1:])
	u.asked[len(u.asked)-1] = uploadQuestion{at: now}
}

func (u *uploadPace) answer(asked, now time.Time) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.heard, u.silent = now, 0
	took := max(now.Sub(asked), 1)
	for i := range u.asked {
		if u.asked[i].at.Equal(asked) {
			u.asked[i].took = took
		}
	}
	u.normalLocked(now, took)
}

// opened takes the time to open the connection for the questions.
func (u *uploadPace) opened(took time.Duration) {
	u.mu.Lock()
	defer u.mu.Unlock()
	// Nobody answers what was asked on the last connection. It must not look
	// like a line.
	u.asked = [uploadAsked]uploadQuestion{}
	u.open = took
}

// normalLocked remembers the shortest answers.
func (u *uploadPace) normalLocked(now time.Time, took time.Duration) {
	period := now.UnixNano() / int64(uploadPeriod)
	for i := range min(period-u.period, int64(len(u.low))) {
		u.low[uint64(period-i)%uint64(len(u.low))] = 0
	}
	u.period = period
	if low := &u.low[uint64(period)%uint64(len(u.low))]; *low == 0 || took < *low {
		*low = took
	}
}

// baseLocked is the round trip without a line, zero before the first answer.
// A line that was there before the first question makes all answers late. The
// connection opened faster then, because phones send that packet first.
func (u *uploadPace) baseLocked(now time.Time) (base time.Duration) {
	for _, low := range u.low {
		if low != 0 && (base == 0 || low < base) {
			base = low
		}
	}
	if u.open != 0 && base-u.open >= uploadLong && now.After(u.nearby) {
		return u.open
	}
	return base
}

// waitLocked is the shortest time that one of the last n questions waited in
// line. One late answer is the radio. A line makes them all late. A question
// without an answer counts from the moment it is late.
func (u *uploadPace) waitLocked(now time.Time, n int) (wait time.Duration, known bool) {
	base := u.baseLocked(now)
	if base == 0 {
		return 0, false
	}
	wait = time.Hour
	for i := len(u.asked) - 1; i >= 0 && n > 0; i-- {
		q := u.asked[i]
		if q.at.IsZero() {
			return 0, false
		}
		took := q.took
		if took == 0 {
			if took = now.Sub(q.at); took < base+uploadLong {
				continue
			}
		}
		wait = min(wait, took-base)
		n--
	}
	return wait, n == 0
}

// toldLocked reports an answer to a question that was asked since then. Only
// that one can tell what a change did.
func (u *uploadPace) toldLocked(since time.Time) bool {
	for _, q := range u.asked {
		if q.took != 0 && !q.at.Before(since) {
			return true
		}
	}
	return false
}

// steer sets the speed. It returns false if there is nothing to watch.
func (u *uploadPace) steer(now time.Time) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	speed, held := u.speedLocked(now), u.held
	u.held = false
	switch {
	case held || speed >= uploadBusy:
		u.busy = now
	case now.Sub(u.busy) > uploadRest:
		u.watching = false
		return false
	}
	// Without answers there is nothing to go by. After a break in the network
	// the next watch starts at once, and a server that is gone does not matter.
	switch {
	case u.heard.IsZero() && (now.Sub(u.begun) > uploadDead || u.open == 0 && now.Sub(u.begun) > uploadQuiet):
		u.silent = min(max(2*u.silent, uploadBlind), uploadBlindMost)
		u.rate, u.watching, u.blind = 0, false, now.Add(u.silent)
		return false
	case !u.heard.IsZero() && now.Sub(u.heard) > uploadDead:
		u.rate, u.watching = 0, false
		return false
	}
	if wait, ok := u.waitLocked(now, 6); ok && wait >= uploadLong {
		switch {
		case !u.line:
			u.line, u.ramp, u.since = true, false, now
			u.good = max(min(u.good, speed), uploadLeast)
		case now.Before(u.settle) || u.heard.Before(u.cut):
			return true // Silence says nothing about the last cut.
		case now.Sub(u.since) > uploadGiveUp:
			// It does not get shorter, so it may not be the line of this laptop.
			// Take the longer round trip as normal. If the phone still gets rid of
			// old data, the round trip gets shorter after all.
			u.line, u.ramp, u.since, u.low = false, true, now, [6]time.Duration{}
			u.near = min(max(2*u.near, uploadNearby), uploadNearMost)
			u.nearby = now.Add(u.near)
			return true
		default:
			u.good = max(u.good*.7, uploadLeast)
		}
		// Let the line get empty, for a moment only.
		u.rate = max(u.good*.5, uploadLeast)
		u.cut, u.settle = now, now.Add(uploadSettle+u.baseLocked(now))
		return true
	}
	wait, ok := u.waitLocked(now, 3)
	switch {
	case !ok || wait >= uploadShort:
	case u.line:
		// After more than one cut the speed is a guess, so look for it again.
		u.ramp = now.Sub(u.since) > 2*uploadSettle
		u.line, u.since = false, now
		u.rate = u.good
		if now.After(u.nearby) {
			u.near = 0
		}
	case held && u.toldLocked(u.grown):
		u.good = max(u.good, speed)
		step := .15
		if !u.ramp {
			// Feel the way at first. Later the network may have become faster.
			step = .002 * min(1+now.Sub(u.since).Seconds(), 15)
		}
		u.rate, u.grown = min(u.rate*(1+step), 2*u.good), now
	}
	return true
}

// The DNS server that the tunnel sets anyway. The questions use TCP because
// mobile networks may drop some of the DNS queries over UDP.
const uploadServer = "1.1.1.1:53"

// uploadWatch asks one question after the other while an upload is running.
type uploadWatch struct {
	m      *muxClient
	stream *muxStream
	dialed time.Time
	mu     sync.Mutex
	asked  map[uint16]time.Time // without an answer
}

func (m *muxClient) watchUpload() {
	w := &uploadWatch{m: m, asked: map[uint16]time.Time{}}
	defer w.hangUp()
	for id := uint16(rand.Uint32()); m.upload.steer(m.now()); id++ {
		w.ask(id)
		// On a slow network a piece of an upload takes as long as this. In step
		// with the pieces every question would wait for one, and look like a line.
		select {
		case <-m.ctx.Done():
			return
		case <-time.After(uploadTick + rand.N(uploadTick/2)):
		}
	}
}

func (w *uploadWatch) hangUp() {
	if w.stream != nil {
		w.stream.Close()
		w.stream = nil
	}
}

// dial opens the connection for the questions, at most once a second. A new one
// now and then tells again how long the round trip is without a line.
func (w *uploadWatch) dial() bool {
	now := w.m.now()
	if now.Sub(w.dialed) < time.Second {
		return false
	}
	w.dialed = now
	ctx, cancel := context.WithTimeout(w.m.ctx, uploadQuiet)
	defer cancel()
	s, err := w.m.openTCP(ctx, uploadServer)
	if err != nil {
		return false
	}
	// Its time must show the line on the phone, not the one on the laptop.
	s.c.mu.Lock()
	s.ahead = true
	s.c.mu.Unlock()
	w.mu.Lock()
	clear(w.asked)
	w.mu.Unlock()
	w.m.upload.opened(w.m.now().Sub(now))
	w.stream = s
	go w.listen(s)
	return true
}

func (w *uploadWatch) ask(id uint16) {
	if w.m.now().Sub(w.dialed) > uploadRenew {
		w.hangUp()
	}
	if w.stream == nil && !w.dial() {
		return
	}
	now := w.m.now()
	w.mu.Lock()
	w.asked[id] = now
	w.mu.Unlock()
	w.m.upload.ask(now)
	// The start of authority of the DNS root is the shortest question there is.
	q := binary.BigEndian.AppendUint16([]byte{0, 17}, id)
	if _, err := w.stream.Write(append(q, 1, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 6, 0, 1)); err != nil {
		w.hangUp()
	}
}

func (w *uploadWatch) listen(s *muxStream) {
	var head [4]byte
	for {
		if _, err := io.ReadFull(s, head[:]); err != nil {
			return
		}
		rest := int64(binary.BigEndian.Uint16(head[:])) - 2
		if rest < 0 {
			return
		}
		if _, err := io.CopyN(io.Discard, s, rest); err != nil {
			return
		}
		id := binary.BigEndian.Uint16(head[2:])
		w.mu.Lock()
		at, ok := w.asked[id]
		delete(w.asked, id)
		w.mu.Unlock()
		if ok {
			w.m.upload.answer(at, w.m.now())
		}
	}
}
