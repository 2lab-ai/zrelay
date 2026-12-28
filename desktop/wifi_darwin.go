package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const menuScript = `on run argv
 activate
 set choices to {item 2 of argv, item 3 of argv, item 4 of argv}
 return button returned of (display dialog (item 1 of argv) with title "zRelay Connect" buttons choices default button 3 cancel button 1)
end run`
const codeScript = `on run argv
 activate
 return text returned of (display dialog (item 1 of argv) with title "zRelay Connect" default answer "")
end run`
const infoScript = `on run argv
 activate
 display dialog (item 1 of argv) with title "zRelay Connect" buttons {"OK"} default button 1
end run`

const noticeScript = `on run argv
 display notification (item 1 of argv) with title "zRelay Connect"
end run`

func newMacMenu(dir string) (*macMenu, error) {
	key, fingerprint, err := macIdentity(dir)
	if err != nil {
		return nil, err
	}
	return &macMenu{
		fingerprint: fingerprint,
		register:    register,
		verifyCode:  verifyShortCode,
		approve: func(ctx context.Context, p phone) (bool, error) {
			return requestMacApproval(ctx, p, key)
		},
		prove:  requestProof,
		launch: launchMenuTunnel,
	}, nil
}

func launchWifi(ctx context.Context, p phone) (func() error, error) {
	if !p.full || !laptopApproved(ctx, p) {
		return nil, registrationError{fullUnavailable}
	}
	return startNetworkHelper(ctx, p, func(exe, port, hash string) error {
		return runElevated(exe, port, hash, false)
	}, helperEvents{state: func(ready bool) {
		text := msg("Disconnected. Open zRelay.command to reconnect.", "연결이 해제됐습니다. zRelay.command에서 다시 연결할 수 있습니다.")
		if ready {
			text = msg("All apps connected · TCP, UDP and ping", "모든 앱 연결 완료 · TCP, UDP, ping")
		}
		go func() { _, _ = macDialog(ctx, noticeScript, text) }()
	}})
}

func macDialog(ctx context.Context, script string, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, "/usr/bin/osascript", append([]string{"-e", script, "--"}, args...)...).Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && strings.Contains(string(exit.Stderr), "(-128)") {
			return "", context.Canceled
		}
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func isWifiItem(item *loginReceipt) bool {
	if item == nil {
		return false
	}
	b, err := wifiBytes(item.Exe, item.Lang)
	return err == nil && item.Digest == sha256.Sum256(b)
}

