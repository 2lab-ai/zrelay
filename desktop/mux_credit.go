package main

import (
	"encoding/binary"
	"slices"
	"sync"
	"time"
)

// A stream may have this much on the way before the laptop confirms it:
//
//	its speed x (2 x the round trip to the phone + creditLine)
//
// So it can double its speed with every round trip until something else limits
// it, and a Wi-Fi that falters does not. It also bounds the line in the Wi-Fi
// that everything else has to wait in.
//
// The round trip is the one without such a line. If an answer takes longer than
// the formula allows, a trial takes most of the credit away for a few answers. If
// they come sooner then and the data as fast as before, it was a line. If they do
// not come sooner, the way itself got longer.
const (
	creditLine  = 20 * time.Millisecond
	creditStep  = 40 * time.Millisecond  // the shortest measurement of a speed
	creditLong  = 200 * time.Millisecond // enough for a slow stream
	creditKeep  = 2 * time.Second        // the best speed counts for one to two of these
	creditRest  = 10 * time.Second       // a stream without data starts from muxCredit again
	creditLost  = 3 * time.Second        // without an answer from the phone
	creditAgain = time.Second            // between two trials
	creditSure  = 10 * time.Second       // the round trip needs a new proof
	creditLined = 30 * time.Second       // after a line, streams start with little credit
	creditShort = 4096                   // of a stream in a trial
)

// creditTuner is shared by all carriers to one phone.
type creditTuner struct {
	mu       sync.Mutex
	carriers int
	arrived  int64 // of all streams
	way      time.Duration
	sure     time.Time // the last proof of way
	tried    bool      // there was a trial

	ask   uint32
	asked time.Time // zero if no question is on its way
	trips [5]time.Duration
	have  int

	trial int // the number of its step, or zero
	steps int // of all trials
	since time.Time
	next  time.Time     // no trial before
	trip  time.Duration // before this step, and the bytes per second
	speed float64
	part  time.Duration // each stream may send that long
	from  time.Time     // this step has less credit since then
	begun int64         // arrived at that time
	count int           // of answers since then, or -1
	least time.Duration
	line  bool // proven in this trial
	lined time.Time
	lines int // voids all speeds from before
}

// creditFlow is the speed of one stream.
type creditFlow struct {
	since time.Time
	bytes int
	until time.Time // of best[0]
	best  [2]float64
	last  float64
	trial float64 // the last one before this step of the trial
	step  int
	lines int
}

func (t *creditTuner) checkLocked(f *creditFlow) {
	if f.lines != t.lines {
		f.lines, f.best = t.lines, [2]float64{}
		if f.step >= t.steps-1 {
			f.best[0] = f.trial
		} // It rested otherwise.
	}
	if t.trial > 0 && f.step != t.steps {
		f.step, f.trial = t.steps, f.last
	}
}

// arrive counts data of a stream. It returns a question for the phone, or zero.
func (t *creditTuner) arrive(now time.Time, n int, f *creditFlow) (ask uint32) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.arrived += int64(n)
	recent := t.trips[(t.have+len(t.trips)-1)%len(t.trips)]
	if d := now.Sub(f.since); f.since.IsZero() || d > creditRest {
		*f = creditFlow{since: now, lines: t.lines, step: t.steps, until: now.Add(creditKeep)}
	} else if f.bytes += n; d >= max(recent, creditStep) && (f.bytes >= muxCredit || d >= creditLong) {
		f.last = float64(f.bytes) / d.Seconds()
		if now.After(f.until) {
			f.best[1], f.best[0], f.until = f.best[0], 0, now.Add(max(creditKeep, 8*recent))
		}
		f.best[0] = max(f.best[0], f.last)
		f.since, f.bytes = now, 0
	}
	t.checkLocked(f)
	if late := now.Sub(t.asked); t.asked.IsZero() || late > creditLost {
		t.asked = now
		t.ask = t.ask%1e9 + 1
		return t.ask
	} else if late > 2*(2*t.way+creditLine) && t.idleLocked(now) {
		t.startLocked(now, late)
	}
	return 0
}

// join and leave count the carriers. A question gets lost with its carrier. After
// the last one, the way to the phone may be another one.
func (t *creditTuner) join() {
	t.mu.Lock()
	t.carriers++
	t.mu.Unlock()
}

func (t *creditTuner) leave() {
	t.mu.Lock()
	t.asked = time.Time{}
	if t.carriers--; t.carriers <= 0 {
		t.carriers, t.way, t.tried, t.have, t.trial, t.next, t.lined = 0, 0, false, 0, 0, time.Time{}, time.Time{}
	}
	t.mu.Unlock()
}

