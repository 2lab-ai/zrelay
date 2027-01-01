package main

import (
	"context"
	"net"
	"net/netip"
	"os"
	"testing"
	"time"

	"github.com/2lab-ai/zrelay/desktop/internal/winroute"
	"golang.org/x/sys/windows"
)

// The router of this computer stands in for the phone. Each round opens a new
// Wintun adapter and sends the traffic of the computer into it for a moment, so
// this only runs where ZRELAY_LIVE_ROUTES is set, next to wintun.dll.
func TestLiveWindowsRoutes(t *testing.T) {
	if os.Getenv("ZRELAY_LIVE_ROUTES") != "disposable" {
		t.Skip("needs a disposable Windows computer")
	}
	best := func(raw string) uint32 {
		t.Helper()
		var index uint32
		if err := windows.GetBestInterfaceEx(&windows.SockaddrInet4{Addr: netip.MustParseAddr(raw).As4()}, &index); err != nil {
			t.Fatal(raw, err)
		}
		return index
	}
	before := best("1.1.1.1")
	var p phone
	links := networks()
	for link := range links {
		for _, ip := range gatewayCandidates(context.Background())[link.index] {
			if q := (phone{host: ip.String(), link: link}); uint32(link.index) == before && links.contains(q) {
				p = q
			}
		}
	}
	if p.host == "" {
		t.Fatal("no private router on the default interface")
	}
	for round := range 5 {
		func() {
			device, err := openDevice()
			if err != nil {
				t.Fatal(err)
			}
			defer device.Close()
			_, lookup := net.InterfaceByName("zRelay")
			start := time.Now()
			restore, err := setupRoutes(routeDevice{"zRelay", device}, p)
			took := time.Since(start)
			if err != nil {
				t.Fatalf("round %d after %v: %v", round, took, err)
			}
			tunnel, other, peer := best("1.1.1.1"), best("203.0.113.1"), best(p.host)
			if err := restore(); err != nil {
				t.Fatal("restore:", err)
			}
			t.Logf("round %d: routes set in %v, name listed at once: %t", round, took, lookup == nil)
			if tunnel == before || other != tunnel || peer != before {
				t.Fatalf("interfaces: DNS %d, other %d, router %d, default %d", tunnel, other, peer, before)
			}
			if err := awaitWindowsRoute(func() error {
				return checkWindowsEgress(netip.MustParseAddr("1.1.1.1"), before, winroute.DNSPath)
			}, func(error) bool { return true }, time.Sleep); err != nil {
				t.Fatal("default route not back:", err)
			}
		}()
	}
}
