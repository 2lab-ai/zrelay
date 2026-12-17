package main

import (
	"context"
	"crypto/tls"
	"fmt"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"sync/atomic"
	"time"
)

func webTimes(d time.Duration) []time.Duration {
	if d > 2*time.Minute {
		return []time.Duration{0, 2 * time.Minute, d}
	}
	return []time.Duration{0, d}
}

type webResult struct {
	verified bool
	connect  int
	tlsOK    bool
	status   int
}

func (r webResult) summary() string {
	switch {
	case !r.verified:
		return msg("Skipped. Could not verify the same phone, session and Wi-Fi link.", "동일한 휴대전화, 세션, Wi-Fi 연결을 확인할 수 없어 건너뛰었습니다.")
	case r.connect == 0:
		return msg("No proxy CONNECT response.", "프록시 CONNECT 응답 없음")
	case r.connect != http.StatusOK:
		return fmt.Sprintf("CONNECT %d", r.connect)
	case !r.tlsOK:
		return msg("CONNECT 200 · TLS did not complete", "CONNECT 200 · TLS 연결 미완료")
	case r.status == 0:
		return msg("CONNECT 200 · TLS OK · no HTTP response", "CONNECT 200 · TLS 정상 · HTTP 응답 없음")
	}
	return fmt.Sprintf(msg("CONNECT 200 · TLS OK · HTTP %d", "CONNECT 200 · TLS 정상 · HTTP %d"), r.status)
}

// A fresh, explicitly proxied transport per sample. Never follow redirects, pass
// cookies, or print the URL, response text or errors that could contain it.
func webHead(ctx context.Context, target *url.URL, tr *http.Transport) webResult {
	var connect atomic.Int32
	var secure atomic.Bool
	tr.OnProxyConnectResponse = func(_ context.Context, _ *url.URL, _ *http.Request, res *http.Response) error {
		connect.Store(int32(res.StatusCode))
		return nil
	}
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		TLSHandshakeDone: func(_ tls.ConnectionState, err error) { secure.Store(err == nil) },
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, target.String(), nil)
	if err != nil || tr.Proxy == nil {
		return webResult{verified: true}
	}
	res, err := tr.RoundTrip(req)
	result := webResult{verified: true, connect: int(connect.Load()), tlsOK: secure.Load()}
	if err == nil {
		res.Body.Close()
		result.status = res.StatusCode
	}
	return result
}

func sampleWeb(ctx context.Context, p phone, target *url.URL) webResult {
	links := networks()
	if !links.contains(p) || !httpProof(ctx, p, links[p.link]) || !networks().contains(p) {
		return webResult{}
	}
	return webHead(ctx, target, diagnosticTransport(p))
}

// Checkpoints have independent deadlines. A slow handshake cannot delay the
// next checkpoint or pause local probes. Cancellation stops all timers.
func startWebChecks(ctx context.Context, p phone, target *url.URL, d time.Duration) <-chan bool {
	times := webTimes(d)
	done := make(chan bool, 1)
	results := make(chan bool, len(times))
	start := time.Now()
	for _, offset := range times {
		go func(at time.Duration) {
			timer := time.NewTimer(time.Until(start.Add(at)))
			defer timer.Stop()
			select {
			case <-ctx.Done():
				results <- false
				return
			case <-timer.C:
			}
			probe, cancel := context.WithTimeout(ctx, 15*time.Second)
			defer cancel()
			r := sampleWeb(probe, p, target)
			if ctx.Err() == nil {
				fmt.Printf("%s · HTTPS HEAD · %s\n", at, r.summary())
			}
			results <- r.status > 0
		}(offset)
	}
	go func() {
		count := 0
		for range times {
			if <-results {
				count++
			}
		}
		if ctx.Err() == nil {
			fmt.Printf(msg("HTTPS responses %d/%d. Any HTTP status confirms reachability. Check the page separately.\n", "HTTPS 응답 %d/%d회. HTTP 오류도 서버에 도달했음을 뜻합니다. 페이지가 정상적으로 열렸는지는 별도 확인이 필요합니다.\n"), count, len(times))
		}
		done <- count == len(times)
	}()
	return done
}
