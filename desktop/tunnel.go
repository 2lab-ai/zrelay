package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"golang.zx2c4.com/wireguard/tun"
)

// The browser login item cannot request elevation. The separate Wi-Fi
// login item requires explicit enrollment and a Mac challenge first.
func useAllApps(p phone, system, unattended bool) bool {
	return p.full && !system && !unattended
}

func laptopApproved(ctx context.Context, p phone) bool {
	ok, _ := laptopPolicy(ctx, p)
	return ok
}

func laptopPolicy(ctx context.Context, p phone) (approved, manualChecks bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.origin()+"status", nil)
	if err != nil {
		return false, false
	}
	client := http.Client{Timeout: 1800 * time.Millisecond, Transport: localTransport(net.ParseIP(p.link.address)),
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return false, false
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 32))
	return err == nil && resp.StatusCode == 200 && string(body) == "approved", resp.Header.Get("X-ZRelay-Checks") == "manual"
}

// Deployed phones that ignore the optional check header return a signed
// identity only. They still require a positive /status response. Never
// retry after a denial, timeout or malformed proof.
func tunnelApproved(ctx context.Context, p phone, proof proofResult) bool {
	if !p.full || ctx.Err() != nil {
		return false
	}
	approved := proof == approvalProof || (proof == identityProof && laptopApproved(ctx, p))
	return approved && ctx.Err() == nil
}

var fullUnavailable = osError{"All apps needs the approved phone on this Wi-Fi.", "이 Wi-Fi에서 휴대전화 연결과 노트북 승인을 확인하세요."}
var adminNeeded = osError{"Administrator access is required for All apps.", "모든 앱 연결에는 관리자 권한이 필요합니다."}

// Only the interactive Mac client registers this option. The phone cannot
// select it. Include it in the request digest verified by the helper.
var macPrimaryRequested bool
var startPrimary func(context.Context, string, phone) (restore func() error, active func() (bool, error), err error)

// The UI remains unprivileged. The helper gets a single immutable request,
// bound to the digest supplied at launch. No shell, paths or route instructions
// are accepted on the local control connection.
type networkRequest struct {
	Phone, Local, Session, Pin, Nonce, Lang string
	Index                                   int
	Primary                                 bool
}

func (v networkRequest) resolve(links linkTable) (phone, relay, error) {
	if _, err := hex.DecodeString(v.Pin); err != nil {
		return phone{}, relay{}, fullUnavailable
	}
	r, err := phoneRelay(v.Phone, links)
	if err != nil || !hex32(v.Session) || !hex32(v.Nonce) || len(v.Pin) != 64 || v.Index <= 0 ||
		(v.Lang != "en" && v.Lang != "ko") {
		return phone{}, relay{}, fullUnavailable
	}
	host, ps, _ := net.SplitHostPort(v.Phone)
	port, _ := strconv.Atoi(ps)
	for id, n := range links {
		if id.index == v.Index && id.address == v.Local && peerOn(n, net.ParseIP(host)) {
			return phone{host: host, port: port, session: v.Session, pin: v.Pin, full: true, link: id}, r, nil
		}
	}
	return phone{}, relay{}, fullUnavailable
}

func (m *monitor) launchTunnel(ctx context.Context, p phone) (func() error, error) {
	if !p.full {
		return nil, registrationError{fullUnavailable}
	}
	approved, manual := laptopPolicy(ctx, p)
	if !approved {
		return nil, registrationError{fullUnavailable}
	}
	if manual {
		m.ui.emit("checks", "manual")
	}
	return m.startTunnel(ctx, p, runElevated)
}

func (m *monitor) startTunnel(ctx context.Context, p phone, launch func(string, string, string) error, notices ...func(bool)) (func() error, error) {
	done := make(chan struct{})
	refresh := make(chan struct{}, 1)
	stop, err := startHelper(ctx, p, launch, refresh, func(state string) {
		switch state {
		case "done", "error":
			if m.helperPending.Swap(false) {
				m.ui.emit("repair", state)
			}
			return
		case "restored":
			m.ui.emit("repair", state)
			return
		}
		m.tunnelReady.Store(state == "ready")
		if state != "ready" && m.helperPending.Swap(false) {
			m.ui.emit("repair", "error")
		}
		if state == "ready" || state == "failed" {
			for _, notice := range notices {
				notice(state == "ready")
			}
		}
		switch state {
		case "ready":
			m.ui.helperEvent(p)(true)
		case "recovering":
			m.ui.emit("connecting", p.host)
		case "failed":
			close(done)
		}
	})
	if err == nil {
		m.helperDone = done
		m.helperRefresh = refresh
	}
	return stop, err
}

