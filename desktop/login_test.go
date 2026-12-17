package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestLoginOptions(t *testing.T) {
	for _, op := range []string{"enable", "status", "stop", "disable", "run", "reconnect"} {
		if !validLoginOptions(op, false, false, false, "") || validLoginOptions(op, true, false, false, "") ||
			validLoginOptions(op, false, true, false, "") || validLoginOptions(op, false, false, true, "") ||
			validLoginOptions(op, false, false, false, "192.168.0.1") {
			t.Fatal(op)
		}
	}
	if validLoginOptions("unsupported", false, false, false, "") {
		t.Fatal("accepted an invalid operation")
	}
}

func TestLoginRegistration(t *testing.T) {
	dir := t.TempDir()
	cfg := loginConfig{dir, filepath.Join(dir, "startup", "Connect")}
	exe := filepath.Join(dir, "zRelay Connect")
	const pin = "0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF"
	encode := func(path, lang string) ([]byte, error) { return []byte(path + " " + lang), nil }
	if err := cfg.manage("enable", "ko"); err == nil {
		t.Fatal("unpaired login enabled")
	}
	if err := cfg.allowed(exe, "ko", pin); err == nil {
		t.Fatal("absent login item")
	}
	if err := cfg.install(exe, "ko", encode); err != nil {
		t.Fatal(err)
	}
	if err := cfg.install(exe, "ko", encode); err != nil {
		t.Fatal("second install", err)
	}
	if err := cfg.allowed(exe, "ko", pin); err != nil {
		t.Fatal(err)
	}
	if cfg.allowed(exe, "ko", "") == nil || cfg.allowed(exe, "en", pin) == nil || cfg.allowed(exe+"2", "ko", pin) == nil {
		t.Fatal("accepted an unpaired, moved, or changed registration")
	}
	if err := cfg.install(exe, "en", encode); err == nil {
		t.Fatal("overwrote original")
	}
	if err := cfg.uninstall(); err != nil {
		t.Fatal(err)
	}
	if err := cfg.uninstall(); err != nil {
		t.Fatal("repeat disable", err)
	}
	if err := createPrivate(cfg.item, []byte("unrelated")); err != nil {
		t.Fatal(err)
	}
	if cfg.install(exe, "ko", encode) == nil || cfg.uninstall() == nil {
		t.Fatal("modified unrelated startup item")
	}
	if err := os.Remove(cfg.item); err != nil {
		t.Fatal(err)
	}
	if err := cfg.install(exe, "ko", encode); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg.item, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if cfg.uninstall() == nil || cfg.allowed(exe, "ko", pin) == nil {
		t.Fatal("modified startup item trusted")
	}
	got, err := os.ReadFile(cfg.item)
	if err != nil || string(got) != "changed" {
		t.Fatal(err)
	}
}

func TestLoginOwnership(t *testing.T) {
	cfg := loginConfig{dir: t.TempDir()}
	for _, login := range []bool{false, true} {
		release, err := cfg.begin(login)
		if err != nil {
			t.Fatal(err)
		}
		if active, err := cfg.running(); err != nil || active != login {
			t.Fatal("wrong mode", active, err)
		}
		for _, dup := range []bool{false, true} {
			if closeDup, e := cfg.begin(dup); !errors.Is(e, errRunning) {
				if closeDup != nil {
					closeDup()
				}
				t.Fatal("duplicate started", e)
			}
		}
		if !login {
			if err := cfg.signal("stop"); err != nil || cfg.command() != "" || cfg.signal("reconnect") == nil {
				t.Fatal("manual instance affected")
			}
		}
		release()
		if active, err := cfg.running(); err != nil || active {
			t.Fatal("status after stop", active, err)
		}
	}
}

func TestLoginNoTerminal(t *testing.T) {
	p := verifiedTestPeer()
	cfg := loginConfig{dir: t.TempDir()}
	release, err := cfg.begin(true)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	m := &monitor{login: &cfg, links: func() linkTable { return linkTable{p.link: sampleNetwork()} }}
	var starts, stops atomic.Int32
	connect := func(_ context.Context, got phone, system bool) (func() error, error) {
		if got != p || system {
			t.Error("unexpected browser")
		}
		starts.Add(1)
		return func() error { stops.Add(1); return nil }, nil
	}
	replies := make(chan observation)
	ticks := make(chan time.Time)
	done := make(chan error, 1)
	go func() {
		err := m.watch(ctx, false, "", p.pin, nil, replies, ticks, connect)
		release()
		done <- err
	}()
	send := func(q phone) {
		select {
		case replies <- observation{q, time.Now()}:
		case <-ctx.Done():
			t.Fatal("reply timeout")
		}
	}
	tick := func() {
		select {
		case ticks <- time.Now():
		case <-ctx.Done():
			t.Fatal("tick timeout")
		}
	}
	wrong := p
	wrong.pin = p.pin[:12] + strings.Repeat("C", 52)
	send(wrong)
	send(p)
	send(p)
	tick()
	// A tick send unblocks as soon as watch receives it. A second observation
	// is a barrier for that tick's command handling, just like the next probe.
	send(p)
	if starts.Load() != 1 {
		t.Fatal("initial launch", starts.Load())
	}
	if err := cfg.signal("reconnect"); err != nil {
		t.Fatal(err)
	}
	tick()
	send(p)
	tick()
	send(p)
	if starts.Load() != 2 || stops.Load() != 1 {
		t.Fatal("reconnect", starts.Load(), stops.Load())
	}
	stop := make(chan error, 1)
	go func() { stop <- cfg.signal("stop") }()
	// Observe termination directly. A correctly consumed stop marker can
	// disappear before a concurrent filesystem poll sees it.
watchExit:
	for {
		select {
		case ticks <- time.Now():
			time.Sleep(time.Millisecond)
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
			break watchExit
		case <-ctx.Done():
			t.Fatal("stop time limit")
		}
	}
	if err := <-stop; err != nil {
		t.Fatal(err)
	}
	if stops.Load() != 2 || m.current.Load() != nil {
		t.Fatal("not stopped")
	}
}
