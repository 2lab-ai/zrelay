package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

const linuxResolve = "/usr/bin/resolvectl"

var linuxDNSRequired = osError{
	"Full traffic on Linux needs systemd-resolved, resolvectl and the local DNS stub.",
	"Linux 전체 연결에는 systemd-resolved, resolvectl과 로컬 DNS 스텁이 필요합니다.",
}

var routeDNSError error = linuxDNSRequired

func linuxRouteCommand(path string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Env = []string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL=C", "SYSTEMD_PAGER=cat"}
	out, err := cmd.Output()
	if err != nil {
		// Route queries and diagnostics can include private addresses.
		return nil, fmt.Errorf("%s %s: %w", path, args[0], err)
	}
	return out, nil
}

func linuxUsesStub(conf string) bool {
	found := false
	for _, line := range strings.Split(conf, "\n") {
		f := strings.Fields(line)
		if len(f) >= 2 && f[0] == "nameserver" {
			if f[1] != "127.0.0.53" && f[1] != "127.0.0.54" {
				return false
			}
			found = true
		}
	}
	return found
}

// The caller holds a newly created, non-persistent TUN. All changes live
// on that device, so even process death drops the routes and per-link DNS.
func setupRoutes(target routeDevice, p phone) (func() error, error) {
	name := target.name
	if name != "zrelay0" || !networks().contains(p) {
		return nil, osError{"Check the phone's Wi-Fi connection.", "휴대폰 Wi-Fi 연결을 확인하세요."}
	}
	wifi, err := net.InterfaceByIndex(p.link.index)
	if err != nil {
		return nil, err
	}
	conf, err := os.ReadFile("/etc/resolv.conf")
	if err != nil || !linuxUsesStub(string(conf)) {
		return nil, linuxDNSRequired
	}
	for _, ip := range []string{"/usr/sbin/ip", "/usr/bin/ip", "/sbin/ip", "/bin/ip"} {
		if st, err := os.Stat(ip); err == nil && st.Mode().IsRegular() && st.Mode()&0111 != 0 {
			return linuxRoutes(ip, name, p.host, wifi.Name, linuxRouteCommand)
		}
	}
	return nil, osError{"Install iproute2 for full traffic.", "전체 연결에는 iproute2가 필요합니다."}
}

func linuxRoutes(ip, name, host, wifi string, run func(string, ...string) ([]byte, error)) (func() error, error) {
	conflict := osError{"Check existing VPN routes and DNS settings.", "기존 VPN 경로와 DNS 설정을 확인하세요."}
	domains, err := run(linuxResolve, "domain")
	if err != nil {
		return nil, errors.Join(linuxDNSRequired, err)
	}
	for _, domain := range strings.Fields(string(domains)) {
		if domain == "~." {
			return nil, conflict
		}
	}
	// Keep connected subnets and more specific routes. Do not displace
	// another tunnel's default or split routes, even with a higher metric.
	for _, family := range []string{"-4", "-6"} {
		out, err := run(ip, "-j", family, "route", "show", "table", "all")
		if err != nil {
			return nil, err
		}
		var routes []struct{ Dst, Dev string }
		if err := json.Unmarshal(out, &routes); err != nil {
			return nil, err
		}
		for _, route := range routes {
			switch route.Dst {
			case "0.0.0.0/1", "128.0.0.0/1", "::/1", "::/2", "2000::/3":
				return nil, conflict
			case "default":
				if route.Dev != "" && route.Dev != wifi {
					if link, err := net.InterfaceByName(route.Dev); err != nil || link.Flags&net.FlagPointToPoint != 0 {
						return nil, conflict
					}
				}
			}
		}
	}

	var undo [][]string
	var once sync.Once
	var cleanupErr error
	restore := func() error {
		once.Do(func() {
			for i := len(undo) - 1; i >= 0; i-- {
				_, err := run(undo[i][0], undo[i][1:]...)
				cleanupErr = errors.Join(cleanupErr, err)
			}
		})
		return cleanupErr
	}
	// Use add, never replace. An earlier route wins if another tool
	// configured it during preflight, and it must never enter our undo list.
	for _, step := range [][]string{
		// Link down drops IPv6 addresses. During rollback, remove the addresses first.
		{"link", "set", "dev", name, "up"},
		{"addr", "add", "198.18.0.1/30", "dev", name},
		{"-6", "addr", "add", "fd7a:7265:6c61:7900::1/64", "dev", name, "nodad"},
		{"route", "add", "0.0.0.0/1", "dev", name},
		{"route", "add", "128.0.0.0/1", "dev", name},
		{"-6", "route", "add", "2000::/3", "dev", name},
	} {
		if _, err := run(ip, step...); err != nil {
			return nil, errors.Join(err, restore())
		}
		revert := []string{ip}
		for _, arg := range step {
			switch arg {
			case "add":
				arg = "del"
			case "up":
				arg = "down"
			case "nodad":
				continue
			}
			revert = append(revert, arg)
		}
		undo = append(undo, revert)
	}
	// Policy routing can take precedence over the main routing table.
	for _, dst := range []string{host, "1.1.1.1", "1.0.0.1", "2606:4700:4700::1111"} {
		want := name
		if dst == host {
			want = wifi
		}
		family := "-4"
		if strings.Contains(dst, ":") {
			family = "-6"
		}
		out, err := run(ip, "-j", family, "route", "get", dst)
		var path []struct{ Dev string }
		if err != nil || json.Unmarshal(out, &path) != nil || len(path) != 1 || path[0].Dev != want {
			return nil, errors.Join(conflict, err, restore())
		}
	}
	// Publish DNS only after checking that both resolvers use this TUN.
	if _, err := run(linuxResolve, "dns", name, "1.1.1.1", "1.0.0.1"); err != nil {
		return nil, errors.Join(linuxDNSRequired, err, restore())
	}
	undo = append(undo, []string{linuxResolve, "revert", name})
	if _, err := run(linuxResolve, "domain", name, "~."); err != nil {
		return nil, errors.Join(linuxDNSRequired, err, restore())
	}
	return restore, nil
}
