package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

func lockFile(path string) (*os.File, error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := syscall.CreateFile(p, syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0, nil, syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err == syscall.Errno(32) {
		return nil, errRunning
	} // ERROR_SHARING_VIOLATION
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(h), path), nil
}

func osLoginFile() (string, error) {
	var buf [syscall.MAX_PATH]uint16
	// CSIDL_STARTUP for the current user. Do not infer it from the UI language.
	hr, _, _ := windowsLib("shell32.dll").NewProc("SHGetFolderPathW").Call(0, 7, 0, 0, uintptr(unsafe.Pointer(&buf[0])))
	dir := syscall.UTF16ToString(buf[:])
	if hr != 0 || !filepath.IsAbs(dir) {
		return "", fmt.Errorf(msg("Startup folder unavailable (0x%x)", "시작프로그램 폴더에 접근할 수 없습니다 (0x%x)"), hr)
	}
	return filepath.Join(dir, "zRelay Connect.lnk"), nil
}

// Use the Windows shortcut API through a fixed command. No executable path or
// user input is interpolated into code. Only creating a shortcut requires it.
const makeShortcut = `$ErrorActionPreference = 'Stop'
$link = (New-Object -ComObject WScript.Shell).CreateShortcut($env:ZRELAY_LINK_FILE)
$link.TargetPath = $env:ZRELAY_LINK_TARGET
$link.Arguments = '-autostart run -lang ' + $env:ZRELAY_LINK_LANG
$link.Description = 'zRelay Connect'
$link.WindowStyle = 1
$link.Save()`

func loginBytes(exe, lang string) ([]byte, error) {
	if !filepath.IsAbs(exe) || len(filepath.VolumeName(exe)) != 2 || strings.ContainsAny(exe, "\x00\n\r%\"") ||
		!strings.EqualFold(filepath.Ext(exe), ".exe") || (lang != "en" && lang != "ko") {
		return nil, os.ErrInvalid
	}
	var system [512]uint16
	n, _, _ := kernel32.NewProc("GetSystemDirectoryW").Call(uintptr(unsafe.Pointer(&system[0])), uintptr(len(system)))
	if n == 0 || n >= uintptr(len(system)) {
		return nil, os.ErrNotExist
	}
	ps := filepath.Join(syscall.UTF16ToString(system[:]), "WindowsPowerShell", "v1.0", "powershell.exe")
	dir, err := os.MkdirTemp("", "zrelay-shortcut-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "zRelay Connect.lnk")
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, ps, "-NoLogo", "-NoProfile", "-NonInteractive", "-Command", makeShortcut)
	cmd.Env = append(os.Environ(), "ZRELAY_LINK_FILE="+path, "ZRELAY_LINK_TARGET="+exe, "ZRELAY_LINK_LANG="+lang)
	if err = cmd.Run(); err != nil {
		return nil, fmt.Errorf(msg("Cannot create the Startup shortcut. Check PowerShell and Windows Script Host permissions (%w)", "시작프로그램 바로 가기를 만들 수 없습니다. PowerShell 및 Windows Script Host 권한을 확인하세요 (%w)"), err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(b) < 76 || !bytes.Equal(b[:4], []byte{76, 0, 0, 0}) {
		return nil, os.ErrInvalid
	}
	return b, nil
}
