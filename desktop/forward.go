package main

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/netip"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

type relayOptions struct {
	addr, tcp, udp, ping string
	invalid              bool
}

func (o *relayOptions) selected() bool {
	selected := false
	flag.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "relay", "tcp", "udp", "ping":
			selected = true
			o.invalid = o.invalid || f.Value.String() == ""
		case "lang":
		default:
			o.invalid = true
		}
	})
	return selected
}

type relay struct {
	addr string
	dial net.Dialer
}

func phoneRelay(addr string, links linkTable) (relay, error) {
	invalid := errors.New(msg("Use the phone's private IPv4:port on this Wi-Fi.", "이 Wi-Fi에 연결된 휴대전화의 사설 IPv4:포트를 입력하세요."))
	a, err := netip.ParseAddrPort(addr)
	if err != nil || !a.Addr().Is4() || !a.Addr().IsPrivate() || a.Port() < 1024 || a.Port() == discoveryPort || a.String() != addr {
		return relay{}, invalid
	}
	dst := net.IP(a.Addr().AsSlice())
	var src *net.TCPAddr
	for _, n := range links {
		if peerOn(n, dst) {
			if src != nil {
				return relay{}, invalid
			}
			src = &net.TCPAddr{IP: n.IP}
		}
	}
	if src == nil || links.owns(dst) {
		return relay{}, invalid
	}
	return relay{addr: addr, dial: net.Dialer{LocalAddr: src, Timeout: 5 * time.Second}}, nil
}

func portNumber(raw string) int {
	n, err := strconv.ParseUint(raw, 10, 16)
	if err != nil || strconv.Itoa(int(n)) != raw {
		return 0
	}
	return int(n)
}

func mapping(raw string) (int, string, error) {
	local, dest, _ := strings.Cut(raw, "=")
	host, port, err := net.SplitHostPort(dest)
	if err != nil || portNumber(local) == 0 || portNumber(port) == 0 || !publicHost(host) || net.JoinHostPort(host, port) != dest {
		return 0, "", errors.New(msg("Use localPort=publicHost:port with ports 1–65535.", "로컬포트=공인주소:포트 형식으로 1~65535번 포트를 입력하세요."))
	}
	return portNumber(local), dest, nil
}

func (o relayOptions) run(ctx context.Context) error {
	modes := 0
	for _, v := range []string{o.tcp, o.udp, o.ping} {
		if v != "" {
			modes++
		}
	}
	if o.invalid || o.addr == "" || modes != 1 {
		return errors.New(msg("Use -relay with one of -tcp, -udp or -ping.", "-relay와 함께 -tcp, -udp, -ping 중 하나를 지정하세요."))
	}
	r, err := phoneRelay(o.addr, networks())
	if err != nil {
		return err
	}
	if o.ping != "" {
		rtt, err := r.ping(ctx, o.ping)
		if err != nil {
			return err
		}
		fmt.Printf(msg("ICMP Echo reply · phone RTT %.3f ms\n", "ICMP Echo 응답 · 휴대전화 기준 왕복 시간 %.3f ms\n"), float64(rtt)/float64(time.Millisecond))
		return nil
	}
	port, dest, err := mapping(o.tcp + o.udp)
	if err != nil {
		return err
	}
	ip := net.IPv4(127, 0, 0, 1)
	notice := msg("Manual relay · no pairing · Ctrl+C to stop", "수동 중계 · 페어링 없음 · Ctrl+C로 종료")
	if o.tcp != "" {
		l, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: ip, Port: port})
		if err != nil {
			return err
		}
		fmt.Println("TCP", l.Addr(), notice)
		return r.serveTCP(ctx, l, dest)
	}
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: ip, Port: port})
	if err != nil {
		return err
	}
	fmt.Println("UDP", c.LocalAddr(), notice)
	return r.serveUDP(ctx, c, dest)
}

// Close blocked reads, writes and accepts on cancellation, including during setup.
func closeOnCancel(ctx context.Context, c io.Closer) func() {
	// A registered callback needs no waiting goroutine for each open socket.
	closeOnce := sync.OnceFunc(func() { c.Close() })
	stop := context.AfterFunc(ctx, closeOnce)
	return func() {
		stop()
		closeOnce() // Wait for an in-flight callback before returning.
	}
}

// Opening a numeric UDP flow only needs a private Wi-Fi connection and
// phone-side socket setup. An unanswered handshake otherwise holds a queue
// of stale realtime packets. Do not retransmit any of them automatically.
const numericUDPSetup = 3 * time.Second

