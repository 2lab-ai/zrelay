package main

import (
	"context"
	"golang.zx2c4.com/wireguard/tun"
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestDriver(t *testing.T) {
	lab := os.Getenv("LAB")
	if lab == "" || os.Getenv("ROLE") != "driver" {
		t.Skip()
	}
	dev, err := tun.CreateTUN("trial0", tunnelMTU)
	if err != nil {
		t.Fatal(err)
	}
	defer dev.Close()
	for _, args := range [][]string{{"addr", "add", "198.18.0.1/30", "dev", "trial0"}, {"link", "set", "trial0", "up"}, {"route", "add", "default", "dev", "trial0"}} {
		if out, e := exec.Command("ip", args...).CombinedOutput(); e != nil {
			t.Fatal(e, string(out))
		}
	}
	var u packetUDP
	done := make(chan error, 1)
	go func() { done <- u.runPackets(context.Background(), dev, relay{addr: "192.168.49.1:13128"}) }()
	if err := os.WriteFile(lab+"/driver-ready", nil, 0600); err != nil {
		t.Fatal(err)
	}
	for {
		select {
		case e := <-done:
			t.Fatal(e)
		case <-time.After(10 * time.Millisecond):
		}
		if _, err := os.Stat(lab + "/reset"); err == nil {
			break
		}
	}
	start := time.Now()
	u.reset()
	t.Log("UDP reset duration", time.Since(start))
	if err := os.WriteFile(lab+"/reset-ok", nil, 0600); err != nil {
		t.Fatal(err)
	}
	for {
		select {
		case e := <-done:
			t.Fatal(e)
		case <-time.After(100 * time.Millisecond):
		}
		if _, err := os.Stat(lab + "/done"); err == nil {
			return
		}
	}
}