// The watcher queues at most one request for the current ready helper. The
// same control socket carries the result, never a new address or route.
func (m *monitor) refreshPrimary() bool {
	if m.helperRefresh == nil || !m.tunnelReady.Load() || !m.helperPending.CompareAndSwap(false, true) {
		return false
	}
	if !m.tunnelReady.Load() {
		m.helperPending.Store(false)
		return false
	}
	select {
	case m.helperRefresh <- struct{}{}:
		return true
	default:
		m.helperPending.Store(false)
		return false
	}
}

const refreshRequest byte = 'R'

func startHelper(ctx context.Context, p phone, launch func(string, string, string) error, refresh <-chan struct{}, notify func(string)) (func() error, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	token, err := challengeNonce()
	if err != nil {
		return nil, err
	}
	request, err := json.Marshal(networkRequest{
		Phone: net.JoinHostPort(p.host, strconv.Itoa(p.port)), Local: p.link.address,
		Session: p.session, Pin: p.pin, Nonce: token, Lang: language,
		Index: p.link.index, Primary: macPrimaryRequested,
	})
	if err != nil {
		return nil, err
	}
	hash := fmt.Sprintf("%x", sha256.Sum256(request))
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		return nil, err
	}
	port := strconv.Itoa(listener.Addr().(*net.TCPAddr).Port)
	fmt.Println(msg("All apps · Allow temporary network routes and Cloudflare DNS (1.1.1.1, 1.0.0.1) in the administrator prompt.",
		"모든 앱 · 임시 네트워크 경로와 Cloudflare DNS(1.1.1.1, 1.0.0.1)를 적용하려면 관리자 권한을 허용하세요."))
	session, cancel := context.WithCancel(ctx)
	done := make(chan error, 1)
	finished := make(chan struct{})
	go func() {
		// Windows returns as soon as UAC starts the worker. On other systems
		// the launcher waits for completion. The control socket owns its lifetime.
		if err := launch(exe, port, hash); err != nil {
			listener.Close()
		}
	}()
	go func() {
		defer close(finished)
		defer cancel()
		defer listener.Close()
		defer func() {
			if session.Err() == nil {
				notify("failed")
			} else {
				notify("inactive")
			}
		}()
		listener.SetDeadline(time.Now().Add(2 * time.Minute))
		c, err := listener.AcceptTCP()
		if err != nil {
			if session.Err() == nil {
				fmt.Fprintln(os.Stderr, adminNeeded, msg("Press r to retry.", "r을 입력해 다시 시도하세요."))
			}
			done <- nil
			return
		}
		listener.Close()
		defer c.Close()
		c.SetDeadline(time.Now().Add(5 * time.Second))
		in := bufio.NewReaderSize(c, 2048)
		hello, err := in.ReadSlice('\n')
		if err != nil || string(hello) != hash+"\n" || session.Err() != nil {
			done <- errors.New("zRelay helper handshake")
			return
		}
		if _, err := c.Write(append(request, '\n')); err != nil {
			done <- err
			return
		}
		c.SetDeadline(time.Time{})
		stop := context.AfterFunc(session, func() { c.CloseWrite(); c.SetReadDeadline(time.Now().Add(20 * time.Second)) })
		defer stop()
		go func() {
			for {
				select {
				case <-session.Done():
					return
				case <-refresh:
					c.SetWriteDeadline(time.Now().Add(time.Second))
					if _, err := c.Write([]byte{refreshRequest}); err != nil {
						c.CloseWrite()
						c.SetReadDeadline(time.Now().Add(20 * time.Second))
						return
					}
				}
			}
		}()
		for {
			msgline, err := in.ReadSlice('\n')
			if err != nil {
				if session.Err() == nil {
					fmt.Fprintln(os.Stderr, msg("Network helper stopped. Press r to retry.", "네트워크 연결이 중단됐습니다. r을 입력해 다시 시도하세요."))
				}
				done <- errors.New(msg("Could not verify network cleanup.", "네트워크 설정 복구를 확인하지 못했습니다."))
				return
			}
			switch string(msgline) {
			case "repair-done\n", "repair-error\n", "repair-restored\n":
				if session.Err() == nil {
					notify(string(msgline[len("repair-") : len(msgline)-1]))
				}
			case "inactive\n":
				notify("inactive")
			case "recovering\n":
				if session.Err() == nil {
					notify("recovering")
					fmt.Println(msg("Checking the phone again…", "휴대전화 연결을 다시 확인합니다."))
				}
			case "ready\n":
				if session.Err() != nil {
					continue
				}
				notify("ready")
				if macPrimaryRequested {
					fmt.Println(msg("Temporary IPv4 default active · phone reachable over Wi-Fi", "임시 IPv4 기본 경로 적용 완료 · 휴대전화 Wi-Fi 경로 확인"))
				}
				fmt.Println(msg("All apps connected · TCP, UDP and ping", "모든 앱 연결 완료 · TCP, UDP, ping"))
			case "cleanup-failed\n":
				done <- errors.New(msg("Could not verify network cleanup.", "네트워크 설정 복구를 확인하지 못했습니다."))
				return
			case "stopped\n":
				fmt.Println(msg("All apps disconnected. Press r to reconnect.", "모든 앱 연결을 해제했습니다. 다시 연결하려면 r을 입력하세요."))
				done <- nil
				return
			default:
				fmt.Fprintf(os.Stderr, "zRelay · %q\n", string(msgline[:len(msgline)-1]))
			}
		}
	}()
	return func() error { cancel(); listener.Close(); <-finished; return <-done }, nil
}

