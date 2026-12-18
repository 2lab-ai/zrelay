package main

import (
	"errors"
	"testing"
)

func TestWindowsRoutesRejectInvalidTargets(t *testing.T) {
	for _, tc := range []struct{ name, host string }{
		{"Wi-Fi", "192.168.49.1"}, {"zRelay", "::1"}, {"zRelay", "1.1.1.1"}, {"zRelay", "192.168.49.1;calc"},
	} {
		p := phone{host: tc.host, link: linkID{index: 5}}
		if undo, err := setupRoutes(tc.name, p); undo != nil || !errors.Is(err, windowsRouteConflict) {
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
