package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestDiagnosticGuardrails(t *testing.T) {
	for _, s := range []string{"http://example.org", "https://localhost", "https://host.local", "https://127.0.0.1", "https://127.1", "https://192.168.1.1", "https://[::1]", "https://u:p@example.org", "https://example.org:443/", "https://example.org:9999", "https://example.org/private?secret", "https://example.org/#secret", "https://exa mple.org/"} {
		if _, err := checkURL(s); err == nil || strings.Contains(err.Error(), "secret") {
			t.Fatal("unsafe input accepted or logged")
		}
	}
	if _, err := checkURL("https://www.example.org/bigfile"); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(t.TempDir(), "missing")
	for _, d := range []string{"garbage", "0", "4s", "61m"} {
		if err := runDiagnostic(context.Background(), missing, d, "", "", nil); err == nil || err.Error() == needPairing().Error() {
			t.Fatal("duration", d)
		}
	}
	if err := runDiagnostic(context.Background(), missing, "5s", "", "", nil); err == nil || err.Error() != needPairing().Error() {
		t.Fatal("unpaired probe")
	}
	var stats checkStats
	stats.record(5*time.Millisecond, true)
	stats.record(time.Second, false)
	if stats.passed != 1 || stats.sum != 5*time.Millisecond {
		t.Fatal("miss counted")
	}
	u, h := sampleLocal(context.Background(), verifiedTestPeer(), nil)
	if u.ok || h.ok {
		t.Fatal("no link")
	}
}

// Every byte stays on loopback. The simulated phone accepts only HTTP CONNECT.
// A local TLS origin verifies the request and deliberately ignores the Range.
func TestDiagnosticHTTPS(t *testing.T) {
	for _, status := range []int{200, 206, 302, 403} {
		var hits, connections atomic.Int32
		origin := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits.Add(1)
			if r.Method != "GET" || r.URL.Path != "/download" || r.Header.Get("Range") != "bytes=0-8388607" || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
				t.Error("bad request")
			}
			if status == 302 {
				w.Header().Set("Location", "https://example.com/other")
			}
			w.WriteHeader(status)
			if status == 200 {
				_, _ = io.Copy(w, bytes.NewReader(make([]byte, checkLimit+8192)))
			} else {
				_, _ = io.WriteString(w, "ok")
			}
		}))
		proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			connections.Add(1)
			if r.Method != "CONNECT" || r.Host != "example.com:443" {
				t.Error("wrong proxy destination")
				w.WriteHeader(400)
				return
			}
			remote, err := net.Dial("tcp", origin.Listener.Addr().String())
			if err != nil {
				t.Error(err)
				return
			}
			defer remote.Close()
			client, _, err := w.(http.Hijacker).Hijack()
			if err != nil {
				t.Error(err)
				return
			}
			defer client.Close()
			fmt.Fprint(client, "HTTP/1.1 200 Connection Established\r\n\r\n")
			go io.Copy(remote, client)
			_, _ = io.Copy(client, remote)
		}))
		addr := proxy.Listener.Addr().(*net.TCPAddr)
		p := phone{host: addr.IP.String(), port: addr.Port, link: linkID{address: addr.IP.String()}}
		tr := diagnosticTransport(p)
		pool := x509.NewCertPool()
		pool.AddCert(origin.Certificate())
		tr.TLSClientConfig = &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
		target, err := checkURL("https://example.com/download")
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		result := checkTransfer(ctx, target, tr)
		cancel()
		proxy.Close()
		origin.Close()
		if hits.Load() != 1 || connections.Load() != 1 || result.ok != (status == 200 || status == 206) || status == 200 && result.bytes != checkLimit || status == 206 && result.bytes != 2 {
			t.Fatal("unexpected transfer", status, result, hits.Load(), connections.Load())
		}
	}
}
