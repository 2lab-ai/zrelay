package main

import (
	"os"
	"os/exec"
)

func deviceName() (string, error) { return "zrelay0", nil }
func runElevated(exe, port, hash string, _ bool) error {
	if os.Geteuid() == 0 {
		return exec.Command(exe, "--network-helper", port, hash).Run()
	}
	return exec.Command("/usr/bin/pkexec", exe, "--network-helper", port, hash).Run()
}
