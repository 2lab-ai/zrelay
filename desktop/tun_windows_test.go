package main

import (
	"net/netip"
	"strings"
	"testing"
)

func TestWindowsTunnelPlan(t *testing.T) {
	dns := netip.MustParseAddr("9.9.9.9")
	for _, adapter := range []string{"*", "Wi-Fi", "zrl*12345678901", "zrl0000000000[]"} {
		if _, err := windowsTunnelEnvironment(adapter, dns); err == nil {
			t.Fatal("non-tunnel or wildcard adapter accepted", adapter)
		}
	}
	env, err := windowsTunnelEnvironment("zrl0123456789af", dns)
	if err != nil {
		t.Fatal(err)
	}
	plan := strings.Join(env, "\n")
	for _, key := range []string{"ZRELAY_TUN=zrl0123456789af", "ZRELAY_DNS=9.9.9.9", "ZRELAY_MTU=1280", "ZRELAY_ROUTES=0.0.0.0/1,128.0.0.0/1,::/1,8000::/1"} {
		if !strings.Contains(plan, key) {
			t.Fatalf("missing %s", key)
		}
	}
}
