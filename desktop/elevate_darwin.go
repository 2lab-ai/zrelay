package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
)

func deviceName() (string, error) { return "utun", nil }

// Pass all dynamic values as AppleScript argv, never as program text.
const adminScript = `on run argv
 set cmd to quoted form of (item 1 of argv) & " --network-helper " & quoted form of (item 2 of argv) & " " & quoted form of (item 3 of argv)
 do shell script cmd with prompt (item 4 of argv) with administrator privileges
end run`

func launchMenuTunnel(ctx context.Context, p phone, events helperEvents) (func() error, error) {
	if !p.full || !laptopApproved(ctx, p) {
		return nil, errMenuProof
	}
	return startMenuHelper(ctx, p, func(prompt context.Context, exe, port, hash string) error {
		return requestAdmin(prompt, exe, port, hash, events.changed, true)
	}, events)
}

func runElevated(exe, port, hash string, keep bool) error {
	return requestAdmin(context.Background(), exe, port, hash, false, keep)
}

func requestAdmin(ctx context.Context, exe, port, hash string, changed, keep bool) error {
	prompt := msg("Connect all apps via your paired phone. Temporarily change network routes and DNS (Cloudflare).", "등록한 휴대폰으로 모든 앱을 연결합니다. 네트워크 경로와 DNS(Cloudflare)를 일시적으로 변경합니다.")
	if macPrimaryRequested {
		prompt = msg("Temporarily make the phone tunnel the IPv4 default and use Cloudflare DNS.", "연결 중 휴대폰 터널을 IPv4 기본 경로로 지정하고 Cloudflare DNS를 사용합니다.")
	}
	if keep {
		prompt += msg(" This also covers reconnecting to this phone until you disconnect.", " 연결을 해제할 때까지 이 휴대폰에 다시 연결할 때도 적용됩니다.")
	}
	if changed {
		prompt = msg("Phone identity changed. Allow only to replace the saved phone. ", "휴대폰 식별자가 바뀌었습니다. 저장한 휴대폰을 교체하려는 경우에만 허용하세요. ") + prompt
	}
	return exec.CommandContext(ctx, "/usr/bin/osascript", "-e", adminScript, "--", exe, port, hash, "zRelay · "+prompt).Run()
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
