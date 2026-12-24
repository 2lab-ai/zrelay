package main

import (
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

func browserPaths() []string {
	roots := []string{"/Applications"}
	if home, err := os.UserHomeDir(); err == nil {
		roots = append(roots, filepath.Join(home, "Applications"))
	}
	var list []string
	for _, root := range roots {
		for _, name := range []string{"Google Chrome", "Microsoft Edge", "Chromium"} {
			list = append(list, filepath.Join(root, name+".app", "Contents", "MacOS", name))
		}
	}
	return list
}

func closeBrowserProcess(p *os.Process) { _ = p.Signal(syscall.SIGTERM) }
func openPage(url string) error         { return exec.Command("/usr/bin/open", url).Run() }

const networksetup = "/usr/sbin/networksetup"

// As large as on the loopback device of macOS.
const tunnelMTU = 16384

func gatewayCandidates(parent context.Context) gatewayTable {
	return wifiGateways(parent, false)
}

func menuRouters(parent context.Context) gatewayTable {
	return wifiGateways(parent, true)
}

// getoption returns just the first value of a multi-address option.
// Read one accepted lease so ambiguity cannot turn into a first-responder
// choice. Use its DHCP server only for hotspots without a router option.
func menuDHCPPeers(index int, packet string) gatewayTable {
	var router, server string
	var seenRouter, seenServer, badServer bool
	for _, line := range strings.Split(packet, "\n") {
		name, value, ok := strings.Cut(strings.TrimSpace(line), ":")
		fields := strings.Fields(name)
		if len(fields) == 0 {
			continue
		}
		switch fields[0] {
		case "router":
			if seenRouter || !ok || name != "router (ip_mult)" {
				return nil
			}
			seenRouter = true
			value = strings.TrimSpace(value)
			if value != "" {
				if !strings.HasPrefix(value, "{") || !strings.HasSuffix(value, "}") {
					return nil
				}
				router = strings.TrimSpace(value[1 : len(value)-1])
			}
		case "server_identifier":
			if seenServer || !ok || name != "server_identifier (ip)" {
				badServer = true
			}
			seenServer = true
			server = strings.TrimSpace(value)
		}
	}
	peer := router
	if peer == "" {
		if badServer {
			return nil
		}
		peer = server
	}
	ip := net.ParseIP(peer)
	if !private4(ip) || ip.String() != peer {
		return nil
	}
	// gatewayTable.targets checks the address against this adapter's
	// actual subnet at discovery and again before accepting readiness.
	return gatewayTable{index: {ip}}
}

func wifiGateways(parent context.Context, menu bool) gatewayTable {
	ctx, cancel := context.WithTimeout(parent, 1200*time.Millisecond)
	defer cancel()
	data, err := exec.CommandContext(ctx, networksetup, "-listallhardwareports").Output()
	if err != nil {
		return nil
	}
	var wifi bool
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "Hardware Port:") {
			wifi = strings.TrimSpace(line) == "Hardware Port: Wi-Fi"
		}
		if !wifi || !strings.HasPrefix(line, "Device: en") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 2 {
			return nil
		}
		adapter, err := net.InterfaceByName(fields[1])
		if err != nil {
			return nil
		}
		if menu {
			packet, err := exec.CommandContext(ctx, "/usr/sbin/ipconfig", "getpacket", fields[1]).Output()
			if err != nil {
				return nil
			}
			return menuDHCPPeers(adapter.Index, string(packet))
		}
		var list []net.IP
		for _, key := range []string{"server_identifier", "router"} {
			b, err := exec.CommandContext(ctx, "/usr/sbin/ipconfig", "getoption", fields[1], key).Output()
			if err == nil {
				for _, field := range strings.Fields(string(b)) {
					ip := net.ParseIP(field)
					if ip.To4() != nil && ip.IsPrivate() {
						list = append(list, ip)
					}
				}
			}
		}
		return gatewayTable{adapter.Index: list}
	}
	return nil
}

type macDriver struct{}

func osDriver() proxyDriver       { return macDriver{} }
func (macDriver) slots() []string { return []string{"webproxy", "securewebproxy"} }

func wifiSetting(flag string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, networksetup, append([]string{flag, "Wi-Fi"}, args...)...).Output()
	if err != nil || strings.Contains(string(output), "** Error") {
		return "", errors.New(msg("Check macOS Wi-Fi service permissions or use the default separate browser window.", "macOS Wi-Fi 서비스 설정 권한을 확인하세요. 기본 전용 브라우저 모드도 사용할 수 있습니다"))
	}
	return strings.TrimSpace(string(output)), nil
}

func (macDriver) preflight(address string) error {
	host, _, _ := net.SplitHostPort(address)
	out, err := wifiSetting("-getinfo")
	if err != nil {
		return err
	}
	lines := networkFields(out)
	ip := net.ParseIP(lines["IP address"]).To4()
	m := net.ParseIP(lines["Subnet mask"]).To4()
	if ip == nil || m == nil {
		return settingsConflict
	}
	network := net.IPNet{IP: ip, Mask: net.IPMask(m)}
	prefix, _ := network.Mask.Size()
	if prefix < 16 || !network.Contains(net.ParseIP(host)) {
		return errors.New(msg("Connect to the phone over Wi-Fi and retry.", "Wi-Fi 서비스에 휴대폰을 연결한 뒤 다시 시도하세요"))
	}
	out, err = wifiSetting("-getproxyautodiscovery")
	if err != nil || out != "Auto Proxy Discovery: Off" {
		return settingsConflict
	}
	out, err = wifiSetting("-getautoproxyurl")
	pac := networkFields(out)
	if err != nil || pac["Enabled"] != "No" || (pac["URL"] != "" && pac["URL"] != "(null)") {
		return settingsConflict
	}
	socks, err := macDriver{}.read("socksfirewallproxy")
	if err != nil || socks.Active {
		return settingsConflict
	}
	return nil
}
func (macDriver) read(name string) (proxyOption, error) {
	out, err := wifiSetting("-get" + name)
	if err != nil {
		return proxyOption{}, err
	}
	return parseNetworkProxy(out)
}
func (macDriver) enable(name, addr string) error {
	host, port, _ := net.SplitHostPort(addr)
	_, err := wifiSetting("-set"+name, host, port, "off")
	return err
}
func (macDriver) disable(name string) error {
	_, err := wifiSetting("-set"+name+"state", "off")
	return err
}
