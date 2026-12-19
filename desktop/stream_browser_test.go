package main

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
	"time"
)

func TestStreamProxyArguments(t *testing.T) {
	profile := "/tmp/zrelay profile"
	want := []string{
		"--user-data-dir=" + profile, "--no-first-run", "--no-default-browser-check",
		"--proxy-server=http://192.168.169.17:8877", "--proxy-bypass-list=192.168.169.17",
		"--disable-background-mode", "--disable-quic", "--new-window", "https://chzzk.naver.com/",
	}
	if args := streamArgs(profile, "192.168.169.17", "192.168.169.17:8877"); !reflect.DeepEqual(args, want) {
		t.Fatal(args)
	}
}

func TestStreamWindow(t *testing.T) {
	for _, mode := range []string{"open", "quit", "unavailable", "beforeHelper", "browser", "cli", "wrongPin", "stale", "noLink", "identity", "denied", "moved", "recovery", "cancelled", "lostAtLaunch"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			p := verifiedTestPeer()
			p.full = mode != "browser"
			active := connection{p, time.Now(), func() error { t.Fatal("changed tunnel"); return nil }}
			links := linkTable{p.link: sampleNetwork()}
			var events []string
			m := &monitor{
				links: func() linkTable { return links },
				ui: func(state, detail string) {
					if state != "streaming" {
						t.Fatalf("changed UI phase to %s", state)
					}
					events = append(events, detail)
				},
			}
			pin := p.pin
			ready := mode != "beforeHelper"
			switch mode {
			case "cli":
				m.ui = nil
			case "wrongPin":
				pin = "other"
			case "stale":
				active.last = time.Now().Add(-systemTimeout)
			case "noLink":
				links = nil
			}
			m.update(&active)
			w := newStreamWindow(m)
			w.ready = func() bool { return ready }
			exit := make(chan struct{})
			var proofs, launches, stops int
			w.prove = func(_ context.Context, q phone, local *net.IPNet, approval bool) proofResult {
				proofs++
				if !approval || q != p || local != links[p.link] {
					t.Fatal("wrong signed challenge")
				}
				switch mode {
				case "denied":
					return invalidProof
				case "identity":
					return identityProof
				case "moved":
					links = nil
				case "cancelled":
					cancel()
				case "recovery":
					ready = false
				}
				return approvalProof
			}
			w.open = func(q phone) (browserWindow, error) {
				launches++
				if q != p {
					t.Fatal("wrong phone")
				}
				if mode == "unavailable" {
					return browserWindow{}, errors.New("no browser")
				}
				if mode == "lostAtLaunch" {
					links = nil
				}
				return browserWindow{exit, func() error { stops++; return nil }}, nil
			}
			w.toggle(ctx, m, active, pin)
			want := []string{"error"}
			var expectedProofs, expectedLaunches, expectedStops int
			switch mode {
			case "open", "quit":
				if w.exited != exit || w.close == nil {
					t.Fatal("no browser to watch")
				}
				if mode == "quit" {
					close(exit)
					<-w.exited
					w.stop(m.ui)
				} else {
					w.toggle(ctx, m, active, pin)
				}
				expectedProofs, expectedLaunches, expectedStops = 1, 1, 1
				want = []string{"ready", "closed"}
			case "cli":
				want = nil
			case "identity", "denied", "moved", "cancelled", "recovery":
				expectedProofs = 1
			case "unavailable":
				expectedProofs, expectedLaunches = 1, 1
			case "lostAtLaunch":
				expectedProofs, expectedLaunches, expectedStops = 1, 1, 1
				want = []string{"closed"}
			}
			w.stop(m.ui)
			if proofs != expectedProofs || launches != expectedLaunches || stops != expectedStops ||
				w.exited != nil || w.close != nil || !reflect.DeepEqual(events, want) || !m.matches(p) {
				t.Fatalf("proofs=%d launches=%d stops=%d events=%v", proofs, launches, stops, events)
			}
		})
	}
}

// Run the test binary as a short-lived child rather than launching the user's
// browser or contacting any network. The child exits when its marker appears.
func TestStreamChildLifecycle(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("desktop stream window uses macOS process signals")
	}
	const testArg = "-test.run=^TestStreamChildLifecycle$"
	if len(os.Args) == 4 && os.Args[1] == testArg && os.Args[2] == "--" {
		end := time.Now().Add(15 * time.Second)
		for time.Now().Before(end) {
			if _, err := os.Stat(os.Args[3]); err == nil {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("child not stopped")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, manual := range []bool{true, false} {
		var dir, marker string
		window, err := launchBrowser([]string{exe}, "192.168.169.17", 8877, func(profile, _, _ string) []string {
			dir = profile
			marker = filepath.Join(profile, "finish")
			return []string{testArg, "--", marker}
		})
		if err != nil {
			t.Fatal(err)
		}
		if manual {
			if err := os.WriteFile(marker, nil, 0600); err != nil {
				window.close()
				t.Fatal(err)
			}
			select {
			case <-window.exited:
			case <-time.After(6 * time.Second):
				window.close()
				t.Fatal("no process exit event")
			}
		}
		if err := window.close(); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Fatal("left a temporary profile")
		}
	}
}

func TestBrowserLateProfileWrite(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "profile")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	recreated := make(chan error, 1)
	go func() {
		// A browser helper flushes a file after the first removal.
		time.Sleep(250 * time.Millisecond)
		recreated <- os.MkdirAll(filepath.Join(dir, "Default"), 0700)
	}()
	err := removeBrowserProfile(dir)
	if e := <-recreated; e != nil {
		t.Fatal(e)
	}
	if err != nil {
		t.Fatal(err)
	}
	if _, e := os.Stat(dir); !os.IsNotExist(e) {
		t.Fatal("left a late profile write")
	}
}