func wifiEntry(args []string) (bool, error) {
	setup := len(args) == 1 && args[0] == "--wifi-setup"
	if !setup && (len(args) != 3 || args[0] != "--wifi-run" || args[1] != "-lang" || (args[2] != "ko" && args[2] != "en")) {
		return true, os.ErrInvalid
	}
	if setup {
		if loc, _ := exec.Command("/usr/bin/defaults", "read", "-g", "AppleLocale").Output(); strings.HasPrefix(string(loc), "ko") {
			language = "ko"
		}
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return true, err
	}
	item, err := osLoginFile()
	if err != nil {
		return true, err
	}
	exe, err := os.Executable()
	if err != nil {
		return true, err
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return true, err
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer cancel()
	cfg := loginConfig{filepath.Join(dir, "zRelay"), item}
	if !setup {
		return true, cfg.watchWifi(ctx, exe)
	}
	handled, err := cfg.setupWifi(ctx, exe)
	if errors.Is(err, context.Canceled) {
		return true, nil
	}
	if err != nil {
		_, _ = macDialog(ctx, infoScript, err.Error())
	}
	return handled, err
}

func (cfg loginConfig) pairWifi(ctx context.Context) error {
	path := cfg.file("phone.sha256")
	if pin, err := readPin(path); err != nil || pin != "" {
		return err
	}
	value, err := macDialog(ctx, codeScript, msg("Turn on All apps on your phone and join its Wi-Fi. Enter the 12-character phone code. The phone shows it under Wi-Fi password and addresses. Do not enter a password.", "휴대폰에서 모든 앱을 켜고 그 Wi-Fi에 연결하세요. 휴대폰의 ‘Wi-Fi 암호와 주소’에 있는 휴대폰 코드 12자리를 입력하세요. 암호는 입력하지 마세요."))
	if err != nil {
		return err
	}
	code := parseCode(value)
	if code == "" {
		return errors.New(msg("Check the phone code (12 characters, 0–9 and A–F).", "휴대폰 코드 12자리(숫자와 A~F)를 확인하세요."))
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	m := &monitor{links: networks, wake: make(chan struct{}, 1)}
	replies := make(chan observation, 16)
	go m.discover(ctx, nil, replies)
	for {
		select {
		case <-ctx.Done():
			return errors.New(msg("Check the phone code, All apps on the phone and Local Network permission on the Mac, then try again.", "휴대폰 코드와 휴대폰의 모든 앱 설정, Mac의 로컬 네트워크 권한을 확인하고 다시 시도하세요."))
		case q := <-replies:
			links := m.links()
			if !q.liveness && q.full && !elapsed(time.Now(), q.at, 3*time.Second) && len(q.pin) == 64 && strings.HasPrefix(q.pin, code) && links.contains(q.phone) && httpProof(ctx, q.phone, links[q.link]) && m.links().contains(q.phone) {
				return savePin(path, q.pin)
			}
		}
	}
}

func (cfg loginConfig) setupWifi(ctx context.Context, exe string) (bool, error) {
	r, err := cfg.read()
	if err != nil {
		return true, err
	}
	domain := "gui/" + strconv.Itoa(os.Getuid())
	target := domain + "/" + loginLabel
	cancel := msg("Cancel", "취소")
	if r != nil {
		if !isWifiItem(r) {
			return true, errors.New(msg("Browser login is enabled. Run ./zRelay-Connect -autostart disable first.", "브라우저 자동 시작이 켜져 있습니다. 먼저 ./zRelay-Connect -autostart disable 을 실행하세요."))
		}
		disable, again := msg("Disable", "자동 해제"), msg("Reconnect", "다시 연결")
		choice, err := macDialog(ctx, menuScript, msg("Reconnect all apps now, or stop and remove automatic connection?", "모든 앱을 다시 연결하거나 자동 연결을 중지하고 해제할 수 있습니다."), cancel, disable, again)
		if err != nil {
			return true, err
		}
		switch choice {
		case disable:
			if err = cfg.manage("disable", r.Lang); err != nil {
				return true, err
			}
			_ = exec.Command("/bin/launchctl", "bootout", target).Run()
			return true, nil
		case again:
			if r.Exe != exe {
				return true, loginConflict(cfg.item)
			}
			if active, err := cfg.running(); err != nil {
				return true, err
			} else if active {
				return true, cfg.signal("reconnect")
			}
		default:
			return true, nil
		}
	} else {
		once, setup := msg("Just once", "이번만"), msg("Set up automatically", "자동 설정")
		choice, err := macDialog(ctx, menuScript, msg("At login, look for your paired phone. The first connection installs a network helper with administrator permission. It sets temporary network routes and Cloudflare DNS and does not ask again. Keep this folder in ~/Applications. Open this file again to disable.", "로그인할 때 등록한 휴대폰을 탐색합니다. 처음 연결할 때 관리자 권한으로 네트워크 도우미를 설치합니다. 임시 네트워크 경로와 Cloudflare DNS를 설정하며 이후에는 묻지 않습니다. 폴더는 ~/Applications에 두세요. 다시 열면 해제할 수 있습니다."), cancel, once, setup)
		if err != nil {
			return true, err
		}
		if choice != setup {
			return choice != once, nil
		}
	}
	if err = cfg.enrollWifi(ctx, exe, r == nil); err != nil {
		return true, err
	}
	if err = exec.CommandContext(ctx, "/bin/launchctl", "bootstrap", domain, cfg.item).Run(); err != nil {
		if exec.CommandContext(ctx, "/bin/launchctl", "kickstart", target).Run() != nil {
			return true, errors.New(msg("Check Login Items in System Settings and reopen zRelay.command.", "시스템 설정의 로그인 항목을 확인하고 zRelay.command를 다시 여세요."))
		}
	}
	limit := time.Now().Add(6 * time.Second)
	for time.Now().Before(limit) {
		if active, err := cfg.running(); err != nil || active {
			return true, err
		}
		time.Sleep(150 * time.Millisecond)
	}
	return true, errors.New(msg("Connect did not start. Check Login Items and the app’s location.", "Connect가 시작되지 않았습니다. 로그인 항목과 앱 위치를 확인하세요."))
}

func (cfg loginConfig) enrollWifi(ctx context.Context, exe string, install bool) error {
	release, err := cfg.begin(false)
	if err != nil {
		return err
	}
	defer release()
	if err = cfg.pairWifi(ctx); err != nil {
		return err
	}
	if _, _, err = macIdentity(cfg.dir); err != nil {
		return err
	}
	if !install {
		return nil
	}
	guard, err := lockFile(cfg.file("login-management.lock"))
	if err != nil {
		return err
	}
	defer guard.Close()
	return cfg.install(exe, language, wifiBytes)
}

func (cfg loginConfig) watchWifi(ctx context.Context, exe string) error {
	release, err := cfg.begin(true)
	if err != nil {
		return err
	}
	defer release()
	path := cfg.file("phone.sha256")
	pin, err := readPin(path)
	if err != nil {
		return err
	}
	if err = cfg.allowed(exe, language, pin); err != nil {
		return err
	}
	if r, err := cfg.read(); err != nil || !isWifiItem(r) {
		return loginConflict(cfg.item)
	}
	key, code, err := macIdentity(cfg.dir)
	if err != nil {
		return err
	}
	gate := wifiGate{pin: pin, links: networks, prove: httpProof, register: register, launch: launchWifi,
		trust: func(ctx context.Context, p phone) (bool, error) { return requestMacTrust(ctx, p, key) },
		prompt: func(ctx context.Context, p phone) {
			_, _ = macDialog(ctx, infoScript, fmt.Sprintf(msg("Mac · %s\n%s\nOn the phone, check both values. Select Remember this Mac, then Remember and allow.", "Mac 확인 코드 · %s\n%s\n휴대폰에서 코드와 IP가 일치하면 ‘이 Mac 기억’ → ‘기억하고 승인’을 선택하세요."), code, p.link.address))
		}}
	defer gate.closePrompt()
	m := &monitor{links: networks, wake: make(chan struct{}, 1), login: &cfg}
	replies := make(chan observation, 16)
	go m.discover(ctx, nil, replies)
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	// Use the stricter system policy: no automatic re-prompt on failure.
	return m.watch(ctx, true, path, pin, nil, replies, tick.C, gate.connect)
}
