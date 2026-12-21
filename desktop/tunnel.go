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
	"runtime"
	"strconv"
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

var fullUnavailable = osError{"All apps needs the approved phone on this Wi-Fi.", "이 Wi-Fi에서 휴대전화 연결과 노트북 승인을 확인하세요."}
var adminNeeded = osError{"Administrator access is required for All apps.", "모든 앱 연결에는 관리자 권한이 필요합니다."}

// Only the interactive Mac client registers this option. The phone cannot
// select it. Include it in the request digest verified by the helper.
var macPrimaryRequested bool
var startPrimary func(context.Context, string, phone) (restore func() error, healthy func() bool, err error)

// The UI remains unprivileged. The helper gets a single immutable request,
// bound to the digest supplied at launch. No shell, paths or route instructions
// are accepted on the local control connection.
type networkRequest struct {
	Phone, Local, Session, Pin, Nonce, Lang string
	Index                                   int
	Primary, UI                             bool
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
	return startNetworkHelper(ctx, p, runElevated, events)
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
	request, err := json.Marshal(networkRequest{
		Phone: net.JoinHostPort(p.host, strconv.Itoa(p.port)), Local: p.link.address,
		Session: p.session, Pin: p.pin, Nonce: token, Lang: language,
		Index: p.link.index, Primary: macPrimaryRequested, UI: events.ui != nil,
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
			if session.Err() == nil {
				fmt.Fprintln(os.Stderr, adminNeeded, msg("Press r to retry.", "r을 입력해 다시 시도하세요."))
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
		stop := context.AfterFunc(session, func() { c.CloseWrite(); c.SetReadDeadline(time.Now().Add(20 * time.Second)) })
		defer stop()
		ready := false
		var sending atomic.Bool
		for {
			msgline, err := in.ReadSlice('\n')
			if err != nil {
				if session.Err() == nil {
					fmt.Fprintln(os.Stderr, msg("Network helper stopped. Press r to retry.", "네트워크 연결이 중단됐습니다. r을 입력해 다시 시도하세요."))
				}
				done <- errors.New(msg("Could not verify network cleanup.", "네트워크 설정 복구를 확인하지 못했습니다."))
				return
			}
			if body, ok := bytes.CutPrefix(msgline, []byte(linkStatsPrefix)); ok {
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
			switch string(msgline) {
			case "ready\n":
				if ready {
					continue
				}
				failure = errors.New(msg("Network helper stopped. Check Wi-Fi and retry.", "연결이 중단됐습니다. Wi-Fi를 확인하고 다시 시도하세요."))
				ready = true
				notify(true)
				if macPrimaryRequested {
					fmt.Println(msg("Temporary IPv4 default active · phone reachable over Wi-Fi", "임시 IPv4 기본 경로 적용 완료 · 휴대전화 Wi-Fi 경로 확인"))
				}
				fmt.Println(msg("All apps connected · TCP, UDP and ping", "모든 앱 연결 완료 · TCP, UDP, ping"))
			case "stopped\n":
				fmt.Println(msg("All apps disconnected. Press r to reconnect.", "모든 앱 연결을 해제했습니다. 다시 연결하려면 r을 입력하세요."))
				if session.Err() != nil && errors.Is(failure, errMenuRollback) {
					done <- errMenuRollback
				} else {
					done <- nil
				}
				return
			default:
				if events.failed != nil {
					failure = menuFailureDetail(string(msgline[:len(msgline)-1]), failure)
				} else if events.ui == nil {
					fmt.Fprintf(os.Stderr, "zRelay · %q\n", string(msgline[:len(msgline)-1]))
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
	go func() { in.ReadByte(); cancel() }()
	p, r, err := v.resolve(networks())
	if err == nil {
		language = v.Lang
		err = serveNetwork(ctx, p, r, c, v.Primary, v.UI)
	}
	if err != nil {
		if v.UI && runtime.GOOS == "darwin" {
			fmt.Fprintln(c, menuFailureCode(err, v.Primary))
		} else {
			fmt.Fprintln(c, err)
		}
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

func serveNetwork(ctx context.Context, p phone, r relay, control net.Conn, primary, ui bool) (result error) {
	if primary && startPrimary == nil {
		return os.ErrInvalid
	}
	// Re-check the signed identity and authorization after the OS prompt.
	var phoneUs int64
	valid := func() bool {
		links := networks()
		if ctx.Err() != nil || !links.contains(p) {
			return false
		}
		proof, elapsed := timedProof(ctx, p, links[p.link], true)
		phoneUs = elapsed.Microseconds()
		if ui && runtime.GOOS == "darwin" {
			// The Mac menu requires an IP-bound signed grant at every
			// privilege boundary. A plain status response is insufficient.
			return proof == approvalProof && ctx.Err() == nil
		}
		return tunnelApproved(ctx, p, proof)
	}
	if !valid() {
		return fullUnavailable
	}
	// Select a transport only after the helper verified the signed peer,
	// the local interface and approval. This request never registers a device.
	capacity, udpSource, approved := relayCapabilities(ctx, p)
	if !approved {
		return fullUnavailable
	}
	r.muxCapacity, r.udpSource = capacity, udpSource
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
	defer device.Close()
	name, err = device.Name()
	if err != nil {
		return err
	}
	go func() {
		for range device.Events() {
		}
	}()
	if !valid() {
		return fullUnavailable
	}
	session, cancel := context.WithCancel(ctx)
	defer cancel()
	ended := make(chan error, 1)
	packets := newPacketSession(session, r)
	go func() { ended <- packets.run(device) }()
	restore, err := setupRoutes(name, p)
	if err != nil {
		return err
	}
	defer func() {
		cancel()
		result = errors.Join(result, rollbackResult(restore()))
	}()
	var healthy func() bool
	if primary {
		if !valid() {
			return fullUnavailable
		}
		closePrimary, check, err := startPrimary(session, name, p)
		if err != nil {
			return err
		}
		defer func() {
			cancel()
			result = errors.Join(result, rollbackResult(closePrimary()))
		}()
		healthy = check
	}
	if !valid() {
		return fullUnavailable
	}
	if _, err := fmt.Fprintln(control, "ready"); err != nil {
		return err
	}
	link := ""
	if ui {
		if iface, err := net.InterfaceByIndex(p.link.index); err == nil {
			link = deviceLabel(iface.Name)
		}
	}
	tick := time.NewTicker(3 * time.Second)
	defer tick.Stop()
	for {
		if ui && ctx.Err() == nil {
			stats := packets.snapshot()
			stats.PhoneUs, stats.Iface, stats.Link, stats.Primary = phoneUs, deviceLabel(name), link, primary
			if err := stats.writeTo(control); err != nil {
				return err
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case err := <-ended:
			return err
		case <-tick.C:
			if !valid() || (healthy != nil && !healthy()) {
				return fullUnavailable
			}
		}
	}
}
