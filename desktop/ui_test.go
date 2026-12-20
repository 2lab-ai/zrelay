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

func TestUIWatchReplacesChangedPhone(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	old, current := verifiedTestPeer(), verifiedTestPeer()
	current.host = "192.168.169.18"
	current.pin = strings.Repeat("B", 64)
	path := filepath.Join(t.TempDir(), "zRelay", "phone.sha256")
	if err := savePin(path, old.pin); err != nil {
		t.Fatal(err)
	}
	in := make(chan string, 2)
	events := make(chan string, 16)
	replies := make(chan observation, 2)
	m := &monitor{
		links: func() linkTable { return linkTable{current.link: sampleNetwork()} },
		wake:  make(chan struct{}, 1),
		ui:    func(k, v string) { events <- k + " " + v },
	}
	connect := func(context.Context, phone, bool) (func() error, error) { return func() error { return nil }, nil }
	done := make(chan error, 1)
	go func() { done <- m.watch(ctx, false, path, old.pin, in, replies, nil, connect) }()
	select {
	case got := <-events:
		if got != "searching " {
			t.Fatal("initial state", got)
		}
	case <-ctx.Done():
		t.Fatal("missing initial state")
	}
	replies <- observation{current, time.Now()}
	select {
	case got := <-events:
		if !strings.HasPrefix(got, "searching ") || !strings.Contains(got, "Saved phone changed") {
			t.Fatal("change message", got)
		}
	case <-ctx.Done():
		t.Fatal("missing changed-phone state")
	}
	if got, err := readPin(path); err != nil || got != "" {
		t.Fatalf("stale pin remains %q %v", got, err)
	}
	in <- current.pin[:12]
	select {
	case got := <-events:
		if got != "searching " {
			t.Fatal("new pairing state", got)
		}
	case <-ctx.Done():
		t.Fatal("missing new pairing state")
	}
	replies <- observation{current, time.Now()}
	select {
	case got := <-events:
		if !strings.HasPrefix(got, "connecting ") {
			t.Fatal("new phone was not accepted", got)
		}
	case <-ctx.Done():
		t.Fatal("missing connecting state")
	}
	close(in)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestUIWatchAutoPairsSignedPhone(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	p := verifiedTestPeer()
	p.full = true
	path := filepath.Join(t.TempDir(), "zRelay", "phone.sha256")
	in := make(chan string, 1)
	events := make(chan string, 8)
	replies := make(chan observation, 1)
	m := &monitor{
		autoPair: true,
		links:    func() linkTable { return linkTable{p.link: sampleNetwork()} },
		wake:     make(chan struct{}, 1),
		ui:       func(k, v string) { events <- k + " " + v },
	}
	connect := func(context.Context, phone, bool) (func() error, error) { return func() error { return nil }, nil }
	done := make(chan error, 1)
	go func() { done <- m.watch(ctx, false, path, "", in, replies, nil, connect) }()
	select {
	case got := <-events:
		if got != "searching " {
			t.Fatal("initial state", got)
		}
	case <-ctx.Done():
		t.Fatal("missing initial state")
	}
	replies <- observation{p, time.Now()}
	select {
	case got := <-events:
		if !strings.HasPrefix(got, "connecting ") {
			t.Fatal("auto pair state", got)
		}
	case <-ctx.Done():
		var seen []string
		for {
			select {
			case got := <-events:
				seen = append(seen, got)
			default:
				t.Fatalf("missing auto pair state, seen=%v", seen)
			}
		}
	}
	deadline := time.After(time.Second)
	for {
		got, err := readPin(path)
		if err != nil {
			t.Fatal(err)
		}
		if got == p.pin {
			break
		}
		select {
		case <-deadline:
			t.Fatalf("pin not saved %q", got)
		case <-time.After(time.Millisecond):
		}
	}
	close(in)
	if err := <-done; err != nil {
		t.Fatal(err)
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
					return nil, registrationError{fullUnavailable}
				case "failure":
					return nil, errors.New("offline")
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
			expect("connecting " + p.host)
			switch mode {
			case "browser":
				expect("browser " + p.host)
			case "approval":
				expect("approval " + p.host)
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
