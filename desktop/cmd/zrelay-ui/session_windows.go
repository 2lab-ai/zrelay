// The network engine keeps ownership of pairing, consent and tunnel cleanup.
// The UI reads only its framed status lines and never passes codes on argv.
package main

import (
	"bufio"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/windows"
)

func connect(lang string, report func(status)) (io.WriteCloser, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	engine := filepath.Join(filepath.Dir(exe), "zRelay-Connect.exe")
	return launch(exec.Command(engine, "-ui", "-lang", lang), report)
}

func launch(cmd *exec.Cmd, report func(status)) (io.WriteCloser, error) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	input, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		input.Close()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		input.Close()
		output.Close()
		return nil, err
	}
	go func() {
		scanner := bufio.NewScanner(output)
		for scanner.Scan() {
			if current, ok := event(scanner.Text()); ok {
				report(current)
			}
		}
		// Closing the control pipe also requests cleanup if scanning failed.
		input.Close()
		output.Close()
		if err := cmd.Wait(); err != nil || scanner.Err() != nil {
			report(status{state: "failed"})
		} else {
			report(status{state: "exited"})
		}
	}()
	return input, nil
}
