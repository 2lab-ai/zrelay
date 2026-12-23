package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// A child process with the same stdio contract. It never touches a phone or
// routes.
func TestUIChild(t *testing.T) {
	switch os.Getenv("ZRELAY_GUI_FIXTURE") {
	case "script":
		lines := bufio.NewScanner(os.Stdin)
		fmt.Println("diagnostic output to ignore")
		fmt.Println("@zrelay\tpairing\t")
		for _, step := range []struct{ command, reply string }{
			{"0123456789AB", "error\t잠시 후 재시도"},
			{"r", "tunnel\t192.168.49.1"},
			{"q", "disconnected\t"},
		} {
			if !lines.Scan() || lines.Text() != step.command {
				t.Fatal("unexpected command")
			}
			fmt.Println("@zrelay\t" + step.reply)
		}
	case "slow", "stuck": // two ways to end a connection
		fmt.Println("@zrelay\ttunnel\t192.168.49.1")
		io.ReadAll(os.Stdin)
		if os.Getenv("ZRELAY_GUI_FIXTURE") == "stuck" {
			time.Sleep(time.Minute)
		}
		time.Sleep(300 * time.Millisecond)
		fmt.Println("@zrelay\tdisconnected\t")
	case "wait":
		input, _ := io.ReadAll(os.Stdin)
		fmt.Printf("@zrelay\tfatal\t%s\n", input)
		os.Exit(1)
	}
}

func child(mode string) *exec.Cmd {
	cmd := exec.Command(os.Args[0], "-test.run=^TestUIChild$")
	cmd.Env = append(os.Environ(), "ZRELAY_GUI_FIXTURE="+mode)
	return cmd
}

// run starts a program and returns a reader for its events.
func run(t *testing.T, cmd *exec.Cmd, before func()) (io.WriteCloser, func(state string) status) {
	t.Helper()
	events := make(chan status, 10)
	in, err := launch(cmd, before, func(s status) { events <- s })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { in.Close() })
	return in, func(state string) status {
		t.Helper()
		select {
		case s := <-events:
			if s.state != state {
				t.Fatalf("got %q, want %q", s.state, state)
			}
			return s
		case <-time.After(20 * time.Second):
			t.Fatalf("no %q", state)
		}
		return status{}
	}
}

func TestLaunch(t *testing.T) {
	in, read := run(t, child("script"), func() {})
	read(phasePairing)
	io.WriteString(in, "0123456789AB\n")
	if s := read(phaseError); s.detail != "잠시 후 재시도" {
		t.Fatalf("got %q", s.detail)
	}
	io.WriteString(in, "r\n")
	read(phaseTunnel)
	io.WriteString(in, "q\n")
	read(phaseLost)
	read(phaseExited)

	// The window can go on while Windows still checks the program. What a
	// person does meanwhile is not lost.
	hold, slow := make(chan struct{}), child("")
	in, read = run(t, slow, func() {
		<-hold
		slow.Env = child("wait").Env
	})
	if _, err := io.WriteString(in, "q\n"); err != nil {
		t.Fatal(err)
	}
	in.Close()
	close(hold)
	if s := read(phaseFatal); s.detail != "q" {
		t.Fatalf("got %q", s.detail)
	}
	read(phaseFailed)
	if slow.Stdin.(*os.File).Close() == nil {
		t.Fatal("the input of an engine that has ended is still open")
	}

	// Closing the input is enough to end it.
	in, read = run(t, child("wait"), func() {})
	in.Close()
	read(phaseFatal)
	read(phaseFailed)

	in, read = run(t, exec.Command(filepath.Join(t.TempDir(), "zRelay-Connect.exe")), func() {})
	read(phaseMissing)
	if _, err := io.WriteString(in, "q\n"); !errors.Is(err, os.ErrClosed) {
		t.Fatalf("a command for nobody: %v", err)
	}
}
