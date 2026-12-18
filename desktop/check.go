package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const checkLimit = 8 << 20

func checkURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	invalid := errors.New(msg("Use a public HTTPS URL without a port, credentials, query or fragment.", "포트, 계정 정보, 쿼리, 프래그먼트가 없는 공개 HTTPS 주소를 사용하세요."))
	if err != nil || u.Scheme != "https" || u.User != nil || u.Host != u.Hostname() || strings.ContainsAny(raw, "?#") || !publicHost(u.Host) {
		return nil, invalid
	}
	return u, nil
}

// DNS names stay unresolved until the phone can check its own network's answers.
func publicHost(host string) bool {
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsGlobalUnicast() && !ip.IsPrivate()
	}
	if len(host) > 253 || !strings.Contains(host, ".") || strings.HasSuffix(host, ".") || strings.HasSuffix(strings.ToLower(host), ".localhost") || strings.HasSuffix(strings.ToLower(host), ".local") {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, c := range label {
			if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '-') {
				return false
			}
		}
	}
	last := host[strings.LastIndexByte(host, '.')+1]
	return last < '0' || last > '9'
}

type transferResult struct {
	bytes    int64
	duration time.Duration
	ok       bool
}

// No cookies, implicit proxies or redirects. Discard errors from the HTTP
// library because even a failed request may carry the full private URL.
func checkTransfer(ctx context.Context, target *url.URL, tr *http.Transport) transferResult {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return transferResult{}
	}
	req.Header.Set("Range", fmt.Sprintf("bytes=0-%d", checkLimit-1))
	req.Header.Set("Accept-Encoding", "identity")
	client := http.Client{Timeout: 25 * time.Second, Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	start := time.Now()
	res, err := client.Do(req)
	if err != nil {
		return transferResult{}
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusPartialContent {
		return transferResult{}
	}
	n, err := io.Copy(io.Discard, io.LimitReader(res.Body, checkLimit))
	return transferResult{n, time.Since(start), err == nil && n > 0}
}

type checkStats struct {
	passed int
	sum    time.Duration
}

func (s *checkStats) record(d time.Duration, ok bool) string {
	if !ok {
		return msg("miss", "실패")
	}
	s.passed++
	s.sum += d
	return d.Round(time.Microsecond).String()
}

func (s checkStats) report(protocol string, total int) {
	fmt.Printf(msg("%s · %d passed, %d missed", "%s · 성공 %d회, 실패 %d회"), protocol, s.passed, total-s.passed)
	if s.passed > 0 {
		fmt.Printf(msg(", mean RTT %v", ", 평균 왕복 %v"), (s.sum / time.Duration(s.passed)).Round(time.Microsecond))
	}
	fmt.Println()
}

func pinnedPhone(ctx context.Context, pin string, host net.IP) (phone, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	m := &monitor{links: networks}
	replies := make(chan observation, 8)
	go m.discover(ctx, host, replies)
	for {
		select {
		case <-ctx.Done():
			return phone{}, errors.New(msg("No signed reply from your paired phone. Check Wi-Fi and discovery.", "등록한 휴대전화의 서명 응답이 없습니다. Wi-Fi 및 자동 탐색을 확인하세요."))
		case q := <-replies:
			if q.pin == pin && !elapsed(time.Now(), q.at, 3*time.Second) && networks().contains(q.phone) {
				return q.phone, nil
			}
		}
	}
}

type measurement struct {
	rtt time.Duration
	ok  bool
}

func sampleLocal(ctx context.Context, p phone, all linkTable) (measurement, measurement) {
	if !all.contains(p) {
		return measurement{}, measurement{}
	}
	udp := make(chan measurement, 1)
	go func() {
		replies := make(chan observation, 1)
		start := time.Now()
		probe(ctx, p.link, []net.IP{net.ParseIP(p.host)}, all, replies)
		select {
		case q := <-replies:
			udp <- measurement{q.at.Sub(start), q.sameSession(p)}
		default:
			udp <- measurement{}
		}
	}()
	start := time.Now()
	ok := httpProof(ctx, p, all[p.link])
	httpSample := measurement{time.Since(start), ok}
	udpSample := <-udp
	if !networks().contains(p) {
		return measurement{}, measurement{}
	}
	return udpSample, httpSample
}

func diagnosticTransport(p phone) *http.Transport {
	tr := localTransport(net.ParseIP(p.link.address))
	tr.Proxy = http.ProxyURL(&url.URL{Scheme: "http", Host: net.JoinHostPort(p.host, fmt.Sprint(p.port))})
	return tr
}

func runDiagnostic(ctx context.Context, path, duration, raw, web string, host net.IP) error {
	d, err := time.ParseDuration(duration)
	if err != nil || d < 5*time.Second || d > time.Hour {
		return errors.New(msg("Choose -check 5s through -check 60m.", "-check 기간은 5s~60m 범위에서 지정하세요."))
	}
	var target, endpoint *url.URL
	if web != "" && raw != "" {
		return errors.New(msg("Choose either -check-web or -check-url.", "-check-web과 -check-url 중 하나만 선택하세요."))
	}
	if web != "" {
		if endpoint, err = checkURL(web); err != nil {
			return err
		}
		fmt.Printf(msg("HTTPS HEAD via proxy at %v. No page download. Carrier data charges may apply.\n", "%v에 프록시로 HTTPS HEAD 요청을 보냅니다. 페이지 본문은 받지 않습니다. 데이터 요금이 발생할 수 있습니다.\n"), webTimes(d))
	} else if raw != "" {
		if target, err = checkURL(raw); err != nil {
			return err
		}
		fmt.Println(msg("One HTTPS test through the approved proxy. Up to 8 MiB of response body plus overhead. Carrier data charges may apply.", "승인한 프록시로 HTTPS 요청 한 번을 전송합니다. 응답 본문 최대 8 MiB와 추가 통신량에 데이터 요금이 발생할 수 있습니다."))
	} else {
		fmt.Println(msg("Local checks only. No internet download.", "로컬 연결만 검사합니다. 인터넷 다운로드는 없습니다."))
	}
	pin, err := readPin(path)
	if err != nil {
		return err
	}
	if pin == "" {
		return needPairing()
	}
	p, err := pinnedPhone(ctx, pin, host)
	if err != nil {
		return err
	}
	fmt.Println(msg("Paired phone verified. Lock its screen now. Sampling every 3 seconds.", "등록한 휴대전화를 확인했습니다. 지금 화면을 잠그세요. 3초마다 검사합니다."))
	// Keep the final web checkpoint alive after local sampling ends.
	var webDone <-chan bool
	if endpoint != nil {
		webDone = startWebChecks(ctx, p, endpoint, d)
	}
	ctx, cancel := context.WithTimeout(ctx, d)
	defer cancel()
	var transfer chan transferResult
	if target != nil {
		if !networks().contains(p) {
			return errors.New(msg("The Wi-Fi link changed.", "Wi-Fi 연결이 변경됐습니다."))
		}
		tr := diagnosticTransport(p)
		transfer = make(chan transferResult, 1)
		go func() { transfer <- checkTransfer(ctx, target, tr) }()
	}
	tick := time.NewTicker(3 * time.Second)
	defer tick.Stop()
	var udp, tcp checkStats
	total := 0
	start := time.Now()
	for ctx.Err() == nil {
		a, b := sampleLocal(ctx, p, networks())
		if ctx.Err() != nil {
			break
		}
		total++
		fmt.Printf("%v · UDP %s · HTTP %s\n", time.Since(start).Round(time.Second), udp.record(a.rtt, a.ok), tcp.record(b.rtt, b.ok))
		select {
		case <-ctx.Done():
		case <-tick.C:
		}
	}
	udp.report("UDP", total)
	tcp.report("HTTP", total)
	if transfer != nil {
		r := <-transfer
		if !r.ok {
			return errors.New(msg("Download incomplete. Check phone approval, file URL and internet access.", "다운로드를 마치지 못했습니다. 휴대전화 승인, 파일 주소 및 인터넷 연결을 확인하세요."))
		}
		fmt.Printf("HTTPS · %d bytes · %v · %.2f Mbit/s\n", r.bytes, r.duration.Round(time.Millisecond), float64(r.bytes)*8e-6/r.duration.Seconds())
	}
	webOK := webDone == nil || <-webDone
	if errors.Is(ctx.Err(), context.Canceled) {
		return context.Canceled
	}
	if !webOK {
		return errors.New(msg("Some HTTPS checks did not reach an HTTP response. See the stages above.", "일부 HTTPS 검사에서 HTTP 응답을 받지 못했습니다. 위의 단계별 결과를 확인하세요."))
	}
	if total == 0 || tcp.passed != total || udp.passed != total {
		return errors.New(msg("Missing signed checks. Local replies do not prove internet access.", "일부 서명 응답을 받지 못했습니다. 로컬 응답만으로는 인터넷 연결을 확인할 수 없습니다."))
	}
	return nil
}
