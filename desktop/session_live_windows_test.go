package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/textproto"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.zx2c4.com/wireguard/tun"
	"golang.zx2c4.com/wireguard/windows/tunnel/winipcfg"
)

// A Windows container stands in for the phone: another computer on a private
// network of this one, with its own address. It signs like the phone app and
// answers every destination itself, so nothing here needs the Internet.

const (
	livePhonePort   = 8787
	livePhoneSwitch = 8788 // turns the answers of the phone off and on
	liveAnswer      = "answered by the phone"
	liveAddress     = "198.51.100.7" // of every name
	liveBig         = 8 << 20
)

type livePhone struct {
	key     *ecdsa.PrivateKey
	pub     []byte
	session string
	silent  atomic.Bool
	mu      sync.Mutex
	asked   map[string]int // approval requests of each laptop
}

func (s *livePhone) sign(statement string) string {
	sum := sha256.Sum256([]byte(statement))
	sig, err := ecdsa.SignASN1(rand.Reader, s.key, sum[:])
	if err != nil {
		panic(err)
	}
	return base64.StdEncoding.EncodeToString(sig)
}

// statement is the signed answer to a challenge. With a peer it also confirms
// the approval of that laptop.
func (s *livePhone) statement(nonce, own, peer string) string {
	kind, suffix := "ZR1", ""
	if peer != "" {
		kind, suffix = "ZRA", " "+peer
	}
	text := fmt.Sprintf("%s %s %s %d %s 2", kind, nonce, own, livePhonePort, s.session)
	return text + " " + base64.StdEncoding.EncodeToString(s.pub) + " " + s.sign(text+suffix)
}

func (s *livePhone) serve(c net.Conn) {
	defer c.Close()
	if s.silent.Load() {
		time.Sleep(3 * time.Second)
		return
	}
	in := bufio.NewReader(c)
	text := textproto.NewReader(in)
	line, err := text.ReadLine()
	if err != nil {
		return
	}
	head, err := text.ReadMIMEHeader()
	f := strings.Fields(line)
	if err != nil || len(f) != 3 {
		return
	}
	own, _, _ := net.SplitHostPort(c.LocalAddr().String())
	peer, _, _ := net.SplitHostPort(c.RemoteAddr().String())
	reply := func(body string) {
		fmt.Fprintf(c, "HTTP/1.1 200 OK\r\nContent-Type: text/plain\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s", len(body), body)
	}
	s.mu.Lock()
	allowed := s.asked[peer] > 1
	s.mu.Unlock()
	switch path := f[1]; {
	case f[0] == "CONNECT" || f[0] == "ZUDP" || f[0] == "ZPING":
		if !allowed {
			fmt.Fprint(c, "HTTP/1.1 403 Forbidden\r\n\r\n")
			return
		}
		fmt.Fprint(c, "HTTP/1.1 200 OK\r\nX-ZRelay-RTT-Us: 1000\r\n\r\n")
		switch f[0] {
		case "CONNECT":
			s.web(c, in)
		case "ZUDP":
			s.datagrams(c, in, strings.HasSuffix(path, ":53"))
		}
	case path == "/mac-challenge":
		nonce, _ := challengeNonce()
		reply(nonce)
	case path == "/connect-approve":
		v := strings.Split(head.Get("X-Zrelay-Login"), ".")
		if len(v) != 4 {
			return
		}
		der, _ := base64.StdEncoding.DecodeString(v[2])
		s.mu.Lock()
		s.asked[peer]++
		state := "pending"
		if s.asked[peer] > 1 {
			state = "once"
		}
		s.mu.Unlock()
		grant := fmt.Sprintf("zRelay-Grant-2 %s %s %s %s %s %x", state, v[0], v[1], s.session, peer, sha256.Sum256(der))
		reply(state + "." + base64.StdEncoding.EncodeToString(s.pub) + "." + s.sign(grant))
	case strings.HasPrefix(path, "/discover/"):
		if head.Get("X-Zrelay-Check") == "approval" && allowed {
			reply(s.statement(path[10:], own, peer))
		} else {
			reply(s.statement(path[10:], own, ""))
		}
	case path == "/status" && allowed:
		reply("approved")
	default:
		reply("zRelay")
	}
}

