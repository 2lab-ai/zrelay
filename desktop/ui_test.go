package main

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestUIStatusFraming(t *testing.T) {
	var b strings.Builder
	uiStream(&b).emit("fatal", "실패\n@zrelay\ttunnel\t1\r")
	if b.String() != "@zrelay\tfatal\t실패 @zrelay tunnel 1 \n" {
		t.Fatalf("invalid message %q", b.String())
	}
}

func TestUIWatchIgnoresUnrelatedPhone(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	p := verifiedTestPeer()
	p.full = true
	other := p
	other.host = "192.168.169.18"
	other.pin = strings.Repeat("B", 64)
	dir := t.TempDir()
	path := filepath.Join(dir, "phone.sha256")
	if err := savePin(path, p.pin); err != nil {
		t.Fatal(err)
	}
	key, _, err := macIdentity(dir)
	if err != nil {
		t.Fatal(err)
	}
	in := make(chan string)
	replies := make(chan observation)
	m := &monitor{
		links: func() linkTable { return linkTable{p.link: sampleNetwork()} },
		wake:  make(chan struct{}, 1),
		ui:    func(string, string) {},
	}
	starts, stops := 0, 0
	connect := func(context.Context, phone, bool) (func() error, error) {
		starts++
		return func() error { stops++; return nil }, nil
	}
	done := make(chan error, 1)
	go func() { done <- m.watch(ctx, false, path, p.pin, in, replies, nil, connect) }()
	for _, peer := range []phone{p, other, p} {
		select {
		case replies <- observation{peer, time.Now()}:
		case <-ctx.Done():
			t.Fatal("watcher did not consume reply")
		}
	}
	close(in)
	if err := <-done; err != nil || starts != 1 || stops != 1 {
		t.Fatalf("session interrupted, starts=%d stops=%d err=%v", starts, stops, err)
	}
	if got, err := readPin(path); err != nil || got != p.pin {
		t.Error("unrelated broadcast removed phone identity")
	}
	if got, _, err := macIdentity(dir); err != nil || !key.Equal(got) {
		t.Error("unrelated broadcast removed Mac identity")
	}
}

func TestUIWatch(t *testing.T) {
	for _, mode := range []string{"browser", "approval", "tunnel", "failure", "expired"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
			defer cancel()
			p := verifiedTestPeer()
			p.full = mode != "browser"
			in := make(chan string, 2)
			events := make(chan string, 16)
			replies := make(chan observation, 1)
			ticks := make(chan time.Time, 1)
			m := &monitor{
				links: func() linkTable { return linkTable{p.link: sampleNetwork()} },
				wake:  make(chan struct{}, 1),
				ui:    func(k, v string) { events <- k + " " + v },
			}
			stopped := 0
			fn := func(context.Context, phone, bool) (func() error, error) {
				switch mode {
				case "approval":
					return nil, approvalPending{"AABB-CCDD-EEFF · " + p.link.address}
				case "failure":
					return nil, errors.New("offline")
				}
				if p.full {
					m.ui.emit("connecting", p.host)
				}
				return func() error { stopped++; return nil }, nil
			}
			path := filepath.Join(t.TempDir(), "pin")
			done := make(chan error, 1)
			go func() { done <- m.watch(ctx, false, path, "", in, replies, ticks, fn) }()
			expect := func(want string) {
				t.Helper()
				select {
				case s := <-events:
					if s != want || strings.Contains(s, p.pin[:12]) {
						t.Fatalf("got %q want %q", s, want)
					}
				case <-ctx.Done():
					t.Fatal("no event for " + want)
				}
			}
			expect("pairing ")
			in <- "invalid"
			expect("invalid ")
			in <- p.pin[:12]
			expect("searching ")
			replies <- observation{p, time.Now()}
			if mode != "approval" && mode != "failure" {
				expect("connecting " + p.host)
			}
			switch mode {
			case "browser":
				expect("browser " + p.host)
			case "approval":
				expect("approval AABB-CCDD-EEFF · " + p.link.address)
			case "failure":
				expect("error offline")
			default:
				// Connecting or launching a child must never imply readiness.
				m.ui.helperEvent(p).state(true)
				expect("tunnel " + p.host)
				if mode == "expired" {
					ticks <- time.Now().Add(systemTimeout + time.Second)
					expect("disconnected ")
				} else {
					m.ui.helperEvent(p).state(false)
					select {
					case event := <-events:
						if !strings.HasPrefix(event, "error ") {
							t.Fatal(event)
						}
					case <-ctx.Done():
						t.Fatal("missing error")
					}
				}
			}
			close(in)
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-ctx.Done():
				t.Fatal("UI exit left the worker running")
			}
			want := 1
			if mode == "approval" || mode == "failure" {
				want = 0
			}
			if stopped != want {
				t.Fatalf("cleanup %d want %d", stopped, want)
			}
		})
	}
}
