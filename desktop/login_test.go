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

func TestTerminalLoginIgnoresRedirectedInput(t *testing.T) {
	cfg := loginConfig{dir: t.TempDir()}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	if terminalLogin(cfg, "en", r) != nil {
		t.Fatal("accepted piped input")
	}
	file, err := os.CreateTemp(cfg.dir, "redirect")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if terminalLogin(cfg, "ko", file) != nil {
		t.Fatal("accepted redirected input")
	}
}

func TestLoginCommandsStayInSession(t *testing.T) {
	cfg := loginConfig{dir: t.TempDir()}
	cfg.item = cfg.file("test-start")
	release, err := cfg.begin(false)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	path := cfg.file("phone.sha256")
	p := verifiedTestPeer()
	m := &monitor{links: func() linkTable { return linkTable{p.link: sampleNetwork()} }}
	var calls []string
	m.manageLogin = func(action string) error {
		calls = append(calls, action)
		if pin, e := readPin(path); e != nil || pin != p.pin {
			t.Error("command before pairing")
		}
		if action == "enable" {
			if len(calls) == 1 {
				return os.ErrPermission
			} // a failed command must not close the browser
			return cfg.install(cfg.file("Connect"), "en", func(string, string) ([]byte, error) { return []byte("temp"), nil })
		}
		if action == "status" {
			if receipt, e := cfg.read(); e != nil || receipt == nil {
				t.Error("registration missing", e)
			}
			return nil
		}
		if action == "disable" {
			return cfg.manage("disable", "en")
		}
		t.Error("unexpected command", action)
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	lines := make(chan string)
	replies := make(chan observation)
	done := make(chan error, 1)
	var starts, stops atomic.Int32
	go func() {
		done <- m.watch(ctx, false, path, "", lines, replies, nil, func(_ context.Context, got phone, system bool) (func() error, error) {
			if got != p || system {
				t.Error("unexpected activation")
			}
			starts.Add(1)
			return func() error { stops.Add(1); return nil }, nil
		})
	}()
	send := func(text string) {
		select {
		case lines <- text:
		case <-ctx.Done():
			t.Fatal("input timeout")
		}
	}
	send("login on")
	send(p.pin[:12])
	send("login off") // timing before the pairing proof arrives
	select {
	case replies <- observation{p, time.Now()}:
	case <-ctx.Done():
		t.Fatal("reply timeout")
	}
	for _, cmd := range []string{"login", "login on now", "login on", "LOGIN ON", "login status", "login off", "unknown"} {
		send(cmd)
	}
	if starts.Load() != 1 || stops.Load() != 0 || m.current.Load() == nil {
		t.Error("browser session changed")
	}
	send("q")
	if e := <-done; e != nil {
		t.Fatal(e)
	}
	if got := strings.Join(calls, " "); got != "enable enable status disable" {
		t.Fatal("unexpected actions", got)
	}
	if _, e := os.Stat(cfg.item); !os.IsNotExist(e) {
		t.Fatal("temporary login item was not removed")
	}
	if pin, e := readPin(path); e != nil || pin != p.pin {
		t.Error("pairing was lost")
	}
	if stops.Load() != 1 {
		t.Error("browser cleanup")
	}
}

func TestNoLoginCommandsInSystemOrUnattended(t *testing.T) {
	for _, system := range []bool{true, false} {
		commands := make(chan string, 4)
		for _, s := range []string{"login on", "login off", "login status", "q"} {
			commands <- s
		}
		m := &monitor{manageLogin: func(string) error { t.Fatal("unexpected login action"); return nil }}
		if !system {
			m.login = &loginConfig{dir: t.TempDir()}
		}
		if err := m.watch(context.Background(), system, "", verifiedTestPeer().pin, commands, nil, nil, nil); err != nil {
			t.Fatal(err)
		}
	}
}
