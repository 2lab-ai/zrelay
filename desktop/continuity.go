package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"time"
)

const (
	proofDelay     = 6 * time.Second
	missingTimeout = 90 * time.Second
	systemTimeout  = 12 * time.Second
)

// The link is observed locally, never read from the signed packet, persisted or sent.
// The adapter's address can change when moving between Wi-Fi networks, even
// where both use the same private IPv4 range.
type linkID struct {
	index   int
	device  string
	address string
	prefix  int
}

type linkTable map[linkID]*net.IPNet

func (links linkTable) contains(p phone) bool {
	ip := net.ParseIP(p.host)
	n, ok := links[p.link]
	return ok && peerOn(n, ip) && !links.owns(ip)
}

func (links linkTable) owns(ip net.IP) bool {
	for _, local := range links {
		if local.IP.Equal(ip) {
			return true
		}
	}
	return false
}

// The watcher alone updates current. Discovery may read an immutable snapshot
// only after successful pinning and activation, and never across a link change.
type monitor struct {
	ui            uiEvents
	login         *loginConfig
	manageLogin   func(string) error // Only set for a manual browser session on a terminal.
	current       atomic.Pointer[observation]
	links         func() linkTable
	wake          chan struct{}
	tunnelReady   atomic.Bool // Only the helper can confirm active routes and DNS.
	helperRefresh chan struct{}
	helperPending atomic.Bool
	helperDone    <-chan struct{} // Only the watcher swaps or clears it, one per launch.
}

func (m *monitor) paired(all linkTable, manual net.IP) *observation {
	peer := m.current.Load()
	if peer == nil || !all.contains(peer.phone) || (manual != nil && !manual.Equal(net.ParseIP(peer.host))) {
		return nil
	}
	return peer
}

// Some monotonic clocks stop while the laptop sleeps. A proof queued
// before sleep must not be treated as a new challenge after resume.
func elapsed(now, since time.Time, duration time.Duration) bool {
	return now.Sub(since) >= duration || now.Round(0).Sub(since.Round(0)) >= duration
}

func (o observation) needsProof(now time.Time) bool { return elapsed(now, o.at, proofDelay) }

func (m *monitor) update(c *connection) {
	if c.close == nil {
		m.current.Store(nil)
		return
	}
	m.current.Store(&observation{c.phone, c.last})
}

func challengeNonce() (string, error) {
	var r [16]byte
	if _, err := rand.Read(r[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(r[:]), nil
}

func localTransport(ip net.IP) *http.Transport {
	tr := &http.Transport{DisableKeepAlives: true, DisableCompression: true, MaxResponseHeaderBytes: 8192}
	if ip != nil {
		d := &net.Dialer{LocalAddr: &net.TCPAddr{IP: ip}}
		tr.DialContext = func(ctx context.Context, _, addr string) (net.Conn, error) { return d.DialContext(ctx, "tcp4", addr) }
	}
	return tr
}

type proofResult int

const (
	invalidProof     proofResult = iota
	unreachableProof             // No reply to a local challenge, never an authorization.
	identityProof
	approvalProof
)

func verifyHTTPReply(p phone, local *net.IPNet, nonce string, res *http.Response, checkApproval bool) proofResult {
	if res.StatusCode != http.StatusOK || res.ContentLength > 512 {
		return invalidProof
	}
	media, _, err := mime.ParseMediaType(res.Header.Get("Content-Type"))
	if err != nil || media != "text/plain" {
		return invalidProof
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, 513))
	if err != nil {
		// A sleep transition can interrupt a response after the headers.
		// Only a fresh, complete proof can ever authorize a reconnect.
		var op *net.OpError
		if errors.As(err, &op) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, io.ErrUnexpectedEOF) {
			return unreachableProof
		}
		return invalidProof
	}
	if len(body) > 512 {
		return invalidProof
	}
	raw := string(body)
	approval := checkApproval && p.full && strings.HasPrefix(raw, "ZRA ")
	verified, ok := verifyStatement(raw, net.ParseIP(p.host), local, nonce, approval)
	if !ok || !p.sameSession(verified) {
		return invalidProof
	}
	if approval {
		return approvalProof
	}
	return identityProof
}

// No redirects, cookies, environment proxy or third-party endpoint. An HTTP
// proof can refresh an active session, never pair, register, or start one.
func (m *monitor) prove(ctx context.Context, active observation, replies chan<- observation) {
	p := active.phone
	links := m.links()
	if !active.needsProof(time.Now()) || !links.contains(p) || !m.matches(p) {
		return
	}
	if !httpProof(ctx, p, links[p.link]) || !m.matches(p) || !m.links().contains(p) {
		return
	}
	p.liveness = true
	select {
	case replies <- observation{p, time.Now()}:
	case <-ctx.Done():
	}
}

func (m *monitor) matches(p phone) bool {
	active := m.current.Load()
	return active != nil && active.link == p.link && active.sameSession(p)
}

func httpProof(ctx context.Context, p phone, local *net.IPNet) bool {
	return requestProof(ctx, p, local, false) == identityProof
}

func requestProof(ctx context.Context, p phone, local *net.IPNet, checkApproval bool) proofResult {
	nonce, err := challengeNonce()
	if err != nil {
		return invalidProof
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.origin()+"discover/"+nonce, nil)
	if err != nil {
		return invalidProof
	}
	if checkApproval {
		req.Header.Set("X-ZRelay-Check", "approval")
	}
	const timeout = 1500 * time.Millisecond
	client := http.Client{Timeout: timeout, Transport: localTransport(local.IP),
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	started := time.Now()
	res, err := client.Do(req)
	if err != nil {
		// Never treat malformed headers, redirects or a refused approval as a
		// sleeping phone. A cancelled parent must not enter recovery either.
		var op *net.OpError
		if ctx.Err() == nil && (errors.As(err, &op) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, io.EOF)) {
			return unreachableProof
		}
		return invalidProof
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusServiceUnavailable {
		return unreachableProof
	}
	proof := verifyHTTPReply(p, local, nonce, res, checkApproval)
	if ctx.Err() != nil {
		return invalidProof
	}
	if proof != invalidProof && elapsed(time.Now(), started, timeout) {
		return unreachableProof
	}
	return proof
}
