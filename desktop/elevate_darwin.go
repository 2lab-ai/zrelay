package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strconv"
)

func deviceName() (string, error) { return "utun", nil }

// Pass all dynamic values as AppleScript argv, never as program text.
const adminScript = `on run argv
 set cmd to quoted form of (item 1 of argv) & " --network-install " & quoted form of (item 2 of argv) & " " & quoted form of (item 3 of argv) & " " & quoted form of (item 4 of argv)
 do shell script cmd with prompt (item 5 of argv) with administrator privileges
end run`

const replaceScript = `on run argv
 activate
 display dialog (item 1 of argv) with title "zRelay" buttons {item 2 of argv, item 3 of argv} default button 1 cancel button 1 with icon caution
end run`

func launchMenuTunnel(ctx context.Context, p phone, events helperEvents) (func() error, error) {
	if !p.full || !laptopApproved(ctx, p) {
		return nil, errMenuProof
	}
	return startMenuHelper(ctx, p, func(prompt context.Context, exe, port, hash string) error {
		return requestAdmin(prompt, exe, port, hash, events.changed)
	}, events)
}

func runElevated(exe, port, hash string, _ bool) error {
	return requestAdmin(context.Background(), exe, port, hash, false)
}

// requestAdmin uses the installed service. Only a Mac without one asks for an
// administrator, and that approval installs it.
func requestAdmin(ctx context.Context, exe, port, hash string, changed bool) error {
	uid := strconv.Itoa(os.Getuid())
	if serviceReady() {
		if changed {
			if err := confirmPhone(ctx); err != nil {
				return err
			}
		}
		if err := askService(ctx, serviceSocket(uid), port, hash); !errors.Is(err, errServiceMissing) {
			return err
		}
	}
	prompt := msg("Install the network helper. This Mac asks only once. zRelay then connects by itself and changes network routes and DNS (Cloudflare) while connected.", "네트워크 도우미를 설치합니다. 암호는 이번 한 번만 묻습니다. 이후에는 zRelay가 자동으로 연결하고, 연결 중에만 네트워크 경로와 DNS(Cloudflare)를 변경합니다.")
	if changed {
		prompt = msg("Phone identity changed. Allow only to replace the saved phone. ", "휴대폰 식별자가 바뀌었습니다. 저장한 휴대폰을 교체하려는 경우에만 허용하세요. ") + prompt
	}
	return exec.CommandContext(ctx, "/usr/bin/osascript", "-e", adminScript, "--", exe, uid, port, hash, "zRelay · "+prompt).Run()
}

func menuFailureCode(err error) string {
	var rollback rollbackError
	switch {
	case errors.As(err, &rollback), errors.Is(err, macRestoreError):
		return "failure rollback"
	case errors.Is(err, adminNeeded), errors.Is(err, os.ErrPermission):
		return "failure admin"
	case errors.Is(err, fullUnavailable):
		return "failure approval"
	case errors.Is(err, macDNSError):
		return "failure dns"
	default:
		return "failure routes"
	}
}
