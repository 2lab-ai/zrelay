package main

import (
	"errors"
	"fmt"
	"net/netip"
	"time"

	"github.com/2lab-ai/zrelay/desktop/internal/winroute"
	"golang.org/x/sys/windows"
	"golang.zx2c4.com/wireguard/tun"
	"golang.zx2c4.com/wireguard/windows/tunnel/winipcfg"
)

type windowsRouteUndo []func() error

func (steps *windowsRouteUndo) restore() error {
	var err error
	for i := len(*steps) - 1; i >= 0; i-- {
		err = errors.Join(err, (*steps)[i]())
	}
	*steps = nil
	return err
}

var windowsRouteConflict = errors.New(msg(
	"Check the Wi-Fi link and disconnect conflicting VPNs before enabling full routing.",
	"Wi-Fi 연결을 확인하고 충돌하는 VPN을 종료한 뒤 전체 연결을 켜세요."))

var routeDNSError = errors.New("Wintun DNS")

func windowsRoutePreflight(tun winipcfg.LUID) error {
	routes, err := winipcfg.GetIPForwardTable2(windows.AF_UNSPEC)
	if err != nil {
		return routeIssue(winroute.Table, 0, err)
	}
	for _, route := range routes {
		dst := route.DestinationPrefix.Prefix()
		// Preserve defaults on ordinary adapters. Never compete with a
		// virtual default route or existing split-default VPN routes.
		if dst.Bits() == 0 {
			iface, err := route.InterfaceLUID.Interface()
			if err != nil {
				return routeIssue(winroute.Table, route.InterfaceIndex, err)
			}
			if iface.OperStatus == winipcfg.IfOperStatusUp &&
				iface.InterfaceAndOperStatusFlags&winipcfg.IAOSFHardwareInterface == 0 {
				return routeIssue(winroute.VirtualDefault, route.InterfaceIndex, windowsRouteConflict)
			}
		} else if dst.Bits() == 1 || (!dst.Addr().Is4() && dst.Bits() <= 3 &&
			dst.Contains(netip.MustParseAddr("2000::"))) {
			return routeIssue(winroute.SplitDefault, route.InterfaceIndex, windowsRouteConflict)
		}
	}
	servers, err := tun.DNS()
	if err != nil {
		return routeIssue(winroute.Resolver, 0, err)
	}
	for _, s := range servers {
		if s.Unmap().Is4() {
			return routeIssue(winroute.Resolver, 0, windowsRouteConflict)
		}
	}
	return nil
}

func checkWindowsEgress(ip netip.Addr, index uint32, stage string) error {
	var actual uint32
	if err := windows.GetBestInterfaceEx(&windows.SockaddrInet4{Addr: ip.As4()}, &actual); err != nil {
		return routeIssue(stage, 0, err)
	}
	if actual != index {
		return routeIssue(stage, actual, windowsRouteConflict)
	}
	return nil
}

// Set only the IPv4 nameserver list on the new adapter. Leave search
// suffixes, other adapters and machine-wide resolver policies alone.
func windowsTunnelDNS(guid windows.GUID, servers string) error {
	value, err := windows.UTF16PtrFromString(servers)
	if err != nil {
		return err
	}
	return winipcfg.SetInterfaceDnsSettings(guid, &winipcfg.DnsInterfaceSettings{
		Version:    winipcfg.DnsInterfaceSettingsVersion1,
		Flags:      winipcfg.DnsInterfaceSettingsFlagNameserver,
		NameServer: value,
	})
}

func windowsPending(err error) bool {
	return errors.Is(err, windows.ERROR_NOT_FOUND) || errors.Is(err, windows.ERROR_FILE_NOT_FOUND)
}

// Both IP families must be ready on the adapter we opened. Retrying a
// read never repeats a successful mutation or touches a different adapter.
func windowsReady(luid winipcfg.LUID, name string, phoneIndex uint32) (*winipcfg.MibIfRow2, error) {
	var ready *winipcfg.MibIfRow2
	err := awaitWindowsRoute(func() error {
		iface, e := luid.Interface()
		if e != nil {
			return routeIssue(winroute.Adapter, 0, e)
		}
		idx := iface.InterfaceIndex
		if iface.InterfaceLUID != luid || iface.Alias() != name || iface.Type != winipcfg.IfTypePropVirtual || idx == 0 || idx == phoneIndex {
			return routeIssue(winroute.Adapter, idx, windowsRouteConflict)
		}
		if _, e = luid.IPInterface(windows.AF_INET); e != nil {
			return routeIssue(winroute.Interface4, idx, e)
		}
		if _, e = luid.IPInterface(windows.AF_INET6); e != nil {
			return routeIssue(winroute.Interface6, idx, e)
		}
		ready = iface
		return nil
	}, windowsPending, time.Sleep)
	return ready, err
}

