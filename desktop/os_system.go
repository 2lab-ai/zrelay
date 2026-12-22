package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// System mode is explicit. Only a clean, disabled proxy or a disabled address
// left by this app is eligible. Never persist another proxy's settings.
type proxyOption struct {
	Active  bool
	Address string
}
type proxyDriver interface {
	slots() []string
	preflight(string) error
	read(string) (proxyOption, error)
	enable(string, string) error
	disable(string) error
}

type osError struct{ en, ko string }

func (e osError) Error() string { return msg(e.en, e.ko) }

var settingsConflict = osError{"Existing proxy, auto-detection or managed settings take priority. Use the default separate browser window.", "기존 프록시, 자동 검색 또는 관리 설정을 유지합니다. 기본 전용 브라우저 모드를 사용하세요"}
var unsupportedSystem = osError{"System proxy mode is unavailable on this operating system.", "이 운영체제에서는 시스템 프록시 자동 설정을 지원하지 않습니다"}

func osStateDir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	dir = filepath.Join(dir, "zRelay")
	return dir, os.MkdirAll(dir, 0700)
}

func startSystemProxy(host string, port int) (func() error, error) {
	addr, err := osEndpoint(host, port)
	if err != nil {
		return nil, err
	}
	dir, err := osStateDir()
	if err != nil {
		return nil, err
	}
	return configureProxy(osDriver(), dir, addr)
}

const pendingFile = "proxy-pending.json"
const previousFile = "proxy-disabled.json"

func configureProxy(d proxyDriver, dir, address string) (func() error, error) {
	if err := d.preflight(address); err != nil {
		return nil, err
	}
	pending := filepath.Join(dir, pendingFile)
	previous := filepath.Join(dir, previousFile)
	old, _ := os.ReadFile(previous)
	var last string
	_ = json.Unmarshal(old, &last)
	initial := map[string]proxyOption{}
	for _, slot := range d.slots() {
		p, err := d.read(slot)
		if err != nil {
			return nil, err
		}
		if p.Active || p.Address != "" && p.Address != last {
			return nil, settingsConflict
		}
		initial[slot] = p
	}

	// O_EXCL prevents an overlapping session from replacing recovery state.
	f, err := os.OpenFile(pending, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(err, os.ErrExist) {
		return nil, errors.New(msg("A system session is running or needs recovery. Quit the companion before using -restore.", "시스템 세션이 있거나 복구가 필요합니다. 실행 중인 도우미를 종료한 뒤 -restore를 사용하세요"))
	}
	if err != nil {
		return nil, err
	}
	if err = json.NewEncoder(f).Encode(address); err == nil {
		err = f.Sync()
	}
	if ce := f.Close(); err == nil {
		err = ce
	}
	if err != nil {
		os.Remove(pending)
		return nil, err
	}
	restore := func() error { return rollbackProxy(d, dir, address) }
	for _, slot := range d.slots() {
		if got, e := d.read(slot); e != nil || got != initial[slot] {
			err = settingsConflict
		} else if err = d.enable(slot, address); err == nil {
			if got, e = d.read(slot); e != nil || got != (proxyOption{true, address}) {
				err = errors.New(msg("The system did not apply the proxy settings.", "시스템이 프록시 변경을 적용하지 않았습니다"))
			}
		}
		if err != nil {
			if re := restore(); re != nil {
				return nil, fmt.Errorf(msg("%w (restore failed with %v)", "%w (복구 오류 %v)"), err, re)
			}
			return nil, err
		}
	}
	return restore, nil
}

func osRecover() error {
	dir, err := osStateDir()
	if err != nil {
		return err
	}
	return rollbackProxy(osDriver(), dir, "")
}

func rollbackProxy(d proxyDriver, dir, expected string) error {
	filename := filepath.Join(dir, pendingFile)
	raw, err := os.ReadFile(filename)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var addr string
	if json.Unmarshal(raw, &addr) != nil || expected != "" && expected != addr {
		return errors.New(msg("Recovery record mismatch. Check the proxy settings manually.", "현재 프록시와 복구 기록이 다릅니다. 설정을 직접 확인하세요"))
	}
	host, p, _ := net.SplitHostPort(addr)
	port, _ := strconv.Atoi(p)
	if valid, e := osEndpoint(host, port); e != nil || valid != addr {
		return errors.New(msg("Invalid proxy recovery address", "복구 주소가 올바르지 않습니다"))
	}
	var first error
	for _, slot := range d.slots() {
		// Ignore any slot changed by the user while zRelay was running.
		cur, e := d.read(slot)
		if e == nil && cur == (proxyOption{true, addr}) {
			if e = d.disable(slot); e == nil {
				cur, e = d.read(slot)
				if e == nil && cur.Active && cur.Address == addr {
					e = errors.New(msg("The proxy is still active.", "프록시가 아직 활성 상태입니다"))
				}
			}
		}
		if e != nil && first == nil {
			first = e
		}
	}
	if first != nil {
		return fmt.Errorf(msg("Check system settings or try -restore again (%w)", "시스템 설정을 확인하거나 -restore를 다시 실행하세요: %w"), first)
	}
	// networksetup may keep the last server/port visible after disabling.
	return os.Rename(filename, filepath.Join(dir, previousFile))
}

// macOS networksetup text is parsed strictly. Unknown/localized output must
// not be interpreted as a direct, unconfigured connection.
func networkFields(out string) map[string]string {
	fields := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		if k, v, ok := strings.Cut(line, ":"); ok {
			fields[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	return fields
}
func parseNetworkProxy(out string) (proxyOption, error) {
	fields := networkFields(out)
	host, ok := fields["Server"]
	port, err := strconv.Atoi(fields["Port"])
	state := fields["Enabled"]
	if err != nil || !ok || fields["Authenticated Proxy Enabled"] != "0" || (state != "Yes" && state != "No") {
		return proxyOption{}, settingsConflict
	}
	if state == "No" && (host == "" || host == "(null)") && port == 0 {
		return proxyOption{}, nil
	}
	if port < 1 || port > 65535 || host == "" {
		return proxyOption{}, settingsConflict
	}
	return proxyOption{state == "Yes", net.JoinHostPort(host, strconv.Itoa(port))}, nil
}