// The only instruction after the immutable, digest-bound request is an
// empty refresh. EOF, invalid bytes and a full queue end the grant.
func readHelperCommands(in *bufio.Reader, requests chan<- struct{}, cancel context.CancelFunc) {
	defer cancel()
	for {
		command, err := in.ReadByte()
		if err != nil || command != refreshRequest {
			return
		}
		select {
		case requests <- struct{}{}:
		default:
			return
		}
	}
}

func networkHelper(port, hash string) error {
	if portNumber(port) == 0 || len(hash) != 64 || !hex32(hash[:32]) || !hex32(hash[32:]) {
		return os.ErrInvalid
	}
	c, err := net.DialTimeout("tcp4", "127.0.0.1:"+port, 3*time.Second)
	if err != nil {
		return err
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(4 * time.Second))
	if _, err = fmt.Fprintln(c, hash); err != nil {
		return err
	}
	in := bufio.NewReaderSize(c, 2048)
	data, err := in.ReadSlice('\n')
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(data[:len(data)-1])) != hash {
		return os.ErrInvalid
	}
	var v networkRequest
	if json.Unmarshal(data, &v) != nil {
		return os.ErrInvalid
	}
	c.SetDeadline(time.Time{})
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer cancel()
	requests := make(chan struct{}, 1)
	go readHelperCommands(in, requests, cancel)
	p, r, err := v.resolve(networks())
	if err == nil {
		language = v.Lang
		err = maintainTunnel(ctx, c, time.Second, func(recovering bool, ready func() error) error {
			return serveNetwork(ctx, p, r, ready, c, requests, v.Primary, recovering)
		})
	}
	if err != nil {
		fmt.Fprintln(c, err)
	}
	if errors.Is(err, errCleanup) {
		fmt.Fprintln(c, "cleanup-failed")
	} else {
		fmt.Fprintln(c, "stopped")
	}
	return err
}

var (
	errNoContact = errors.New("zRelay: phone unavailable")
	errCleanup   = errors.New("zRelay: network cleanup failed")
)

// Keep the existing administrator grant only for a short interruption of
// a previously established tunnel. Each run owns its TUN, routes and DNS;
// all must be removed before we wait or ask for fresh signed approval.
// Never retry an initial failure, a denial, a different link or a cleanup error.
func maintainTunnel(ctx context.Context, control io.Writer, delay time.Duration, run func(bool, func() error) error) error {
	var connected, lost time.Time
	retries := 0
	ready := func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		_, err := fmt.Fprintln(control, "ready")
		if err == nil {
			connected, lost = time.Now(), time.Time{}
		}
		return err
	}
	for ctx.Err() == nil {
		err := run(!connected.IsZero(), ready)
		// Exact match deliberately excludes errors joined with cleanup failures.
		if err != errNoContact || connected.IsZero() || ctx.Err() != nil {
			return err
		}
		if lost.IsZero() && time.Since(connected) >= time.Minute {
			retries = 0
		}
		if retries >= 3 {
			return err
		}
		if lost.IsZero() {
			lost = time.Now()
			if _, err := fmt.Fprintln(control, "recovering"); err != nil {
				return err
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(delay << retries):
		}
		if elapsed(time.Now(), lost, systemTimeout) {
			return err
		}
		retries++
	}
	return nil
}

func tunnelCheck(ctx context.Context, p phone, links linkTable, recovering bool) error {
	if ctx.Err() != nil || !links.contains(p) {
		return fullUnavailable
	}
	return tunnelProofStatus(ctx, p, requestProof(ctx, p, links[p.link], true), recovering)
}

func tunnelProofStatus(ctx context.Context, p phone, proof proofResult, recovering bool) error {
	if proof == unreachableProof && ctx.Err() == nil {
		return errNoContact
	}
	// Re-entry without another OS prompt needs an approval bound to this
	// laptop's address. Identity alone can never authorize re-entry.
	if (recovering && proof != approvalProof) || !tunnelApproved(ctx, p, proof) {
		return fullUnavailable
	}
	return nil
}

// A primary route can disappear even when the phone and the packet tunnel
// remain healthy. Replace only our temporary primary service in that case.
// The caller serializes periodic and manual checks with final cleanup.
type primaryRoute struct {
	install func() (func() error, func() (bool, error), error)
	remove  func() error
	active  func() (bool, error)
	since   time.Time
	repairs int
}

