package main

import (
	"context"
	"errors"
	"net"
	"time"
)

// The OS login item has a separate enrollment from browser auto-start.
// Only fresh discovery can enter this path. A matching SSID isn't identity.
type wifiGate struct {
	pin      string
	links    func() linkTable
	prove    func(context.Context, phone, *net.IPNet) bool
	register func(context.Context, phone) error
	trust    func(context.Context, phone) (bool, error)
	prompt   func(context.Context, phone)
	launch   func(context.Context, phone) (func() error, error)
	pending  phone
	dismiss  context.CancelFunc
	shown    <-chan struct{}
}

func (g *wifiGate) closePrompt() {
	if g.dismiss != nil {
		g.dismiss()
		g.dismiss = nil
	}
}

func (g *wifiGate) connect(ctx context.Context, p phone, _ bool) (func() error, error) {
	links := g.links()
	retry := registrationError{fullUnavailable}
	if ctx.Err() != nil || !p.full || p.liveness || len(g.pin) != 64 || p.pin != g.pin || !links.contains(p) || !g.prove(ctx, p, links[p.link]) {
		return nil, retry
	}
	if !g.pending.sameSession(p) || g.pending.link != p.link {
		g.closePrompt()
		g.pending = phone{}
	}
	if g.register(ctx, p) != nil {
		return nil, retry
	}
	ok, err := g.trust(ctx, p)
	if errors.Is(err, errMacDenied) {
		g.closePrompt()
		return nil, err
	}
	once := errors.Is(err, errMacOnce)
	if (err != nil && !once) || ctx.Err() != nil || !g.links().contains(p) {
		return nil, retry
	}
	if !ok {
		if g.pending == (phone{}) {
			g.pending = p
			promptCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
			g.dismiss = cancel
			done := make(chan struct{})
			g.shown = done
			go func() { defer close(done); g.prompt(promptCtx, p) }()
		}
		if !once {
			return nil, retry
		}
		select {
		case <-g.shown: // The IP was already allowed, but this Mac was not remembered.
		default:
			return nil, retry
		}
	}
	g.closePrompt()
	g.pending = phone{}
	// Check again after the challenge and before requesting system authorization.
	if !g.prove(ctx, p, links[p.link]) || ctx.Err() != nil || !g.links().contains(p) {
		return nil, retry
	}
	return g.launch(ctx, p)
}
