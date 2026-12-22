package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

// Login is opt-in. Nothing in discovery can create or modify a login item.
// Keep an exact receipt so a different item at the same path is never overwritten.
type loginReceipt struct {
	Exe    string
	Lang   string
	Digest [32]byte
}

type loginConfig struct {
	dir, item string
}

func (l loginConfig) file(name string) string { return filepath.Join(l.dir, name) }

func loginConflict(path string) error {
	return fmt.Errorf(msg("Login item has changed. Check it manually: %s", "로그인 항목이 변경됐습니다. 직접 확인하세요: %s"), path)
}

func createPrivate(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(path)
	}
	return err
}

func (l loginConfig) read() (*loginReceipt, error) {
	st, err := os.Lstat(l.item)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() || st.Size() > 1<<20 {
		return nil, loginConflict(l.item)
	}
	b, err := os.ReadFile(l.file("login.json"))
	var receipt loginReceipt
	if err != nil || json.Unmarshal(b, &receipt) != nil {
		return nil, loginConflict(l.item)
	}
	item, err := os.ReadFile(l.item)
	if err != nil {
		return nil, err
	}
	if sha256.Sum256(item) != receipt.Digest {
		return nil, loginConflict(l.item)
	}
	return &receipt, nil
}

func (l loginConfig) install(exe, lang string, encode func(string, string) ([]byte, error)) error {
	if !filepath.IsAbs(exe) || (lang != "en" && lang != "ko") {
		return os.ErrInvalid
	}
	b, err := encode(exe, lang)
	if err != nil {
		return err
	}
	if len(b) == 0 || len(b) > 1<<20 {
		return os.ErrInvalid
	}
	existing, err := l.read()
	if err != nil {
		return err
	}
	if existing != nil {
		if existing.Exe == exe && existing.Lang == lang && existing.Digest == sha256.Sum256(b) {
			return nil
		}
		return errors.New(msg("Run -autostart disable before changing the mode, path or language.", "모드, 경로나 언어를 바꾸기 전에 -autostart disable을 실행하세요."))
	}
	record, err := json.Marshal(loginReceipt{exe, lang, sha256.Sum256(b)})
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(l.item), 0700); err != nil {
		return err
	}
	receipt := l.file("login.json")
	if err = os.Remove(receipt); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err = createPrivate(receipt, record); err != nil {
		return err
	}
	if err = createPrivate(l.item, b); err != nil {
		_ = os.Remove(receipt)
		return err
	}
	return nil
}