// web is the destination of a TCP connection through the tunnel.
func (s *livePhone) web(c net.Conn, in *bufio.Reader) {
	req, err := http.ReadRequest(in)
	if err != nil {
		return
	}
	n, _ := io.Copy(io.Discard, req.Body)
	body := fmt.Sprintf("%s %d", liveAnswer, n)
	if req.URL.Path == "/big" {
		body = strings.Repeat("z", liveBig)
	}
	fmt.Fprintf(c, "HTTP/1.1 200 OK\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s", len(body), body)
}

// datagrams answers DNS questions for an IPv4 address and echoes the rest.
func (s *livePhone) datagrams(c net.Conn, in io.Reader, dns bool) {
	for {
		var size [2]byte
		if _, err := io.ReadFull(in, size[:]); err != nil {
			return
		}
		b := make([]byte, binary.BigEndian.Uint16(size[:]))
		if _, err := io.ReadFull(in, b); err != nil {
			return
		}
		if dns {
			end := 12
			for end < len(b) && b[end] != 0 {
				end += int(b[end]) + 1
			}
			end += 5
			if end > len(b) {
				return
			}
			answers := byte(0)
			if b[end-3] == 1 { // A
				answers = 1
			}
			b = append([]byte{b[0], b[1], 0x81, 0x80, 0, 1, 0, answers, 0, 0, 0, 0}, b[12:end]...)
			if answers == 1 {
				b = append(b, 0xc0, 12, 0, 1, 0, 1, 0, 0, 0, 1, 0, 4)
				b = append(b, net.ParseIP(liveAddress).To4()...)
			}
		}
		if _, err := c.Write(append(binary.BigEndian.AppendUint16(nil, uint16(len(b))), b...)); err != nil {
			return
		}
	}
}

// TestLivePhone is the phone. It runs inside the container.
func TestLivePhone(t *testing.T) {
	raw := os.Getenv("ZRELAY_LIVE_PHONE_KEY")
	if raw == "" {
		t.Skip("runs in the container of TestLiveWindowsSession")
	}
	der, _ := base64.StdEncoding.DecodeString(raw)
	key, err := x509.ParseECPrivateKey(der)
	if err != nil {
		t.Fatal(err)
	}
	s := &livePhone{key: key, asked: map[string]int{}}
	s.pub, _ = x509.MarshalPKIXPublicKey(&key.PublicKey)
	s.session, _ = challengeNonce()
	udp, err := net.ListenUDP("udp4", &net.UDPAddr{Port: discoveryPort})
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		var b [64]byte
		for {
			n, from, err := udp.ReadFromUDP(b[:])
			if err != nil || s.silent.Load() || n != 36 {
				continue
			}
			probe, err := net.DialUDP("udp4", nil, from)
			if err != nil {
				continue
			}
			own := probe.LocalAddr().(*net.UDPAddr).IP.String()
			probe.Close()
			udp.WriteToUDP([]byte(s.statement(string(b[4:36]), own, "")), from)
		}
	}()
	go http.ListenAndServe(fmt.Sprintf(":%d", livePhoneSwitch), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.silent.Store(r.URL.Path == "/off")
	}))
	l, err := net.Listen("tcp4", fmt.Sprintf(":%d", livePhonePort))
	if err != nil {
		t.Fatal(err)
	}
	for {
		c, err := l.Accept()
		if err != nil {
			t.Fatal(err)
		}
		go s.serve(c)
	}
}

