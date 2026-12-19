package main

import (
	"context"
	"fmt"
	"net"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tailscale.com/ipn/store/mem"
	"tailscale.com/net/netns"
	"tailscale.com/tailcfg"
	"tailscale.com/tsnet"
	"tailscale.com/tstest/integration"
	"tailscale.com/tstest/integration/testcontrol"
	"tailscale.com/types/logger"
)

// Run the same binary in two isolated kernel network namespaces. Only the
// control address, synthetic peer IP and synchronization markers cross via disk.
func TestPeers(t *testing.T) {
	const host = "192.0.2.2"
	lab, role := os.Getenv("LAB"), os.Getenv("ROLE")
	if lab == "" || (role != "client" && role != "server") {
		t.Fatal("LAB and ROLE are required")
	}
	for _, name := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "http_proxy", "https_proxy", "all_proxy", "TS_AUTHKEY", "TS_AUTH_KEY", "TS_CLIENT_ID", "TS_CLIENT_SECRET", "TS_ID_TOKEN", "TS_AUDIENCE"} {
		t.Setenv(name, "")
	}
	netns.SetEnabled(false)
	t.Cleanup(func() { netns.SetEnabled(true) })
	publish := func(key, value string) {
		t.Helper()
		file := filepath.Join(lab, key)
		if err := os.WriteFile(file+".tmp", []byte(value+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(file+".tmp", file); err != nil {
			t.Fatal(err)
		}
	}
	read := func(key string, timeout time.Duration) string {
		t.Helper()
		due := time.Now().Add(timeout)
		for time.Now().Before(due) {
			b, err := os.ReadFile(filepath.Join(lab, key))
			if err == nil {
				return strings.TrimSpace(string(b))
			}
			if !os.IsNotExist(err) {
				t.Fatal(err)
			}
			time.Sleep(40 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for %s", key)
		return ""
	}
	var controlURL string
	if role == "server" {
		derp := integration.RunDERPAndSTUN(t, logger.Discard, host)
		ctl := &testcontrol.Server{DERPMap: derp, DNSConfig: &tailcfg.DNSConfig{Proxied: true}, MagicDNSDomain: "lab.ts.net", Logf: logger.Discard}
		srv := httptest.NewUnstartedServer(ctl)
		ctl.HTTPTestServer = srv
		srv.Listener.Close()
		ln, err := net.Listen("tcp4", host+":0")
		if err != nil {
			t.Fatal(err)
		}
		srv.Listener = ln
		srv.Start()
		t.Cleanup(srv.Close)
		controlURL = srv.URL
		publish("control", controlURL)
		t.Logf("isolated control=%s DERP=%d STUN=%d", controlURL, derp.Regions[1].Nodes[0].DERPPort, derp.Regions[1].Nodes[0].STUNPort)
	} else {
		controlURL = read("control", 10*time.Second)
		a, err := netip.ParseAddrPort(strings.TrimPrefix(controlURL, "http://"))
		if err != nil || a.Addr().String() != host || a.Port() == 0 || controlURL != "http://"+a.String() {
			t.Fatal("unexpected control address")
		}
	}
	node := &tsnet.Server{Hostname: "lab-" + role, Dir: t.TempDir(), Store: new(mem.Store), Ephemeral: true, ControlURL: controlURL, UserLogf: logger.Discard}
	defer node.Close()
	up, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	_, err := node.Up(up)
	cancel()
	if err != nil {
		t.Fatalf("%s Up: %v", role, err)
	}
	self, _ := node.TailscaleIPs()
	if !self.Is4() {
		t.Fatal("missing local tailnet IPv4")
	}
	t.Logf("%s up %s", role, self)
	if role == "server" {
		publish("peer", self.String())
		for until := time.Now().Add(110 * time.Second); time.Now().Before(until); time.Sleep(100 * time.Millisecond) {
			if _, err := os.Stat(filepath.Join(lab, "done")); err == nil {
				return
			}
		}
		return
	}
	peer, err := netip.ParseAddr(read("peer", 10*time.Second))
	if err != nil || peer == self || !netip.MustParsePrefix("100.64.0.0/10").Contains(peer) {
		t.Fatal("invalid peer IP")
	}
	lc, err := node.LocalClient()
	if err != nil {
		t.Fatal(err)
	}
	sample := func(ctx context.Context, label string, kind tailcfg.PingType) (ok, direct bool) {
		start := time.Now()
		ctx, stop := context.WithTimeout(ctx, 2*time.Second)
		defer stop()
		result, err := lc.Ping(ctx, peer, kind)
		elapsed := time.Since(start)
		if err != nil || result == nil {
			t.Logf("%s %s FAIL elapsed=%s err=%v", label, kind, elapsed, err)
			return false, false
		}
		ok = result.Err == "" && !result.IsLocalIP && result.IP == peer.String() && result.LatencySeconds > 0
		if kind != tailcfg.PingDisco {
			ok = ok && result.NodeIP == peer.String()
		}
		ep, e := netip.ParseAddrPort(result.Endpoint)
		direct = ok && kind == tailcfg.PingDisco && e == nil && ep.Addr().String() == host && result.DERPRegionID == 0 && result.PeerRelay == ""
		t.Logf("%s %s ok=%t peer=%s rtt_ms=%.3f elapsed_ms=%.3f endpoint=%q derp=%d direct_disco=%t err=%q", label, kind, ok, result.IP, 1000*result.LatencySeconds, float64(elapsed)/float64(time.Millisecond), result.Endpoint, result.DERPRegionID, direct, result.Err)
		return
	}
	for _, phase := range []string{"before", "after"} {
		if phase == "after" {
			publish("reset", "1")
			read("reset-ok", 10*time.Second)
		}
		ctx, stop := context.WithTimeout(context.Background(), 22*time.Second)
		start := time.Now()
		var pairs, attempts, failures int
		var direct bool
		for ctx.Err() == nil && pairs < 7 {
			attempts++
			label := fmt.Sprintf("%s[%02d]", phase, attempts)
			if !direct || pairs == 6 {
				_, observed := sample(ctx, label, tailcfg.PingDisco)
				direct = direct || observed
			}
			tsmp, _ := sample(ctx, label, tailcfg.PingTSMP)
			icmp, _ := sample(ctx, label, tailcfg.PingICMP)
			if tsmp && icmp {
				pairs++
				if pairs == 1 {
					t.Logf("%s first_pair_after=%s", phase, time.Since(start))
				}
			} else {
				failures++
			}
			if pairs < 7 {
				time.Sleep(220 * time.Millisecond)
			}
		}
		stop()
		t.Logf("%s pairs=%d attempts=%d failed_pairs=%d direct_disco_seen=%t duration=%s", phase, pairs, attempts, failures, direct, time.Since(start))
		if pairs < 5 {
			t.Fatalf("%s insufficient paired TSMP and ICMP responses", phase)
		}
	}
}
