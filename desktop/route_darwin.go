package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	macIfconfig = "/sbin/ifconfig"
	macRoute    = "/sbin/route"
	macNetstat  = "/usr/sbin/netstat"
	macSC       = "/usr/sbin/scutil"
	macV4       = "198.18.0.1"
	macV6       = "fd7a:7265:6c61:7900::1"
)

var (
	macUTUN     = regexp.MustCompile(`^utun(0|[1-9][0-9]{0,8})$`)
	macConflict = osError{"Check the phone's Wi-Fi link and other VPN routes.", "휴대전화 Wi-Fi 연결과 다른 VPN 경로를 확인하세요."}
	macDNSError = osError{"Could not activate temporary DNS on macOS.", "macOS에서 임시 DNS를 적용할 수 없습니다."}
)

// All children run as root. Never consult the invoking user's PATH, home or working directory.
func macCommand(ctx context.Context, path string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Dir = "/"
	cmd.Env = []string{"PATH=/usr/bin:/bin:/usr/sbin:/sbin", "HOME=/var/empty", "LC_ALL=C"}
	return cmd
}

type macRun func(string, ...string) (string, error)

func macRunTool(path string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	out, err := macCommand(ctx, path, args...).Output()
	if err != nil {
		// Tool output and arguments may contain private addresses.
		return "", fmt.Errorf("%s: %w", path, err)
	}
	return strings.TrimSpace(string(out)), nil
}

func setupRoutes(name string, p phone) (func() error, error) {
	addr, err := netip.ParseAddr(p.host)
	if os.Geteuid() != 0 || !macUTUN.MatchString(name) || err != nil || !addr.Is4() || !addr.IsPrivate() || p.link.index < 1 || !networks().contains(p) {
		return nil, macConflict
	}
	tun, err := net.InterfaceByName(name)
	if err != nil || tun.Flags&net.FlagPointToPoint == 0 || tun.Index == p.link.index {
		return nil, macConflict
	}
	wifi, err := net.InterfaceByIndex(p.link.index)
	if err != nil {
		return nil, macConflict
	}
	ports, err := macRunTool(networksetup, "-listallhardwareports")
	if err != nil || !strings.Contains("\n"+ports+"\n", "\nHardware Port: Wi-Fi\nDevice: "+wifi.Name+"\n") {
		return nil, macConflict
	}
	return macApplyRoutes(name, wifi.Name, p.host, macRunTool, macTemporaryDNS)
}

// Consume only unscoped routes. macOS creates scoped IPv6 defaults for idle
// system utuns; these do not compete with an ordinary destination lookup.
func macRouteTable(run macRun) (map[string]string, error) {
	out, err := run(macNetstat, "-rn")
	if err != nil {
		return nil, err
	}
	owners := map[string]string{}
	header := false
	for _, row := range strings.Split(out, "\n") {
		f := strings.Fields(row)
		if len(f) < 4 {
			continue
		}
		if f[0] == "Destination" && f[1] == "Gateway" && f[2] == "Flags" && f[3] == "Netif" {
			header = true
			continue
		}
		if !header || strings.Contains(f[2], "I") {
			continue
		}
		// netstat abbreviates trailing zero octets using classful notation.
		switch f[0] {
		case "0/1", "0.0/1", "0.0.0/1", "0.0.0.0/1":
			owners["0.0.0.0/1"] = f[3]
		case "128/1", "128.0/1", "128.0.0/1", "128.0.0.0/1":
			owners["128.0.0.0/1"] = f[3]
		case "::/1", "::/2", "2000::/3":
			owners[f[0]] = f[3]
		case "default":
			for _, prefix := range []string{"utun", "tun", "tap", "ppp", "ipsec", "gif"} {
				if strings.HasPrefix(f[3], prefix) {
					owners["vpn"] = f[3]
				}
			}
		}
	}
	if !header {
		return nil, macConflict
	}
	return owners, nil
}

