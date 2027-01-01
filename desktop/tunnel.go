package main

import (
	"bufio"
	"bytes"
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
	"strings"
	"sync/atomic"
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
	_, approved := relayStatus(ctx, p)
	return approved
}

func relayStatus(ctx context.Context, p phone) (int, bool) {
	capacity, _, approved := relayCapabilities(ctx, p)
	return capacity, approved
}

func relayCapabilities(ctx context.Context, p phone) (capacity int, udpSource, approved bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.origin()+"status", nil)
	if err != nil {
		return 0, false, false
	}
	client := http.Client{Timeout: 1800 * time.Millisecond, Transport: localTransport(net.ParseIP(p.link.address)),
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return 0, false, false
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 32))
	if err != nil || resp.StatusCode != http.StatusOK || string(body) != "approved" || ctx.Err() != nil {
		return 0, false, false
	}
	if !p.full {
		return 0, false, true
	}
	capacity, err = muxAdvertisement(resp.Header)
	return capacity, capacity > 0 && offersUDPSource(resp.Header), err == nil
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

var fullUnavailable = osError{"All apps needs the approved phone on this Wi-Fi.", "이 Wi-Fi에서 휴대폰 연결과 노트북 승인을 확인하세요."}
var adminNeeded = osError{"Administrator access is required for All apps.", "모든 앱 연결에는 관리자 권한이 필요합니다."}

// Only the interactive Mac client registers this option. The phone cannot
// select it. Include it in the request digest verified by the helper.
var macPrimaryRequested bool
var startPrimary func(context.Context, string, phone) (restore func() error, healthy func() bool, err error)

