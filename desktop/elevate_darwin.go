package main

import "os/exec"

func deviceName() (string, error) { return "utun", nil }
func runElevated(exe, port, hash string) error {
	// Pass all dynamic values as AppleScript argv, never as program text.
	const script = `on run argv
 set cmd to quoted form of (item 1 of argv) & " --network-helper " & quoted form of (item 2 of argv) & " " & quoted form of (item 3 of argv)
 do shell script cmd with administrator privileges
end run`
	return exec.Command("/usr/bin/osascript", "-e", script, "--", exe, port, hash).Run()
}
