package main

import "testing"

func TestProtocol(t *testing.T) {
	for _, line := range []string{
		"All apps connected", "junk@zrelay\ttunnel\taddress", "@zrelay\ttunnel", "@zrelay\texited\t", "@zrelay\tother\t",
		"@zrelay\terror\tinjected\nline", "@zrelay\terror\tbad\x00", "@zrelay\terror\tbad\tfield",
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
		en, _ := locale("en").describe(want)
		ko, _ := locale("ko").describe(want)
		if en == "" || ko == "" || en == ko || en == "Ready to connect" {
			t.Fatalf("missing translation for %s", name)
		}
	}
	if got, ok := event("@zrelay\tpairing\t"); !ok || got.detail != "" {
		t.Fatal("empty detail rejected")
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
