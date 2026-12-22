package main

import (
	"errors"
	"sync"
	"time"
)

const (
	pathWindow   = 20 // seconds
	stallSamples = 4
	stallSlow    = 2 * time.Second
	stallChecks  = 3
	proofQuick   = 500 * time.Millisecond
	rebuildWait  = 5 * time.Minute
	rebuildMost  = 30 * time.Minute
	stallHealthy = 10 * time.Minute
)

var errPathStalled = errors.New("zRelay: connections stalled on a responsive phone")

// pathLog holds how long recent connections of the laptop's own apps took to
// open. Nothing is sent to measure this. One row covers one second, so a
// burst of connections cannot grow it.
type pathLog struct {
	mu   sync.Mutex
	rows [pathWindow]struct {
		second  int64
		samples int
		fastest time.Duration
	}
}

func (l *pathLog) add(now time.Time, took time.Duration) {
	if l == nil {
		return
	}
	second := now.Unix()
	l.mu.Lock()
	defer l.mu.Unlock()
	row := &l.rows[uint64(second)%pathWindow]
	if row.second != second {
		row.second, row.samples = second, 0
	}
	if row.samples == 0 || took < row.fastest {
		row.fastest = took
	}
	row.samples++
}

func (l *pathLog) recent(now time.Time) (samples int, fastest time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, row := range l.rows {
		age := now.Unix() - row.second
		if row.samples == 0 || age < 0 || age >= pathWindow {
			continue
		}
		if samples == 0 || row.fastest < fastest {
			fastest = row.fastest
		}
		samples += row.samples
	}
	return samples, fastest
}

// stallGuard decides when a tunnel should be rebuilt. It outlives the tunnels
// it judges and has no clock of its own.
type stallGuard struct {
	checks  int       // consecutive stalled checks
	healthy time.Time // start of the current healthy period
	next    time.Time // no rebuild before this
	wait    time.Duration
}

// check takes the connection times of the last seconds and the time of the
// signed phone proof, zero if it was missed. A slow phone explains slow
// connections, so it never leads to a rebuild.
func (g *stallGuard) check(now time.Time, samples int, fastest, proof time.Duration) bool {
	switch {
	case proof <= 0 || proof >= proofQuick:
		g.checks, g.healthy = 0, time.Time{}
	case samples == 0: // Idle. This neither proves nor disproves anything.
		g.checks = 0
	case fastest <= stallSlow:
		g.checks = 0
		if g.healthy.IsZero() {
			g.healthy = now
		}
	case samples < stallSamples:
		g.checks, g.healthy = 0, time.Time{}
	default:
		g.checks++
		g.healthy = time.Time{}
	}
	if !g.healthy.IsZero() && elapsed(now, g.healthy, stallHealthy) {
		g.wait, g.next = 0, time.Time{}
	}
	if g.checks < stallChecks || now.Before(g.next) {
		return false
	}
	g.checks = 0
	g.wait = min(max(2*g.wait, rebuildWait), rebuildMost)
	g.next = now.Add(g.wait)
	return true
}
