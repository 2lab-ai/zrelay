package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func verifiedTestPeer() phone {
	return phone{host: "192.168.169.17", port: 8877, session: sessionID, pin: strings.Repeat("A", 64), open: true,
		link: linkID{index: 3, device: "adapter A", address: "192.168.169.75", prefix: 24}}
}

func TestDirectHeartbeatScope(t *testing.T) {
	p := verifiedTestPeer()
	all := linkTable{p.link: sampleNetwork()}
	m := &monitor{}
	if m.paired(all, nil) != nil {
		t.Fatal("unpaired address available")
	}
	now := time.Now()
	c := connection{p, now, func() error { return nil }}
	m.update(&c)
	paired := m.paired(all, nil)
	if paired == nil || paired.host != p.host || !paired.sameSession(p) {
		t.Fatal("missing signed unicast destination")
	}
	if paired.needsProof(now.Add(5999*time.Millisecond)) || !paired.needsProof(now.Add(6*time.Second)) {
		t.Fatal("HTTP fallback delay")
	}
	if m.paired(all, net.ParseIP("192.168.169.18")) != nil {
		t.Fatal("overrode manual address")
	}
	for _, field := range []string{"index", "adapter", "address", "mask"} {
		changed := p.link
		switch field {
		case "index":
			changed.index++
		case "adapter":
			changed.device = "adapter B"
		case "address":
			changed.address = "192.168.169.76"
		case "mask":
			changed.prefix = 25
		}
		if m.paired(linkTable{changed: sampleNetwork()}, nil) != nil {
			t.Fatal("trusted changed link", field)
		}
		q := p
		q.link = changed
		if c.refresh(observation{q, now.Add(time.Second)}) {
			t.Fatal("refreshed a session on a changed link")
		}
	}
	if m.paired(nil, nil) != nil {
		t.Fatal("lost interface")
	}
	if c.expired(now.Add(89*time.Second), false) || !c.expired(now.Add(90*time.Second), false) {
		t.Fatal("browser grace period")
	}
	if c.expired(now.Add(11*time.Second), true) || !c.expired(now.Add(12*time.Second), true) {
		t.Fatal("system grace period")
	}
	if err := c.stop(); err != nil {
		t.Fatal(err)
	}
	m.update(&c)
	if m.paired(all, nil) != nil || m.matches(p) {
		t.Fatal("previous target survived stop")
	}
}

func TestSignedHTTPLiveness(t *testing.T) {
	p := verifiedTestPeer()
	packet, pin := signedReply(t, "1")
	p.pin = pin
	verify := func(peer phone, nonce, raw string, status int, media string) bool {
		res := &http.Response{StatusCode: status, Header: http.Header{"Content-Type": []string{media}}, Body: io.NopCloser(strings.NewReader(raw)), ContentLength: -1}
		return verifyHTTPReply(peer, sampleNetwork(), nonce, res, false) == identityProof
	}
	if !verify(p, challenge, packet, 200, "text/plain; charset=utf-8") {
		t.Fatal("valid HTTP signature rejected")
	}
	if verify(p, challenge, packet, 302, "text/plain") || verify(p, challenge, packet, 200, "text/html") ||
		verify(p, sessionID, packet, 200, "text/plain") || verify(p, challenge, packet+"\n", 200, "text/plain") ||
		verify(p, challenge, strings.Repeat("X", 513), 200, "text/plain") {
		t.Fatal("accepted redirect, wrong MIME type, replay or invalid data")
	}
	for _, field := range []string{"host", "port", "session", "key"} {
		other := p
		switch field {
		case "host":
			other.host = "192.168.169.18"
		case "port":
			other.port++
		case "session":
			other.session = challenge
		case "key":
			other.pin = pin[:12] + strings.Repeat("X", 52)
		}
		if verify(other, challenge, packet, 200, "text/plain") {
			t.Fatal("accepted changed " + field)
		}
	}
}

