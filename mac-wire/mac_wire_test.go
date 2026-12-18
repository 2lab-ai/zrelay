package main

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"fmt"
	"net"
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestMacJavaWire(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "java", "-ea", "-cp", os.Getenv("TEST_MAC_WIRE"), "ai.twolab.relay.MacWire")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		in.Close()
		if err := cmd.Wait(); err != nil {
			t.Error("java fixture failed")
		}
	}()
	lines := bufio.NewScanner(out)
	ask := func(query string) string {
		t.Helper()
		if _, err := fmt.Fprintln(in, query); err != nil || !lines.Scan() {
			t.Fatal("fixture command failed")
		}
		return lines.Text()
	}
	local := &net.IPNet{IP: net.ParseIP("192.168.49.2"), Mask: net.CIDRMask(24, 32)}
	var pin, last string
	discover := func() phone {
		t.Helper()
		if last != "" {
			fmt.Fprintln(in, "new")
		}
		nonce, err := challengeNonce()
		if err != nil {
			t.Fatal(err)
		}
		p, ok := verifyStatement(ask(nonce), net.ParseIP("192.168.49.1"), local, nonce)
		if !ok || !p.full || !p.open || p.session == last || (pin != "" && p.pin != pin) {
			t.Fatal("invalid discovery or stale session")
		}
		pin, last = p.pin, p.session
		p.host = "127.0.0.1"
		p.link.address = local.IP.String()
		if register(ctx, p) != nil {
			t.Fatal("registration failed")
		}
		return p
	}
	dir := t.TempDir()
	key, code, err := macIdentity(dir)
	if err != nil {
		t.Fatal(err)
	}
	check := func(p phone, k *ecdsa.PrivateKey, want bool, wantErr error) {
		t.Helper()
		ok, err := exchangeMacProof(ctx, p, k, func() bool { return true })
		if ok != want || err != wantErr {
			t.Fatalf("bad login result %v %v", ok, err)
		}
	}
	p := discover()
	check(p, key, false, nil)
	if ask("state") != "PENDING" || ask("remember") != code {
		t.Fatal("code mismatch or automatic first-use grant")
	}
	check(p, key, true, nil)
	if ask("state") != "APPROVED" {
		t.Fatal("unapproved")
	}
	reloaded, c, e := macIdentity(dir)
	if e != nil || code != c {
		t.Fatal("key not reused")
	}
	next := discover()
	old := next
	old.session = p.session
	check(old, reloaded, false, errMacDenied)
	wrong := next
	wrong.link.address = "192.168.49.3"
	check(wrong, reloaded, false, errMacDenied)
	if ask("state") != "PENDING" {
		t.Fatal("invalid proof opened gate")
	}
	check(next, reloaded, true, nil)
	if ask("state") != "APPROVED" {
		t.Fatal("remembered reconnect failed")
	}
	if ask("block") != "blocked" {
		t.Fatal("revocation failed")
	}
	check(next, reloaded, false, errMacDenied)
	check(discover(), reloaded, false, nil)
	if ask("state") != "PENDING" {
		t.Fatal("revoked key auto-connected")
	}
	t.Log("Signed discovery, registration, pending, code match, remembered approval, wrong session/IP rejected, reconnect, block and revoked rejoin PASS")
}