func (r relay) tunnel(ctx context.Context, method, dest string, use func(*net.TCPConn, *bufio.Reader, http.Header) error) error {
	dial := r.dial
	var until time.Time
	if method == "ZUDP" {
		if _, parseErr := netip.ParseAddrPort(dest); parseErr == nil {
			until = time.Now().Add(numericUDPSetup)
			if dial.Deadline.IsZero() || until.Before(dial.Deadline) {
				dial.Deadline = until
			}
		}
	}
	c, err := dial.DialContext(ctx, "tcp4", r.addr)
	if err != nil {
		return err
	}
	defer closeOnCancel(ctx, c)()
	if until.IsZero() {
		until = time.Now().Add(20 * time.Second)
	}
	if err = c.SetDeadline(until); err != nil {
		return err
	}
	if _, err = fmt.Fprintf(c, "%s %s HTTP/1.1\r\nHost: %s\r\n\r\n", method, dest, dest); err != nil {
		return err
	}
	// Limit the handshake while keeping any payload already read into the buffer.
	bounded := &io.LimitedReader{R: c, N: 8192}
	in := bufio.NewReader(bounded)
	resp, err := http.ReadResponse(in, nil)
	if err != nil || resp.Proto != "HTTP/1.1" {
		return errors.New(msg("Invalid relay response.", "잘못된 중계 응답입니다."))
	}
	switch resp.StatusCode {
	case 200:
	case 403:
		return errors.New(msg("HTTP 403: check device approval, relay settings and data limit.", "HTTP 403: 기기 승인, 중계 설정과 데이터 한도를 확인하세요."))
	case 502:
		return errors.New(msg("HTTP 502: destination or relay unavailable.", "HTTP 502: 목적지 또는 중계를 사용할 수 없습니다."))
	case 504:
		return errors.New(msg("HTTP 504: the phone timed out waiting for a reply.", "HTTP 504: 휴대전화의 응답 대기 시간이 지났습니다."))
	default:
		return fmt.Errorf("zRelay HTTP %d", resp.StatusCode)
	}
	if resp.ContentLength > 0 || len(resp.TransferEncoding) != 0 {
		return errors.New(msg("Unexpected relay body.", "예상하지 못한 중계 응답 본문입니다."))
	}
	if !time.Now().Before(until) {
		return context.DeadlineExceeded
	}
	bounded.N = math.MaxInt64
	if err = c.SetDeadline(time.Time{}); err != nil {
		return err
	}
	return use(c.(*net.TCPConn), in, resp.Header)
}

func (r relay) ping(ctx context.Context, host string) (time.Duration, error) {
	if !publicHost(host) {
		return 0, errors.New(msg("Use -ping with a public IP or domain name.", "-ping 뒤에 공인 IP 또는 도메인 이름을 입력하세요."))
	}
	var rtt time.Duration
	err := r.tunnel(ctx, "ZPING", net.JoinHostPort(host, "0"), func(_ *net.TCPConn, _ *bufio.Reader, h http.Header) error {
		const key = "X-ZRelay-RTT-Us"
		us, err := strconv.ParseUint(h.Get(key), 10, 32)
		if err != nil || len(h.Values(key)) != 1 || us >= 2_000_000 {
			return errors.New(msg("Invalid ICMP Echo response.", "잘못된 ICMP Echo 응답입니다."))
		}
		rtt = time.Duration(us) * time.Microsecond
		return nil
	})
	return rtt, err
}

const maxPeers = 64

func (r relay) serveTCP(ctx context.Context, l *net.TCPListener, dest string) error {
	ctx, stop := context.WithCancel(ctx)
	var wg sync.WaitGroup
	defer wg.Wait()
	defer stop()
	defer closeOnCancel(ctx, l)()
	slots := make(chan struct{}, maxPeers)
	for {
		client, err := l.AcceptTCP()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		if !client.RemoteAddr().(*net.TCPAddr).IP.IsLoopback() {
			client.Close()
			continue
		}
		select {
		case slots <- struct{}{}:
		default:
			client.Close()
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-slots }()
			defer closeOnCancel(ctx, client)()
			err := r.tunnel(ctx, "CONNECT", dest, func(remote *net.TCPConn, in *bufio.Reader, _ http.Header) error {
				return bridgeTCP(client, remote, in)
			})
			if err != nil && ctx.Err() == nil {
				fmt.Fprintln(os.Stderr, err)
			}
		}()
	}
}