func (l loginConfig) uninstall() error {
	item, err := l.read()
	if err != nil {
		return err
	}
	if item != nil {
		if err = os.Remove(l.item); err != nil {
			return err
		}
	}
	err = os.Remove(l.file("login.json"))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

var errRunning = errors.New(msg("Connect is already running. Quit it first or check -autostart status.", "Connect가 이미 실행 중입니다. 먼저 종료하거나 -autostart status로 확인하세요."))

// Use a kernel-owned lock, not a PID file. A crash releases the lock automatically.
func (l loginConfig) acquire() (*os.File, error) {
	if err := os.MkdirAll(l.dir, 0700); err != nil {
		return nil, err
	}
	return lockFile(l.file("connect.lock"))
}

func (l loginConfig) begin(login bool) (func(), error) {
	f, err := l.acquire()
	if err != nil {
		return nil, err
	}
	for _, name := range []string{"login.stop", "login.reconnect", "login.active"} {
		if err = os.Remove(l.file(name)); err != nil && !os.IsNotExist(err) {
			f.Close()
			return nil, err
		}
	}
	if login {
		if err = createPrivate(l.file("login.active"), nil); err != nil {
			f.Close()
			return nil, err
		}
	}
	return func() {
		if login {
			_ = os.Remove(l.file("login.active"))
		}
		f.Close()
	}, nil
}

func (l loginConfig) running() (bool, error) {
	f, err := l.acquire()
	if err == nil {
		f.Close()
		return false, nil
	}
	if !errors.Is(err, errRunning) {
		return false, err
	}
	_, err = os.Lstat(l.file("login.active"))
	if os.IsNotExist(err) {
		return false, nil
	}
	return err == nil, err
}

// Commands are limited to stopping this login instance or asking it to
// rediscover a paired phone. There is no command listener or process-kill API.
func (l loginConfig) signal(action string) error {
	active, err := l.running()
	if err != nil {
		return err
	}
	if !active {
		if action == "stop" {
			return nil
		}
		return errors.New(msg("Login helper is not running.", "로그인 도우미가 실행 중이지 않습니다."))
	}
	if err = createPrivate(l.file("login."+action), nil); err != nil && !os.IsExist(err) {
		return err
	}
	if action == "reconnect" {
		return nil
	}
	limit := time.Now().Add(12 * time.Second)
	for time.Now().Before(limit) {
		time.Sleep(150 * time.Millisecond)
		if active, err = l.running(); err != nil || !active {
			return err
		}
	}
	return errors.New(msg("Stop requested. Check -autostart status before retrying.", "종료를 요청했습니다. 다시 시도하기 전에 -autostart status로 확인하세요."))
}

func (l loginConfig) command() string {
	for _, key := range []string{"stop", "reconnect"} {
		if os.Remove(l.file("login."+key)) == nil {
			return key
		}
	}
	return ""
}

func needPairing() error {
	return errors.New(msg("Run Connect normally to pair your phone first.", "Connect를 일반 모드로 실행해 먼저 휴대폰을 등록하세요."))
}

// Use a separate management lock so an install and uninstall cannot race.
func (l loginConfig) manage(action, lang string) error {
	if err := os.MkdirAll(l.dir, 0700); err != nil {
		return err
	}
	guard, err := lockFile(l.file("login-management.lock"))
	if err != nil {
		return err
	}
	defer guard.Close()
	switch action {
	case "stop", "reconnect":
		if err = l.signal(action); err != nil {
			return err
		}
		if action == "stop" {
			fmt.Println(msg("Login helper stopped for this login.", "이번 로그인에서 자동 연결을 종료했습니다."))
		} else {
			fmt.Println(msg("Requested reconnection.", "다시 연결하도록 요청했습니다."))
		}
		return nil
	case "enable":
		pin, err := readPin(l.file("phone.sha256"))
		if err != nil {
			return err
		}
		if pin == "" {
			return needPairing()
		}
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		exe, err = filepath.EvalSymlinks(exe)
		if err != nil {
			return err
		}
		if err = l.install(exe, lang, loginBytes); err != nil {
			return err
		}
		fmt.Println(msg("Enabled for the next login. Keep Connect at this path.", "다음 로그인부터 자동 연결합니다. 실행 파일을 이 위치에 유지하세요."), exe)
		fmt.Println(msg("Dedicated browser only. Save work before disconnecting. Remove with -autostart disable.", "전용 브라우저에만 적용합니다. 연결 종료 전에 작업을 저장하세요. 해제는 -autostart disable입니다."))
	case "disable":
		if err = l.uninstall(); err != nil {
			return err
		}
		if err = l.signal("stop"); err != nil {
			return err
		}
		fmt.Println(msg("Login startup removed. Your phone pairing was kept.", "자동 시작을 해제했습니다. 휴대폰 등록 정보는 유지됩니다."))
	case "status":
		active, err := l.running()
		if err != nil {
			return err
		}
		if active {
			fmt.Println(msg("Login helper is running.", "로그인 도우미 실행 중"))
		} else {
			fmt.Println(msg("Login helper is stopped.", "로그인 도우미 중지됨"))
		}
		record, err := l.read()
		if err != nil {
			return err
		}
		if record == nil {
			fmt.Println(msg("No login item.", "자동 시작 항목 없음"))
			return nil
		}
		fmt.Println(msg("Registered at login", "로그인 시 실행 등록"), record.Exe, record.Lang)
		if _, err = os.Stat(record.Exe); err != nil {
			return err
		}
		if pin, err := readPin(l.file("phone.sha256")); err != nil {
			return err
		} else if pin == "" {
			return needPairing()
		}
	default:
		return os.ErrInvalid
	}
	fmt.Println(msg("Login item", "로그인 항목"), l.item)
	return nil
}

func (l loginConfig) allowed(exe, lang, pin string) error {
	if pin == "" {
		return needPairing()
	}
	item, err := l.read()
	if err != nil {
		return err
	}
	if item == nil || item.Exe != exe || item.Lang != lang {
		return loginConflict(l.item)
	}
	return nil
}

func validLoginOptions(action string, system, restore, forget bool, manual string) bool {
	switch action {
	case "":
		return true
	case "run", "enable", "disable", "status", "stop", "reconnect":
		return !system && !restore && !forget && manual == ""
	default:
		return false
	}
}

// Do not allow redirected input to persist settings. Resolve the login path
// only on request, so a missing startup directory cannot prevent normal use.
func terminalLogin(cfg loginConfig, lang string, in *os.File) func(string) error {
	info, err := in.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 || (runtime.GOOS != "darwin" && runtime.GOOS != "windows") {
		return nil
	}
	return func(action string) error {
		item, err := osLoginFile()
		if err != nil {
			return err
		}
		cfg.item = item
		return cfg.manage(action, lang)
	}
}
