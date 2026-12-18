package main

import (
	"context"
	"errors"
	"net/netip"
	"os"
	"strconv"
	"strings"
)

func init() {
	systemTunnelSetup = tunnelSetup{linuxTunnelPreflight, configureLinuxTunnel}
}

func linuxTool(name string) (string, error) {
	for _, dir := range []string{"/usr/sbin/", "/usr/bin/", "/sbin/", "/bin/"} {
		if info, err := os.Stat(dir + name); err == nil && info.Mode().IsRegular() && info.Mode()&0111 != 0 {
			return dir + name, nil
		}
	}
	return "", errors.New("missing Linux network utility: " + name)
}

func linuxTunnelPreflight(ctx context.Context, _ phone) (string, error) {
	if os.Geteuid() != 0 {
		return "", errors.New(msg("Full-device mode requires root on Linux.", "Linux에서 전체 기기 모드는 관리자 권한이 필요합니다."))
	}
	if _, err := linuxTool("ip"); err != nil {
		return "", err
	}
	resolve, err := linuxTool("resolvectl")
	if err != nil {
		return "", err
	}
	if _, err := tunnelCommand(ctx, resolve, "dns"); err != nil {
		return "", err
	}
	return tunnelName()
}

func linuxTunnelCommands(name string) [][]string {
	cmds := [][]string{
		{"address", "add", tunnelSource4IP + "/32", "dev", name},
		{"-6", "address", "add", tunnelSource6IP + "/128", "dev", name, "nodad"},
		{"link", "set", "dev", name, "mtu", strconv.Itoa(systemTunnelMTU), "up"},
	}
	for _, prefix := range tunnelPrefixes {
		family, src := "-4", tunnelSource4IP
		if strings.Contains(prefix, ":") {
			family, src = "-6", tunnelSource6IP
		}
		cmds = append(cmds, []string{family, "route", "add", prefix, "dev", name, "src", src})
	}
	return cmds
}

func configureLinuxTunnel(ctx context.Context, name string, _ phone, dns netip.Addr) (func() error, error) {
	ip, err := linuxTool("ip")
	if err != nil {
		return nil, err
	}
	resolve, err := linuxTool("resolvectl")
	if err != nil {
		return nil, err
	}
	for _, args := range linuxTunnelCommands(name) {
		if _, err := tunnelCommand(ctx, ip, args...); err != nil {
			return nil, err
		}
	}
	// A routing-only root domain tells systemd-resolved which link handles
	// unscoped queries, without rewriting /etc/resolv.conf.
	restore := func() error {
		_, err := tunnelCommand(context.Background(), resolve, "revert", name)
		return err
	}
	if _, err := tunnelCommand(ctx, resolve, "dns", name, dns.String()); err != nil {
		return restore, err
	}
	_, err = tunnelCommand(ctx, resolve, "domain", name, "~.")
	return restore, err
}
