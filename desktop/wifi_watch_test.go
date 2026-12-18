package main

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"
)

func TestWifiLoginGate(t *testing.T) {
	ctx := context.Background()
	p := verifiedTestPeer()
	p.full = true
	links := linkTable{p.link: sampleNetwork()}
	var requests, launches int
	prompts := make(chan context.Context, 4)
	ok, proof := false, true
	var denied error
	g := wifiGate{pin: p.pin, links: func() linkTable { return links },
		prove:    func(context.Context, phone, *net.IPNet) bool { return proof },
		register: func(context.Context, phone) error { requests++; return nil },
		trust:    func(context.Context, phone) (bool, error) { return ok, denied },
		prompt:   func(ctx context.Context, p phone) { prompts <- ctx },
		launch: func(context.Context, phone) (func() error, error) {
			launches++
			return func() error { return nil }, nil
		},
	}
	defer g.closePrompt()
	for _, alter := range []func(*phone){func(q *phone) { q.full = false }, func(q *phone) { q.link.index++ }, func(q *phone) { q.pin = "unpaired" }, func(q *phone) { q.liveness = true }, func(q *phone) { proof = false }} {
		q := p
		alter(&q)
		if _, err := g.connect(ctx, q, true); err == nil || requests != 0 {
			t.Fatal("unexpected registration")
		}
	}
	proof = true
	for i := 0; i < 2; i++ {
		if _, err := g.connect(ctx, p, true); err == nil {
			t.Fatal("approved before trust")
		}
	}
	var pending context.Context
	select {
	case pending = <-prompts:
	case <-time.After(2 * time.Second):
		t.Fatal("missing pairing dialog")
	}
	if launches != 0 || requests != 2 {
		t.Fatal("unexpected elevation")
	}
	ok = true
	if _, err := g.connect(ctx, p, true); err != nil || launches != 1 || pending.Err() == nil {
		t.Fatal("trusted Mac", err)
	}
	denied = errMacDenied
	if _, err := g.connect(ctx, p, true); !errors.Is(err, errMacDenied) || launches != 1 {
		t.Fatal("denied Mac")
	}
	g.trust = func(context.Context, phone) (bool, error) { proof = false; return true, nil }
	if _, err := g.connect(ctx, p, true); err == nil || launches != 1 {
		t.Fatal("accepted stale phone")
	}
	proof = true
	g.trust = func(context.Context, phone) (bool, error) { links = nil; return true, nil }
	if _, err := g.connect(ctx, p, true); err == nil || launches != 1 {
		t.Fatal("link changed")
	}
}

func TestWifiLoginRequiresNewSessionAfterDenial(t *testing.T) {
	p := verifiedTestPeer()
	p.full = true
	cfg := loginConfig{dir: t.TempDir()}
	m := &monitor{links: func() linkTable { return linkTable{p.link: sampleNetwork()} }, login: &cfg}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	replies := make(chan observation)
	done := make(chan error, 1)
	var calls int
	go func() {
		done <- m.watch(ctx, true, "", p.pin, nil, replies, nil, func(context.Context, phone, bool) (func() error, error) {
			calls++
			return nil, errMacDenied
		})
	}()
	for i := 0; i < 5; i++ {
		replies <- observation{p, time.Now()}
	}
	cancel()
	if err := <-done; err != nil || calls != 1 {
		t.Fatal(err, calls)
	}
}

func TestWifiShowsCodeEvenWhenDownloadAlreadyApproved(t *testing.T) {
	p := verifiedTestPeer()
	p.full = true
	proceed := make(chan struct{})
	launched := false
	g := wifiGate{pin: p.pin, links: func() linkTable { return linkTable{p.link: sampleNetwork()} },
		prove: func(context.Context, phone, *net.IPNet) bool { return true }, register: func(context.Context, phone) error { return nil },
		trust:  func(context.Context, phone) (bool, error) { return false, errMacOnce },
		prompt: func(context.Context, phone) { <-proceed },
		launch: func(context.Context, phone) (func() error, error) {
			launched = true
			return func() error { return nil }, nil
		}}
	defer g.closePrompt()
	if _, err := g.connect(context.Background(), p, true); err == nil || launched || g.shown == nil {
		t.Fatal("skipped Mac code")
	}
	close(proceed)
	<-g.shown
	if _, err := g.connect(context.Background(), p, true); err != nil || !launched {
		t.Fatal("session-only approval failed")
	}
}