// answer takes the time of a question.
func (t *creditTuner) answer(now time.Time, ask uint32) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if ask != t.ask || t.asked.IsZero() {
		return
	}
	trip := max(now.Sub(t.asked), time.Microsecond)
	t.asked = time.Time{}
	t.trips[t.have%len(t.trips)] = trip
	t.have++
	if t.trial > 0 {
		t.tryLocked(now, trip)
		return
	}
	usual := t.usualLocked(len(t.trips))
	if t.way == 0 {
		// There may be a line already.
		t.way, t.sure = usual, now.Add(creditAgain-creditSure)
	}
	t.way = min(t.way, usual)
	if t.tried && usual <= t.way+t.way/4+time.Millisecond {
		t.sure = now
	}
	if lately := t.usualLocked(3); t.idleLocked(now) && (lately > 2*t.way+creditLine || now.Sub(t.sure) > creditSure) {
		t.startLocked(now, lately)
	}
}

// usualLocked is the median of the last n trips.
func (t *creditTuner) usualLocked(n int) time.Duration {
	n = min(n, t.have)
	var all [len(t.trips)]time.Duration
	for i := range n {
		all[i] = t.trips[(t.have-1-i)%len(t.trips)]
	}
	slices.Sort(all[:n])
	return all[n/2]
}

func (t *creditTuner) idleLocked(now time.Time) bool {
	return t.trial == 0 && t.have >= 3 && !now.Before(t.next)
}

func (t *creditTuner) startLocked(now time.Time, trip time.Duration) {
	t.since, t.line, t.trial, t.trip, t.speed = now, false, 0, trip, 0
	t.stepLocked(now)
}

func (t *creditTuner) stepLocked(now time.Time) {
	t.trial++
	t.steps++
	t.part = min(t.way+creditLine/2, t.trip/2)
	t.from, t.begun, t.count, t.least = now, t.arrived, -1, 0
}

// tryLocked takes a trip with less credit.
func (t *creditTuner) tryLocked(now time.Time, trip time.Duration) {
	speed := float64(t.arrived-t.begun) / max(now.Sub(t.from), time.Microsecond).Seconds()
	if t.count++; t.count == 0 {
		// The data from before has arrived by now.
		if t.trial == 1 {
			t.trip, t.speed = max(t.trip, trip), speed
		}
		t.from, t.begun = now, t.arrived
		return
	}
	if t.count == 1 || trip < t.least {
		t.least = trip
	}
	if t.count < 3 {
		return
	}
	if t.least < t.trip*3/4 && speed > .7*t.speed && t.trial < 10 {
		t.line, t.trip = true, t.least
		t.stepLocked(now)
		return
	}
	t.way, t.sure, t.tried, t.trial, t.have = t.least, now, true, 0, 0
	t.next = now.Add(max(creditAgain, 5*now.Sub(t.since)))
	if t.line {
		t.lines++
		t.lined = now.Add(creditLined)
	}
}

// window is the credit of a stream.
func (t *creditTuner) window(now time.Time, f *creditFlow) int {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.checkLocked(f)
	if t.trial > 0 {
		least := float64(creditShort)
		if f.trial == 0 {
			least = muxTCPFrame
		}
		return int(min(max(f.trial*t.part.Seconds(), least), muxCreditMost))
	}
	speed, least, trips := max(f.best[0], f.best[1]), muxCredit, 2*t.way+creditLine
	if now.Before(t.lined) {
		least, trips = muxTCPFrame, t.way+t.way/4+creditLine/2
	}
	return int(min(max(speed*trips.Seconds(), float64(least)), muxCreditMost))
}

// creditLocked returns credit after the reader took data. In a large window
// several reads share one frame.
func (s *muxStream) creditLocked() {
	c, window := s.c, muxCredit
	if c.large {
		s.countLocked()
		// Streams at rest keep their credit, so leave some for the next one.
		window = min(c.client.credit.window(c.client.now(), &s.flow), muxCredit+(muxSpare-c.spent+s.over)/4)
	}
	n := window - s.recv - s.bytes
	if n <= 0 || c.large && n < window/4 {
		return
	}
	s.recv += n
	s.countLocked()
	var credit [4]byte
	binary.BigEndian.PutUint32(credit[:], uint32(n))
	c.queueLocked(muxWindow, s.id, credit[:])
}

// countLocked keeps the sum of what this stream may still send or has stored
// here beyond muxCredit.
func (s *muxStream) countLocked() {
	over := max(s.recv+s.bytes-muxCredit, 0)
	s.c.spent += over - s.over
	s.over = over
}
