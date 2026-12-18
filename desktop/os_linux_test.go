package main

import (
	"net"
	"path/filepath"
	"strings"
	"testing"
)

func TestLinuxGatewaySelection(t *testing.T) {
	routes := strings.NewReader(`Iface Destination Gateway Flags RefCnt Use Metric Mask
wlan0 00000000 0131A8C0 0003 0 0 900 00000000
eth0 00000000 0100000A 0003 0 0 100 00000000
wlan0 0031A8C0 0231A8C0 0003 0 0 100 00FFFFFF
wlan0 00000000 0331A8C0 0203 0 0 100 00000000
wlan0 00000000 0431A8C0 0002 0 0 100 00000000
wlan0 00000000 0531A8C0 0001 0 0 100 00000000
wlan0 00000000 08080808 0003 0 0 100 00000000
wlan0 00000000 XXXXXXXX 0003 0 0 100 00000000
wlan0 malformed
unknown 00000000 0631A8C0 0003 0 0 100 00000000`)
	got := linuxGateways(routes, []net.Interface{{Index: 3, Name: "wlan0"}, {Index: 7, Name: "eth0"}})
	if len(got) != 2 || len(got[3]) != 1 || got[3][0].String() != "192.168.49.1" ||
		len(got[7]) != 1 || got[7][0].String() != "10.0.0.1" {
		t.Fatalf("unexpected Linux gateways %v", got)
	}
}

func TestLinuxBrowserIsolation(t *testing.T) {
	paths := browserPaths()
	if len(paths) == 0 || len(osDriver().slots()) != 0 {
		t.Fatal("Linux should support the dedicated browser only")
	}
	for _, path := range paths {
		if filepath.Dir(path) != "/usr/bin" {
			t.Fatalf("unexpected browser location %q", path)
		}
	}
}
