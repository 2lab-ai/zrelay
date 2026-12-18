package main

import "testing"

func TestMacTailscaleSplitRoutes(t *testing.T) {
	const table = "Destination Gateway Flags Netif Expire\n" +
		"default 192.168.49.1 UGScg en0\n" +
		"default fe80::%utun3 UGcIg utun3\n" +
		"100.64/10 link#5 UCS utun3\n" +
		"100.100.100.100 link#5 UH utun3\n" +
		"fd7a:115c:a1e0::/48 link#5 Uc utun3\n"
	for _, tc := range []struct {
		extra    string
		conflict bool
	}{
		{"", false},
		{"default link#5 UGSc utun3\n", true},
		{"0/1 link#5 USc utun3\n128.0/1 link#5 USc utun3\n", true},
	} {
		owners, err := macRouteTable(func(path string, args ...string) (string, error) {
			if path != macNetstat || len(args) != 1 || args[0] != "-rn" {
				t.Fatal("unexpected mutation")
			}
			return table + tc.extra, nil
		})
		if err != nil || (len(owners) > 0) != tc.conflict {
			t.Fatalf("got %v error %v", owners, err)
		}
	}
}

func TestMacTailscaleSplitDNS(t *testing.T) {
	const relay = "resolver #1\n  nameserver[0] : 1.1.1.1\n  nameserver[1] : 1.0.0.1\n\n"
	const magic = "resolver #2\n  domain : example.ts.net\n  nameserver[0] : 100.100.100.100\n  flags : Supplemental, Request A records\n\n"
	if !macDNSActive("DNS configuration\n\n" + relay + magic) {
		t.Fatal("rejected separate split DNS")
	}
	if macDNSActive("DNS configuration\n\nresolver #1\n  nameserver[0] : 100.100.100.100\n\nDNS configuration (for scoped queries)\n\n" + relay) {
		t.Fatal("wrong default resolver accepted")
	}
}
