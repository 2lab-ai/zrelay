package main

import (
	"strings"
	"testing"
)

func TestMacTunnelService(t *testing.T) {
	order := "(1) USB Ethernet\n(Hardware Port: USB, Device: en10)\n" +
		"(2) Office Wi-Fi\n(Hardware Port: Wi-Fi, Device: en1)\n"
	got, err := macTunnelService(order, "en1")
	if err != nil || got != "Office Wi-Fi" {
		t.Fatal(got, err)
	}
	for _, listing := range []string{"", order + order, strings.Replace(order, "(2)", "(*)", 1)} {
		if _, err := macTunnelService(listing, "en1"); err == nil {
			t.Fatal("ambiguous or missing adapter accepted")
		}
	}
}

func TestMacDNSSnapshot(t *testing.T) {
	for input, expected := range map[string]string{
		"There aren't any DNS Servers set on Wi-Fi.": "Empty",
		"9.9.9.9\n2001:4860:4860::8888":              "9.9.9.9 2001:4860:4860::8888",
	} {
		values, err := macDNSSnapshot(input, "Wi-Fi")
		if err != nil || strings.Join(values, " ") != expected {
			t.Fatal(input, values, err)
		}
	}
	for _, unknown := range []string{"", "** Error", "1.1.1.1\nunexpected", "There aren't any DNS Servers set on en1."} {
		if _, err := macDNSSnapshot(unknown, "Wi-Fi"); err == nil {
			t.Fatal("DNS output cannot be restored", unknown)
		}
	}
}
