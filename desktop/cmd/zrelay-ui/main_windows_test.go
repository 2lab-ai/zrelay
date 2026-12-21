package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"testing"
	"time"
)

// A child process with the same stdio contract. It never touches a phone or routes.
func TestUIChild(t *testing.T) {
	if os.Getenv("ZRELAY_GUI_FIXTURE") != "enabled" {
		return
	}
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
}

func TestNativeControls(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	ui = window{testing: true, locale: "ko"}
	if !ui.create() || !ui.selfTest() {
		t.Fatal("window self-test failed")
	}
	defer user("DestroyWindow", ui.hwnd)
	const request = "AABB-CCDD-EEFF · 192.168.49.101"
	ui.render(status{"approval", request})
	if getText(ui.phone) != request {
		t.Fatal("the Connect code and PC address must be visible without a phone label")
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestUIChild$")
	cmd.Env = append(os.Environ(), "ZRELAY_GUI_FIXTURE=enabled")
	events := make(chan status, 10)
	in, err := launch(cmd, func(s status) { events <- s })
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	ui.stdin = in
	read := func(state string) {
		t.Helper()
		select {
		case s := <-events:
			if s.state != state {
				t.Fatalf("got %q, want %q", s.state, state)
			}
			ui.receive(s)
		case <-time.After(10 * time.Second):
			t.Fatal("no response")
		}
	}
	read("pairing")
	setText(ui.code, "q")
	ui.command(idAction)
	if ui.current.state != "invalid" {
		t.Fatal("accepted a command as a pairing code")
	}
	setText(ui.code, "0123-4567-89ab")
	ui.command(idAction)
	read("error")
	if getText(ui.detail) != "잠시 후 재시도" {
		t.Fatal("lost the localized error")
	}
	ui.command(idAction)
	read("tunnel")
	ui.command(idPrimary)
	read("disconnected")
	if !ui.stopping || ui.current.state != "stopping" {
		t.Fatal("failed to wait for the child")
	}
	read("exited")
	if ui.stdin != nil || ui.stopping || getText(ui.primary) != "연결" {
		t.Fatal("disconnect failed")
	}
}
