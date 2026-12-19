package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const challenge = "0123456789abcdef0123456789abcdef"
const sessionID = "aaaa0000aaaa0000aaaa0000aaaa0000"

func sampleNetwork() *net.IPNet {
	return &net.IPNet{IP: net.IPv4(192, 168, 169, 75), Mask: net.CIDRMask(24, 32)}
}

func signedReply(t *testing.T, open string) (string, string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pub, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	base := "ZR1 " + challenge + " 192.168.169.17 8877 " + sessionID + " " + open
	digest := sha256.Sum256([]byte(base))
	sig, err := ecdsa.SignASN1(rand.Reader, key, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	return base + " " + base64.StdEncoding.EncodeToString(pub) + " " + base64.StdEncoding.EncodeToString(sig), fmt.Sprintf("%X", sha256.Sum256(pub))
}

func TestPhoneSignature(t *testing.T) {
	packet, pin := signedReply(t, "1")
	src := &net.UDPAddr{IP: net.IPv4(192, 168, 169, 17), Port: discoveryPort}
	parse := func(data string) (phone, bool) { return parseReply(data, src, sampleNetwork(), challenge) }
	p, ok := parse(packet)
	if !ok || p.pin != pin || p.session != sessionID || !p.open || p.full || p.origin() != "http://192.168.169.17:8877/" {
		t.Fatalf("parse %#v", p)
	}
	closed, _ := signedReply(t, "0")
	if c, ok := parse(closed); !ok || c.open || c.full {
		t.Fatal("no-page preference")
	}
	for _, flags := range []string{"2", "3"} {
		raw, _ := signedReply(t, flags)
		got, ok := parse(raw)
		if !ok || !got.full || got.open != (flags == "3") {
			t.Fatalf("wrong all-apps flags %s", flags)
		}
	}
	for _, flags := range []string{"4", "-1", "02", "2x", ""} {
		raw, _ := signedReply(t, flags)
		if _, ok := parse(raw); ok {
			t.Fatalf("accepted unknown signed flags %q", flags)
		}
	}
	for _, test := range []string{strings.Replace(packet, " 1 ", " 3 ", 1), packet + "\n", packet + " ", packet[:len(packet)-3], "", closed + " extra",
		strings.Replace(packet, " 1 ", " 0 ", 1), strings.Replace(packet, sessionID, challenge, 1),
		strings.Replace(packet, "8877", "8878", 1), strings.Replace(packet, "8877", "0212", 1),
		strings.Replace(packet, challenge, sessionID, 1), strings.Replace(packet, "ZR1", "ZR2", 1),
		strings.Replace(packet, ".17 ", ".18 ", 1), strings.Replace(packet, ".17 ", ".17:80 ", 1)} {
		if _, ok := parse(test); ok {
			t.Fatalf("accepted modified response %q", test)
		}
	}
	if _, ok := parseReply(packet, src, sampleNetwork(), sessionID); ok {
		t.Fatal("accepted stale nonce")
	}
	src.Port++
	if _, ok := parse(packet); ok {
		t.Fatal("wrong port")
	}
	src.Port = discoveryPort
	for _, ip := range []string{"192.168.169.18", "192.168.169.75", "192.168.161.17", "127.0.0.1", "0.0.0.0"} {
		src.IP = net.ParseIP(ip)
		if _, ok := parse(packet); ok {
			t.Fatal("wrong source", ip)
		}
	}
}

func TestTargetBoundaries(t *testing.T) {
	n := sampleNetwork()
	gw := net.ParseIP("192.168.169.17")
	if !peerOn(n, gw) {
		t.Fatal("expected local gateway")
	}
	for _, ip := range []string{"192.168.169.75", "192.168.169.0", "192.168.169.255", "192.168.170.17", "127.0.0.1", "fc00::1", "8.8.8.8"} {
		if peerOn(n, net.ParseIP(ip)) {
			t.Fatal("not a peer", ip)
		}
	}
	gateways := []net.IP{gw, gw, net.ParseIP("10.0.0.1"), nil}
	list := destinations(n, gateways, nil)
	if len(list) != 2 || list[0].String() != "192.168.169.255" || !list[1].Equal(gw) {
		t.Fatal("bad auto target set", list)
	}
	manual := net.ParseIP("192.168.169.33")
	list = destinations(n, gateways, manual)
	if len(list) != 1 || !list[0].Equal(manual) {
		t.Fatal("manual host must disable automatic discovery")
	}
	if len(destinations(n, gateways, net.ParseIP("192.168.168.17"))) != 0 {
		t.Fatal("manual IP outside subnet")
	}
	n.Mask = net.CIDRMask(13, 32)
	if broadcast(n) != nil {
		t.Fatal("too broad")
	}
}

func TestGatewaysStayOnTheirAdapter(t *testing.T) {
	wifi, ethernet := linkID{index: 4}, linkID{index: 9}
	links := linkTable{wifi: sampleNetwork(), ethernet: sampleNetwork()}
	links[ethernet].IP = net.ParseIP("192.168.169.76")
	router := net.ParseIP("192.168.169.1")
	dhcp := net.ParseIP("192.168.169.2")
	gateways := gatewayTable{wifi.index: {router, router, net.ParseIP("10.0.0.1")}, ethernet.index: {dhcp}}
	for link, want := range map[linkID]net.IP{wifi: router, ethernet: dhcp} {
		got := gateways.targets(link, links)
		if len(got) != 1 || !got[0].Equal(want) {
			t.Fatalf("adapter %d got %v, want %v", link.index, got, want)
		}
	}
	if !links.owns(links[ethernet].IP) || links.owns(router) {
		t.Fatal("incorrect self-address filter")
	}
}

func TestRediscoveryWakesImmediately(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	rounds := make(chan struct{}, 2)
	m := &monitor{
		wake: make(chan struct{}, 1),
		links: func() linkTable {
			rounds <- struct{}{}
			return nil // Start no network I/O.
		},
	}
	m.rediscover()
	m.rediscover()
	if len(m.wake) != 1 {
		t.Fatal("repeated requests did not coalesce")
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		m.discover(ctx, nil, nil)
	}()
	for i := 0; i < 2; i++ {
		select {
		case <-rounds:
		case <-ctx.Done():
			t.Fatal("discovery waited for the periodic tick")
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("discovery did not stop")
	}
}

func TestPairing(t *testing.T) {
	if parseCode("aaaa 1111-FaCe") != "AAAA1111FACE" || parseCode("AAAA-1111") != "" || parseCode("AAAA-1111-ZFFF") != "" {
		t.Fatal("bad code normalization")
	}
	path := filepath.Join(t.TempDir(), "config", "phone.sha256")
	if got, err := readPin(path); err != nil || got != "" {
		t.Fatal(got, err)
	}
	_, pin := signedReply(t, "1")
	if err := savePin(path, pin); err != nil {
		t.Fatal(err)
	}
	if err := savePin(path, strings.Repeat("0", 64)); err == nil {
		t.Fatal("overwrote paired phone")
	}
	if got, err := readPin(path); err != nil || got != pin {
		t.Fatal(got, err)
	}
	if err := os.WriteFile(path, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := readPin(path); err == nil {
		t.Fatal("broken pin must block pairing")
	}
}

func TestForgetPairing(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "zRelay", "phone.sha256")
	if err := savePin(path, strings.Repeat("A", 64)); err != nil {
		t.Fatal(err)
	}
	key := filepath.Join(dir, "zRelay", macKeyFile)
	if err := os.WriteFile(key, []byte("key"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := forgetPairing(path); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{path, key} {
		if _, err := os.Stat(file); !os.IsNotExist(err) {
			t.Fatalf("pairing file remains: %s (%v)", file, err)
		}
	}
	if err := forgetPairing(path); err != nil {
		t.Fatal(err)
	}
}

func TestSessionLifecycle(t *testing.T) {
	p := phone{host: "192.168.169.17", session: sessionID, pin: strings.Repeat("B", 64), port: 8787, open: true}
	cleaned := 0
	now := time.Now()
	c := connection{p, now, func() error { cleaned++; return nil }}
	if !c.refresh(observation{p, now.Add(time.Second)}) || c.expired(now.Add(missingTimeout), false) || !c.expired(now.Add(missingTimeout+time.Second), false) {
		t.Fatal("duplicate or loss grace")
	}
	q := p
	q.full = true
	if c.refresh(observation{q, now}) {
		t.Fatal("changed forwarding capability")
	}
	q = p
	q.port++
	if c.refresh(observation{q, now}) {
		t.Fatal("new port")
	}
	q = p
	q.session = challenge
	if c.refresh(observation{q, now}) {
		t.Fatal("new session")
	}
	q = p
	q.pin = strings.Repeat("B", 63) + "C"
	if c.refresh(observation{q, now}) {
		t.Fatal("trusted short prefix only")
	}
	if c.stop() != nil || c.stop() != nil || cleaned != 1 || c.expired(now.Add(time.Hour), false) {
		t.Fatal("cleanup exactly once")
	}
}

func TestRegistrationLocalOnly(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusFound, http.StatusForbidden} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/" || r.Method != "GET" || r.Header.Get("Cookie") != "" {
				t.Error("unexpected request", r)
			}
			if status == http.StatusFound {
				w.Header().Set("Location", "/other")
			}
			w.WriteHeader(status)
		}))
		addr := server.Listener.Addr().(*net.TCPAddr)
		err := register(context.Background(), phone{host: addr.IP.String(), port: addr.Port})
		server.Close()
		if (err == nil) != (status == http.StatusOK) {
			t.Fatal(status, err)
		}
	}
}

