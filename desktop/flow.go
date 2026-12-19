package main

import (
	"context"
	"net/http"
	"strconv"
	"sync"
	"time"
)

const (
	defaultRelayFlows = 128
	maxRelayFlows     = 192
)

type flowKind int

const (
	regularUDP flowKind = iota
	regularTCP
	dnsFlow
)

// One budget per All apps session. The phone shares its own limit with other
// clients, so its admission decision still takes precedence.
type flowPool struct {
	mu        sync.Mutex
	limit     int
	used, dns int
	busyUntil time.Time
	udp       map[*flowSlot]time.Time
}

type flowSlot struct {
	pool   *flowPool
	dns    bool
	ctx    context.Context
	cancel context.CancelFunc // only ordinary UDP mappings can be reclaimed
}

func newFlowPool() *flowPool {
	return &flowPool{limit: defaultRelayFlows, udp: make(map[*flowSlot]time.Time)}
}

// Never wait for a socket or a worker in the TUN reader. Under pressure,
// retire one idle mapping before the short-lived DNS and TCP reserves fill.
// Count it until both pumps have actually stopped.
func (p *flowPool) acquire(ctx context.Context, kind flowKind, now time.Time) *flowSlot {
	p.mu.Lock()
	defer p.mu.Unlock()
	if ctx.Err() != nil || now.Before(p.busyUntil) {
		return nil
	}
	reserve := max(1, p.limit/32)
	// Count outstanding lookups against their reserve. Excess DNS traffic
	// competes for ordinary slots so a DNS burst cannot shut out TCP.
	keep := max(0, reserve-p.dns)
	free := p.limit - p.used
	if free <= keep+reserve {
		p.reclaim(now)
	}
	switch kind {
	case regularUDP:
		keep += reserve
	case dnsFlow:
		if p.dns < reserve {
			keep = 0
		} else {
			keep = reserve
		}
	}
	if free <= keep {
		return nil
	}
	p.used++
	f := &flowSlot{pool: p, ctx: ctx, dns: kind == dnsFlow}
	if f.dns {
		p.dns++
	}
	if kind == regularUDP {
		f.ctx, f.cancel = context.WithCancel(ctx)
	}
	return f
}

// p.mu is held. Never reclaim a stream, pending handshake or active mapping.
func (p *flowPool) reclaim(now time.Time) {
	cutoff := now.Add(-10 * time.Second)
	var oldest *flowSlot
	for f, last := range p.udp {
		if last.Before(cutoff) {
			oldest, cutoff = f, last
		}
	}
	if oldest != nil {
		delete(p.udp, oldest)
		oldest.cancel()
	}
}

func (f *flowSlot) connected(h http.Header) {
	p := f.pool
	p.mu.Lock()
	defer p.mu.Unlock()
	// Only a successful relay handshake can update the session budget.
	if v := h.Values("X-ZRelay-Capacity"); len(v) == 1 {
		if n, err := strconv.Atoi(v[0]); err == nil && n >= 16 && n <= maxRelayFlows && strconv.Itoa(n) == v[0] {
			p.limit = n
		}
	}
	if f.cancel != nil {
		p.udp[f] = time.Now()
	}
}

func (f *flowSlot) touch(now time.Time) {
	p := f.pool
	p.mu.Lock()
	if last, ok := p.udp[f]; ok && now.After(last) {
		p.udp[f] = now
	}
	p.mu.Unlock()
}

func (f *flowSlot) release(err error) {
	if f.cancel != nil {
		f.cancel()
	}
	p := f.pool
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.udp, f)
	p.used--
	if f.dns {
		p.dns--
	}
	if err == errRelayBusy {
		// Avoid a burst of fresh dials while other clients fill the phone.
		now := time.Now()
		p.busyUntil = now.Add(100 * time.Millisecond)
		p.reclaim(now)
	}
}
