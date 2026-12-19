package main

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"testing"
)

func TestMacRouteInputs(t *testing.T) {
	for _, name := range []string{"en0", "utun", "utun-1", "utun00", "utun1/../en0", "utun1\nremove foo"} {
		if macUTUN.MatchString(name) {
			t.Fatal(name)
		}
	}
	if !macUTUN.MatchString("utun0") || !macUTUN.MatchString("utun102") {
		t.Fatal("valid utun")
	}
	t.Setenv("DYLD_INSERT_LIBRARIES", "untrusted")
	cmd := macCommand(context.Background(), macSC, "--dns")
	if cmd.Dir != "/" || !strings.HasPrefix(cmd.Path, "/") || strings.Contains(strings.Join(cmd.Env, " "), "untrusted") {
		t.Fatal("unsafe child environment")
	}

	const dns = "resolver #1\n  nameserver[0] : 1.1.1.1\n  nameserver[1] : 1.0.0.1\n"
	if !macDNSActive("DNS configuration\n\n" + dns + "\nresolver #2\n  domain : local\n") {
		t.Fatal("default resolver")
	}
	for _, raw := range []string{"DNS configuration (for scoped queries)\n" + dns, dns + "  domain : example.org\n", dns + "  nameserver[2] : 127.0.0.1", strings.Replace(dns, "1.0.0.1", "10.0.0.5", 1)} {
		if macDNSActive(raw) {
			t.Fatal("unexpected effective DNS")
		}
	}
}

func TestMacRouteTransaction(t *testing.T) {
	for _, tc := range []string{"normal", "vpn", "split", "add error", "wrong DNS route", "dns error", "changed owner"} {
		t.Run(tc, func(t *testing.T) {
			const host = "192.168.49.1"
			owner := map[string]string{}
			addresses := 0
			dnsActive := false
			steps := 0
			run := func(path string, args ...string) (string, error) {
				steps++
				switch path {
				case macNetstat:
					table := "Destination Gateway Flags Netif Expire\ndefault fe80::%utun0 UGcIg utun0\ndefault 192.168.49.1 UGScg en0\n"
					if tc == "vpn" {
						table += "default link#4 UGSc utun1\n"
					}
					if tc == "split" {
						table += "128.0/1 link#4 USc en2\n"
					}
					for dst, name := range owner {
						switch dst {
						case "0.0.0.0/1":
							dst = "0/1"
						case "128.0.0.0/1":
							dst = "128.0/1"
						}
						table += dst + " link#5 USc " + name + "\n"
					}
					return table, nil
				case macIfconfig:
					if args[0] != "utun5" {
						t.Fatal("other device")
					}
					if args[len(args)-1] == "delete" {
						addresses--
					} else {
						addresses++
					}
					return "", nil
				case macRoute:
					if args[1] == "get" {
						if args[3] == host || (args[3] == "1.0.0.1" && tc == "wrong DNS route") {
							return " interface: en0", nil
						}
						return " interface: utun5", nil
					}
					dst := args[3]
					if dst != "0.0.0.0/1" && dst != "128.0.0.0/1" && dst != "2000::/3" {
						t.Fatal("changed default")
					}
					if args[1] == "add" {
						if tc == "add error" && dst == "128.0.0.0/1" {
							return "add net: File exists", nil
						}
						owner[dst] = args[5]
					} else if args[1] == "delete" {
						if dnsActive || owner[dst] != "utun5" {
							t.Fatal("unsafe delete")
						}
						delete(owner, dst)
					} else {
						t.Fatal("unexpected mutation")
					}
					return "net: gateway utun5", nil
				}
				t.Fatal(path)
				return "", nil
			}
			dns := func(name string) (func() error, error) {
				if len(owner) != 3 || name != "utun5" {
					t.Fatal("DNS before routes")
				}
				if tc == "dns error" {
					return nil, errors.New("DNS failed")
				}
				dnsActive = true
				return func() error { dnsActive = false; return nil }, nil
			}
			undo, err := macApplyRoutes("utun5", "en0", host, run, dns)
			if tc == "normal" || tc == "changed owner" {
				if err != nil || !dnsActive || len(owner) != 3 {
					t.Fatal(err)
				}
				if tc == "changed owner" {
					owner["128.0.0.0/1"] = "utun6"
				}
				if err = undo(); err != nil {
					t.Fatal(err)
				}
				n := steps
				if err = undo(); err != nil || steps != n {
					t.Fatal("teardown repeated")
				}
				if tc == "changed owner" {
					if owner["128.0.0.0/1"] != "utun6" {
						t.Fatal("replacement removed")
					}
					delete(owner, "128.0.0.0/1")
				}
			} else if err == nil || undo != nil {
				t.Fatal("failure not reported")
			}
			if (tc == "vpn" || tc == "split") && steps != 1 {
				t.Fatal("continued despite existing VPN")
			}
			if dnsActive || len(owner) != 0 || addresses != 0 {
				t.Fatalf("incomplete rollback: %v, %v, %v", dnsActive, owner, addresses)
			}
		})
	}
}

func TestMacTemporaryKeyWait(t *testing.T) {
	// Obtain real process exit statuses without changing the dynamic store.
	status := func(command string) error {
		t.Helper()
		err := exec.Command("/bin/sh", "-c", command).Run()
		if _, ok := err.(*exec.ExitError); !ok {
			t.Fatal("missing exit status", err)
		}
		return fmt.Errorf("%s: %w", macSC, err)
	}
	missing, invalid := status("exit 1"), status("exit 2")
	const key = "State:/Network/Service/ai.twolab.zrelay.utun5.fixture/DNS"
	for _, tc := range []struct {
		name          string
		first, second error
		wantCalls     int
		wantErr       error
	}{
		{"visible", nil, nil, 1, nil},
		{"visible on recheck", missing, nil, 2, nil},
		{"never visible", missing, missing, 2, missing},
		{"unexpected exit", invalid, nil, 1, invalid},
		{"cancelled", context.Canceled, nil, 1, context.Canceled},
		{"recheck failed", missing, invalid, 2, invalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			run := func(tool string, args ...string) (string, error) {
				calls++
				if calls > tc.wantCalls || tool != macSC || strings.Join(args, " ") != fmt.Sprintf("-w %s -t %d", key, 3-calls) {
					t.Fatal("unexpected network operation", tool, args)
				}
				if calls == 1 {
					return "", tc.first
				}
				return "", tc.second
			}
			if err := macWaitTemporaryKey(key, run); calls != tc.wantCalls || !errors.Is(err, tc.wantErr) || err != nil && strings.Contains(err.Error(), key) {
				t.Fatal("key confirmation", calls, err)
			}
		})
	}
}
