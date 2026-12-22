package main

import "time"

const (
	paceWindow = 100 * time.Millisecond
	paceTime   = 50 * time.Millisecond
	paceLeast  = 32 << 10
	paceStart  = 64 << 10
	paceMost   = 1 << 20
)

// sendPace decides how much unsent data one carrier leaves to the kernel.
// New work cannot pass that data, so it should last for paceTime only. A fixed
// size would be seconds of delay on a slow link or leave a fast one idle.
type sendPace struct {
	limit       int
	since, last time.Time
	bytes       int
	idle, quiet bool // no backlog at some point in this window, after the last batch
}

// sent records a batch that the kernel accepted. idle means that no backlog
// remained: the app sets the speed then, so it can raise the limit only.
func (p *sendPace) sent(now time.Time, n int, idle bool) {
	if p.since.IsZero() || p.quiet && now.Sub(p.last) > paceWindow {
		p.since, p.bytes, p.idle = now, 0, false
	} else {
		p.bytes += n
	}
	p.last, p.quiet, p.idle = now, idle, p.idle || idle
	took := now.Sub(p.since)
	if took < paceWindow {
		return
	}
	want := min(max(int(float64(p.bytes)*float64(paceTime)/float64(took)), paceLeast), paceMost)
	if !p.idle {
		// Come down in steps. One slow moment is not yet a slow link.
		want = max(want, p.limit*3/4)
	}
	if want > p.limit || !p.idle {
		p.limit = want
	}
	p.since, p.bytes, p.idle = now, 0, false
}
