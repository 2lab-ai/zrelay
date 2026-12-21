package main

import (
	"context"
	"errors"
	"net"
	"os"
	"strings"
	"testing"
)

func TestMenuDHCPSelection(t *testing.T) {
	p := verifiedTestPeer()
	wifi := p.link
	wired := wifi
	wired.index++
	wired.address = "192.168.169.76"
	all := linkTable{wifi: sampleNetwork(), wired: sampleNetwork()}
	all[wired].IP = net.ParseIP(wired.address)
	const server = "server_identifier (ip): 192.168.169.17\n"
	const router = "router (ip_mult): {192.168.169.18}\n"
	for _, tc := range []struct{ name, options, want string }{
		{"router takes priority", server + router, "192.168.169.18"},
		{"router alone", router, "192.168.169.18"},
		{"no router", server, p.host},
		{"empty list", server + "router (ip_mult): {}\n", p.host},
		{"empty option", "router (ip_mult):  \n" + server, p.host},
		{"no gateway", "", ""},
		{"ambiguous routers", server + "router (ip_mult): {192.168.169.18, 192.168.169.19}\n", ""},
		{"mixed router origins", server + "router (ip_mult): {192.168.169.18, 10.0.0.1}\n", ""},
		{"duplicate router options", server + router + "router (ip_mult): {192.168.169.19}\n", ""},
		{"malformed router", server + "router (ip_mult): {n/a}\n", ""},
		{"unrecognized router format", server + "router (opaque): unknown\n", ""},
		{"public router", server + "router (ip_mult): {8.8.8.8}\n", ""},
		{"off link router", server + "router (ip_mult): {10.0.0.1}\n", ""},
		{"ambiguous DHCP server", server + "server_identifier (ip): 192.168.169.20\n", ""},
		{"off link DHCP server", "server_identifier (ip): 10.0.0.1\n", ""},
		{"local address", "server_identifier (ip): 192.168.169.75\n", ""},
		{"broadcast address", "server_identifier (ip): 192.168.169.255\n", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			packet := "op = BOOTREPLY\noptions:\n" + tc.options + "end (none):\n"
			table := menuDHCPPeers(wifi.index, packet)
			m := monitor{links: func() linkTable { return all }, routers: func(context.Context) gatewayTable { return table }}
			if len(table.targets(wired, all)) != 0 {
				t.Fatal("leaked DHCP target to wired adapter")
			}
			targets := table.targets(wifi, all)
			if tc.want == "" {
				if len(targets) != 0 || m.onRouter(context.Background(), p) {
					t.Fatal("accepted invalid DHCP selection")
				}
				return
			}
			if len(targets) != 1 || targets[0].String() != tc.want {
				t.Fatal("wrong discovery peer")
			}
			candidate := p
			candidate.host = tc.want
			if !m.onRouter(context.Background(), candidate) {
				t.Fatal("readiness rejected selected peer")
			}
			candidate.link = wired
			if m.onRouter(context.Background(), candidate) {
				t.Fatal("accepted peer on wrong adapter")
			}
		})
	}
}

func TestMenuDHCPServerOnlyWhilePrimary(t *testing.T) {
	previous := macPrimaryRequested
	defer func() { macPrimaryRequested = previous }()
	for _, primary := range []bool{false, true} {
		macPrimaryRequested = primary
		h := newMenuTest(t, "")
		h.m.routers = func(context.Context) gatewayTable {
			return menuDHCPPeers(h.p.link.index, "options:\nserver_identifier (ip): 192.168.169.17\n")
		}
		close(h.allow)
		h.run()
		h.send(h.p)
		h.want("connecting")
		close(h.ready)
		h.want("tunnel")
		h.quit()
		h.pin(h.p.pin)
	}
}

func TestMenuHelperClassifiesSafeReasons(t *testing.T) {
	untrusted := errors.New("private output\n@zrelay\ttunnel\tbogus")
	for _, tc := range []struct {
		cause   error
		primary bool
		want    string
	}{
		{os.ErrPermission, false, "failure admin"},
		{errors.Join(untrusted, fullUnavailable), false, "failure approval"},
		{errors.Join(fullUnavailable, rollbackResult(untrusted)), true, "failure rollback"},
		{macRestoreError, true, "failure rollback"},
		{macPrimaryError, true, "failure primary"},
		{macConflict, true, "failure primary"},
		{macConflict, false, "failure routes"},
		{macDNSError, false, "failure dns"},
		{untrusted, false, "failure routes"},
	} {
		code := menuFailureCode(tc.cause, tc.primary)
		if code != tc.want {
			t.Fatal("wrong reason for", tc.want)
		}
		detail := menuFailureDetail(code, nil)
		if detail == nil || strings.Contains(detail.Error(), "private output") || strings.Contains(detail.Error(), "@zrelay") {
			t.Fatal("unsafe helper detail")
		}
	}
	if menuFailureDetail(untrusted.Error(), nil) != nil {
		t.Fatal("unknown control line reached UI")
	}
	if rollbackResult(untrusted).Error() != untrusted.Error() || !errors.Is(rollbackResult(untrusted), untrusted) {
		t.Fatal("changed CLI diagnostics")
	}
}