func liveRun(t *testing.T, name string, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	if err != nil {
		t.Fatalf("%s %q: %v %s", name, args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func powershell(t *testing.T, script string) string {
	t.Helper()
	return liveRun(t, "powershell", "-NoProfile", "-Command", "$ErrorActionPreference='Stop'; "+script)
}

func liveBest(t *testing.T, ip string) uint32 {
	t.Helper()
	var index uint32
	if err := windows.GetBestInterfaceEx(&windows.SockaddrInet4{Addr: netip.MustParseAddr(ip).As4()}, &index); err != nil {
		return 0
	}
	return index
}

// liveApp is zRelay-Connect as the window starts it.
type liveApp struct {
	t     *testing.T
	cmd   *exec.Cmd
	in    io.WriteCloser
	lines chan string
	out   *bytes.Buffer
}

func startLiveApp(t *testing.T, exe, config, host string) *liveApp {
	t.Helper()
	a := &liveApp{t: t, cmd: exec.Command(exe, "-ui", "-host", host), lines: make(chan string, 4096), out: &bytes.Buffer{}}
	a.cmd.Env = append(os.Environ(), "APPDATA="+config)
	a.cmd.Stderr = a.out
	a.in, _ = a.cmd.StdinPipe()
	out, err := a.cmd.StdoutPipe()
	if err == nil {
		err = a.cmd.Start()
	}
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		defer close(a.lines)
		for s := bufio.NewScanner(out); s.Scan(); {
			a.lines <- s.Text()
		}
	}()
	return a
}

// want waits for a state whose reason contains detail.
func (a *liveApp) want(state, detail string) {
	a.t.Helper()
	start := time.Now()
	limit := time.After(75 * time.Second)
	var seen []string
	for {
		select {
		case line, ok := <-a.lines:
			if !ok {
				a.t.Fatalf("Connect ended before %s %s. %q %s", state, detail, seen, a.out)
			}
			f := strings.Split(line, "\t")
			if len(f) != 3 || f[0] != "@zrelay" || f[1] == "linkstats" {
				continue
			}
			seen = append(seen, f[1]+" "+f[2])
			if f[1] == state && strings.Contains(f[2], detail) {
				a.t.Logf("%s after %v, by way of %q", state, time.Since(start).Round(time.Millisecond), seen)
				return
			}
		case <-limit:
			a.t.Fatalf("no %s %s, only %q %s", state, detail, seen, a.out)
		}
	}
}

func (a *liveApp) quit() {
	a.t.Helper()
	fmt.Fprintln(a.in, "q")
	done := make(chan error, 1)
	go func() {
		for range a.lines {
		}
		done <- a.cmd.Wait()
	}()
	select {
	case err := <-done:
		if err != nil {
			a.t.Fatalf("Connect ended with %v %s", err, a.out)
		}
	case <-time.After(45 * time.Second):
		a.cmd.Process.Kill()
		a.t.Fatal("Connect did not end")
	}
}

// liveTraffic uses the network the way other programs do.
func liveTraffic(t *testing.T, ipv6 bool) {
	t.Helper()
	client := http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true}}
	get := func(url string) string {
		res, err := client.Get(url)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		body, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		return string(body)
	}
	if got := get("http://1.2.3.4/"); got != liveAnswer+" 0" {
		t.Fatalf("TCP: %q", got)
	}
	if got := get(fmt.Sprintf("http://live-%d.example.com/", time.Now().UnixNano())); got != liveAnswer+" 0" {
		t.Fatalf("name and TCP: %q", got)
	}
	start := time.Now()
	if got := get("http://1.2.3.4/big"); len(got) != liveBig {
		t.Fatalf("download: %d bytes", len(got))
	}
	down := time.Since(start)
	res, err := client.Post("http://1.2.3.4/", "text/plain", bytes.NewReader(make([]byte, liveBig)))
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if string(body) != fmt.Sprintf("%s %d", liveAnswer, liveBig) {
		t.Fatalf("upload: %q", body)
	}
	c, err := net.Dial("udp", "9.9.9.9:443")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(10 * time.Second))
	c.Write([]byte("echo"))
	var echo [8]byte
	if n, err := c.Read(echo[:]); err != nil || string(echo[:n]) != "echo" {
		t.Fatalf("UDP: %q %v", echo[:n], err)
	}
	liveRun(t, "ping", "-n", "1", "-w", "4000", "8.8.4.4")
	if ipv6 {
		if got := get("http://[2606:4700:4700::1111]/"); got != liveAnswer+" 0" {
			t.Fatalf("IPv6: %q", got)
		}
	}
	t.Logf("TCP, DNS, UDP and ping work, IPv6 %t, 8 MiB down in %v", ipv6, down.Round(time.Millisecond))
}

// liveAdapter is the virtual adapter of another program.
func liveAdapter(t *testing.T, name string) (winipcfg.LUID, func()) {
	t.Helper()
	device, err := tun.CreateTUN(name, 1400)
	if err != nil {
		t.Fatal(err)
	}
	luid := winipcfg.LUID(device.(*tun.NativeTun).LUID())
	if err := awaitWindowsRoute(func() error { return luid.AddIPAddress(netip.MustParsePrefix("10.77.0.2/24")) },
		func(error) bool { return true }, time.Sleep); err != nil {
		t.Fatal(err)
	}
	return luid, func() { device.Close() }
}