// The UI remains unprivileged. The helper gets a single immutable request,
// bound to the digest supplied at launch. No shell, paths or route instructions
// are accepted on the local control connection. With Keep the helper also
// waits between tunnels for the same phone key.
type networkRequest struct {
	Phone, Local, Session, Pin, Nonce, Lang string
	Index                                   int
	Primary, UI, Keep                       bool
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

func launchTunnel(ctx context.Context, p phone, events helperEvents) (func() error, error) {
	if !p.full || !laptopApproved(ctx, p) {
		return nil, registrationError{fullUnavailable}
	}
	return startNetworkHelper(ctx, p, func(exe, port, hash string) error {
		return runElevated(exe, port, hash, events.keep != nil)
	}, events)
}

func launchRequest(p phone) networkRequest {
	return networkRequest{
		Phone: net.JoinHostPort(p.host, strconv.Itoa(p.port)), Local: p.link.address,
		Session: p.session, Pin: p.pin, Index: p.link.index,
	}
}

func startNetworkHelper(ctx context.Context, p phone, launch func(string, string, string) error, events helperEvents) (func() error, error) {
	notify := func(ready bool) {
		if events.state != nil {
			events.state(ready)
		}
	}
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	token, err := challengeNonce()
	if err != nil {
		return nil, err
	}
	v := launchRequest(p)
	v.Nonce, v.Lang = token, language
	v.Primary, v.UI, v.Keep = macPrimaryRequested, events.ui != nil, events.keep != nil
	request, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	hash := fmt.Sprintf("%x", sha256.Sum256(request))
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		return nil, err
	}
	port := strconv.Itoa(listener.Addr().(*net.TCPAddr).Port)
	if !serviceReady() {
		fmt.Println(msg("All apps · Allow temporary network routes and Cloudflare DNS (1.1.1.1, 1.0.0.1) in the administrator prompt.",
			"모든 앱 · 임시 네트워크 경로와 Cloudflare DNS(1.1.1.1, 1.0.0.1)를 적용하려면 관리자 권한을 허용하세요."))
		if v.Keep && !v.UI {
			fmt.Println(msg("This also covers reconnecting to this phone until you quit.", "종료할 때까지 이 휴대폰에 다시 연결할 때도 적용됩니다."))
		}
	}
	session, cancel := context.WithCancel(ctx)
	done := make(chan error, 1)
	finished := make(chan struct{})
	var kept atomic.Bool // The user did not replace the saved phone.
	go func() {
		// Windows returns as soon as UAC starts the worker. On other systems
		// the launcher waits for completion. The control socket owns its lifetime.
		if err := launch(exe, port, hash); err != nil {
			kept.Store(errors.Is(err, errPhoneKept))
			listener.Close()
		}
	}()
	go func() {
		defer close(finished)
		defer listener.Close()
		var failure error = adminNeeded
		defer func() {
			if session.Err() == nil {
				if events.failed != nil {
					events.failed(failure)
				} else {
					notify(false)
				}
			}
		}()
		listener.SetDeadline(time.Now().Add(2 * time.Minute))
		c, err := listener.AcceptTCP()
		if err != nil {
			if kept.Load() {
				failure = errPhoneKept
			}
			if session.Err() == nil {
				fmt.Fprintln(os.Stderr, failure, msg("Press r to retry.", "r을 입력해 다시 시도하세요."))
			}
			done <- nil
			return
		}
		listener.Close()
		failure = errors.New(msg("Could not start network routes. Check Wi-Fi and permissions, then retry.", "네트워크 경로 설정 실패. Wi-Fi와 권한을 확인하고 다시 시도하세요."))
		defer c.Close()
		c.SetDeadline(time.Now().Add(5 * time.Second))
		in := bufio.NewReaderSize(c, 2048)
		cancelHandshake := context.AfterFunc(session, func() { c.Close() })
		hello, err := in.ReadSlice('\n')
		if !cancelHandshake() || session.Err() != nil {
			done <- nil
			return
		}
		if err != nil || string(hello) != hash+"\n" {
			done <- errors.New("zRelay helper handshake")
			return
		}
		if events.authorized != nil && !events.authorized() {
			done <- nil
			return
		}
		if _, err := c.Write(append(request, '\n')); err != nil {
			done <- err
			return
		}
		c.SetDeadline(time.Time{})
		app := newAppConn(c)
		stop := context.AfterFunc(session, func() { app.CloseWrite(); c.SetReadDeadline(time.Now().Add(20 * time.Second)) })
		defer stop()
		var link *helperLink
		if events.keep != nil {
			link = newHelperLink(app, token, finished)
			events.keep(link)
		}
		ready := false
		var sending atomic.Bool
		for {
			msgline, err := in.ReadSlice('\n')
			if err != nil {
				if session.Err() == nil {
					fmt.Fprintln(os.Stderr, msg("Network helper stopped. Press r to retry.", "네트워크 연결이 중단됐습니다. r을 입력해 다시 시도하세요."))
				}
				if link.waiting() {
					done <- nil // Its last tunnel was already taken down.
				} else {
					done <- errors.New(msg("Could not verify network cleanup.", "네트워크 설정 복구를 확인하지 못했습니다."))
				}
				return
			}
			if body, ok := bytes.CutPrefix(msgline, []byte(linkStatsPrefix)); ok {
				if link != nil {
					link.reports.Add(1)
				}
				if ready && events.ui != nil && session.Err() == nil {
					if detail, valid := decodeLinkStats(body[:len(body)-1]); valid && sending.CompareAndSwap(false, true) {
						// A stalled UI must never hold up shutdown or accumulate samples.
						go func() {
							defer sending.Store(false)
							if session.Err() == nil {
								events.ui.emit("linkstats", detail)
							}
						}()
					}
				}
				continue
			}
			line := string(msgline)
			switch {
			case link != nil && line == "lost\n":
				ready = false
				events.lost(failure)
				failure = errHelperStopped
				link.answered()
			case link != nil && line == "refused\n":
				if link.pending() == 1 {
					// Nothing else is running, so this answers the attempt.
					events.lost(menuFailureDetail("failure approval", failure))
				}
				link.answered()
			case line == "ready\n":
				if ready {
					continue
				}
				failure = errors.New(msg("Network helper stopped. Check Wi-Fi and retry.", "연결이 중단됐습니다. Wi-Fi를 확인하고 다시 시도하세요."))
				ready = true
				notify(true)
				if macPrimaryRequested && link == nil {
					fmt.Println(msg("Temporary IPv4 default active · phone reachable over Wi-Fi", "임시 IPv4 기본 경로 적용 완료 · 휴대폰 Wi-Fi 경로 확인"))
				}
				fmt.Println(msg("All apps connected · TCP, UDP and ping", "모든 앱 연결 완료 · TCP, UDP, ping"))
			case line == "stopped\n":
				fmt.Println(msg("All apps disconnected. Press r to reconnect.", "모든 앱 연결을 해제했습니다. 다시 연결하려면 r을 입력하세요."))
				if session.Err() != nil && errors.Is(failure, errMenuRollback) {
					done <- errMenuRollback
				} else {
					done <- nil
				}
				return
			default:
				line = line[:len(line)-1]
				if events.failed != nil {
					failure = menuFailureDetail(line, failure)
				}
				// A helper for one tunnel also explains itself to a terminal.
				if link == nil && events.ui == nil && !strings.HasPrefix(line, "failure ") {
					fmt.Fprintf(os.Stderr, "zRelay · %q\n", line)
				}
			}
		}
	}()
	return func() error { cancel(); listener.Close(); <-finished; return <-done }, nil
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
	language = v.Lang
	return systemTunnels().run(ctx, c, in, v)
}

