package main

import (
	"errors"
	"fmt"
	"net"
	"net/netip"

	"golang.org/x/sys/windows"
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
		return err
	}
	for _, route := range routes {
		dst := route.DestinationPrefix.Prefix()
		// Preserve defaults on ordinary adapters. Never compete with a
		// virtual default route or existing split-default VPN routes.
		if dst.Bits() == 0 {
			iface, err := route.InterfaceLUID.Interface()
			if err != nil {
				return err
			}
			if iface.OperStatus == winipcfg.IfOperStatusUp &&
				iface.InterfaceAndOperStatusFlags&winipcfg.IAOSFHardwareInterface == 0 {
				return windowsRouteConflict
			}
		} else if dst.Bits() == 1 || (!dst.Addr().Is4() && dst.Bits() <= 3 &&
			dst.Contains(netip.MustParseAddr("2000::"))) {
			return windowsRouteConflict
		}
	}
	servers, err := tun.DNS()
	if err != nil {
		return err
	}
	for _, s := range servers {
		if s.Unmap().Is4() {
			return windowsRouteConflict
		}
	}
	return nil
}

func checkWindowsEgress(ip netip.Addr, index int) error {
	var actual uint32
	if err := windows.GetBestInterfaceEx(&windows.SockaddrInet4{Addr: ip.As4()}, &actual); err != nil {
		return err
	}
	if int(actual) != index {
		return windowsRouteConflict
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

// The caller creates a dedicated Wintun adapter for this session. Use its
// LUID for mutations so a recycled interface index cannot redirect cleanup.
func setupRoutes(name string, p phone) (cleanup func() error, err error) {
	peer, err := netip.ParseAddr(p.host)
	if name != "zRelay" || err != nil || !peer.Is4() || !peer.IsPrivate() || p.link.index <= 0 || !networks().contains(p) {
		return nil, windowsRouteConflict
	}
	if err = checkWindowsEgress(peer, p.link.index); err != nil {
		return nil, err
	}
	adapter, err := net.InterfaceByName(name)
	if err != nil {
		return nil, err
	}
	luid, err := winipcfg.LUIDFromIndex(uint32(adapter.Index))
	if err != nil {
		return nil, err
	}
	iface, err := luid.Interface()
	if err != nil {
		return nil, err
	}
	if iface.Alias() != name || iface.Type != winipcfg.IfTypePropVirtual || adapter.Index == p.link.index {
		return nil, windowsRouteConflict
	}
	if err = windowsRoutePreflight(luid); err != nil {
		return nil, err
	}

	var undo windowsRouteUndo
	defer func() {
		if err != nil {
			err = errors.Join(err, undo.restore())
		}
	}()
	for _, raw := range []string{"198.18.0.1/30", "fd7a:7265:6c61:7900::1/64"} {
		addr := netip.MustParsePrefix(raw)
		family := winipcfg.AddressFamily(windows.AF_INET)
		if addr.Addr().Is6() {
			family = windows.AF_INET6
		}
		original, e := luid.IPInterface(family)
		if e != nil {
			return nil, e
		}
		config := *original
		config.NLMTU, config.DadTransmits = uint32(tunnelMTU), 0
		config.UseAutomaticMetric, config.Metric = false, 1
		if e = config.Set(); e != nil {
			return nil, fmt.Errorf("Wintun MTU: %w", e)
		}
		undo = append(undo, original.Set)
		if e = luid.AddIPAddress(addr); e != nil {
			return nil, fmt.Errorf("Wintun IP: %w", e)
		}
		undo = append(undo, func() error { return luid.DeleteIPAddress(addr) })
	}
	for _, raw := range []string{"0.0.0.0/1", "128.0.0.0/1", "2000::/3"} {
		dst := netip.MustParsePrefix(raw)
		hop := netip.IPv4Unspecified()
		if dst.Addr().Is6() {
			hop = netip.IPv6Unspecified()
		}
		if err = luid.AddRoute(dst, hop, 0); err != nil {
			return nil, fmt.Errorf("Wintun route: %w", err)
		}
		undo = append(undo, func() error { return luid.DeleteRoute(dst, hop) })
	}
	// More specific on-link routes must still win for the phone. Neither
	// DNS server may be routed through another adapter's static route.
	if err = checkWindowsEgress(peer, p.link.index); err != nil {
		return nil, err
	}
	for _, ip := range []string{"1.1.1.1", "1.0.0.1"} {
		if err = checkWindowsEgress(netip.MustParseAddr(ip), adapter.Index); err != nil {
			return nil, err
		}
	}
	if err = windowsTunnelDNS(iface.InterfaceGUID, "1.1.1.1,1.0.0.1"); err != nil {
		return nil, fmt.Errorf("%w: %w", routeDNSError, err)
	}
	undo = append(undo, func() error { return windowsTunnelDNS(iface.InterfaceGUID, "") })
	return undo.restore, nil
}
