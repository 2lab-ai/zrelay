package main

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var serviceHash = strings.Repeat("ab", 32)

func serviceLab(t *testing.T, answer func(net.Conn)) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "zr") // A socket path is short.
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	path := filepath.Join(dir, "s")
	l, err := net.Listen("unix", path)
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go answer(c)
		}
	}()
	return path
}

func TestServiceStartsAHelperWithoutAPrompt(t *testing.T) {
	asked := make(chan string, 1)
	leave := make(chan error)
	path := serviceLab(t, func(c net.Conn) {
		_ = answerService(c, func(port, hash string) error { asked <- port + " " + hash; return <-leave })
	})
	done := make(chan error, 1)
	ask := func() { done <- askService(context.Background(), path, "4321", serviceHash) }
	go ask()
	if got := <-asked; got != "4321 "+serviceHash {
		t.Fatal(got)
	}
	select {
	case err := <-done:
		t.Fatal("returned before the helper ended", err)
	case <-time.After(50 * time.Millisecond):
	}
	leave <- nil
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	go ask()
	<-asked
	leave <- errors.New("no\nroutes")
	if err := <-done; err == nil || errors.Is(err, errServiceMissing) || !strings.Contains(err.Error(), "no routes") {
		t.Fatal("lost the reason of the helper", err)
	}
}

// Only these cases may lead to another administrator prompt.
func TestServiceMissing(t *testing.T) {
	if err := askService(context.Background(), filepath.Join(t.TempDir(), "none"), "4321", serviceHash); !errors.Is(err, errServiceMissing) {
		t.Fatal(err)
	}
	path := serviceLab(t, func(c net.Conn) { c.Close() }) // It cannot start.
	if err := askService(context.Background(), path, "4321", serviceHash); !errors.Is(err, errServiceMissing) {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	silent := serviceLab(t, func(net.Conn) { cancel() })
	if err := askService(ctx, silent, "4321", serviceHash); !errors.Is(err, context.Canceled) {
		t.Fatal("a cancelled attempt asked for an administrator", err)
	}
}

func TestServiceRefusesOtherRequests(t *testing.T) {
	for _, line := range []string{"", "4321", "0 " + serviceHash, "4321 " + serviceHash + " x", "04321x " + serviceHash,
		"4321 " + strings.Repeat("zz", 32), "4321 " + strings.Repeat("ab", 200)} {
		app, service := net.Pipe()
		done := make(chan error, 1)
		go func() {
			done <- answerService(service, func(string, string) error { t.Errorf("accepted %q", line); return nil })
		}()
		app.SetDeadline(time.Now().Add(2 * time.Second))
		_, _ = app.Write([]byte(line + "\n"))
		if err := <-done; err == nil {
			t.Errorf("no error for %q", line)
		}
		app.Close()
	}
}

func TestServiceDefinition(t *testing.T) {
	for _, uid := range []string{"", "0", "-1", "0501", "501 ", "4294967296", "../501"} {
		if _, err := servicePlist("/x", uid); err == nil {
			t.Errorf("accepted user %q", uid)
		}
	}
	b, err := servicePlist("/Library/a & b", "501")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Args []string `xml:"dict>array>string"`
	}
	if err := xml.Unmarshal(b, &doc); err != nil || strings.Join(doc.Args, "|") != "/Library/a & b|--network-service|501" {
		t.Fatal(doc, err)
	}
	if path := serviceSocket("4294967295"); len(path) > 103 || !bytes.Contains(b, []byte(serviceSocket("501"))) {
		t.Fatal("unusable socket path", path)
	}
	// The menu looks for the same file before it announces a password.
	menu, err := os.ReadFile(filepath.Join("..", "ui", "macos", "main.swift"))
	if err != nil || !strings.Contains(string(menu), strings.Replace(serviceSocket("UID"), "UID", `\(getuid())`, 1)) {
		t.Fatal("the menu expects another socket", err)
	}
}

// An installed service stays when the app is updated. If this test fails, the
// installed one cannot serve this app: raise serviceVersion with the change.
func TestInstalledServiceUnderstandsThisApp(t *testing.T) {
	for want, v := range map[string]any{
		`{"Phone":"","Local":"","Session":"","Pin":"","Nonce":"","Lang":"","Index":0,"Primary":false,"UI":false,"Keep":false}`:                                                            networkRequest{},
		`{"Phone":"","Local":"","Session":"","Pin":"","Nonce":"","Index":0}`:                                                                                                              resumeRequest{},
		`{"v":0,"phoneUs":0,"via":"","active":0,"pending":0,"dns":0,"limit":0,"busy":0,"lanes":0,"iface":"","link":"","primary":false,"up":0,"down":0,"tcp":0,"udp":0,"udpShared":false}`: linkStats{},
	} {
		if b, err := json.Marshal(v); err != nil || string(b) != want || serviceVersion != "1" {
			t.Errorf("%T of version %s is %s", v, serviceVersion, b)
		}
	}
}

func TestKeptPhoneIsTheReason(t *testing.T) {
	failed := make(chan error, 1)
	stop, err := startNetworkHelper(context.Background(), phone{}, func(string, string, string) error { return errPhoneKept },
		helperEvents{failed: func(err error) { failed <- err }})
	if err != nil {
		t.Fatal(err)
	}
	if err := <-failed; !errors.Is(err, errPhoneKept) {
		t.Fatal(err)
	}
	if err := stop(); err != nil {
		t.Fatal(err)
	}
}
