package main

import (
	"container/list"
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
	dnsTCP
)

// Apply the same priorities to in-flight opens and established sockets.
// DNS consumes its own reserve first. Bursts of UDP or DNS leave TCP space.
type flowCounts struct{ used, dns int }

func (a flowCounts) permits(kind flowKind, limit int) bool {
	reserve := max(1, limit/32)
	keep := max(0, reserve-a.dns)
	switch kind {
	case regularUDP:
		keep += reserve
	case dnsFlow, dnsTCP:
		if a.dns < reserve {
			keep = 0
		} else {
			keep = reserve
		}
	}
	return a.used < limit-keep
}

func (a *flowCounts) change(dns bool, delta int) {
	a.used += delta
	if dns {
		a.dns += delta
	}
}

// One budget per All apps session. The phone shares its own limit with other
// clients, so its admission decision still takes precedence.
type flowPool struct {
	mu        sync.Mutex
	limit     int
	active    flowCounts
	tcp       int
	busy      uint64
	busyUntil time.Time
	udp       list.List // ordinary UDP mappings, least recently used first
	multiplex bool
	pending   flowCounts
}

type flowSlot struct {
	pool    *flowPool
	dns     bool
	tcp     bool
	opening bool
	last    time.Time
	element *list.Element
	ctx     context.Context
	cancel  context.CancelFunc // only ordinary UDP mappings can be reclaimed
}

func newFlowPool() *flowPool {
	return &flowPool{limit: defaultRelayFlows}
}

// Never wait for a socket or a worker in the TUN reader. Under pressure,
// retire one idle mapping before the short-lived DNS and TCP reserves fill.
// Count it until both pumps have actually stopped.
func (p *flowPool) acquire(ctx context.Context, kind flowKind, now time.Time) *flowSlot {
	p.mu.Lock()
	defer p.mu.Unlock()
	if ctx.Err() != nil {
		return nil
	}
	if now.Before(p.busyUntil) || (p.multiplex && !p.pending.permits(kind, muxMaxOpening)) {
		p.busy++
		return nil
	}
	if !p.active.permits(regularUDP, p.limit) {
		p.reclaim(now)
	}
	if !p.active.permits(kind, p.limit) {
		p.busy++
		return nil
	}
	f := &flowSlot{pool: p, ctx: ctx, opening: true, dns: kind == dnsFlow || kind == dnsTCP, tcp: kind == regularTCP || kind == dnsTCP}
	if f.tcp {
		p.tcp++
	}
	p.active.change(f.dns, 1)
	p.pending.change(f.dns, 1)
	if kind == regularUDP {
		f.ctx, f.cancel = context.WithCancel(ctx)
	}
	return f
}

// p.mu is held. Never reclaim a stream, pending handshake or active mapping.
func (p *flowPool) reclaim(now time.Time) {
	if head := p.udp.Front(); head != nil {
		oldest := head.Value.(*flowSlot)
		if now.Sub(oldest.last) > 10*time.Second {
			p.udp.Remove(head)
			oldest.element = nil
			oldest.cancel()
		}
	}
}

func (f *flowSlot) connected(h http.Header) {
	p := f.pool
	p.mu.Lock()
	defer p.mu.Unlock()
	// Only a successful relay handshake can update the session budget.
	p.pending.change(f.dns, -1)
	f.opening = false
	if v := h.Values("X-ZRelay-Capacity"); !p.multiplex && len(v) == 1 {
		if n, err := strconv.Atoi(v[0]); err == nil && n >= 16 && n <= maxRelayFlows && strconv.Itoa(n) == v[0] {
			p.limit = n
		}
	}
	if f.cancel != nil {
		f.last = time.Now()
		f.element = p.udp.PushBack(f)
	}
}

func (f *flowSlot) touch(now time.Time) {
	p := f.pool
	p.mu.Lock()
	if f.element != nil && now.After(f.last) {
		f.last = now
		p.udp.MoveToBack(f.element)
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
	if f.element != nil {
		p.udp.Remove(f.element)
		f.element = nil
	}
	if f.opening {
		p.pending.change(f.dns, -1)
	}
	p.active.change(f.dns, -1)
	if f.tcp {
		p.tcp--
	}
	if err == errRelayBusy {
		p.busy++
		// Avoid a burst of fresh dials while other clients fill the phone.
		now := time.Now()
		p.busyUntil = now.Add(100 * time.Millisecond)
		p.reclaim(now)
	}
}
