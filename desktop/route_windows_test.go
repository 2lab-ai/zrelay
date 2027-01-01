package main

import (
	"errors"
	"net/netip"
	"testing"
	"time"

	"github.com/2lab-ai/zrelay/desktop/internal/winroute"
	"golang.org/x/sys/windows"
)

func TestWindowsRoutesRejectInvalidTargets(t *testing.T) {
	for _, tc := range []struct{ name, host string }{
		{"Wi-Fi", "192.168.49.1"}, {"zRelay", "::1"}, {"zRelay", "1.1.1.1"}, {"zRelay", "192.168.49.1;calc"},
	} {
		p := phone{host: tc.host, link: linkID{index: 5}}
		if undo, err := setupRoutes(routeDevice{name: tc.name}, p); undo != nil || !errors.Is(err, windowsRouteConflict) {
			t.Fatalf("%+v: %v", tc, err)
		}
	}
}

func TestWindowsRouteRollback(t *testing.T) {
	var order string
	failure := errors.New("cleanup")
	steps := windowsRouteUndo{
		func() error { order += "address"; return nil },
		func() error { order += "route "; return failure },
		func() error { order += "dns "; return nil },
	}
	if !errors.Is(steps.restore(), failure) || steps.restore() != nil || order != "dns route address" {
		t.Fatalf("cleanup order %q", order)
	}
}

func TestWindowsVerifyPaths(t *testing.T) {
	const phoneIndex, tunnelIndex = 5, 23
	peer := netip.MustParseAddr("192.168.49.1")
	for _, tc := range []struct {
		name      string
		peer, dns []error // results by round, the last one repeats
		stage     string
		pauses    int
	}{
		{"ready", []error{nil}, []error{nil}, "", 0},
		{"route published late", []error{nil}, []error{windowsRouteConflict, windows.ERROR_NETWORK_UNREACHABLE, windows.ERROR_NOT_FOUND, nil}, "", 3},
		{"another adapter keeps the DNS route", []error{nil}, []error{windowsRouteConflict}, winroute.DNSPath, 7},
		{"lookup refused", []error{nil}, []error{windows.ERROR_ACCESS_DENIED}, winroute.DNSPath, 0},
		{"phone behind another adapter", []error{windowsRouteConflict}, []error{nil}, winroute.Peer, 0},
		{"phone moves during the wait", []error{nil, windowsRouteConflict}, []error{windowsRouteConflict}, winroute.Peer, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pauses := 0
			err := windowsVerifyPaths(peer, phoneIndex, tunnelIndex, func(ip netip.Addr, index uint32, stage string) error {
				results, want := tc.dns, uint32(tunnelIndex)
				if ip == peer {
					results, want = tc.peer, phoneIndex
				}
				if index != want {
					t.Fatalf("%v checked against interface %d", ip, index)
				}
				if e := results[min(pauses, len(results)-1)]; e != nil {
					return routeIssue(stage, 0, e)
				}
				return nil
			}, func(time.Duration) { pauses++ })
			var issue windowsRouteIssue
			errors.As(err, &issue)
			if (err == nil) != (tc.stage == "") || issue.detail.Stage != tc.stage || pauses != tc.pauses {
				t.Fatalf("got %v after %d pauses", err, pauses)
			}
		})
	}
}

func TestWindowsRollbackWithoutAdapter(t *testing.T) {
	here := func() error { return nil }
	gone := func() error { return windows.ERROR_FILE_NOT_FOUND }
	denied := windows.ERROR_ACCESS_DENIED
	for _, tc := range []struct {
		err     error
		adapter func() error
		want    error
	}{
		{nil, here, nil}, {windows.ERROR_NOT_FOUND, here, nil}, {denied, gone, nil},
		{denied, here, denied}, {denied, func() error { return denied }, denied},
	} {
		if got := stillWindowsError(tc.err, tc.adapter); got != tc.want {
			t.Errorf("%v: got %v", tc, got)
		}
	}
}