func TestWatchTemporaryLossAndNetworkChange(t *testing.T) {
	for _, system := range []bool{false, true} {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		p := verifiedTestPeer()
		var removed atomic.Bool
		m := &monitor{links: func() linkTable {
			if removed.Load() {
				return nil
			}
			return linkTable{p.link: sampleNetwork()}
		}}
		input := make(chan string)
		replies := make(chan observation)
		ticks := make(chan time.Time)
		done := make(chan error, 1)
		var starts, stops atomic.Int32
		connect := func(_ context.Context, got phone, mode bool) (func() error, error) {
			if got != p || mode != system {
				t.Error("unexpected activation")
			}
			starts.Add(1)
			return func() error { stops.Add(1); return nil }, nil
		}
		go func() { done <- m.watch(ctx, system, "", p.pin, input, replies, ticks, connect) }()
		send := func(q phone) {
			select {
			case replies <- observation{q, time.Now()}:
			case <-ctx.Done():
				t.Fatal("reply timeout")
			}
		}
		tick := func(after time.Duration) {
			select {
			case ticks <- time.Now().Add(after):
			case <-ctx.Done():
				t.Fatal("tick timeout")
			}
		}
		live := p
		live.liveness = true
		// A valid signature from a queued, pre-sleep packet must not
		// register the laptop or open the old session's approval page.
		old := p
		old.session = challenge
		select {
		case replies <- observation{old, time.Now().Round(0).Add(-time.Hour)}:
		case <-ctx.Done():
			t.Fatal("stale packet timeout")
		}
		send(live)
		send(p)
		tick(9 * time.Second)
		if !system {
			tick(30 * time.Second)
		}
		send(live)
		send(p)
		if starts.Load() != 1 || stops.Load() != 0 {
			t.Fatal("temporary loss closed or reopened the browser")
		}
		removed.Store(true)
		tick(time.Second)
		tick(2 * time.Second)
		if stops.Load() != 1 || m.current.Load() != nil {
			t.Fatal("proxy survived a network change")
		}
		removed.Store(false)
		send(live)
		cancel()
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		if starts.Load() != 1 || stops.Load() != 1 {
			t.Fatal("stale proof activated an expired session")
		}
	}
}

func TestWatchDeadHelperAndExplicitRetry(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	p := verifiedTestPeer()
	p.full = true
	input := make(chan string)
	replies := make(chan observation)
	done := make(chan error, 1)
	ended := make(chan struct{})
	events := make(chan string, 16)
	m := &monitor{
		links: func() linkTable { return linkTable{p.link: sampleNetwork()} },
		ui:    func(state, detail string) { events <- state },
	}
	starts, stops := 0, 0
	connect := func(context.Context, phone, bool) (func() error, error) {
		starts++
		if starts == 1 {
			m.helperDone = ended
		} else {
			m.helperDone = make(chan struct{})
		}
		m.ui.helperEvent(p)(true)
		return func() error { stops++; return nil }, nil
	}
	go func() { done <- m.watch(ctx, false, "", p.pin, input, replies, nil, connect) }()
	send := func() {
		t.Helper()
		select {
		case replies <- observation{p, time.Now()}:
		case <-ctx.Done():
			t.Fatal("discovery stalled")
		}
	}
	expect := func(want string) {
		t.Helper()
		select {
		case got := <-events:
			if got != want {
				t.Fatalf("got %s, want %s", got, want)
			}
		case <-ctx.Done():
			t.Fatal("no event", want)
		}
	}
	expect("searching")
	send()
	expect("connecting")
	expect("tunnel")
	close(ended)
	expect("disconnected")
	expect("error")
	send()
	send()
	if m.current.Load() != nil {
		t.Fatal("UDP extended a dead helper")
	}
	select {
	case input <- "r":
	case <-ctx.Done():
		t.Fatal("could not explicitly retry")
	}
	expect("searching")
	send()
	expect("connecting")
	expect("tunnel")
	close(input)
	select {
	case err := <-done:
		if err != nil || starts != 2 || stops != 2 {
			t.Fatal("unexpected helper lifetime", err, starts, stops)
		}
	case <-ctx.Done():
		t.Fatal("watcher did not exit")
	}
}
