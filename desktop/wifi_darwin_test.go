package main

import (
	"encoding/xml"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

func TestMacWifiScripts(t *testing.T) {
	for name, script := range map[string]string{"setup": menuScript, "code": codeScript, "approval": infoScript, "notice": noticeScript, "authorize": adminScript, "replace": replaceScript} {
		dst := filepath.Join(t.TempDir(), name+".scpt")
		if out, err := exec.Command("/usr/bin/osacompile", "-o", dst, "-e", script).CombinedOutput(); err != nil {
			t.Fatalf("%s: %v %s", name, err, out)
		}
	}
}
func TestMacWifiLoginOptIn(t *testing.T) {
	cfg := loginConfig{dir: t.TempDir(), item: filepath.Join(t.TempDir(), "wifi.plist")}
	exe := cfg.file("Mac & '사용자'/zRelay-Connect")
	if err := cfg.install(exe, "ko", loginBytes); err != nil {
		t.Fatal(err)
	}
	if r, err := cfg.read(); err != nil || isWifiItem(r) {
		t.Fatal("browser login authorizes Wi-Fi")
	}
	if cfg.install(exe, "ko", wifiBytes) == nil {
		t.Fatal("replaced browser login")
	}
	if err := cfg.uninstall(); err != nil {
		t.Fatal(err)
	}
	if err := cfg.install(exe, "ko", wifiBytes); err != nil {
		t.Fatal(err)
	}
	if r, err := cfg.read(); err != nil || !isWifiItem(r) {
		t.Fatal("failed to recognize Wi-Fi consent", err)
	}
	if cfg.install(exe, "ko", loginBytes) == nil {
		t.Fatal("replaced Wi-Fi login")
	}
	out, err := exec.Command("/usr/bin/plutil", "-lint", cfg.item).CombinedOutput()
	if err != nil {
		t.Fatalf("%v %s", err, out)
	}
	b, _ := wifiBytes(exe, "ko")
	var doc struct {
		Args []string `xml:"dict>array>string"`
	}
	if err := xml.Unmarshal(b, &doc); err != nil || !reflect.DeepEqual(doc.Args, []string{exe, "--wifi-run", "-lang", "ko"}) {
		t.Fatal(doc, err)
	}
}
