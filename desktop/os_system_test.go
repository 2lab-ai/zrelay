package main

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

const phone1 = "192.168.30.83:8787"
const phone2 = "192.168.8.44:8999"

type fakeSystem struct {
	state                   map[string]proxyOption
	writes                  int
	failEnable, failDisable string
	conflict                bool
}

func freshSystem() *fakeSystem        { return &fakeSystem{state: map[string]proxyOption{}} }
func (f *fakeSystem) slots() []string { return []string{"http", "https"} }
func (f *fakeSystem) preflight(string) error {
	if f.conflict {
		return settingsConflict
	}
	return nil
}
func (f *fakeSystem) read(s string) (proxyOption, error) { return f.state[s], nil }
func (f *fakeSystem) enable(s, a string) error {
	f.writes++
	if f.failEnable == s {
		return errors.New("write failed")
	}
	f.state[s] = proxyOption{true, a}
	return nil
}
func (f *fakeSystem) disable(s string) error {
	f.writes++
	if f.failDisable == s {
		return errors.New("disable failed")
	}
	f.state[s] = proxyOption{false, f.state[s].Address}
	return nil
}

func TestProxyRestoration(t *testing.T) {
	dir := t.TempDir()
	f := freshSystem()
	for _, a := range []string{phone1, phone2} {
		closeProxy, err := configureProxy(f, dir, a)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range f.slots() {
			if f.state[s] != (proxyOption{true, a}) {
				t.Fatal("missing", s)
			}
		}
		if _, err = configureProxy(f, dir, phone1); err == nil {
			t.Fatal("overlap")
		}
		if err = closeProxy(); err != nil {
			t.Fatal(err)
		}
		for _, s := range f.slots() {
			if f.state[s].Active {
				t.Fatal("not disabled", s)
			}
		}
		if _, err = os.Stat(filepath.Join(dir, pendingFile)); !os.IsNotExist(err) {
			t.Fatal("left stale recovery file")
		}
	}
}
func TestNoChangesToExistingProxy(t *testing.T) {
	f := freshSystem()
	dir := t.TempDir()
	for _, p := range []proxyOption{{true, phone1}, {true, "company.example:8080"}, {false, "company.example:1080"}, {false, ""}} {
		f.state["https"] = p
		f.conflict = p == (proxyOption{})
		_, err := configureProxy(f, dir, phone1)
		if !errors.Is(err, settingsConflict) || f.writes != 0 {
			t.Fatal("overwrote existing settings", p, err)
		}
	}
}
func TestRollbackAfterPartialFailureAndCrash(t *testing.T) {
	f := freshSystem()
	dir := t.TempDir()
	f.failEnable = "https"
	if _, e := configureProxy(f, dir, phone1); e == nil || f.state["http"].Active {
		t.Fatal("partial failure left a proxy active")
	}
	f.failEnable = ""
	if _, e := configureProxy(f, dir, phone2); e != nil {
		t.Fatal(e)
	}
	custom := proxyOption{true, "company.example:8080"}
	f.state["https"] = custom
	f.failDisable = "http"
	if err := rollbackProxy(f, dir, ""); err == nil {
		t.Fatal("restore failure hidden")
	}
	f.failDisable = ""
	if err := rollbackProxy(f, dir, ""); err != nil {
		t.Fatal(err)
	}
	if f.state["http"].Active || f.state["https"] != custom {
		t.Fatal("overwrote changed user settings")
	}
}
func TestInvalidProxyRecovery(t *testing.T) {
	f := freshSystem()
	dir := t.TempDir()
	for _, raw := range []string{"", "not JSON", `"8.8.8.8:8080"`, `"192.168.0.8:80"`} {
		if err := os.WriteFile(filepath.Join(dir, pendingFile), []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		if rollbackProxy(f, dir, "") == nil || f.writes != 0 {
			t.Fatal("applied invalid recovery")
		}
	}
}
func TestMacProxyParsing(t *testing.T) {
	input := "Enabled: No\nServer:\nPort: 0\nAuthenticated Proxy Enabled: 0"
	if p, e := parseNetworkProxy(input); e != nil || p != (proxyOption{}) {
		t.Fatal(p, e)
	}
	if p, e := parseNetworkProxy("Enabled: Yes\nServer: 192.168.30.83\nPort: 8787\nAuthenticated Proxy Enabled: 0"); e != nil || p != (proxyOption{true, phone1}) {
		t.Fatal(p, e)
	}
	for _, bad := range []string{"", "Unknown: No", input[:len(input)-1] + "1", "Server: foo\nPort: 8080"} {
		if _, e := parseNetworkProxy(bad); e == nil {
			t.Fatal("accepted", bad)
		}
	}
}
func TestBrowserArguments(t *testing.T) {
	for _, host := range []string{"::1", "192.168.1.1:3128", "127.0.0.1", "example.org", "--extra", "192.168.1.1/"} {
		if _, err := osEndpoint(host, 8787); err == nil {
			t.Fatal(host)
		}
	}
	addr, e := osEndpoint("192.168.30.83", 8787)
	if e != nil || addr != phone1 {
		t.Fatal(addr, e)
	}
	expected := []string{"--user-data-dir=/tmp/Test Directory", "--no-first-run", "--no-default-browser-check", "--proxy-server=http://" + phone1, "--proxy-bypass-list=192.168.30.83", "--disable-background-mode", "--new-window", "http://" + phone1 + "/"}
	for _, show := range []bool{true, false} {
		if !show {
			expected[len(expected)-1] = "about:blank"
		}
		if args := isolatedArgs("/tmp/Test Directory", "192.168.30.83", phone1, show); !reflect.DeepEqual(args, expected) {
			t.Fatal(args)
		}
	}
}
