package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"

	"golang.org/x/sys/windows"
)

func deviceName() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	path := filepath.Join(filepath.Dir(exe), "wintun.dll")
	// Hold a non-writable, non-deletable handle through verification and
	// loading. The helper exits with the session, releasing the module.
	ptr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", err
	}
	handle, err := windows.CreateFile(ptr, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return "", err
	}
	dll := os.NewFile(uintptr(handle), path)
	defer dll.Close()
	info, err := dll.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 2<<20 {
		return "", os.ErrInvalid
	}
	expected := map[string]string{
		"amd64": "e5da8447dc2c320edc0fc52fa01885c103de8c118481f683643cacc3220dafce",
		"arm64": "f7ba89005544be9d85231a9e0d5f23b2d15b3311667e2dad0debd344918a3f80",
	}
	b, err := io.ReadAll(dll)
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(b)) != expected[runtime.GOARCH] {
		return "", errors.New("Wintun SHA-256 mismatch")
	}
	if _, err := windows.LoadLibraryEx(path, 0, windows.LOAD_LIBRARY_SEARCH_SYSTEM32); err != nil {
		return "", err
	}
	return "zRelay", nil
}

func runElevated(exe, port, hash string, _ bool) error {
	verb, _ := windows.UTF16PtrFromString("runas")
	path, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		return err
	}
	args, err := windows.UTF16PtrFromString("--network-helper " + port + " " + hash)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, path, args, nil, windows.SW_HIDE)
}
