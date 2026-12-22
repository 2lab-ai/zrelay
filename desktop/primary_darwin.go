package main

import (
	"context"
	"errors"
	"flag"
	"net"
	"net/netip"
	"strings"
	"sync"
	"time"
)

const macPeer = "198.18.0.2"

var macPrimaryError = osError{
	"Could not confirm the temporary default route. Check that the phone’s Wi-Fi is this Mac’s default network.",
	"임시 기본 경로를 확인하지 못했습니다. 휴대전화 Wi-Fi가 이 Mac의 기본 네트워크인지 확인하세요.",
}
var macRestoreError = osError{
	"Could not confirm removal of the temporary default route. Check the active network in macOS.",
	"임시 기본 경로 해제를 확인하지 못했습니다. macOS에서 활성 네트워크를 확인하세요.",
}

func init() {
	flag.BoolVar(&macPrimaryRequested, "mac-primary", false, msg("All apps: make this tunnel the temporary IPv4 default for interface-bound applications", "모든 앱에서 이 터널을 임시 IPv4 기본 경로로 사용합니다"))
	startPrimary = func(ctx context.Context, name string, p phone) (func() error, func() bool, error) {
		wifi, err := net.InterfaceByIndex(p.link.index)
		if err != nil {
			return nil, nil, macConflict
		}
		closeRoute, err := macStartPrimary(ctx, name, wifi.Name, p.host)
		if err != nil {
			return nil, nil, err
		}
		if !macWaitDNS(ctx) || !primaryIsActive(macRunTool, name, wifi.Name, p.host) {
			return nil, nil, errors.Join(macDNSError, rollbackResult(closeRoute()))
		}
		return closeRoute, func() bool {
			return primaryIsActive(macRunTool, name, wifi.Name, p.host)
		}, nil
	}
}

// A destination lookup alone is not sufficient: a pair of /1s can hide
// the actual /0 used by programs that select an interface before dialing.
type macGateway struct{ name, router string }

func macGatewayTable(run macRun) (macGateway, error) {
	out, err := run(macNetstat, "-rn", "-f", "inet")
	if err != nil {
		return macGateway{}, err
	}
	var g macGateway
	header := false
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) < 4 {
			continue
		}
		if f[0] == "Destination" && f[1] == "Gateway" && f[2] == "Flags" && f[3] == "Netif" {
			header = true
			continue
		}
		if !header || f[0] != "default" || strings.Contains(f[2], "I") {
			continue
		}
		ip, err := netip.ParseAddr(f[1])
		if g.name != "" || !strings.Contains(f[2], "U") || !strings.Contains(f[2], "G") || strings.ContainsAny(f[2], "RB") || err != nil || !ip.Is4() {
			return macGateway{}, macConflict
		}
		g = macGateway{f[3], f[1]}
	}
	if !header {
		return macGateway{}, macConflict
	}
	return g, nil
}

func macLinked(run macRun, ip, device string) bool {
	out, err := run(macRoute, "-n", "get", "-inet", ip)
	return err == nil && networkFields(out)["interface"] == device
}

func primaryIsActive(run macRun, name, wifi, host string) bool {
	g, err := macGatewayTable(run)
	return err == nil && g == (macGateway{name, macPeer}) && macLinked(run, host, wifi)
}

func macStartPrimary(ctx context.Context, name, wifi, host string) (func() error, error) {
	return macInstallPrimary(ctx, name, wifi, host, macRunTool, macTemporaryValue, 3*time.Second)
}

type macPublish func(key, fields string) (func() error, error)

func macInstallPrimary(ctx context.Context, name, wifi, host string, run macRun, publish macPublish, wait time.Duration) (func() error, error) {
	if !macUTUN.MatchString(name) || !strings.HasPrefix(wifi, "en") {
		return nil, macConflict
	}
	g, err := macGatewayTable(run)
	// Only displace a default already going to the approved phone.
	if err != nil || g != (macGateway{wifi, host}) || !macLinked(run, host, wifi) || !macLinked(run, macPeer, name) {
		return nil, macConflict
	}
	info, err := run(macIfconfig, "-v", name)
	if err != nil || !strings.Contains(info, "inet "+macV4+" --> "+macPeer+" ") || networkFields(info)["effective interface"] != "" {
		return nil, macConflict
	}
	id, err := challengeNonce()
	if err != nil {
		return nil, err
	}
	// Let configd rank and restore the physical service. The peer provides
	// a real gateway, which a bare interface route would not supply.
	key := "State:/Network/Service/ai.twolab.zrelay." + name + "." + id + "/IPv4"
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	closeValue, err := publish(key, "d.add InterfaceName "+name+"\nd.add Addresses * "+macV4+
		"\nd.add DestAddresses * "+macPeer+"\nd.add Router "+macPeer+"\nd.add OverridePrimary # 1\n")
	if err != nil {
		return nil, errors.Join(macPrimaryError, err)
	}
	stop := sync.OnceValue(func() error {
		e := closeValue()
		// A different network may own the default by now. Never overwrite it.
		end := time.Now().Add(wait)
		for {
			now, readErr := macGatewayTable(run)
			if readErr == nil && now.name != name && (now.name != "" || !macLinked(run, host, wifi)) {
				// The value ends with the process that owns it, even if that
				// process failed. The route table confirms that it is gone.
				return nil
			}
			if time.Now().After(end) {
				return errors.Join(e, macRestoreError)
			}
			time.Sleep(100 * time.Millisecond)
		}
	})
	end := time.Now().Add(wait)
	for {
		if ctx.Err() == nil && primaryIsActive(run, name, wifi, host) {
			return stop, nil
		}
		if time.Now().After(end) {
			return nil, errors.Join(macPrimaryError, ctx.Err(), rollbackResult(stop()))
		}
		select {
		case <-ctx.Done():
			return nil, errors.Join(ctx.Err(), rollbackResult(stop()))
		case <-time.After(100 * time.Millisecond):
		}
	}
}