// A route may be visible to the table before best-interface lookups use it.
// Fail closed if another adapter still wins. A change to the phone path is
// never a reason to wait with the temporary routes installed.
func windowsVerifyPaths(peer netip.Addr, phoneIndex, index uint32, check func(netip.Addr, uint32, string) error, pause func(time.Duration)) error {
	return awaitWindowsRoute(func() error {
		if err := check(peer, phoneIndex, winroute.Peer); err != nil {
			return err
		}
		for _, ip := range []string{"1.1.1.1", "1.0.0.1"} {
			if err := check(netip.MustParseAddr(ip), index, winroute.DNSPath); err != nil {
				return err
			}
		}
		return nil
	}, func(err error) bool {
		var issue windowsRouteIssue
		return errors.As(err, &issue) && issue.detail.Stage == winroute.DNSPath &&
			(errors.Is(err, windowsRouteConflict) || windowsPending(err) || errors.Is(err, windows.ERROR_NETWORK_UNREACHABLE) || errors.Is(err, windows.ERROR_HOST_UNREACHABLE))
	}, pause)
}

func setupRoutes(target routeDevice, p phone) (cleanup func() error, err error) {
	peer, err := netip.ParseAddr(p.host)
	if target.name != "zRelay" || err != nil || !peer.Is4() || !peer.IsPrivate() || p.link.index <= 0 || !networks().contains(p) {
		return nil, routeIssue(winroute.Link, 0, windowsRouteConflict)
	}
	dev, ok := target.device.(*tun.NativeTun)
	if !ok || dev == nil {
		return nil, routeIssue(winroute.Adapter, 0, windowsRouteConflict)
	}
	luid := winipcfg.LUID(dev.LUID())
	if luid == 0 {
		return nil, routeIssue(winroute.Adapter, 0, windowsRouteConflict)
	}
	phoneIndex := uint32(p.link.index)
	iface, err := windowsReady(luid, target.name, phoneIndex)
	if err != nil {
		return nil, err
	}
	idx := iface.InterfaceIndex
	if err = checkWindowsEgress(peer, phoneIndex, winroute.Peer); err != nil {
		return nil, err
	}
	if err = windowsRoutePreflight(luid); err != nil {
		return nil, err
	}

	var undo windowsRouteUndo
	defer func() {
		if err != nil {
			err = errors.Join(err, rollbackResult(undo.restore()))
		}
	}()
	for _, raw := range []string{"198.18.0.1/30", "fd7a:7265:6c61:7900::1/64"} {
		addr := netip.MustParsePrefix(raw)
		family := winipcfg.AddressFamily(windows.AF_INET)
		ipStage, configStage, addressStage := winroute.Interface4, winroute.Config4, winroute.Address4
		if addr.Addr().Is6() {
			family = windows.AF_INET6
			ipStage, configStage, addressStage = winroute.Interface6, winroute.Config6, winroute.Address6
		}
		original, e := luid.IPInterface(family)
		if e != nil {
			return nil, routeIssue(ipStage, idx, e)
		}
		config := *original
		config.NLMTU, config.DadTransmits = uint32(tunnelMTU), 0
		config.UseAutomaticMetric, config.Metric = false, 1
		if e = config.Set(); e != nil {
			return nil, routeIssue(configStage, idx, e)
		}
		undo = append(undo, original.Set)
		if e = luid.AddIPAddress(addr); e != nil {
			return nil, routeIssue(addressStage, idx, e)
		}
		undo = append(undo, func() error { return luid.DeleteIPAddress(addr) })
	}
	for _, raw := range []string{"0.0.0.0/1", "128.0.0.0/1", "2000::/3"} {
		dst := netip.MustParsePrefix(raw)
		hop := netip.IPv4Unspecified()
		stage := winroute.Route4
		if dst.Addr().Is6() {
			hop = netip.IPv6Unspecified()
			stage = winroute.Route6
		}
		if err = luid.AddRoute(dst, hop, 0); err != nil {
			return nil, routeIssue(stage, idx, err)
		}
		undo = append(undo, func() error { return luid.DeleteRoute(dst, hop) })
	}
	if err = windowsVerifyPaths(peer, phoneIndex, idx, checkWindowsEgress, time.Sleep); err != nil {
		return nil, err
	}
	if err = windowsTunnelDNS(iface.InterfaceGUID, "1.1.1.1,1.0.0.1"); err != nil {
		return nil, fmt.Errorf("%w: %w", routeDNSError, err)
	}
	undo = append(undo, func() error { return windowsTunnelDNS(iface.InterfaceGUID, "") })
	return undo.restore, nil
}
