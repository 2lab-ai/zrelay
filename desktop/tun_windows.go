package main

import (
	"context"
	"encoding/hex"
	"errors"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/windows"
)

func init() {
	systemTunnelSetup = tunnelSetup{windowsTunnelPreflight, configureWindowsTunnel}
}

// Fixed scripts only. Paths and addresses are environment values, never
// interpolated into PowerShell source. Do not search PATH or load profiles.
func windowsTunnelCommand(parent context.Context, script string, env ...string) error {
	systemDir, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(parent, 25*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(systemDir, "WindowsPowerShell", "v1.0", "powershell.exe"),
		"-NoLogo", "-NonInteractive", "-NoProfile", "-Command", "$ErrorActionPreference='Stop'; "+script)
	cmd.Dir = systemDir
	cmd.Env = append(os.Environ(), env...)
	cmd.Env = append(cmd.Env, "PSModulePath="+filepath.Join(systemDir, "WindowsPowerShell", "v1.0", "Modules"))
	cmd.WaitDelay = time.Second
	if data, err := cmd.CombinedOutput(); err != nil {
		return errors.Join(err, errors.New(strings.TrimSpace(string(data))))
	}
	return nil
}

const verifyWintun = `
$sig = Get-AuthenticodeSignature -LiteralPath $env:ZRELAY_DRIVER
if ($sig.Status -ne 'Valid' -or $sig.SignerCertificate.GetNameInfo('SimpleName',$false) -ne 'WireGuard LLC') {
    throw 'Expected an official signed Wintun library'
}
`

func windowsTunnelPreflight(ctx context.Context, _ phone) (string, error) {
	if !windows.GetCurrentProcessToken().IsElevated() {
		return "", errors.New(msg("Full-device mode needs an administrator terminal.", "전체 기기 모드는 관리자 터미널에서 실행하세요."))
	}
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	dll := filepath.Join(filepath.Dir(exe), "wintun.dll")
	if info, err := os.Lstat(dll); err != nil || !info.Mode().IsRegular() {
		return "", errors.New(msg("Place the official signed wintun.dll for this CPU beside Connect.", "현재 CPU용 공식 서명된 wintun.dll을 Connect와 같은 폴더에 넣으세요."))
	}
	if err := windowsTunnelCommand(ctx, verifyWintun, "ZRELAY_DRIVER="+dll); err != nil {
		return "", err
	}
	return tunnelName()
}

// Apply only to the newly created adapter. No DHCP, DNS or route changes
// are made to any physical network interface. The Wintun handle owns its
// virtual adapter, including the transient ActiveStore routes.
const configureWintun = `
$adapter = Get-NetAdapter -Name $env:ZRELAY_TUN -IncludeHidden
if (@($adapter).Count -ne 1 -or $adapter.Name -ne $env:ZRELAY_TUN) { throw 'Missing Wintun adapter' }
$i = $adapter.ifIndex
foreach ($family in @('IPv4','IPv6')) {
    Set-NetIPInterface -InterfaceIndex $i -AddressFamily $family -NlMtuBytes ([int]$env:ZRELAY_MTU) -InterfaceMetric 1 -DadTransmits 0 -PolicyStore ActiveStore
}
New-NetIPAddress -InterfaceIndex $i -AddressFamily IPv4 -IPAddress $env:ZRELAY_V4 -PrefixLength 32 -PolicyStore ActiveStore | Out-Null
New-NetIPAddress -InterfaceIndex $i -AddressFamily IPv6 -IPAddress $env:ZRELAY_V6 -PrefixLength 128 -PolicyStore ActiveStore | Out-Null
foreach ($prefix in $env:ZRELAY_ROUTES.Split(',')) {
    $via = if ($prefix.Contains(':')) { '::' } else { '0.0.0.0' }
    New-NetRoute -InterfaceIndex $i -DestinationPrefix $prefix -NextHop $via -RouteMetric 1 -PolicyStore ActiveStore | Out-Null
}
Set-DnsClientServerAddress -InterfaceIndex $i -ServerAddresses $env:ZRELAY_DNS
`

const resetWintunDNS = `
$adapter = Get-NetAdapter -Name $env:ZRELAY_TUN -IncludeHidden
if (@($adapter).Count -eq 1 -and $adapter.Name -eq $env:ZRELAY_TUN) {
    Set-DnsClientServerAddress -InterfaceIndex $adapter.ifIndex -ResetServerAddresses
}
`

func windowsTunnelEnvironment(name string, dns netip.Addr) ([]string, error) {
	if len(name) != 15 || !strings.HasPrefix(name, "zrl") {
		return nil, errors.New("unexpected Wintun adapter name")
	}
	if _, err := hex.DecodeString(name[3:]); err != nil {
		return nil, errors.New("unexpected Wintun adapter name")
	}
	return []string{
		"ZRELAY_TUN=" + name, "ZRELAY_DNS=" + dns.String(),
		"ZRELAY_MTU=" + strconv.Itoa(systemTunnelMTU), "ZRELAY_V4=" + tunnelSource4IP,
		"ZRELAY_V6=" + tunnelSource6IP, "ZRELAY_ROUTES=" + strings.Join(tunnelPrefixes[:], ","),
	}, nil
}

func configureWindowsTunnel(ctx context.Context, name string, _ phone, dns netip.Addr) (func() error, error) {
	env, err := windowsTunnelEnvironment(name, dns)
	if err != nil {
		return nil, err
	}
	restore := func() error {
		return windowsTunnelCommand(context.Background(), resetWintunDNS, env[0])
	}
	err = windowsTunnelCommand(ctx, configureWintun, env...)
	return restore, err
}
