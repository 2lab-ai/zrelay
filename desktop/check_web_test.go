package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestWebSchedule(t *testing.T) {
	for d, want := range map[time.Duration][]time.Duration{
		5 * time.Second:  {0, 5 * time.Second},
		2 * time.Minute:  {0, 2 * time.Minute},
		30 * time.Minute: {0, 2 * time.Minute, 30 * time.Minute},
	} {
		if got := webTimes(d); !reflect.DeepEqual(got, want) {
			t.Fatal(d, got)
		}
	}
	missing := filepath.Join(t.TempDir(), "missing")
	for _, pair := range [][2]string{{"https://example.com/", "https://example.com/"}, {"", "https://example.com/?secret"}, {"", "https://host.local/"}} {
		err := runDiagnostic(context.Background(), missing, "5s", pair[0], pair[1], nil)
		if err == nil || err.Error() == needPairing().Error() || strings.Contains(err.Error(), "secret") {
			t.Fatal("invalid check-web configuration or URL in error")
		}
	}
	target, _ := checkURL("https://example.com/")
	if r := sampleWeb(context.Background(), phone{}, target); r.verified {
		t.Fatal("no local link")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	select {
	case ok := <-startWebChecks(ctx, phone{}, target, time.Hour):
		if ok {
			t.Fatal("canceled check succeeded")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timer did not stop")
	}
}

// A loopback-only proxy fixture serves the TLS origin itself after CONNECT.
// No remote host or ordinary proxy settings are involved.
func TestWebStages(t *testing.T) {
	cert := httptest.NewTLSServer(nil)
	defer cert.Close()
	for _, tc := range []struct {
		name string
		want webResult
	}{
		{"pending", webResult{true, 403, false, 0}},
		{"upstream", webResult{true, 502, false, 0}},
		{"untrusted", webResult{true, 200, false, 0}},
		{"closed", webResult{true, 200, true, 0}},
		{"success", webResult{true, 200, true, 200}},
		{"redirect", webResult{true, 200, true, 302}},
		{"head unsupported", webResult{true, 200, true, 405}},
	} {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			var serving sync.WaitGroup
			defer serving.Wait()
			var hits atomic.Int32
			proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				serving.Add(1)
				defer serving.Done()
				if hits.Add(1) != 1 || req.Method != "CONNECT" || req.Host != "example.com:443" {
					t.Error("unexpected proxy request")
					w.WriteHeader(400)
					return
				}
				if tc.want.connect != 200 {
					w.WriteHeader(tc.want.connect)
					return
				}
				c, _, err := w.(http.Hijacker).Hijack()
				if err != nil {
					t.Error(err)
					return
				}
				defer c.Close()
				c.SetDeadline(time.Now().Add(5 * time.Second))
				fmt.Fprint(c, "HTTP/1.1 200 Connection Established\r\n\r\n")
				origin := tls.Server(c, cert.TLS)
				if err = origin.Handshake(); err != nil {
					if tc.want.tlsOK {
						t.Error(err)
					}
					return
				}
				r, err := http.ReadRequest(bufio.NewReader(origin))
				if err != nil {
					t.Error(err)
					return
				}
				defer r.Body.Close()
				if r.Method != "HEAD" || r.URL.Path != "/secret" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" || r.ContentLength != 0 {
					t.Error("unexpected origin request")
				}
				if tc.want.status != 0 {
					fmt.Fprintf(origin, "HTTP/1.1 %d Test\r\nLocation: https://example.com/other\r\nContent-Length: 90000000\r\n\r\n", tc.want.status)
				}
			}))
			defer proxy.Close()
			addr := proxy.Listener.Addr().(*net.TCPAddr)
			tr := diagnosticTransport(phone{host: addr.IP.String(), port: addr.Port, link: linkID{address: addr.IP.String()}})
			pool := x509.NewCertPool()
			if tc.want.tlsOK {
				pool.AddCert(cert.Certificate())
			}
			tr.TLSClientConfig = &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
			u, _ := checkURL("https://example.com/secret")
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			got := webHead(ctx, u, tr)
			if got != tc.want || hits.Load() != 1 || strings.Contains(got.summary(), "secret") {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}
