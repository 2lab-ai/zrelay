package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

func TestFastRouteRepair(t *testing.T) {
	for _, tc := range []struct {
		name         string
		manual, lost bool
		want         string
	}{
		{"automatic", false, true, "approval inspect close strict install strict repair-restored"},
		{"manual", true, true, "strict inspect close strict install strict reset repair-done"},
		{"udp only", true, false, "strict inspect reset repair-done"},
		{"healthy", false, false, "approval inspect"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var steps strings.Builder
			var retired, released int
			route := &primaryRoute{
				active: func() (bool, error) { steps.WriteString("inspect "); return !tc.lost, nil },
				remove: func() error { steps.WriteString("close "); retired++; return nil },
				install: func() (func() error, func() (bool, error), error) {
					if retired != 1 {
						t.Fatal("overlapping publication")
					}
					steps.WriteString("install ")
					return func() error { released++; return nil }, func() (bool, error) { return true, nil }, nil
				},
			}
			verify := func(strict bool) error {
				if strict {
					steps.WriteString("strict ")
				} else {
					steps.WriteString("approval ")
				}
				return nil
			}
			reset := func() { steps.WriteString("reset ") }
			if err := maintainRoutes(context.Background(), tc.manual, verify, route, reset, &steps); err != nil || strings.TrimSpace(steps.String()) != tc.want {
				t.Fatal(steps.String(), err)
			}
			if route.close() != nil || route.close() != nil || retired != 1 || (released == 1) != tc.lost {
				t.Fatal("route leaked or multiply released", retired, released)
			}
		})
	}
}

func TestRepairStopsOnFailure(t *testing.T) {
	for _, mode := range []string{"denied", "foreign", "cleanup", "revoked", "install", "link changed", "cancelled"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			failure := errors.New("injected failure")
			var installed, removed, checks int
			route := &primaryRoute{
				active: func() (bool, error) {
					if mode == "foreign" {
						return false, failure
					}
					return false, nil
				},
				remove: func() error {
					removed++
					if mode == "cleanup" {
						return failure
					}
					return nil
				},
				install: func() (func() error, func() (bool, error), error) {
					if mode == "install" {
						return nil, nil, failure
					}
					installed++
					return func() error { removed++; return nil }, nil, nil
				},
			}
			verify := func(strict bool) error {
				if !strict {
					t.Fatal("manual refresh without signed approval")
				}
				checks++
				if mode == "denied" && checks == 1 || mode == "revoked" && checks == 2 || mode == "link changed" && checks == 3 {
					return failure
				}
				if mode == "cancelled" {
					cancel()
					return ctx.Err()
				}
				return nil
			}
			var out strings.Builder
			err := maintainRoutes(ctx, true, verify, route, func() { t.Fatal("reset on failure") }, &out)
			if err == nil || errors.Is(err, errCleanup) != (mode == "cleanup") || out.Len() != 0 {
				t.Fatal("unsafe success or cleanup status", err, out.String())
			}
			_ = route.close()
			if (installed == 1) != (mode == "link changed") || removed != installed+1 {
				t.Fatal("incorrect ownership", installed, removed)
			}
		})
	}
}

func TestPrimaryRepairBudget(t *testing.T) {
	lost := func() (bool, error) { return false, nil }
	close := func() error { return nil }
	route := &primaryRoute{active: lost, remove: close, install: func() (func() error, func() (bool, error), error) { return close, lost, nil }}
	for i := 0; i < 4; i++ {
		got, err := route.ensure(func() error { return nil })
		if got != (i < 3) || (err != nil) != (i == 3) {
			t.Fatal("unexpected repair", i, got, err)
		}
	}
	route.since = time.Now().Add(-time.Minute)
	if got, err := route.ensure(func() error { return nil }); !got || err != nil {
		t.Fatal("did not reset repair budget")
	}
}

func TestHelperCommandScope(t *testing.T) {
	for stream, want := range map[string]int{"": 0, "R": 1, "RR": 1, "RX": 1, "X": 0, "route add default": 0} {
		requests := make(chan struct{}, 1)
		ctx, cancel := context.WithCancel(context.Background())
		readHelperCommands(bufio.NewReader(strings.NewReader(stream)), requests, cancel)
		if ctx.Err() == nil || len(requests) != want {
			t.Fatal("unexpected control command", stream)
		}
		cancel()
	}
}

// Exercise the actual loopback control socket, including queue coalescing.
// The stand-in helper never elevates or changes routing.
func TestManualRefreshControl(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	p := verifiedTestPeer()
	p.full = true
	ack := make(chan struct{})
	done := make(chan error, 1)
	helper := func(exe, port, hash string) (result error) {
		defer func() { done <- result }()
		c, err := net.DialTimeout("tcp4", "127.0.0.1:"+port, time.Second)
		if err != nil {
			return err
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(3 * time.Second))
		fmt.Fprintln(c, hash)
		in := bufio.NewReader(c)
		if _, err := in.ReadSlice('\n'); err != nil {
			return err
		}
		fmt.Fprint(c, "ready\nrepair-restored\n")
		for _, status := range []string{"done", "error"} {
			if b, err := in.ReadByte(); err != nil || b != refreshRequest {
				return fmt.Errorf("unexpected control byte %q %v", b, err)
			}
			select {
			case <-ack:
			case <-ctx.Done():
				return ctx.Err()
			}
			fmt.Fprintln(c, "repair-"+status)
		}
		if _, err := in.ReadByte(); err != io.EOF {
			return fmt.Errorf("missed EOF %v", err)
		}
		_, err = fmt.Fprintln(c, "stopped")
		return err
	}
	events := make(chan string, 8)
	m := &monitor{ui: func(state, detail string) { events <- state + " " + detail }}
	if m.refreshPrimary() {
		t.Fatal("unready refresh")
	}
	stop, err := m.startTunnel(ctx, p, helper)
	if err != nil {
		t.Fatal(err)
	}
	expect := func(want string) {
		t.Helper()
		select {
		case got := <-events:
			if got != want {
				t.Fatalf("got %q want %q", got, want)
			}
		case <-ctx.Done():
			t.Fatal("missing event", want)
		}
	}
	expect("tunnel " + p.host)
	expect("repair restored")
	for _, status := range []string{"done", "error"} {
		if !m.refreshPrimary() || m.refreshPrimary() {
			t.Fatal("invalid refresh queue")
		}
		select {
		case ack <- struct{}{}:
		case <-ctx.Done():
			t.Fatal("command not delivered")
		}
		expect("repair " + status)
		if !m.tunnelReady.Load() {
			t.Fatal("refresh lost readiness")
		}
	}
	if err := stop(); err != nil || m.refreshPrimary() {
		t.Fatal("refresh after stop", err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestManualRefreshStopsWithHelper(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	started := make(chan struct{})
	release := make(chan struct{})
	defer close(release)
	result := make(chan error, 1)
	var control strings.Builder
	go func() {
		result <- maintainRoutes(ctx, true, func(strict bool) error {
			if !strict {
				return fullUnavailable
			}
			return nil
		}, nil, func() { close(started); <-release }, &control)
	}()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("manual refresh never reached UDP")
	}
	cancel()
	select {
	case err := <-result:
		if err != context.Canceled || control.Len() != 0 {
			t.Fatal("reported successful repair after stop", err)
		}
	case <-time.After(time.Second):
		t.Fatal("stuck UDP blocked teardown")
	}
}
