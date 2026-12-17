package main

import (
	"encoding/xml"
	"reflect"
	"testing"
)

func TestMacLoginFile(t *testing.T) {
	t.Setenv("HOME", "/Users/test user")
	got, err := osLoginFile()
	if err != nil || got != "/Users/test user/Library/LaunchAgents/ai.twolab.zrelay.connect.plist" {
		t.Fatal(got, err)
	}
	t.Setenv("HOME", "relative")
	if _, err := osLoginFile(); err == nil {
		t.Fatal("relative home directory accepted")
	}
}

func TestMacLoginPlist(t *testing.T) {
	const exe = "/Users/test user/앱 & <tag>/'test'/zRelay-Connect"
	for _, lang := range []string{"en", "ko"} {
		b, err := loginBytes(exe, lang)
		if err != nil {
			t.Fatal(err)
		}
		var doc struct {
			XMLName xml.Name   `xml:"plist"`
			Keys    []string   `xml:"dict>key"`
			Values  []string   `xml:"dict>string"`
			Args    []string   `xml:"dict>array>string"`
			Run     []struct{} `xml:"dict>true"`
		}
		if err := xml.Unmarshal(b, &doc); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(doc.Keys, []string{"Label", "LimitLoadToSessionType", "RunAtLoad", "ProgramArguments"}) ||
			!reflect.DeepEqual(doc.Values, []string{loginLabel, "Aqua"}) || len(doc.Run) != 1 ||
			!reflect.DeepEqual(doc.Args, []string{exe, "-autostart", "run", "-lang", lang}) {
			t.Fatalf("unexpected login agent: %+v", doc)
		}
	}
	for _, path := range []string{"", "./zRelay", "/bin/\x00", "/a\nb", "/invalid\xff", "/\uffff"} {
		if _, err := loginBytes(path, "en"); err == nil {
			t.Errorf("accepted path %q", path)
		}
	}
	if _, err := loginBytes(exe, "ko -system"); err == nil {
		t.Fatal("unexpected language accepted")
	}
}
