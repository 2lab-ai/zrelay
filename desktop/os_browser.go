package main

import (
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strconv"
	"time"
)

// Validate again at the boundary with the OS, even after verifying the phone.
func osEndpoint(host string, port int) (string, error) {
	ip := net.ParseIP(host)
	if ip == nil || ip.To4() == nil || !ip.IsPrivate() || ip.String() != host || port < 1024 || port > 65535 {
		return "", errors.New(msg("Invalid Wi-Fi address or port", "잘못된 전용 Wi-Fi 주소 또는 포트입니다"))
	}
	return net.JoinHostPort(host, strconv.Itoa(port)), nil
}

func browserArgs(profile, host, address string) []string {
	return []string{
		"--user-data-dir=" + profile, "--no-first-run", "--no-default-browser-check",
		"--proxy-server=http://" + address, "--proxy-bypass-list=" + host,
		"--disable-background-mode",
	}
}

func isolatedArgs(profile, host, address string, show bool) []string {
	page := "about:blank"
	if show {
		page = "http://" + address + "/"
	}
	return append(browserArgs(profile, host, address), "--new-window", page)
}

type browserWindow struct {
	exited <-chan struct{}
	close  func() error
}

func startBrowser(host string, port int, showPage bool) (func() error, error) {
	window, err := launchBrowser(browserPaths(), host, port, func(profile, host, address string) []string {
		return isolatedArgs(profile, host, address, showPage)
	})
	return window.close, err
}

// A unique profile keeps the proxy and process independent of other windows.
// Never kill by image name, and never remove a user-provided profile.
func launchBrowser(paths []string, host string, port int, args func(string, string, string) []string) (browserWindow, error) {
	address, err := osEndpoint(host, port)
	if err != nil {
		return browserWindow{}, err
	}
	for _, path := range paths {
		if st, e := os.Stat(path); e != nil || !st.Mode().IsRegular() {
			continue
		}
		profile, e := os.MkdirTemp("", "zrelay-profile-")
		if e != nil {
			return browserWindow{}, e
		}
		cmd := exec.Command(path, args(profile, host, address)...)
		if e := cmd.Start(); e != nil {
			os.RemoveAll(profile)
			return browserWindow{}, fmt.Errorf(msg("Could not launch the separate browser window (%w)", "전용 브라우저 실행 실패: %w"), e)
		}
		exited := make(chan struct{})
		go func() { _ = cmd.Wait(); close(exited) }()
		select {
		case <-exited:
			if err := removeBrowserProfile(profile); err != nil {
				return browserWindow{}, err
			}
			return browserWindow{}, errors.New(msg("The browser exited unexpectedly. Check permission to launch the browser.", "전용 브라우저가 바로 종료됐습니다. 브라우저 실행 권한을 확인하세요"))
		case <-time.After(400 * time.Millisecond):
		}
		cleanup := func() error {
			select {
			case <-exited:
			default:
				closeBrowserProcess(cmd.Process)
				select {
				case <-exited:
				case <-time.After(3 * time.Second):
					if e := cmd.Process.Kill(); e != nil && !errors.Is(e, os.ErrProcessDone) {
						return e
					}
					<-exited
				}
			}
			return removeBrowserProfile(profile)
		}
		return browserWindow{exited: exited, close: cleanup}, nil
	}
	return browserWindow{}, errors.New(msg("No supported browser found in its default location. See manual setup on your phone.", "지원하는 브라우저를 기본 설치 위치에서 찾지 못했습니다. 휴대전화의 수동 설정 안내를 확인하세요"))
}

// Chromium helpers may recreate Default after the parent has exited, even
// after a successful RemoveAll. Verify a quiet interval before reporting
// cleanup. This function only receives directories created by launchBrowser.
func removeBrowserProfile(profile string) error {
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if os.RemoveAll(profile) == nil {
			time.Sleep(time.Second)
			if _, err := os.Lstat(profile); os.IsNotExist(err) {
				return nil
			}
		} else {
			time.Sleep(150 * time.Millisecond)
		}
	}
	return fmt.Errorf(msg("Please remove the temporary profile after the browser exits (%s)", "임시 프로필을 지울 수 없습니다. 브라우저가 종료된 후 삭제하세요: %s"), profile)
}
