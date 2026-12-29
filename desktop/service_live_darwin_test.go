package main

import (
	"bufio"
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// One administrator approval, then helpers that start without any. It changes
// /Library, so it only runs where ZRELAY_LIVE_SERVICE is set.
func TestLiveService(t *testing.T) {
	if os.Getenv("ZRELAY_LIVE_SERVICE") != "disposable" {
		t.Skip("needs a disposable Mac")
	}
	if serviceReady() {
		t.Fatal("a service is installed already")
	}
	exe := filepath.Join(t.TempDir(), "zRelay-Connect")
	if out, err := exec.Command("go", "build", "-o", exe, ".").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	uid := strconv.Itoa(os.Getuid())
	admin := func(args ...string) error {
		out, err := exec.Command("/usr/bin/sudo", append([]string{"-n", exe}, args...)...).CombinedOutput()
		if len(out) > 0 {
			t.Logf("%s", out)
		}
		return err
	}
	defer admin("--network-remove")
	listen := func() (*net.TCPListener, string) {
		l, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
		if err != nil {
			t.Fatal(err)
		}
		l.SetDeadline(time.Now().Add(40 * time.Second))
		return l, strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
	}
	// hello waits for a helper that starts on the port and hangs up on it.
	hello := func(l *net.TCPListener) {
		t.Helper()
		defer l.Close()
		c, err := l.Accept()
		if err != nil {
			t.Fatal("no helper", err)
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(5 * time.Second))
		if line, err := bufio.NewReader(c).ReadString('\n'); err != nil || line != serviceHash+"\n" {
			t.Fatalf("%q %v", line, err)
		}
	}
	for range 2 { // Installing again replaces the service.
		l, port := listen()
		done := make(chan error, 1)
		go func() { done <- admin("--network-install", uid, port, serviceHash) }()
		hello(l)
		<-done // The helper reports the closed connection.
		if !serviceReady() {
			t.Fatal("the approval left no service")
		}
	}
	for range 3 {
		l, port := listen()
		done := make(chan error, 1)
		start := time.Now()
		go func() { done <- askService(context.Background(), serviceSocket(uid), port, serviceHash) }()
		hello(l)
		if err := <-done; err == nil || errors.Is(err, errServiceMissing) {
			t.Fatal("the service did not report its helper", err)
		}
		t.Logf("a helper without a prompt after %v", time.Since(start))
	}
	st, err := os.Stat(filepath.Join(serviceTools, serviceLabel(uid)))
	if err != nil || st.Mode().Perm() != 0755 || os.WriteFile(filepath.Join(serviceTools, serviceLabel(uid)), nil, 0755) == nil {
		t.Fatal("the user can change what runs as root", err)
	}
	if out, err := exec.Command("/usr/bin/sudo", "-n", "-u", "nobody", "/usr/bin/nc", "-U", "-w", "2", serviceSocket(uid)).CombinedOutput(); err == nil {
		t.Fatalf("another user reached the service: %s", out)
	}
	if err := admin("--network-remove"); err != nil {
		t.Fatal(err)
	}
	left, _ := filepath.Glob("/Library/*/" + serviceName + "*")
	if serviceReady() || len(left) != 0 {
		t.Fatal("removal left something behind", left)
	}
}
