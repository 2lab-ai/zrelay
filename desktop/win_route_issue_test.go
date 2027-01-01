//go:build !darwin

package main

import (
	"errors"
	"fmt"
	"strings"
	"syscall"
	"testing"

	"github.com/2lab-ai/zrelay/desktop/internal/winroute"
)

func TestWindowsRouteReporting(t *testing.T) {
	private := fmt.Errorf("SSID private address 192.168.49.2: %w", syscall.Errno(87))
	err := routeIssue(winroute.Config4, 42, private)
	if !errors.Is(err, private) || strings.Contains(err.Error(), "private") {
		t.Fatal(err)
	}
	got := helperFailure(errors.Join(err, nil))
	if got != "failure routes [R10 E87 IF42]" {
		t.Fatalf("lost route detail: %q", got)
	}
	shown := menuFailureDetail(got, nil)
	if !errors.Is(shown, errTunnelRoutes) || !localFault(shown) || !strings.HasSuffix(shown.Error(), " [R10 E87 IF42]") {
		t.Fatalf("bad state: %v", shown)
	}
	if got := helperFailure(errors.Join(err, rollbackResult(private))); got != "failure rollback" {
		t.Fatal(got)
	}
	if menuFailureDetail("failure routes", nil) != errTunnelRoutes {
		t.Fatal("missing general reason")
	}
	for _, raw := range []string{"failure routes [R99]", "failure routes [R03 E9] more", "failure routes [R03 IF22] SSID", "failure dns [R10]", "failure routes [R01 IF-2]", "failure routes [R02 E3\n]"} {
		if got := menuFailureDetail(raw, errPhoneLost); got != errPhoneLost {
			t.Errorf("reflected %q", raw)
		}
	}
}

func TestWindowsRouteDetailThroughHelperAndReconnect(t *testing.T) {
	d := newDesktopTest(t)
	failure := routeIssue(winroute.VirtualDefault, 23, errors.New("private"))
	d.sys.routeError.Store(&failure)
	d.begin()
	d.send(d.p)
	d.want("connecting")
	d.want("error", "[R05 IF23]")
	d.settled()
	d.sys.clean()
	d.sys.routeError.Store(nil)
	d.back()
	d.prompts(1)
	d.finish()
}
