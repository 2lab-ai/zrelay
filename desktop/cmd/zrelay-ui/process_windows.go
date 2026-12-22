// The network engine keeps ownership of pairing, consent and tunnel cleanup.
// The window reads only its framed status lines and never passes codes on argv.
package main

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

func hidden(cmd *exec.Cmd) *exec.Cmd {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	return cmd
}

// connect starts the engine beside this program. With clear it first removes
// a saved phone that the engine cannot read. If that fails, the engine finds
// the same record and names it again.
func connect(lang string, clear bool, report func(status)) (io.WriteCloser, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	engine := filepath.Join(filepath.Dir(exe), "zRelay-Connect.exe")
	forget := func() {
		if clear {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			_ = hidden(exec.CommandContext(ctx, engine, "-forget", "-lang", lang)).Run()
		}
	}
	return launch(hidden(exec.Command(engine, "-ui", "-lang", lang)), forget, report)
}