func (p *primaryRoute) open() error {
	var err error
	p.remove, p.active, err = p.install()
	return err
}

func (p *primaryRoute) close() error {
	if p.remove == nil {
		return nil
	}
	remove := p.remove
	p.remove, p.active = nil, nil
	return remove()
}

func (p *primaryRoute) ensure(approve func() error) (bool, error) {
	ok, err := p.active()
	if err != nil || ok {
		return false, err
	}
	if time.Since(p.since) >= time.Minute {
		p.since, p.repairs = time.Now(), 0
	}
	if p.repairs >= 3 {
		return false, fullUnavailable
	}
	p.repairs++
	if err := p.close(); err != nil {
		return false, errors.Join(errCleanup, err)
	}
	if err := approve(); err != nil {
		return false, err
	}
	if err := p.open(); err != nil {
		return false, err
	}
	if err := approve(); err != nil {
		return false, err
	}
	return true, nil
}

func serveNetwork(ctx context.Context, p phone, r relay, ready func() error, control io.Writer, requests <-chan struct{}, primary, recovering bool) (result error) {
	if primary && startPrimary == nil {
		return os.ErrInvalid
	}
	// Re-check the signed identity and authorization after the OS prompt.
	checkPhone := func() error {
		return tunnelCheck(ctx, p, networks(), recovering)
	}
	if err := checkPhone(); err != nil {
		return err
	}
	name, err := deviceName()
	if err != nil {
		return err
	}
	if name != "utun" {
		if _, err := net.InterfaceByName(name); err == nil {
			return errors.New("zRelay adapter already exists")
		}
	}
	device, err := tun.CreateTUN(name, tunnelMTU)
	if err != nil {
		return fmt.Errorf("TUN: %w", err)
	}
	cleanup := func(close func() error) {
		if err := close(); err != nil {
			result = errors.Join(result, errCleanup, err)
		}
	}
	defer cleanup(device.Close)
	name, err = device.Name()
	if err != nil {
		return err
	}
	go func() {
		for range device.Events() {
		}
	}()
	if err := checkPhone(); err != nil {
		return err
	}
	session, cancel := context.WithCancel(ctx)
	defer cancel()
	ended := make(chan error, 1)
	var udp packetUDP
	go func() { ended <- udp.runPackets(session, device, r) }()
	restore, err := setupRoutes(name, p)
	if err != nil {
		return err
	}
	defer func() {
		cancel()
		cleanup(restore)
	}()
	var route *primaryRoute
	if primary {
		if err := checkPhone(); err != nil {
			return err
		}
		route = &primaryRoute{install: func() (func() error, func() (bool, error), error) {
			return startPrimary(session, name, p)
		}}
		if err := route.open(); err != nil {
			return err
		}
		defer func() {
			cancel()
			cleanup(route.close)
		}()
	}
	if err := checkPhone(); err != nil {
		return err
	}
	// Do not carry a request that raced a disconnect into a new TUN.
	select {
	case <-requests:
		if _, err := fmt.Fprintln(control, "repair-error"); err != nil {
			return err
		}
	default:
	}
	if err := ready(); err != nil {
		return err
	}
	defer fmt.Fprintln(control, "inactive") // Withdraw readiness before tearing down routes and DNS.
	tick := time.NewTicker(3 * time.Second)
	defer tick.Stop()
	verify := func(strict bool) error {
		if err := tunnelCheck(ctx, p, networks(), recovering || strict); err != nil {
			return err
		}
		if strict && !networks().contains(p) {
			return fullUnavailable
		}
		return nil
	}
	for {
		manual := false
		select {
		case <-ctx.Done():
			return nil
		case err := <-ended:
			return err
		case <-requests:
			manual = true
		case <-tick.C:
		}
		if err := maintainRoutes(ctx, manual, verify, route, udp.reset, control); err != nil {
			if manual {
				fmt.Fprintln(control, "repair-error")
			}
			return err
		}
	}
}

func maintainRoutes(ctx context.Context, manual bool, verify func(bool) error, route *primaryRoute, resetUDP func(), control io.Writer) error {
	if err := verify(manual); err != nil {
		return err
	}
	var restored bool
	if route != nil {
		var err error
		restored, err = route.ensure(func() error { return verify(true) })
		if err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if manual {
		// A stuck flow must not prevent future authorization checks or
		// hold the helper open after the user disconnects.
		done := make(chan struct{})
		go func() { resetUDP(); close(done) }()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
			return fullUnavailable
		case <-done:
		}
		_, err := fmt.Fprintln(control, "repair-done")
		return err
	}
	if restored {
		_, err := fmt.Fprintln(control, "repair-restored")
		return err
	}
	return nil
}
