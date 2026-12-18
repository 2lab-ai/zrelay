package main

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestLinuxDNSStub(t *testing.T) {
	for _, content := range []string{"# nameserver 127.0.0.53", "nameserver 10.0.0.1", "nameserver 127.0.0.53\nnameserver 8.8.8.8"} {
		if linuxUsesStub(content) {
			t.Fatal("accepted unmanaged DNS")
		}
	}
	if !linuxUsesStub("# stub\n nameserver 127.0.0.53 # comment\noptions edns0\n") {
		t.Fatal("missing stub")
	}
}

func TestLinuxRoutes(t *testing.T) {
	const ip = "/usr/sbin/ip"
	const host = "192.168.49.1"
	// Exercise the plan with an in-memory command runner. Never change the host.
	for _, tc := range []struct {
		name, fault string
		undone      int
	}{
		{"ok", "", 7},
		{"existing DNS domain", "dns-conflict", 0},
		{"existing VPN", "vpn", 0},
		{"route add race", "128.0.0.0/1", 4},
		{"unexpected phone path", "bad-phone", 6},
		{"unexpected DNS path", "bad-dns", 6},
		{"resolvectl failure", "~.", 7},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var writes, undo []string
			run := func(path string, argv ...string) ([]byte, error) {
				if path != ip && path != linuxResolve {
					t.Fatalf("unexpected executable %s", path)
				}
				cmd := strings.Join(argv, " ")
				if cmd == "domain" {
					if tc.fault == "dns-conflict" {
						return []byte("Link 3 (wg0): ~."), nil
					}
					return []byte("Link 1 (wlan0): example.org"), nil
				}
				if strings.Contains(cmd, "route show") {
					if tc.fault == "vpn" {
						return []byte(`[{"dst":"128.0.0.0/1","dev":"tun0"}]`), nil
					}
					return []byte(`[{"dst":"default","dev":"wlan0"}]`), nil
				}
				if strings.Contains(cmd, "route get") {
					if strings.HasSuffix(cmd, host) && tc.fault != "bad-phone" ||
						strings.HasSuffix(cmd, "1.0.0.1") && tc.fault == "bad-dns" {
						return []byte(`[{"dev":"wlan0"}]`), nil
					}
					return []byte(`[{"dev":"zrelay0"}]`), nil
				}
				if !strings.Contains(cmd, "zrelay0") || strings.Contains(cmd, "replace") {
					t.Fatalf("unexpected change %s", cmd)
				}
				if strings.Contains(cmd, " del ") || strings.HasSuffix(cmd, " down") || argv[0] == "revert" {
					undo = append(undo, cmd)
					return nil, nil
				}
				if tc.fault != "" && strings.Contains(cmd, tc.fault) {
					return nil, errors.New("injected failure")
				}
				writes = append(writes, cmd)
				return nil, nil
			}
			restore, err := linuxRoutes(ip, "zrelay0", host, "wlan0", run)
			if tc.fault == "" {
				if err != nil || len(writes) != 8 || len(undo) != 0 || writes[6] != "dns zrelay0 1.1.1.1 1.0.0.1" || writes[7] != "domain zrelay0 ~." {
					t.Fatalf("setup %v %v %v", writes, undo, err)
				}
				if restore() != nil || restore() != nil {
					t.Fatal("cleanup failed")
				}
			} else if err == nil || restore != nil || len(writes) != tc.undone {
				t.Fatalf("failed setup left state %v %v %v", writes, undo, err)
			}
			expected := []string{
				"revert zrelay0", "-6 route del 2000::/3 dev zrelay0",
				"route del 128.0.0.0/1 dev zrelay0", "route del 0.0.0.0/1 dev zrelay0",
				"-6 addr del fd7a:7265:6c61:7900::1/64 dev zrelay0",
				"addr del 198.18.0.1/30 dev zrelay0", "link set dev zrelay0 down",
			}
			if tc.undone != 0 && !reflect.DeepEqual(undo, expected[len(expected)-tc.undone:]) || len(undo) != tc.undone {
				t.Fatalf("incorrect rollback %v", undo)
			}
		})
	}
}