// Once the phone has sent FIN, an abandoned local stream has no inbound
// traffic to wake it. Refresh the idle deadline while uploads are active.
type tcpStream interface {
	net.Conn
	CloseWrite() error
}
type halfClosedUpload struct{ client, remote tcpStream }

func (u halfClosedUpload) Read(p []byte) (int, error) {
	deadline := time.Now().Add(180 * time.Second)
	u.client.SetReadDeadline(deadline)
	u.remote.SetWriteDeadline(deadline)
	return u.client.Read(p)
}

// Forward a FIN without discarding the opposite stream. Cancellation closes
// both sockets in the caller. A copy failure must also wake the other pump.
func bridgeTCP(client, remote tcpStream, in *bufio.Reader) error {
	finish := func(dst tcpStream, err error) error {
		if err == nil {
			err = dst.CloseWrite()
		}
		if err != nil {
			client.Close()
			remote.Close()
		}
		return err
	}
	uploaded := make(chan error, 1)
	go func() {
		_, err := io.Copy(remote, client)
		var timeout net.Error
		if errors.As(err, &timeout) && timeout.Timeout() {
			_, err = io.Copy(remote, halfClosedUpload{client, remote})
		}
		uploaded <- finish(remote, err)
	}()
	_, err := io.Copy(client, in)
	if err = finish(client, err); err == nil {
		// Interrupt the read (never a pending write) to leave the fast
		// socket-to-socket copy path and start tracking upload inactivity.
		client.SetReadDeadline(time.Now())
	}
	upErr := <-uploaded
	if err != nil {
		return err
	}
	return upErr
}

const maxDatagram = 65507

// macOS caps a UDP send at the socket's write buffer, often just 9216 bytes.
func prepareUDPSender(c *net.UDPConn) error {
	if runtime.GOOS == "darwin" {
		return c.SetWriteBuffer(maxDatagram)
	}
	return nil
}

// Each loopback sender owns one tunnel. A stalled sender only fills its own queue.
func (r relay) serveUDP(ctx context.Context, c *net.UDPConn, dest string) error {
	ctx, stop := context.WithCancel(ctx)
	var wg sync.WaitGroup
	defer wg.Wait()
	defer stop()
	defer closeOnCancel(ctx, c)()
	if err := prepareUDPSender(c); err != nil {
		return err
	}
	var mu sync.Mutex
	peers := make(map[netip.AddrPort]chan []byte)
	var buf [maxDatagram + 2]byte
	for {
		n, peer, err := c.ReadFromUDPAddrPort(buf[2:])
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		if !peer.Addr().IsLoopback() {
			continue
		}
		mu.Lock()
		queue := peers[peer]
		if queue == nil && len(peers) < maxPeers {
			queue = make(chan []byte, 16)
			peers[peer] = queue
			wg.Add(1)
			go func() {
				defer wg.Done()
				err := r.tunnel(ctx, "ZUDP", dest, func(remote *net.TCPConn, in *bufio.Reader, _ http.Header) error {
					return exchangeDatagrams(c, peer, queue, remote, in)
				})
				mu.Lock()
				delete(peers, peer)
				mu.Unlock()
				if err != nil && ctx.Err() == nil {
					fmt.Fprintln(os.Stderr, err)
				}
			}()
		}
		mu.Unlock()
		// One writer per queue. A missing queue is also full (zero capacity).
		if len(queue) < cap(queue) {
			binary.BigEndian.PutUint16(buf[:2], uint16(n))
			queue <- append([]byte(nil), buf[:n+2]...)
		}
	}
}

func exchangeDatagrams(c *net.UDPConn, peer netip.AddrPort, queue <-chan []byte, remote *net.TCPConn, in *bufio.Reader) error {
	stop, done := make(chan struct{}), make(chan struct{})
	defer func() { close(stop); remote.Close(); <-done }()
	refresh := func() { remote.SetDeadline(time.Now().Add(90 * time.Second)) }
	refresh()
	go func() {
		defer close(done)
		for {
			select {
			case <-stop:
				return
			case packet := <-queue:
				refresh()
				if _, err := remote.Write(packet); err != nil {
					remote.Close()
					return
				}
			}
		}
	}()
	err := readUDPFrames(in, func(payload []byte) error {
		refresh()
		_, err := c.WriteToUDPAddrPort(payload, peer)
		return err
	})
	if err == io.EOF {
		return nil
	}
	return err
}
