package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestAllAppsRequiresManualPairedSession(t *testing.T) {
	p := verifiedTestPeer()
	for mask := 0; mask < 8; mask++ {
		p.full = mask&1 != 0
		if useAllApps(p, mask&2 != 0, mask&4 != 0) != (mask == 1) {
			t.Fatal("unexpected privilege prompt", mask)
		}
	}
	c := connection{phone: p, last: time.Now(), close: func() error { return nil }}
	if !c.expired(c.last.Add(systemTimeout), false) {
		t.Fatal("stale full session")
	}
}

func TestTunnelScope(t *testing.T) {
	p := verifiedTestPeer()
	p.full = true
	a := linkTable{p.link: sampleNetwork()}
	v := networkRequest{p.host + ":8877", p.link.address, p.session, p.pin, strings.Repeat("f", 32), "ko", p.link.index, false, false, false}
	q, r, err := v.resolve(a)
	if err != nil || !q.sameSession(p) || q.link != p.link || r.addr != v.Phone {
		t.Fatal("scope", err)
	}
	for _, key := range []string{"adapter", "host", "local", "nonce", "session", "pin", "language"} {
		x := v
		switch key {
		case "adapter":
			x.Index++
		case "host":
			x.Phone = "1.1.1.1:8787"
		case "local":
			x.Local = p.host
		case "nonce":
			x.Nonce = ""
		case "session":
			x.Session += "0"
		case "pin":
			x.Pin = strings.Repeat("X", 64)
		case "language":
			x.Lang = "oops"
		}
		if _, _, err := x.resolve(a); err == nil {
			t.Fatal("accepted", key)
		}
	}
}

func TestApprovalProbeRequests(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/status" {
			t.Error("unexpected approval path")
		}
		calls.Add(1)
		fmt.Fprint(w, "approved")
	}))
	defer srv.Close()
	p := phone{host: "127.0.0.1", port: srv.Listener.Addr().(*net.TCPAddr).Port, full: true, link: linkID{address: "127.0.0.1"}}
	ctx := context.Background()
	if !tunnelApproved(ctx, p, approvalProof) || tunnelApproved(ctx, p, invalidProof) || calls.Load() != 0 {
		t.Fatal("combined proof or failed check triggered another HTTP connection")
	}
	if !tunnelApproved(ctx, p, identityProof) || calls.Load() != 1 {
		t.Fatal("identity-only response skipped approval check")
	}
	ctx, cancel := context.WithCancel(ctx)
	cancel()
	if tunnelApproved(ctx, p, approvalProof) || tunnelApproved(ctx, p, identityProof) || calls.Load() != 1 {
		t.Fatal("cancelled setup accepted a proof or retried")
	}
}

func TestTunnelApproval(t *testing.T) {
	for _, value := range []string{"pending", "approved", "blocked", "expired", "exhausted", "approved\n", "redirect"} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/status" {
				t.Error("unexpected path")
				return
			}
			if value == "redirect" {
				http.Redirect(w, r, "/other", 302)
				return
			}
			fmt.Fprint(w, value)
		}))
		addr := srv.Listener.Addr().(*net.TCPAddr)
		p := phone{host: "127.0.0.1", port: addr.Port, full: true, link: linkID{address: "127.0.0.1"}}
		got := laptopApproved(context.Background(), p)
		srv.Close()
		if got != (value == "approved") {
			t.Fatal(value)
		}
	}
}

// The mock only accepts the loopback control request and waits for EOF.
// No elevated process is started, and no host network settings are changed.
func TestHelperBoundToParent(t *testing.T) {
	p := verifiedTestPeer()
	p.full = true
	ready := make(chan error, 1)
	helper := func(exe, port, hash string) error {
		c, err := net.DialTimeout("tcp4", "127.0.0.1:"+port, 2*time.Second)
		if err != nil {
			ready <- err
			return err
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(4 * time.Second))
		fmt.Fprintln(c, hash)
		in := bufio.NewReader(c)
		data, err := in.ReadSlice('\n')
		if err != nil {
			ready <- err
			return err
		}
		var v networkRequest
		if fmt.Sprintf("%x", sha256.Sum256(data[:len(data)-1])) != hash || json.Unmarshal(data, &v) != nil || !hex32(v.Nonce) || v.Phone != p.host+":"+strconv.Itoa(p.port) || v.Pin != p.pin {
			ready <- fmt.Errorf("invalid request")
			return nil
		}
		fmt.Fprintln(c, "ready")
		ready <- nil
		if _, err := in.ReadByte(); err == nil {
			return fmt.Errorf("unexpected control data")
		}
		_, err = fmt.Fprintln(c, "stopped")
		return err
	}
	stop, err := startNetworkHelper(context.Background(), p, helper, helperEvents{})
	if err != nil {
		t.Fatal(err)
	}
	if err := <-ready; err != nil {
		t.Fatal(err)
	}
	if err := stop(); err != nil {
		t.Fatal(err)
	}
}
