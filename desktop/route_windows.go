package main

import (
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"time"

	"github.com/2lab-ai/zrelay/desktop/internal/winroute"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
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

var routeDNSError = errors.New("Wintun DNS")

// windowsRoutePreflight finds another VPN in the way. ipv6 is false if the
// IPv6 default belongs to a virtual adapter that does not carry IPv4. zRelay
// then leaves IPv6 alone.
func windowsRoutePreflight(tun winipcfg.LUID, phoneIndex uint32) (ipv6 bool, err error) {
	table, err := winipcfg.GetIPForwardTable2(windows.AF_UNSPEC)
	if err != nil {
		return false, routeIssue(winroute.Table, 0, err)
	}
	var routes []windowsRoute
	for _, row := range table {
		dst := row.DestinationPrefix.Prefix()
		if row.InterfaceLUID == tun || !takesInternet(dst) {
			continue
		}
		iface, err := row.InterfaceLUID.Interface()
		if windowsPending(err) {
			continue // The adapter went away after the table was read.
		}
		if err != nil {
			return false, routeIssue(winroute.Table, row.InterfaceIndex, err)
		}
		switch iface.OperStatus {
		case winipcfg.IfOperStatusDown, winipcfg.IfOperStatusNotPresent, winipcfg.IfOperStatusLowerLayerDown:
			continue // Windows does not use this route.
		}
		route := windowsRoute{dst: dst, index: row.InterfaceIndex, metric: uint64(row.Metric)}
		family := winipcfg.AddressFamily(windows.AF_INET)
		if dst.Addr().Is6() {
			family = windows.AF_INET6
		}
		if ip, err := row.InterfaceLUID.IPInterface(family); err == nil {
			route.metric += uint64(ip.Metric)
		}
		if dst.Bits() == 0 {
			route.ordinary = row.InterfaceIndex == phoneIndex ||
				iface.InterfaceAndOperStatusFlags&winipcfg.IAOSFHardwareInterface != 0 ||
				iface.TunnelType == winipcfg.TunnelTypeTeredo || iface.TunnelType == winipcfg.TunnelType6to4 ||
				hyperVSwitch(iface.InterfaceGUID)
		}
		routes = append(routes, route)
	}
	if ipv6, err = judgeWindowsRoutes(routes); err != nil {
		return false, err
	}
	servers, err := tun.DNS()
	if err != nil {
		return false, routeIssue(winroute.Resolver, 0, err)
	}
	for _, s := range servers {
		if s.Unmap().Is4() {
			return false, routeIssue(winroute.Resolver, 0, windowsRouteConflict)
		}
	}
	return ipv6, nil
}

const networkAdapters = `SYSTEM\CurrentControlSet\Control\Class\{4d36e972-e325-11ce-bfc1-08002be10318}`

// hyperVSwitch recognizes the adapter through which Windows itself uses a
// Hyper-V switch. It stands for the physical adapter behind the switch. The
// driver ID does not depend on the language, and only administrators can
// write this key.
func hyperVSwitch(guid windows.GUID) bool {
	class, err := registry.OpenKey(registry.LOCAL_MACHINE, networkAdapters, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return false
	}
	defer class.Close()
	names, _ := class.ReadSubKeyNames(-1)
	for _, name := range names {
		key, err := registry.OpenKey(class, name, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		id, _, _ := key.GetStringValue("NetCfgInstanceId")
		driver, _, _ := key.GetStringValue("ComponentId")
		key.Close()
		if strings.EqualFold(id, guid.String()) {
			return strings.EqualFold(driver, "vms_mp")
		}
	}
	return false
}

// windowsIPv6Off is true if no connected network of this laptop uses IPv6.
// Then nothing can bypass a tunnel without IPv6.
func windowsIPv6Off() bool {
	table, err := winipcfg.GetIPInterfaceTable(windows.AF_INET6)
	if windowsPending(err) {
		return true
	}
	if err != nil {
		return false
	}
	for _, row := range table {
		if !row.Connected {
			continue
		}
		iface, err := row.InterfaceLUID.Interface()
		if windowsPending(err) {
			continue
		}
		if err != nil || iface.Type != winipcfg.IfTypeSoftwareLoopback {
			return false
		}
	}
	return true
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

// stillWindowsError drops the error of an undo step if its setting is gone,
// alone or with the adapter.
func stillWindowsError(err error, adapter func() error) error {
	if err == nil || windowsPending(err) || windowsPending(adapter()) {
		return nil
	}
	return err
}

// Both IP families must be ready on the adapter we opened, unless IPv6 is
// off on this laptop. Retrying a read never repeats a successful mutation or
// touches a different adapter.
func windowsReady(luid winipcfg.LUID, name string, phoneIndex uint32) (ready *winipcfg.MibIfRow2, ipv6 bool, err error) {
	err = awaitWindowsRoute(func() error {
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
		_, e = luid.IPInterface(windows.AF_INET6)
		if ipv6 = e == nil; !ipv6 && !(windowsPending(e) && windowsIPv6Off()) {
			return routeIssue(winroute.Interface6, idx, e)
		}
		ready = iface
		return nil
	}, windowsPending, time.Sleep)
	return ready, ipv6, err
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
	iface, ipv6, err := windowsReady(luid, target.name, phoneIndex)
	if err != nil {
		return nil, err
	}
	idx := iface.InterfaceIndex
	if err = checkWindowsEgress(peer, phoneIndex, winroute.Peer); err != nil {
		return nil, err
	}
	free, err := windowsRoutePreflight(luid, phoneIndex)
	if err != nil {
		return nil, err
	}
	ipv6 = ipv6 && free

	var undo windowsRouteUndo
	// Every setting is on this adapter and goes away with it.
	later := func(step func() error) {
		undo = append(undo, func() error { return stillWindowsError(step(), func() error { _, e := luid.Interface(); return e }) })
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, rollbackResult(undo.restore()))
		}
	}()
	for _, raw := range []string{"198.18.0.1/30", "fd7a:7265:6c61:7900::1/64"} {
		addr := netip.MustParsePrefix(raw)
		if addr.Addr().Is6() && !ipv6 {
			continue
		}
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
		later(original.Set)
		if e = luid.AddIPAddress(addr); e != nil {
			return nil, routeIssue(addressStage, idx, e)
		}
		later(func() error { return luid.DeleteIPAddress(addr) })
	}
	for _, raw := range []string{"0.0.0.0/1", "128.0.0.0/1", "2000::/3"} {
		dst := netip.MustParsePrefix(raw)
		if dst.Addr().Is6() && !ipv6 {
			continue
		}
		hop := netip.IPv4Unspecified()
		stage := winroute.Route4
		if dst.Addr().Is6() {
			hop = netip.IPv6Unspecified()
			stage = winroute.Route6
		}
		if err = luid.AddRoute(dst, hop, 0); err != nil {
			return nil, routeIssue(stage, idx, err)
		}
		later(func() error { return luid.DeleteRoute(dst, hop) })
	}
	if err = windowsVerifyPaths(peer, phoneIndex, idx, checkWindowsEgress, time.Sleep); err != nil {
		return nil, err
	}
	if err = windowsTunnelDNS(iface.InterfaceGUID, "1.1.1.1,1.0.0.1"); err != nil {
		return nil, fmt.Errorf("%w: %w", routeDNSError, err)
	}
	later(func() error { return windowsTunnelDNS(iface.InterfaceGUID, "") })
	return undo.restore, nil
}
