package main

import (
	"strings"
	"testing"
)

func TestProtocol(t *testing.T) {
	for _, line := range []string{
		"All apps connected", "junk@zrelay\ttunnel\taddress", "@zrelay\ttunnel", "@zrelay\texited\t", "@zrelay\tother\t",
		"@zrelay\tstopping\t", "@zrelay\terror\tinjected\nline", "@zrelay\terror\tbad\x00", "@zrelay\terror\tbad\tfield",
		"@zrelay\tlinkstats\t" + strings.Repeat("1", statsLimit+1),
	} {
		if _, ok := event(line); ok {
			t.Fatalf("accepted invalid frame %q", line)
		}
	}
	for _, name := range []string{"pairing", "invalid", "searching", "approval", "connecting", "tunnel", "browser", "disconnected", "error", "fatal"} {
		want := status{name, "상태"}
		if got, ok := event("@zrelay\t" + name + "\t상태"); !ok || got != want {
			t.Fatalf("invalid frame %q", got)
		}
	}
	if got, ok := event("@zrelay\tpairing\t"); !ok || got.detail != "" {
		t.Fatal("empty detail rejected")
	}
	if got, _ := event("@zrelay\terror\tgood\u202e\u200bbad\x1b\xff\u00a0end"); got.detail != "goodbad end" {
		t.Fatalf("invisible characters reach the window in %q", got.detail)
	}
	got, _ := event("@zrelay\terror\t" + strings.Repeat("가", 1000))
	if n := len([]rune(got.detail)); n != detailLimit || !strings.HasSuffix(got.detail, "…") {
		t.Fatalf("detail has %d characters", n)
	}
}

func TestLinesAreBounded(t *testing.T) {
	input := "noise\n@zrelay\tsearching\t\r\n" +
		strings.Repeat("x", 3*lineLimit) + "@zrelay\ttunnel\tfake\n" +
		"@zrelay\terror\t" + strings.Repeat("y", lineLimit) + "\n@zrelay\ttunnel\t192.168.49.1\n@zrelay\tfatal\tcut"
	var got []status
	if err := readEvents(strings.NewReader(input), func(s status) { got = append(got, s) }); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].state != phaseSearching || got[1] != (status{phaseTunnel, "192.168.49.1"}) {
		t.Fatalf("got %v", got)
	}
}

func TestStats(t *testing.T) {
	good := exampleStats(12500, 6, 2, 4, 512, 10, 20)
	v, ok := parseStats(good)
	if !ok || v.PhoneUs != 12500 || v.Active != 6 || v.Pending != 2 || v.TCP != 4 || v.Limit != 512 || v.Up != 10 || v.Down != 20 {
		t.Fatalf("got %+v, %v", v, ok)
	}
	for _, bad := range []string{
		"", "{}", "[]", good + "x", strings.Replace(good, `"v":1`, `"v":2`, 1),
		exampleStats(-1, 6, 2, 4, 512, 0, 0), exampleStats(1500001, 6, 2, 4, 512, 0, 0),
		exampleStats(1, 600, 2, 4, 512, 0, 0), exampleStats(1, 6, 7, 4, 512, 0, 0), exampleStats(1, 6, 2, 7, 512, 0, 0),
		exampleStats(1, 6, 2, 4, 8, 0, 0), strings.Replace(good, `"up":10`, `"up":-10`, 1), strings.Replace(good, `"up":10`, `"up":"10"`, 1),
	} {
		if _, ok := parseStats(bad); ok {
			t.Errorf("accepted %s", bad)
		}
	}
}

func TestRequest(t *testing.T) {
	if q, ok := parseRequest(exampleRequest); !ok || q != (request{"12CD-3456-78EF", "192.168.49.212"}) {
		t.Fatalf("got %v", q)
	}
	for _, bad := range []string{"", "12CD-3456-78EF", "12CD-3456-78EF · 192.168.49.999", "12cd-3456-78ef · 192.168.49.2",
		"12CD-3456-78EF · 192.168.49.2 trust me", "x 12CD-3456-78EF · 192.168.49.2"} {
		if _, ok := parseRequest(bad); ok {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestPairingCode(t *testing.T) {
	if got := pairingCode("abcd 1234-98fe"); got != "ABCD123498FE" {
		t.Fatalf("bad code %s", got)
	}
	for _, code := range []string{"", "q", "r", "login on", "zzzz1234-5678", "12345678901", "0123456789abc", "0123456789ab\nq", "0123456789ab\r"} {
		if pairingCode(code) != "" {
			t.Fatal("accepted invalid input")
		}
	}
}