// Keep the opened device with its name. On Windows the handle identifies
// the new Wintun adapter even before it appears in the OS name listing.
type routeDevice struct {
	name   string
	device tun.Device
}

// tunnelHost is everything one tunnel needs from the operating system and
// the phone. The helper process always uses systemTunnels.
type tunnelHost struct {
	links        func() linkTable
	prove        func(context.Context, phone, *net.IPNet, bool) (proofResult, time.Duration)
	capabilities func(context.Context, phone) (capacity int, udpSource, approved bool)
	open         func() (tun.Device, error)
	session      func(context.Context, relay) *packetSession
	routes       func(routeDevice, phone) (restore func() error, err error)
	primary      func(context.Context, string, phone) (restore func() error, healthy func() bool, err error)
	ticks        func() (<-chan time.Time, func())
}

func systemTunnels() tunnelHost {
	return tunnelHost{links: networks, prove: timedProof, capabilities: relayCapabilities, open: openDevice,
		session: newPacketSession, routes: setupRoutes, primary: startPrimary,
		ticks: func() (<-chan time.Time, func()) {
			tick := time.NewTicker(3 * time.Second)
			return tick.C, tick.Stop
		}}
}

// adapterError is a virtual adapter that did not start.
type adapterError struct{ error }

func (e adapterError) Unwrap() error { return e.error }

func openDevice() (tun.Device, error) {
	name, err := deviceName()
	if err != nil {
		return nil, adapterError{err}
	}
	if name != "utun" {
		if _, err := net.InterfaceByName(name); err == nil {
			return nil, adapterError{errors.New("zRelay adapter already exists")}
		}
	}
	device, err := tun.CreateTUN(name, tunnelMTU)
	if err != nil {
		return nil, adapterError{fmt.Errorf("TUN: %w", err)}
	}
	return quickDevice(device), nil
}