// clickConnect presses the only button that the window shows at its start.
func clickConnect(t *testing.T) {
	t.Helper()
	title, _ := windows.UTF16PtrFromString("zRelay")
	button, _ := windows.UTF16PtrFromString("BUTTON")
	for range 40 {
		time.Sleep(250 * time.Millisecond)
		window, _, _ := user32.NewProc("FindWindowW").Call(0, uintptr(unsafe.Pointer(title)))
		if window == 0 {
			continue
		}
		for b := uintptr(0); ; {
			if b, _, _ = user32.NewProc("FindWindowExW").Call(window, b, uintptr(unsafe.Pointer(button)), 0); b == 0 {
				break
			}
			if shown, _, _ := user32.NewProc("IsWindowVisible").Call(b); shown != 0 {
				user32.NewProc("PostMessageW").Call(b, 0xf5, 0, 0) // BM_CLICK
				return
			}
		}
	}
	t.Fatal("no window with a button")
}

func TestLiveWindowsSession(t *testing.T) {
	dir := os.Getenv("ZRELAY_LIVE_SESSION") // zRelay.exe, zRelay-Connect.exe, wintun.dll and this test
	if dir == "" {
		t.Skip("needs a disposable Windows computer with containers")
	}
	if _, err := deviceName(); err != nil { // Loads the checked wintun.dll beside this test.
		t.Fatal(err)
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := x509.MarshalECPrivateKey(key)
	pub, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
	pin := fmt.Sprintf("%X", sha256.Sum256(pub))
	self, _ := os.Executable()
	id := liveRun(t, "docker", "run", "-d", "-v", filepath.Dir(self)+`:C:\live:ro`, "-e", "ZRELAY_LIVE_PHONE_KEY="+base64.StdEncoding.EncodeToString(der),
		"--user", "ContainerAdministrator", os.Getenv("ZRELAY_LIVE_IMAGE"), `C:\live\`+filepath.Base(self), "-test.run", "^TestLivePhone$", "-test.timeout", "0")
	defer func() {
		if t.Failed() {
			out, _ := exec.Command("docker", "logs", id).CombinedOutput()
			t.Logf("phone: %s", out)
		}
		exec.Command("docker", "rm", "-f", id).Run()
	}()
	host := liveRun(t, "docker", "inspect", "-f", "{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}", id)
	turn := func(path string) {
		t.Helper()
		var err error
		for range 40 {
			var res *http.Response
			if res, err = http.Get(fmt.Sprintf("http://%s:%d/%s", host, livePhoneSwitch, path)); err == nil {
				res.Body.Close()
				return
			}
			time.Sleep(500 * time.Millisecond)
		}
		t.Fatal(err)
	}
	turn("on")
	link := liveBest(t, host)
	before := liveBest(t, "1.1.1.1")
	routes := func() string {
		return powershell(t, `Get-NetRoute | ? { $_.DestinationPrefix -in '0.0.0.0/0','0.0.0.0/1','128.0.0.0/1','2000::/3','::/0' } | sort DestinationPrefix,ifIndex | % { "$($_.DestinationPrefix) $($_.ifIndex) $($_.NextHop)" }`)
	}
	initial := routes()
	t.Logf("phone %s on interface %d, default interface %d\n%s\n%s", host, link, before, initial,
		powershell(t, `Get-NetAdapter -IncludeHidden | ? Status -eq Up | % { "$($_.ifIndex) $($_.Name) | $($_.InterfaceDescription) | hardware $($_.HardwareInterface) | $($_.ComponentID)" }`))
	restored := func(t *testing.T) {
		t.Helper()
		var now string
		for range 20 {
			_, err := net.InterfaceByName("zRelay")
			if now = routes(); err != nil && now == initial && liveBest(t, "1.1.1.1") == before {
				return
			}
			time.Sleep(250 * time.Millisecond)
		}
		t.Fatalf("network settings are not as before:\n%s", now)
	}
	exe, config := filepath.Join(dir, "zRelay-Connect.exe"), t.TempDir()
	step := func(name string, run func(*testing.T)) {
		t.Helper()
		if !t.Run(name, run) {
			exec.Command("taskkill", "/f", "/im", "zRelay-Connect.exe").Run()
			time.Sleep(2 * time.Second)
		}
	}

	step("first pairing, traffic, lost phone, lost adapter, retry and quit", func(t *testing.T) {
		a := startLiveApp(t, exe, config, host)
		a.want("pairing", "")
		fmt.Fprintln(a.in, pin[:12])
		a.want("approval", "")
		a.want("tunnel", host)
		liveTraffic(t, true)
		turn("off")
		a.want("disconnected", "")
		restored(t)
		turn("on")
		a.want("tunnel", host)
		liveTraffic(t, true)
		powershell(t, `Disable-NetAdapter -Name zRelay -Confirm:$false`)
		a.want("error", "[R17")
		a.want("tunnel", host)
		liveTraffic(t, true)
		fmt.Fprintln(a.in, "r")
		a.want("tunnel", host)
		liveTraffic(t, false)
		a.quit()
		restored(t)
	})
	step("the helper is killed", func(t *testing.T) {
		a := startLiveApp(t, exe, config, host)
		a.want("tunnel", host)
		powershell(t, `Get-CimInstance Win32_Process -Filter "Name='zRelay-Connect.exe'" | ? CommandLine -match 'network-helper' | % { Stop-Process -Id $_.ProcessId -Force }`)
		a.want("error", "")
		restored(t)
		fmt.Fprintln(a.in, "r")
		a.want("tunnel", host)
		liveTraffic(t, true)
		// Connect itself dies: the helper must clean up alone.
		a.cmd.Process.Kill()
		a.cmd.Wait()
		restored(t)
	})
	step("the phone is the default gateway behind a Hyper-V switch", func(t *testing.T) {
		powershell(t, fmt.Sprintf(`New-NetRoute -DestinationPrefix 0.0.0.0/0 -InterfaceIndex %d -NextHop %s -RouteMetric 1 -PolicyStore ActiveStore | Out-Null`, link, host))
		defer powershell(t, fmt.Sprintf(`Remove-NetRoute -DestinationPrefix 0.0.0.0/0 -InterfaceIndex %d -Confirm:$false`, link))
		a := startLiveApp(t, exe, config, host)
		a.want("tunnel", host)
		liveTraffic(t, true)
		a.quit()
	})
	step("virtual adapters of other programs", func(t *testing.T) {
		restored(t)
		luid, remove := liveAdapter(t, "Other VPN")
		defer remove()
		hop := netip.MustParseAddr("10.77.0.1")
		all := netip.MustParsePrefix("0.0.0.0/0")
		if err := luid.AddRoute(all, hop, 9256); err != nil {
			t.Fatal(err)
		}
		a := startLiveApp(t, exe, config, host)
		a.want("tunnel", host) // That route carries nothing.
		liveTraffic(t, true)
		a.quit()
		if err := luid.DeleteRoute(all, hop); err != nil {
			t.Fatal(err)
		}
		if err := luid.AddRoute(all, hop, 0); err != nil {
			t.Fatal(err)
		}
		ip, err := luid.IPInterface(windows.AF_INET)
		if err != nil {
			t.Fatal(err)
		}
		ip.UseAutomaticMetric, ip.Metric = false, 1
		if err := ip.Set(); err != nil {
			t.Fatal(err)
		}
		a = startLiveApp(t, exe, config, host)
		a.want("error", "[R05 IF") // A VPN keeps its traffic.
		if err := luid.DeleteRoute(all, hop); err != nil {
			t.Fatal(err)
		}
		a.want("tunnel", host) // Nobody had to choose Retry.
		a.quit()
		half := netip.MustParsePrefix("0.0.0.0/1")
		if err := luid.AddRoute(half, hop, 0); err != nil {
			t.Fatal(err)
		}
		a = startLiveApp(t, exe, config, host)
		a.want("error", "[R06 IF")
		a.quit()
	})
	step("the cable is behind a Hyper-V switch", func(t *testing.T) {
		hop := netip.MustParseAddr(host)
		cable, err := winipcfg.LUIDFromIndex(link)
		if err != nil {
			t.Fatal(err)
		}
		iface, err := cable.Interface()
		if err != nil || !hyperVSwitch(iface) {
			t.Fatal("not recognized", err)
		}
		router := liveRouter(t, before)
		device, err := openDevice()
		if err != nil {
			t.Fatal(err)
		}
		defer device.Close()
		// The cable wins over the network of the phone, and zRelay over both.
		all := netip.MustParsePrefix("0.0.0.0/0")
		ip, err := cable.IPInterface(windows.AF_INET)
		if err != nil {
			t.Fatal(err)
		}
		fast := *ip
		fast.UseAutomaticMetric, fast.Metric = false, 1
		if err := fast.Set(); err != nil {
			t.Fatal(err)
		}
		defer ip.Set()
		if err := cable.AddRoute(all, hop, 0); err != nil {
			t.Fatal(err)
		}
		defer cable.DeleteRoute(all, hop)
		if got := liveBest(t, "1.1.1.1"); got != link {
			t.Fatalf("the cable is not preferred: %d", got)
		}
		restore, err := setupRoutes(routeDevice{"zRelay", device}, router)
		if err != nil {
			t.Fatal(err)
		}
		if got := liveBest(t, "1.1.1.1"); got == link || got == before {
			t.Errorf("interface %d has the traffic", got)
		}
		if err := restore(); err != nil {
			t.Fatal(err)
		}
	})
	step("Wi-Fi goes away and returns", func(t *testing.T) {
		a := startLiveApp(t, exe, config, host)
		a.want("tunnel", host)
		powershell(t, fmt.Sprintf(`Get-NetAdapter -IncludeHidden -InterfaceIndex %d | Disable-NetAdapter -Confirm:$false`, link))
		a.want("disconnected", "")
		powershell(t, `Get-NetAdapter -IncludeHidden -Name 'vEthernet (nat)' | Enable-NetAdapter`)
		a.want("tunnel", host)
		liveTraffic(t, true)
		a.quit()
	})
	step("IPv6 is off", func(t *testing.T) {
		powershell(t, `$ErrorActionPreference='Continue'; Get-NetAdapterBinding -ComponentID ms_tcpip6 -IncludeHidden | ? Enabled | Disable-NetAdapterBinding; exit 0`)
		defer powershell(t, `$ErrorActionPreference='Continue'; Get-NetAdapterBinding -ComponentID ms_tcpip6 -IncludeHidden | Enable-NetAdapterBinding; exit 0`)
		if !windowsIPv6Off() {
			t.Fatal(powershell(t, `Get-NetIPInterface -AddressFamily IPv6 | Out-String`))
		}
		device, err := openDevice()
		if err != nil {
			t.Fatal(err)
		}
		defer device.Close()
		powershell(t, `Disable-NetAdapterBinding -Name zRelay -ComponentID ms_tcpip6`)
		var p phone
		for id := range networks() {
			if uint32(id.index) == link {
				p.host, p.link = host, id
			}
		}
		restore, err := setupRoutes(routeDevice{"zRelay", device}, p)
		if err != nil {
			t.Fatal(err)
		}
		if liveBest(t, "1.1.1.1") == before {
			t.Error("IPv4 does not use the tunnel")
		}
		if err := restore(); err != nil {
			t.Fatal(err)
		}
	})
	step("the app with its window", func(t *testing.T) {
		restored(t)
		app := exec.Command(filepath.Join(dir, "zRelay.exe"))
		app.Env = append(os.Environ(), "APPDATA="+config)
		if err := app.Start(); err != nil {
			t.Fatal(err)
		}
		clickConnect(t)
		up := false
		for start := time.Now(); !up && time.Since(start) < time.Minute; time.Sleep(500 * time.Millisecond) {
			_, err := net.InterfaceByName("zRelay")
			up = err == nil && liveBest(t, "1.1.1.1") != before
		}
		time.Sleep(4 * time.Second)
		if shot := os.Getenv("ZRELAY_LIVE_SHOT"); shot != "" {
			powershell(t, `Add-Type -AssemblyName System.Windows.Forms,System.Drawing; $b=[Windows.Forms.Screen]::PrimaryScreen.Bounds; $i=New-Object Drawing.Bitmap $b.Width,$b.Height; [Drawing.Graphics]::FromImage($i).CopyFromScreen(0,0,0,0,$i.Size); $i.Save('`+shot+`')`)
		}
		if !up {
			app.Process.Kill()
			t.Fatal("the app did not connect")
		}
		liveTraffic(t, true)
		app.Process.Kill() // The engine notices that its window is gone.
		app.Wait()
		restored(t)
	})
}
