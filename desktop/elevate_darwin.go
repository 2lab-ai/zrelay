package main

import "os/exec"

func deviceName() (string, error) { return "utun", nil }

// Pass all dynamic values as AppleScript argv, never as program text.
const adminScript = `on run argv
 set cmd to quoted form of (item 1 of argv) & " --network-helper " & quoted form of (item 2 of argv) & " " & quoted form of (item 3 of argv)
 do shell script cmd with prompt (item 4 of argv) with administrator privileges
end run`

func runElevated(exe, port, hash string) error {
	return exec.Command("/usr/bin/osascript", "-e", adminScript, "--", exe, port, hash, msg("zRelay · Connect all apps via your paired phone. Temporarily change network routes and DNS (Cloudflare).", "zRelay · 등록한 휴대전화로 모든 앱을 연결합니다. 네트워크 경로와 DNS(Cloudflare)를 일시적으로 변경합니다.")).Run()
}
