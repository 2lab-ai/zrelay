package main

import (
	"errors"
	"net/netip"

	"github.com/2lab-ai/zrelay/desktop/internal/winroute"
)

var windowsRouteConflict = errors.New(msg(
	"Check the Wi-Fi link and disconnect conflicting VPNs before enabling full routing.",
	"Wi-Fi 연결을 확인하고 충돌하는 VPN을 종료한 뒤 전체 연결을 켜세요."))

// windowsRoute is a route of another adapter that can carry Internet traffic.
type windowsRoute struct {
	dst      netip.Prefix
	index    uint32
	metric   uint64 // of the route and its interface, the lowest wins
	ordinary bool   // a default route that no VPN owns
}

// takesInternet selects default routes and the halves that VPNs put above them.
func takesInternet(dst netip.Prefix) bool {
	return dst.Bits() == 0 || dst.Bits() == 1 ||
		dst.Addr().Is6() && dst.Bits() <= 3 && dst.Contains(netip.MustParseAddr("2000::"))
}

// judgeWindowsRoutes refuses to compete with a VPN that carries the traffic of
// this laptop. Some programs for games and remote access add a default route
// that Windows never prefers. Such a route carries nothing and is no obstacle.
func judgeWindowsRoutes(routes []windowsRoute) (ipv6 bool, err error) {
	var ordinary, virtual [2]*windowsRoute // the best of each family
	for i := range routes {
		r := &routes[i]
		if r.dst.Bits() != 0 {
			return false, routeIssue(winroute.SplitDefault, r.index, windowsRouteConflict)
		}
		best := &virtual
		if r.ordinary {
			best = &ordinary
		}
		family := 0
		if r.dst.Addr().Is6() {
			family = 1
		}
		if b := best[family]; b == nil || r.metric < b.metric {
			best[family] = r
		}
	}
	carries := func(family int) bool {
		v, o := virtual[family], ordinary[family]
		return v != nil && (o == nil || v.metric <= o.metric)
	}
	if carries(0) {
		return false, routeIssue(winroute.VirtualDefault, virtual[0].index, windowsRouteConflict)
	}
	return !carries(1), nil
}