func (host tunnelHost) run(ctx context.Context, conn net.Conn, in *bufio.Reader, v networkRequest) error {
	c := &controlConn{Conn: conn}
	if v.Keep {
		return host.keep(ctx, c, in, v)
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() { in.ReadByte(); cancel() }()
	p, r, err := v.resolve(host.links())
	if err == nil {
		err = host.serve(ctx, p, r, c, tunnelOptions{primary: v.Primary, ui: v.UI})
	}
	if err != nil {
		fmt.Fprintln(c, err)
		fmt.Fprintln(c, helperFailure(err))
	}
	fmt.Fprintln(c, "stopped")
	return err
}

// Retain the original CLI diagnostic while classifying cleanup separately
// from any setup or link error joined with it.
type rollbackError struct{ error }

func (e rollbackError) Unwrap() error { return e.error }

func rollbackResult(err error) error {
	if err == nil {
		return nil
	}
	return rollbackError{err}
}

type tunnelOptions struct {
	primary, ui bool
	// The rest is for a helper that waits between tunnels.
	keep   bool        // tolerate missed replies, prefer the default route
	stall  *stallGuard // shared by all tunnels of this helper
	before *linkStats  // counters of a tunnel that this one replaces
}

// missLimit ends a kept tunnel after this many consecutive checks without a
// signed reply. A check runs every 3 s and waits 1.5 s, so replies that stop
// for up to 9 s are survived and a silent phone is given up within 14 s. The
// app leaves this decision to the helper while a tunnel is up.
const missLimit = 4

// errPhoneSilent means no answer. fullUnavailable means a negative one.
var errPhoneSilent = osError{"Lost contact with the phone. Trying again.", "휴대폰과 연결이 끊겼습니다. 다시 시도하고 있습니다."}

// lastCheck is the first failed check of a helper for one tunnel. A terminal
// gets one text for all of them, and Connect gets the reason.
type lastCheck struct{ reason error }

func (lastCheck) Error() string     { return fullUnavailable.Error() }
func (e lastCheck) Unwrap() []error { return []error{fullUnavailable, e.reason} }

func (host tunnelHost) serve(ctx context.Context, p phone, r relay, control *controlConn, o tunnelOptions) (result error) {
	if o.primary && host.primary == nil {
		return os.ErrInvalid
	}
	// Re-check the signed identity and authorization after the OS prompt.
	var phoneTime time.Duration
	check := func() (missed bool, err error) {
		phoneTime = 0
		links := host.links()
		if !links.contains(p) {
			links = host.links() // One failed system call is not a lost link.
		}
		if ctx.Err() != nil {
			return false, fullUnavailable
		}
		if !links.contains(p) {
			return false, errPhoneSilent
		}
		proof, elapsed := host.prove(ctx, p, links[p.link], true)
		switch {
		case ctx.Err() != nil:
			return false, fullUnavailable
		case proof == invalidProof:
			return true, errPhoneSilent
		case o.keep && proof != approvalProof, !o.keep && !tunnelApproved(ctx, p, proof):
			// A kept helper requires an IP-bound signed grant at every
			// privilege boundary. A plain status response is insufficient.
			return false, fullUnavailable
		}
		phoneTime = elapsed
		return false, nil
	}
	valid := func() error {
		_, err := check()
		if err != nil && !o.keep {
			return lastCheck{err}
		}
		return err
	}
	if err := valid(); err != nil {
		return err
	}
	// Select a transport only after the helper verified the signed peer,
	// the local interface and approval. This request never registers a device.
	capacity, udpSource, approved := host.capabilities(ctx, p)
	if !approved {
		if o.keep {
			return errPhoneSilent
		}
		return fullUnavailable
	}
	r.muxCapacity, r.udpSource = capacity, udpSource
	device, err := host.open()
	if err != nil {
		return err
	}
	defer device.Close()
	name, err := device.Name()
	if err != nil {
		return err
	}
	go func() {
		for range device.Events() {
		}
	}()
	if err := valid(); err != nil {
		return err
	}
	session, cancel := context.WithCancel(ctx)
	defer cancel()
	ended := make(chan error, 1)
	packets := host.session(session, r)
	go func() { ended <- packets.run(device) }()
	restore, err := host.routes(routeDevice{name, device}, p)
	if err != nil {
		return err
	}
	defer func() {
		cancel()
		result = errors.Join(result, rollbackResult(restore()))
	}()
	primary := defaultRoute{start: func() (func() error, func() bool, error) { return host.primary(session, name, p) }}
	defer func() {
		cancel()
		result = errors.Join(result, primary.release())
	}()
	if o.primary {
		if err := valid(); err != nil {
			return err
		}
		if err := primary.install(); err != nil && (!o.keep || cleanupFailed(err) || ctx.Err() != nil) {
			return err
		}
	}
	if err := valid(); err != nil {
		return err
	}
	if err := control.line("ready", controlTimeout); err != nil {
		return err
	}
	link := ""
	if o.ui {
		if iface, err := net.InterfaceByIndex(p.link.index); err == nil {
			link = deviceLabel(iface.Name)
		}
	}
	stats := func() linkStats {
		v := packets.snapshot()
		if o.before != nil {
			v.Up, v.Down, v.Busy = v.Up+o.before.Up, v.Down+o.before.Down, v.Busy+o.before.Busy
		}
		v.PhoneUs, v.Iface, v.Link, v.Primary = phoneTime.Microseconds(), deviceLabel(name), link, primary.active()
		return v
	}
	ticks, stopTicks := host.ticks()
	defer stopTicks()
	misses := 0
	carried := func() uint64 { return packets.up.Load() + packets.down.Load() }
	packets.paths.moved(time.Now(), carried())
	for {
		if o.ui && ctx.Err() == nil {
			if err := control.stats(stats()); err != nil {
				return err
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case err := <-ended:
			return tunnelEnded(err)
		case now := <-ticks:
			missed, err := check()
			if !o.keep {
				if err != nil {
					return lastCheck{err}
				}
				if o.primary && !primary.healthy() {
					return lastCheck{errTunnelRoutes}
				}
				continue
			}
			if err != nil {
				misses++
				if !missed || misses == missLimit {
					return err
				}
			} else {
				misses = 0
				if o.primary {
					if err := primary.maintain(now); err != nil {
						return err
					}
				}
			}
			samples, fastest := packets.paths.recent(now)
			if o.stall.check(now, samples, fastest, packets.paths.moved(now, carried()), phoneTime) {
				*o.before = stats()
				return errPathStalled
			}
		}
	}
}

const (
	primaryWait = 5 * time.Second
	primaryMost = time.Minute
)

// defaultRoute owns at most one temporary default route of a tunnel.
type defaultRoute struct {
	start   func() (restore func() error, healthy func() bool, err error)
	restore func() error
	check   func() bool
	next    time.Time
	wait    time.Duration
}

func (d *defaultRoute) active() bool  { return d.restore != nil }
func (d *defaultRoute) healthy() bool { return d.check != nil && d.check() }

func (d *defaultRoute) install() error {
	restore, healthy, err := d.start()
	if err == nil {
		d.restore, d.check = restore, healthy
	}
	return err
}

func (d *defaultRoute) release() error {
	restore := d.restore
	d.restore, d.check = nil, nil
	if restore == nil {
		return nil
	}
	return rollbackResult(restore())
}

// maintain replaces a default route that disappeared. If the phone is not
// the gateway, the tunnel continues without one and looks again later. Only
// an unconfirmed removal is an error.
func (d *defaultRoute) maintain(now time.Time) error {
	if d.active() {
		// Ask twice. One failed system command is not a lost route.
		if d.healthy() || d.healthy() {
			return nil
		}
		if err := d.release(); err != nil {
			return err
		}
		d.next, d.wait = time.Time{}, 0
	}
	if now.Before(d.next) {
		return nil
	}
	err := d.install()
	if cleanupFailed(err) {
		return err
	}
	if err != nil {
		d.wait = min(max(2*d.wait, primaryWait), primaryMost)
		d.next = now.Add(d.wait)
	}
	return nil
}
