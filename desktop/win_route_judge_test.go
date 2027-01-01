package main

import (
	"errors"
	"net/netip"
	"testing"

	"github.com/2lab-ai/zrelay/desktop/internal/winroute"
)

func TestJudgeWindowsRoutes(t *testing.T) {
	route := func(dst string, index uint32, metric uint64, ordinary bool) windowsRoute {
		return windowsRoute{netip.MustParsePrefix(dst), index, metric, ordinary}
	}
	const v4, v6 = "0.0.0.0/0", "::/0"
	wifi, wifi6 := route(v4, 5, 50, true), route(v6, 5, 50, true)
	for _, tc := range []struct {
		name   string
		routes []windowsRoute
		stage  string
		index  uint32
		ipv6   bool
	}{
		{"no default", nil, "", 0, true},
		{"Wi-Fi and a faster cable", []windowsRoute{wifi, wifi6, route(v4, 7, 25, true)}, "", 0, true},
		{"VPN carries the traffic", []windowsRoute{wifi, route(v4, 23, 5, false)}, winroute.VirtualDefault, 23, false},
		{"VPN is the only default", []windowsRoute{route(v4, 23, 9000, false)}, winroute.VirtualDefault, 23, false},
		{"VPN with the same metric", []windowsRoute{wifi, route(v4, 23, 50, false)}, winroute.VirtualDefault, 23, false},
		{"default that is never preferred", []windowsRoute{route(v4, 23, 9257, false), wifi, wifi6}, "", 0, true},
		{"best of two virtual defaults", []windowsRoute{route(v4, 23, 9257, false), route(v4, 24, 5, false), wifi}, winroute.VirtualDefault, 24, false},
		{"only IPv6 is virtual", []windowsRoute{wifi, route(v6, 23, 9256, false)}, "", 0, false},
		{"IPv6 default that is never preferred", []windowsRoute{wifi, wifi6, route(v6, 23, 9256, false)}, "", 0, true},
		{"split IPv4", []windowsRoute{wifi, route("128.0.0.0/1", 23, 5, false)}, winroute.SplitDefault, 23, false},
		{"split IPv6", []windowsRoute{wifi, route("2000::/3", 23, 5, false)}, winroute.SplitDefault, 23, false},
	} {
		ipv6, err := judgeWindowsRoutes(tc.routes)
		var issue windowsRouteIssue
		errors.As(err, &issue)
		if (err == nil) != (tc.stage == "") || issue.detail.Stage != tc.stage || issue.detail.Index != tc.index || ipv6 != tc.ipv6 {
			t.Errorf("%s: ipv6 %t, %v", tc.name, ipv6, err)
		}
	}
	for dst, want := range map[string]bool{v4: true, v6: true, "0.0.0.0/1": true, "8000::/1": true, "::/2": true, "2000::/3": true,
		"10.0.0.0/8": false, "fe80::/10": false, "2001:db8::/32": false, "192.168.49.0/24": false} {
		if takesInternet(netip.MustParsePrefix(dst)) != want {
			t.Errorf("%s: wanted %t", dst, want)
		}
	}
}
