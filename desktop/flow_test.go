package main

import (
	"context"
	"net/http"
	"testing"
	"time"
)

func TestFlowAdvertisedCapacity(t *testing.T) {
	for _, tc := range []struct {
		name   string
		values []string
		want   int
	}{
		{"default", nil, 128},
		{"larger", []string{"192"}, 192},
		{"smaller", []string{"16"}, 16},
		{"duplicate", []string{"16", "192"}, 128},
		{"above", []string{"193"}, 128},
		{"below", []string{"15"}, 128},
		{"malformed", []string{"+24"}, 128},
		{"padded", []string{"016"}, 128},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newFlowPool()
			ctx := context.Background()
			now := time.Now()
			first := p.acquire(ctx, regularTCP, now)
			h := make(http.Header)
			for _, v := range tc.values {
				h.Add("X-ZRelay-Capacity", v)
			}
			first.connected(h)
			first.release(nil)
			// Mix TCP and DNS, counting admissions rather than inspecting a field.
			for i := 0; i < tc.want; i++ {
				kind := regularTCP
				if i%16 == 0 {
					kind = dnsFlow
				}
				if p.acquire(ctx, kind, now) == nil {
					t.Fatalf("stopped after %d flows, want %d", i, tc.want)
				}
			}
			for _, kind := range []flowKind{regularUDP, regularTCP, dnsFlow} {
				if p.acquire(ctx, kind, now) != nil {
					t.Fatal("exceeded phone budget")
				}
			}
		})
	}
}

func TestFlowReclaimsOnlyIdleUDP(t *testing.T) {
	p := newFlowPool()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	now := time.Now()
	idle := p.acquire(ctx, regularUDP, now)
	h := make(http.Header)
	h.Set("X-ZRelay-Capacity", "16")
	idle.connected(h)
	active := p.acquire(ctx, regularUDP, now)
	active.connected(nil)
	pending := p.acquire(ctx, regularUDP, now)
	for range 11 {
		if p.acquire(ctx, regularTCP, now) == nil {
			t.Fatal("could not establish mixed load")
		}
	}
	later := time.Now().Add(15 * time.Second)
	active.touch(later)
	if p.acquire(ctx, dnsFlow, later) == nil || p.acquire(ctx, regularTCP, later) == nil {
		t.Fatal("one DNS lookup consumed the place reserved for new TCP")
	}
	if idle.ctx.Err() == nil || active.ctx.Err() != nil || pending.ctx.Err() != nil {
		t.Fatal("failed to retire only the idle mapping")
	}
	if p.acquire(ctx, regularTCP, later) != nil {
		t.Fatal("reused a socket before its pumps stopped")
	}
	idle.release(nil)
	if p.acquire(ctx, regularTCP, later) == nil {
		t.Fatal("did not reuse released capacity")
	}
	cancel()
	active.release(nil)
	pending.release(nil)
	if p.acquire(ctx, regularUDP, later) != nil || p.acquire(ctx, regularTCP, later) != nil {
		t.Fatal("started work after tunnel cancellation")
	}
}

func TestMuxPendingHandshakeReserves(t *testing.T) {
	for _, kind := range []flowKind{regularUDP, regularTCP} {
		p := newFlowPool()
		p.limit, p.multiplex = 32768, true
		ctx, cancel := context.WithCancel(context.Background())
		now := time.Now()
		var pending []*flowSlot
		for range 512 {
			if f := p.acquire(ctx, kind, now); f != nil {
				pending = append(pending, f)
			}
		}
		if len(pending) < 400 {
			t.Fatalf("unexpected admission below load: %d", len(pending))
		}
		if kind == regularUDP && p.acquire(ctx, regularTCP, now) == nil {
			t.Fatal("UDP handshakes blocked TCP")
		}
		if p.acquire(ctx, dnsFlow, now) == nil {
			t.Fatal("busy handshakes blocked DNS")
		}
		pending[0].connected(nil)
		pending[1].release(nil)
		if p.acquire(ctx, kind, now) == nil {
			t.Fatal("completed and failed opens did not release capacity")
		}
		cancel()
	}
}