func macApplyRoutes(name, wifi, host string, run macRun, dns func(string) (func() error, error)) (func() error, error) {
	owners, err := macRouteTable(run)
	if err != nil || len(owners) != 0 {
		return nil, errors.Join(macConflict, err)
	}
	check := func(family, dest, want string) error {
		out, err := run(macRoute, "-n", "get", family, dest)
		if err != nil || networkFields(out)["interface"] != want {
			return errors.Join(macConflict, err)
		}
		return nil
	}
	if err = check("-inet", host, wifi); err != nil {
		return nil, err
	}

	var undo []func() error
	var once sync.Once
	var cleanupErr error
	restore := func() error {
		once.Do(func() {
			for i := len(undo) - 1; i >= 0; i-- {
				cleanupErr = errors.Join(cleanupErr, undo[i]())
			}
		})
		return cleanupErr
	}
	fail := func(e error) (func() error, error) { return nil, errors.Join(e, restore()) }
	address := func(family, ip string, args ...string) error {
		if _, e := run(macIfconfig, append([]string{name, family}, args...)...); e != nil {
			return e
		}
		undo = append(undo, func() error { _, e := run(macIfconfig, name, family, ip, "delete"); return e })
		return nil
	}
	if err = address("inet", macV4, macV4, macPeer, "netmask", "255.255.255.255", "up"); err != nil {
		return fail(err)
	}
	if err = address("inet6", macV6, macV6+"/64", "alias"); err != nil {
		return fail(err)
	}

	// Keep defaults and more specific LAN routes intact. Darwin's route tool
	// can exit zero after an error; require the kernel table to confirm ownership.
	for _, dst := range []string{"0.0.0.0/1", "128.0.0.0/1", "2000::/3"} {
		dst := dst
		family := "-inet"
		if strings.Contains(dst, ":") {
			family = "-inet6"
		}
		change := func(action string) error {
			out, e := run(macRoute, "-n", action, family, dst, "-interface", name)
			if e != nil || !strings.HasSuffix(out, ": gateway "+name) {
				return errors.Join(macConflict, e)
			}
			return nil
		}
		if err = change("add"); err != nil {
			return fail(err)
		}
		undo = append(undo, func() error {
			now, e := macRouteTable(run)
			if e != nil || now[dst] != name {
				return e
			}
			return change("delete")
		})
	}
	owners, err = macRouteTable(run)
	if err != nil || len(owners) != 3 || owners["0.0.0.0/1"] != name || owners["128.0.0.0/1"] != name || owners["2000::/3"] != name {
		return fail(errors.Join(macConflict, err))
	}
	for _, probe := range [][3]string{{"-inet", host, wifi}, {"-inet", "1.1.1.1", name}, {"-inet", "1.0.0.1", name}, {"-inet6", "2606:4700:4700::1111", name}} {
		if err = check(probe[0], probe[1], probe[2]); err != nil {
			return fail(err)
		}
	}
	closeDNS, err := dns(name)
	if err != nil {
		return fail(err)
	}
	undo = append(undo, closeDNS)
	return restore, nil
}

// The publisher and the dynamic-store waiter are separate processes.
// If scutil exits 1 while observing a newly published key, recheck that
// exact key once. Never republish or substitute the effective DNS/route
// checks for this confirmation.
func macWaitTemporaryKey(key string, run macRun) error {
	_, err := run(macSC, "-w", key, "-t", "2")
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		_, err = run(macSC, "-w", key, "-t", "1")
	}
	if err != nil {
		return fmt.Errorf("temporary network key check: %w", err)
	}
	return nil
}

// A temporary dynamic-store entry belongs to the scutil session. Closing
// the pipe (including on parent process death) releases it without writing
// permanent Wi-Fi preferences or overwriting another service's resolver.
func macTemporaryValue(key, fields string) (func() error, error) {
	ctx, cancel := context.WithCancel(context.Background())
	cmd := macCommand(ctx, macSC)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	pipe, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		pipe.Close()
		cancel()
		return nil, err
	}
	stop := func() error {
		timer := time.AfterFunc(2*time.Second, cancel)
		defer timer.Stop()
		defer cancel()
		return errors.Join(pipe.Close(), cmd.Wait())
	}
	_, err = io.WriteString(pipe, "open\nd.init\n"+fields+"add "+key+" temporary\n")
	if err == nil {
		err = macWaitTemporaryKey(key, macRunTool)
	}
	if err != nil {
		return nil, errors.Join(err, stop())
	}
	return stop, nil
}

func macTemporaryDNS(name string) (func() error, error) {
	if !macUTUN.MatchString(name) {
		return nil, macConflict
	}
	id, err := challengeNonce()
	if err != nil {
		return nil, err
	}
	key := "State:/Network/Service/ai.twolab.zrelay." + name + "." + id + "/DNS"
	stop, err := macTemporaryValue(key, "d.add ServerAddresses * 1.1.1.1 1.0.0.1\n"+
		"d.add SupplementalMatchDomains * \"\"\nd.add SupplementalMatchOrders * # 1\n")
	if err != nil {
		return nil, errors.Join(macDNSError, err)
	}
	if macWaitDNS(context.Background()) {
		return stop, nil
	}
	return nil, errors.Join(macDNSError, stop())
}

// The dynamic store is asynchronous. A stored dictionary by itself does
// not prove that the effective default resolver changed.
func macWaitDNS(ctx context.Context) bool {
	end := time.Now().Add(2 * time.Second)
	for ctx.Err() == nil {
		out, err := macRunTool(macSC, "--dns")
		if err != nil {
			return false
		}
		if macDNSActive(out) {
			return true
		}
		if time.Now().After(end) {
			return false
		}
		time.Sleep(100 * time.Millisecond)
	}
	return false
}

func macDNSActive(out string) bool {
	out, _, _ = strings.Cut(out, "DNS configuration (for scoped queries)")
	_, block, ok := strings.Cut(out, "resolver #1\n")
	if !ok {
		return false
	}
	block, _, _ = strings.Cut(block, "\n\n")
	fields := networkFields(block)
	return fields["nameserver[0]"] == "1.1.1.1" && fields["nameserver[1]"] == "1.0.0.1" && fields["nameserver[2]"] == "" && (fields["domain"] == "" || fields["domain"] == ".")
}
