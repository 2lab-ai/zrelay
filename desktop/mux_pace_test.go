package main

import (
	"testing"
	"time"
)

// The kernel gets about 50 ms of data at the speed the link has right now.
func TestSendPace(t *testing.T) {
	type step struct {
		mbit  int           // speed at which the kernel takes data
		lasts time.Duration // how long
		idle  bool          // the queue runs empty after each batch
		want  int
	}
	const kb = 1 << 10
	for name, steps := range map[string][]step{
		"slow link":            {{1, time.Second, false, paceLeast}},
		"five megabits":        {{5, time.Second, false, paceLeast}},
		"twenty megabits":      {{20, time.Second, false, 122 * kb}},
		"fast link":            {{100, time.Second, false, 610 * kb}},
		"very fast link":       {{2000, time.Second, false, paceMost}},
		"first moments":        {{1, 50 * time.Millisecond, false, paceStart}},
		"link gets slow":       {{100, time.Second, false, 610 * kb}, {2, 2 * time.Second, false, paceLeast}},
		"link gets fast":       {{2, time.Second, false, paceLeast}, {100, time.Second, false, 610 * kb}},
		"app sends little":     {{100, time.Second, false, 610 * kb}, {1, time.Second, true, 610 * kb}},
		"app fills it at last": {{2, time.Second, false, paceLeast}, {100, time.Second, true, 610 * kb}},
	} {
		t.Run(name, func(t *testing.T) {
			p := sendPace{limit: paceStart}
			now := time.Unix(1_700_000_000, 0)
			for i, s := range steps {
				const batch = 16 << 10
				gap := time.Duration(batch * 8 * 1000 / s.mbit)
				for passed := time.Duration(0); passed < s.lasts; passed += gap {
					now = now.Add(gap)
					p.sent(now, batch, s.idle)
				}
				if p.limit < s.want*9/10 || p.limit > s.want*11/10 {
					t.Fatalf("step %d: limit %d, wanted about %d", i, p.limit, s.want)
				}
			}
			// A pause says nothing about the speed of the link.
			before := p.limit
			p.sent(now.Add(time.Millisecond), 100, true)
			p.sent(now.Add(time.Minute), 100, false)
			if p.limit != before {
				t.Fatalf("limit went from %d to %d during a pause", before, p.limit)
			}
		})
	}
}

// A busy laptop or a short radio pause looks like a slow link for a moment.
func TestSendPaceComesDownInSteps(t *testing.T) {
	p := sendPace{limit: paceMost}
	now := time.Unix(1_700_000_000, 0)
	slow := func(windows int) {
		for range windows * 10 {
			now = now.Add(paceWindow / 10)
			p.sent(now, 100, false)
		}
	}
	p.sent(now, 100, false)
	slow(2)
	if p.limit < paceMost/2 {
		t.Fatalf("limit fell to %d after two slow windows", p.limit)
	}
	slow(20)
	if p.limit != paceLeast {
		t.Fatalf("limit is still %d after two slow seconds", p.limit)
	}
}
