package main

import (
	"bufio"
	"context"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
	"syscall"
)

func browserPaths() []string {
	return []string{
		"/usr/bin/google-chrome-stable", "/usr/bin/google-chrome",
		"/usr/bin/chromium", "/usr/bin/chromium-browser",
		"/usr/bin/microsoft-edge-stable", "/usr/bin/microsoft-edge",
	}
}

func closeBrowserProcess(p *os.Process) { _ = p.Signal(syscall.SIGTERM) }

func gatewayCandidates(_ context.Context) gatewayTable {
	f, err := os.Open("/proc/net/route")
	if err != nil {
		return nil
	}
	defer f.Close()
	devices, err := net.Interfaces()
	if err != nil {
		return nil
	}
	return linuxGateways(f, devices)
}

// Linux exposes routes per device even when another link has a lower metric.
// Only use an active default gateway. Broadcast still works without a route.
func linuxGateways(routes io.Reader, devices []net.Interface) gatewayTable {
	indices := make(map[string]int)
	for _, device := range devices {
		indices[device.Name] = device.Index
	}
	out := make(gatewayTable)
	scanner := bufio.NewScanner(routes)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 8 || fields[1] != "00000000" || fields[7] != "00000000" || len(fields[2]) != 8 {
			continue
		}
		index, ok := indices[fields[0]]
		flags, err := strconv.ParseUint(fields[3], 16, 32)
		const required = syscall.RTF_UP | syscall.RTF_GATEWAY
		if !ok || err != nil || flags&required != required || flags&syscall.RTF_REJECT != 0 {
			continue
		}
		// /proc/net/route stores IPv4 in little-endian order on amd64 and arm64.
		raw, err := strconv.ParseUint(fields[2], 16, 32)
		ip := net.IPv4(byte(raw), byte(raw>>8), byte(raw>>16), byte(raw>>24))
		if err == nil && private4(ip) {
			out[index] = append(out[index], ip)
		}
	}
	return out
}