func TestLanguageSelection(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{{nil, "en"}, {[]string{"-lang", "ko"}, "ko"}, {[]string{"--lang=ko", "-system"}, "ko"}, {[]string{"--", "-lang", "ko"}, "en"}, {[]string{"-lang=ko", "-lang=en"}, "en"}} {
		if got := languageArgs(tc.args); got != tc.want {
			t.Errorf("%v got %s, expected %s", tc.args, got, tc.want)
		}
	}
}

// Drive pairing, duplicate discovery, expiry, and exit with a fake browser.
// This does not modify the machine's proxy or open a browser.
func TestWatchPairAndExit(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	p := phone{host: "192.168.169.17", session: sessionID, pin: strings.Repeat("A", 64), port: 8787, open: true}
	bad := p
	bad.pin = strings.Repeat("B", 64)
	in := make(chan string)
	replies := make(chan observation)
	ticks := make(chan time.Time)
	path := filepath.Join(t.TempDir(), "pinned")
	n, stops := 0, 0
	connect := func(ctx context.Context, got phone, system bool) (func() error, error) {
		n++
		if got != p || system {
			t.Error("wrong phone or system activated")
		}
		if gotPin, e := readPin(path); e != nil || gotPin != p.pin {
			t.Error("must pair before activation")
		}
		return func() error { stops++; return nil }, nil
	}
	done := make(chan error, 1)
	m := &monitor{links: func() linkTable { return linkTable{p.link: sampleNetwork()} }, wake: make(chan struct{}, 1)}
	go func() { done <- m.watch(ctx, false, path, "", in, replies, ticks, connect) }()
	expectProbe := func() {
		t.Helper()
		select {
		case <-m.wake:
		case <-ctx.Done():
			t.Fatal("missing discovery request")
		}
	}
	input := func(line string) {
		select {
		case in <- line:
		case <-ctx.Done():
			t.Fatal("input timeout")
		}
	}
	send := func(q phone) {
		select {
		case replies <- observation{q, time.Now()}:
		case <-ctx.Done():
			t.Fatal("reply timeout")
		}
	}
	send(p) // before pairing
	input("AAAA-AAAA-AAAA")
	expectProbe()
	send(bad)
	send(p)
	send(p)
	send(bad)
	select {
	case ticks <- time.Now().Add(missingTimeout + time.Second):
	case <-ctx.Done():
		t.Fatal("tick timeout")
	}
	expectProbe()
	input("r")
	expectProbe()
	send(p)
	input("q")
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("exit timeout")
	}
	if n != 2 || stops != 2 {
		t.Fatalf("starts %d stops %d", n, stops)
	}
}
