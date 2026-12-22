package main

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestPrimarySession(t *testing.T) {
	const header = "Destination Gateway Flags Netif Expire\n"
	const wifi = "default 192.168.49.1 UGScg en0\n"
	const split = "0/1 link#9 USc utun9\n128.0/1 link#9 USc utun9\n"
	const active = "default 192.168.49.1 UGScIg en0\ndefault 198.18.0.2 UGScg utun9\n"
	for _, tc := range []string{"success", "different gateway", "dual default", "unexpected device", "delegated", "cancel before", "cancel during", "store failure", "scoped only", "no G", "wrong peer", "phone unreachable", "new network", "lost Wi-Fi", "stuck default"} {
		t.Run(tc, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			service, closed := 0, 0
			run := func(tool string, args ...string) (string, error) {
				switch tool {
				case macNetstat:
					if strings.Join(args, " ") != "-rn -f inet" {
						t.Fatal("expected the IPv4 route table")
					}
					routes := wifi
					if tc == "different gateway" {
						routes = "default 192.168.49.9 UGScg en0\n"
					}
					if tc == "dual default" {
						routes += wifi
					}
					if service > closed || tc == "stuck default" && closed > 0 {
						routes = active
						switch tc {
						case "scoped only":
							routes = strings.Replace(active, "UGScg", "UGScIg", 1)
						case "no G":
							routes = strings.Replace(active, "UGScg", "UScg", 1)
						case "wrong peer":
							routes = strings.Replace(active, "198.18.0.2", "198.18.0.3", 1)
						}
					} else if closed > 0 {
						if tc == "new network" {
							routes = "default 10.1.2.1 UGScg en2\n"
						}
						if tc == "lost Wi-Fi" {
							routes = ""
						}
					}
					return header + routes + split, nil
				case macRoute:
					if len(args) != 4 || strings.Join(args[:3], " ") != "-n get -inet" {
						t.Fatal("unexpected route edit")
					}
					if args[3] == macPeer || tc == "phone unreachable" && service > closed {
						return "interface: utun9", nil
					}
					if tc == "lost Wi-Fi" && closed > 0 {
						return "", macConflict
					}
					return "interface: en0", nil
				case macIfconfig:
					if strings.Join(args, " ") != "-v utun9" {
						t.Fatal("unexpected device")
					}
					out := "inet 198.18.0.1 --> 198.18.0.2 netmask 0xffffffff\n"
					if tc == "delegated" {
						out += "  effective interface: en0\n"
					}
					if tc == "unexpected device" {
						out = ""
					}
					return out, nil
				}
				t.Fatal("unexpected tool")
				return "", macConflict
			}
			publish := func(key, fields string) (func() error, error) {
				if !strings.HasPrefix(key, "State:/Network/Service/ai.twolab.zrelay.utun9.") || !strings.HasSuffix(key, "/IPv4") || !strings.Contains(fields, "d.add Router 198.18.0.2\nd.add OverridePrimary # 1\n") {
					t.Fatal("unexpected service")
				}
				if tc == "store failure" {
					return nil, macConflict
				}
				service++
				if tc == "cancel during" {
					cancel()
				}
				return func() error { closed++; return nil }, nil
			}
			if tc == "cancel before" {
				cancel()
			}
			closePrimary, err := macInstallPrimary(ctx, "utun9", "en0", "192.168.49.1", run, publish, 0)
			switch tc {
			case "success", "new network", "lost Wi-Fi", "stuck default":
				if err != nil || closePrimary == nil || service != 1 {
					t.Fatalf("activation: %v", err)
				}
				e := closePrimary()
				if (tc == "stuck default") != errors.Is(e, macRestoreError) {
					t.Fatal("incorrect release result", e)
				}
				_ = closePrimary()
			default:
				if err == nil || closePrimary != nil {
					t.Fatal("unexpected activation")
				}
				switch tc {
				case "scoped only", "no G", "wrong peer", "phone unreachable", "cancel during":
					if service != 1 {
						t.Fatal("did not exercise rollback")
					}
				default:
					if service != 0 {
						t.Fatal("unexpected publication")
					}
				}
			}
			if service != closed {
				t.Fatal("leaked or repeatedly closed temporary service")
			}
		})
	}
}

// The process that owns the temporary value can be killed. Whether the
// default route is still in place decides if cleanup worked.
func TestPrimaryReleaseFollowsRouteTable(t *testing.T) {
	const header = "Destination Gateway Flags Netif Expire\n"
	const wifi = "default 192.168.49.1 UGScg en0\n"
	const active = "default 198.18.0.2 UGScg utun9\n"
	killed := errors.New("signal: killed")
	for _, stuck := range []bool{false, true} {
		for _, activated := range []bool{false, true} {
			published, released := false, false
			run := func(tool string, args ...string) (string, error) {
				switch tool {
				case macNetstat:
					if published && activated && !released || released && stuck {
						return header + active, nil
					}
					if published && !activated && !released {
						return header + strings.Replace(active, "utun9", "utun8", 1), nil
					}
					return header + wifi, nil
				case macRoute:
					if args[3] == macPeer {
						return "interface: utun9", nil
					}
					return "interface: en0", nil
				}
				return "inet 198.18.0.1 --> 198.18.0.2 netmask 0xffffffff\n", nil
			}
			publish := func(string, string) (func() error, error) {
				published = true
				return func() error { released = true; return killed }, nil
			}
			release, err := macInstallPrimary(context.Background(), "utun9", "en0", "192.168.49.1", run, publish, 0)
			if !activated {
				if err == nil || cleanupFailed(err) != stuck {
					t.Fatalf("activation, still active %t: %v", stuck, err)
				}
				continue
			}
			if err != nil {
				t.Fatal(err)
			}
			if err := release(); (err != nil) != stuck || stuck && !errors.Is(err, macRestoreError) {
				t.Fatalf("release, still active %t: %v", stuck, err)
			}
		}
	}
}
