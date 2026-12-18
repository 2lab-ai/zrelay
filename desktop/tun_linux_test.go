package main

import (
	"strings"
	"testing"
)

func TestLinuxTunnelPlan(t *testing.T) {
	steps := linuxTunnelCommands("zrltest")
	if len(steps) != 7 {
		t.Fatal(steps)
	}
	for i, args := range steps {
		line := strings.Join(args, " ")
		if !strings.Contains(line, "dev zrltest") || strings.Contains(line, "replace") {
			t.Fatal(line)
		}
		if i >= 3 && !strings.Contains(line, "route add "+tunnelPrefixes[i-3]+" ") {
			t.Fatal(line)
		}
	}
	if !strings.Contains(strings.Join(steps[2], " "), "mtu 1280 up") {
		t.Fatal("wrong MTU")
	}
}
