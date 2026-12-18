package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"strconv"
	"strings"
)

func init() {
	systemTunnelSetup = tunnelSetup{macTunnelPreflight, configureMacTunnel}
}

func macTunnelPreflight(_ context.Context, _ phone) (string, error) {
	if os.Geteuid() != 0 {
		return "", errors.New(msg("Full-device mode requires root on macOS.", "macOS에서 전체 기기 모드는 관리자 권한이 필요합니다."))
	}
	return "utun", nil
}

// Locate the actual network service, including renamed Wi-Fi services.
// Refuse ambiguous listings or unsupported DNS output before changing a route.
func macTunnelService(order, adapter string) (string, error) {
	service, match := "", ""
	for _, line := range strings.Split(order, "\n") {
		if strings.HasPrefix(line, "(Hardware Port:") {
			if strings.HasSuffix(line, ", Device: "+adapter+")") && service != "" {
				if match != "" {
					return "", errors.New("multiple network services use the phone adapter")
				}
				match = service
			}
			service = ""
			continue
		}
		service = ""
		index, label, ok := strings.Cut(strings.TrimPrefix(line, "("), ") ")
		if _, err := strconv.Atoi(index); ok && err == nil && label != "" && !strings.HasPrefix(label, "-") {
			service = label
		}
	}
	if match == "" {
		return "", errors.New("networksetup could not identify the phone adapter")
	}
	return match, nil
}

func macDNSSnapshot(text, service string) ([]string, error) {
	if text == "There aren't any DNS Servers set on "+service+"." {
		return []string{"Empty"}, nil
	}
	servers := strings.Fields(text)
	if len(servers) == 0 {
		return nil, errors.New("cannot read macOS DNS configuration")
	}
	for _, server := range servers {
		if _, err := netip.ParseAddr(server); err != nil {
			return nil, errors.New("cannot preserve macOS DNS configuration")
		}
	}
	return servers, nil
}

func setMacTunnelDNS(ctx context.Context, service string, servers ...string) error {
	out, err := tunnelCommand(ctx, networksetup, append([]string{"-setdnsservers", service}, servers...)...)
	if err == nil && strings.Contains(out, "** Error") {
		return errors.New("networksetup rejected DNS configuration")
	}
	return err
}

func configureMacTunnel(ctx context.Context, name string, p phone, dns netip.Addr) (func() error, error) {
	n, err := net.InterfaceByIndex(p.link.index)
	if err != nil {
		return nil, err
	}
	order, err := tunnelCommand(ctx, networksetup, "-listnetworkserviceorder")
	if err != nil {
		return nil, err
	}
	service, err := macTunnelService(order, n.Name)
	if err != nil {
		return nil, err
	}
	get := func(c context.Context) (string, error) {
		return tunnelCommand(c, networksetup, "-getdnsservers", service)
	}
	text, err := get(ctx)
	if err != nil {
		return nil, err
	}
	previous, err := macDNSSnapshot(text, service)
	if err != nil {
		return nil, err
	}
	if _, err := tunnelCommand(ctx, "/sbin/ifconfig", name, "inet", tunnelSource4IP, tunnelSource4IP,
		"netmask", "255.255.255.255", "mtu", strconv.Itoa(systemTunnelMTU), "up"); err != nil {
		return nil, err
	}
	if _, err := tunnelCommand(ctx, "/sbin/ifconfig", name, "inet6", tunnelSource6IP+"/128", "alias"); err != nil {
		return nil, err
	}
	for _, prefix := range tunnelPrefixes {
		family := "-inet"
		if strings.Contains(prefix, ":") {
			family = "-inet6"
		}
		if _, err := tunnelCommand(ctx, "/sbin/route", "-n", "add", family, prefix, "-interface", name); err != nil {
			return nil, err
		}
	}
	if text == dns.String() {
		return nil, nil
	}
	// Recheck ownership before both changes. Never overwrite edits made while
	// Connect was running. "Empty" restores automatic DNS on a DHCP service.
	now, err := get(ctx)
	if err != nil || now != text {
		return nil, errors.New("macOS DNS configuration changed during setup")
	}
	restore := func() error {
		current, err := get(context.Background())
		if err != nil {
			return fmt.Errorf("check DNS on %s: %w", service, err)
		}
		if current != dns.String() {
			return nil
		}
		return setMacTunnelDNS(context.Background(), service, previous...)
	}
	if err := setMacTunnelDNS(ctx, service, dns.String()); err != nil {
		return restore, err
	}
	if now, err := get(ctx); err != nil || now != dns.String() {
		return restore, errors.New("macOS DNS verification failed")
	}
	return restore, nil
}
