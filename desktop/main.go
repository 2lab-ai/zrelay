// zRelay Connect supports interactive use and an optional per-user login item.
package main

import (
	"bufio"
	"context"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// Select help text and package-level errors before flag.Parse handles -h.
var language = languageArgs(os.Args[1:])

func languageArgs(args []string) string {
	lang := "en"
	for i, a := range args {
		if a == "--" {
			break
		}
		switch {
		case a == "-lang" || a == "--lang":
			if i+1 < len(args) {
				lang = args[i+1]
			}
		case strings.HasPrefix(a, "-lang=") || strings.HasPrefix(a, "--lang="):
			_, lang, _ = strings.Cut(a, "=")
		}
	}
	return lang
}

func msg(en, ko string) string {
	if language == "ko" {
		return ko
	}
	return en
}

var desktopUI bool

var allAppsRequired = errors.New(msg(
	"Turn on All apps on the phone. Internet sharing cannot start in browser-only mode.",
	"휴대폰에서 모든 앱을 켜세요. 브라우저 전용 모드에서는 인터넷 공유를 시작할 수 없습니다."))

func main() {
	if err := run(); err != nil {
		if desktopUI {
			uiStream(os.Stdout).emit("fatal", err.Error())
		}
		fmt.Fprintln(os.Stderr, "zRelay ·", err)
		os.Exit(1)
	}
}

func readPin(path string) (string, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	value := strings.TrimSpace(string(data))
	if _, err = hex.DecodeString(value); len(value) != 64 || err != nil {
		return "", errors.New(msg("The paired phone record is damaged. Use -forget to clear it and pair again.", "저장한 휴대폰 정보가 손상됐습니다. -forget 으로 지우고 다시 연결하세요."))
	}
	return strings.ToUpper(value), nil
}

func savePin(path, pin string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	// Two concurrently launched instances must not replace one another's pairing.
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = file.WriteString(pin + "\n")
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	return err
}

func forgetPairing(path string) error {
	for _, file := range []string{path, filepath.Join(filepath.Dir(path), macKeyFile)} {
		if err := os.Remove(file); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

func parseCode(line string) string {
	s := strings.ToUpper(strings.NewReplacer("-", "", " ", "").Replace(line))
	if _, err := hex.DecodeString(s); len(s) != 12 || err != nil {
		return ""
	}
	return s
}

// This is the same local, consent-gated page as a manual visit. Do not send
// cookies or use the machine's current proxy. Never follow a Location header.
func register(ctx context.Context, p phone) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.origin(), nil)
	if err != nil {
		return err
	}
	client := http.Client{
		Timeout:       2 * time.Second,
		Transport:     localTransport(net.ParseIP(p.link.address)),
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf(msg("Setup page returned HTTP %d", "연결 안내 응답 %d"), res.StatusCode)
	}
	return nil
}

type connectFunc func(context.Context, phone, bool) (func() error, error)

type registrationError struct{ error }

func activate(ctx context.Context, p phone, system bool) (func() error, error) {
	if err := register(ctx, p); err != nil {
		return nil, registrationError{err}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !system {
		return startBrowser(p.host, p.port, p.open)
	}
	restore, err := startSystemProxy(p.host, p.port)
	if err != nil {
		return nil, err
	}
	if p.open {
		if err = openPage(p.origin()); err != nil {
			fmt.Println(msg("Could not open the setup page.", "자동으로 페이지를 열지 못했습니다."), err)
		}
	}
	return restore, nil
}

type connection struct {
	phone
	last  time.Time
	close func() error
}

func (c *connection) stop() error {
	if c.close == nil {
		return nil
	}
	closeFn := c.close
	*c = connection{}
	return closeFn()
}

func (c *connection) expired(now time.Time, system bool) bool {
	if c.close == nil {
		return false
	}
	timeout := missingTimeout
	if system || c.full {
		timeout = systemTimeout
	}
	return elapsed(now, c.last, timeout)
}

func (c *connection) refresh(q observation) bool {
	if c.close == nil || !c.sameSession(q.phone) || c.link != q.link {
		return false
	}
	if q.at.After(c.last) {
		c.last = q.at
	}
	return true
}

func readInput(ctx context.Context) <-chan string {
	in := make(chan string)
	go func() {
		defer close(in)
		lines := bufio.NewScanner(os.Stdin)
		for lines.Scan() {
			select {
			case <-ctx.Done():
				return
			case in <- strings.TrimSpace(lines.Text()):
			}
		}
	}()
	return in
}

func run() error {
	if len(os.Args) == 4 && os.Args[1] == "--network-helper" {
		return networkHelper(os.Args[2], os.Args[3])
	}
	if len(os.Args) > 1 && strings.HasPrefix(os.Args[1], "--network-") {
		return serviceEntry(os.Args[1:])
	}
	if len(os.Args) > 1 && (os.Args[1] == "--wifi-setup" || os.Args[1] == "--wifi-run") {
		if handled, err := wifiEntry(os.Args[1:]); handled || err != nil {
			return err
		}
		os.Args = []string{os.Args[0], "-lang", language}
	}
	flag.BoolVar(&desktopUI, "ui", false, msg("Send status events to the desktop app", "데스크톱 앱에 상태 전송"))
	lang := flag.String("lang", "en", msg("Language: en or ko", "언어: en 또는 ko"))
	manual := flag.String("host", "", msg("Use the phone's private IPv4 address instead of automatic discovery", "자동 탐색이 안 될 때 휴대폰에 표시된 사설 IPv4 주소만 지정"))
	system := flag.Bool("system", false, msg("Use the system proxy after confirmation", "시스템 프록시 사용 (사용자 확인 필요)"))
	restore := flag.Bool("restore", false, msg("Recover system proxy settings after an interrupted session", "비정상 종료 뒤 이전 시스템 프록시 복구"))
	forget := flag.Bool("forget", false, msg("Forget the paired phone", "저장한 휴대폰 등록 해제"))
	login := flag.String("autostart", "", msg("Login helper: enable, status, stop, reconnect or disable", "로그인 자동 연결: enable 등록, status 상태, stop 중지, reconnect 다시 연결, disable 해제"))
	duration := flag.String("check", "", msg("Check signed local replies for 5s–60m, e.g. -check 2m", "서명된 로컬 응답을 5초~60분 동안 확인합니다. 예: -check 2m"))
	target := flag.String("check-url", "", msg("With -check, download once via the proxy (public HTTPS only, up to 8 MiB body, data charges may apply)", "-check와 함께 프록시로 한 번 다운로드합니다. 공개 HTTPS만 지원, 본문 최대 8 MiB, 데이터 요금 발생 가능"))
	web := flag.String("check-web", "", msg("With -check, send HTTPS HEAD via the proxy at start, 2m if applicable and end (data charges may apply)", "-check와 함께 시작, 2분(해당 시), 종료 시 프록시를 통해 HTTPS HEAD 전송. 데이터 요금 발생 가능"))
	var forward relayOptions
	flag.StringVar(&forward.addr, "relay", "", msg("Manual forwarding via the phone's private IPv4:port (no pairing)", "휴대폰의 사설 IPv4:포트로 직접 전달 (휴대폰 등록 없음)"))
	flag.StringVar(&forward.tcp, "tcp", "", msg("With -relay, forward local TCP, e.g. 2222=example.org:22", "-relay와 함께 로컬 TCP 포트 전달, 예: 2222=example.org:22"))
	flag.StringVar(&forward.udp, "udp", "", msg("With -relay, forward local UDP, e.g. 1053=1.1.1.1:53", "-relay와 함께 로컬 UDP 포트 전달, 예: 1053=1.1.1.1:53"))
	flag.StringVar(&forward.ping, "ping", "", msg("With -relay, ask the phone for one ICMP Echo, e.g. -ping example.org", "-relay와 함께 휴대폰에서 ICMP Echo 한 번 전송, 예: -ping example.org"))
	flag.Parse()
	if macPrimaryRequested || desktopUI {
		failedPrimaryOption := false
		flag.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "lang", "host", "mac-primary", "ui":
			default:
				failedPrimaryOption = true
			}
		})
		if failedPrimaryOption {
			return errors.New(msg("Use -ui and -mac-primary only with optional -lang or -host.", "-ui 및 -mac-primary에는 -lang과 -host만 함께 사용할 수 있습니다."))
		}
	}
	if !validLoginOptions(*login, *system, *restore, *forget, *manual) || (*lang != "ko" && *lang != "en") || flag.NArg() != 0 || (*forget && *restore) || ((*forget || *restore) && (*system || *manual != "")) {
		flag.Usage()
		return errors.New(msg("Check the selected options.", "옵션 조합을 확인하세요."))
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer cancel()
	if forward.selected() {
		return forward.run(ctx)
	}
	if (*system || *restore) && len(osDriver().slots()) == 0 {
		return unsupportedSystem
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	path := filepath.Join(dir, "zRelay", "phone.sha256")
	var host net.IP
	if *manual != "" {
		host = net.ParseIP(*manual)
		if !private4(host) || host.String() != *manual {
			return errors.New(msg("Enter the private IPv4 address shown by the phone after -host.", "-host 뒤에 휴대폰에 표시된 사설 IPv4 주소만 입력하세요."))
		}
	}
	diagnostic, downloadSet, webSet := false, false, false
	flag.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "check":
			diagnostic = true
		case "check-url":
			diagnostic, downloadSet = true, true
		case "check-web":
			diagnostic, webSet = true, true
		}
	})
	if diagnostic {
		if *system || *forget || *restore || *login != "" || (downloadSet && *target == "") || (webSet && *web == "") {
			return errors.New(msg("Use -check with optional -host, -lang and either -check-url URL or -check-web URL.", "-check에는 -host, -lang과 함께 -check-url URL 또는 -check-web URL을 하나만 지정할 수 있습니다."))
		}
		return runDiagnostic(ctx, path, *duration, *target, *web, host)
	}
	cfg := loginConfig{dir: filepath.Dir(path)}
	unattended := *login == "run"
	if *login != "" {
		cfg.item, err = osLoginFile()
		if err != nil {
			return err
		}
		if !unattended {
			return cfg.manage(*login, *lang)
		}
	}
	release, err := cfg.begin(unattended)
	if err != nil {
		return err
	}
	defer release()
	if *restore {
		if err := osRecover(); err != nil {
			return err
		}
		fmt.Println(msg("Proxy recovery check finished.", "복구 확인을 마쳤습니다."))
		return nil
	}
	if *forget {
		if err = forgetPairing(path); err != nil {
			return err
		}
		fmt.Println(msg("Phone registration cleared.", "저장된 휴대폰 등록을 해제했습니다."))
		return nil
	}
	pin, err := readPin(path)
	if err != nil {
		return err
	}
	if unattended {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		exe, err = filepath.EvalSymlinks(exe)
		if err != nil {
			return err
		}
		if err = cfg.allowed(exe, *lang, pin); err != nil {
			return err
		}
	}
	var input <-chan string
	if unattended {
		fmt.Println(msg("zRelay Connect at login. Use -autostart stop or -autostart disable to quit.", "zRelay Connect 자동 연결 중. 종료는 -autostart stop, 자동 시작 해제는 -autostart disable입니다."))
	} else {
		input = readInput(ctx)
		fmt.Println(msg("zRelay Connect  ·  Press q + Enter or Ctrl+C to quit.", "zRelay Connect  ·  종료하려면 q + Enter 또는 Ctrl+C"))
	}
	if *system {
		fmt.Println(msg("System proxy mode may affect other apps on this computer.", "연결 중에는 시스템 프록시를 변경합니다. 다른 앱에도 적용될 수 있습니다."))
		fmt.Print(msg("Normal exit restores proxy settings. Type yes to continue. ", "정상 종료하면 복원됩니다. 계속하려면 yes를 입력하세요. "))
		select {
		case <-ctx.Done():
			return nil
		case confirmation := <-input:
			if confirmation != "yes" {
				return nil
			}
		}
	} else if macPrimaryRequested {
		fmt.Println(msg("Turn on All apps on your phone. The tunnel temporarily becomes the IPv4 default.", "휴대폰에서 모든 앱을 켜세요. 연결 중에는 터널을 IPv4 기본 경로로 지정합니다."))
	} else {
		fmt.Println(msg("Use All apps on your phone to connect the laptop, or leave it off for a separate browser.", "휴대폰에서 모든 앱을 켜면 노트북 전체에, 끄면 전용 브라우저에 적용됩니다."))
	}
	fmt.Println(msg("Start sharing on the phone and join its Wi-Fi on this laptop. Stay connected even if it says “No internet”.", "휴대폰에서 공유를 시작하고 이 노트북을 그 Wi-Fi에 연결하세요. ‘인터넷 없음’이 떠도 연결을 유지하세요."))
	if pin == "" && !desktopUI {
		fmt.Println(msg("To pair once, enter the 12-character phone code and press Enter. The phone shows it under Wi-Fi password and addresses.", "처음 한 번 휴대폰 코드 12자리를 입력하고 Enter를 누르세요. 코드는 휴대폰의 ‘Wi-Fi 암호와 주소’에 있습니다."))
	}
	replies := make(chan observation, 16)
	m := &monitor{links: networks, wake: make(chan struct{}, 1)}
	if desktopUI {
		m.ui = uiStream(os.Stdout)
	} else if unattended {
		m.login = &cfg
	} else if !*system && !macPrimaryRequested {
		m.manageLogin = terminalLogin(cfg, *lang, os.Stdin)
	}
	check := time.NewTicker(time.Second)
	defer check.Stop()
	if desktopUI && !*system && !unattended {
		menu, err := newMacMenu(cfg.dir)
		if err != nil {
			return err
		}
		if menu != nil {
			m.routers = menuRouters
			go m.discover(ctx, host, replies)
			return m.watchMac(ctx, path, pin, input, replies, check.C, *menu)
		}
	}
	go m.discover(ctx, host, replies)
	if !*system && !unattended {
		m.tunnels = &interactiveTunnel{register: register, approve: requestConnectApproval, launch: launchTunnel,
			prove: func(ctx context.Context, p phone) proofResult {
				links := m.links()
				if !links.contains(p) {
					return invalidProof
				}
				return requestProof(ctx, p, links[p.link], true)
			}}
	}
	connect := func(ctx context.Context, p phone, system bool) (func() error, error) {
		if macPrimaryRequested && !p.full {
			return nil, errors.New(msg("Turn on All apps on the phone.", "휴대폰에서 모든 앱을 켜세요."))
		}
		if useAllApps(p, system, unattended) {
			return m.tunnels.connect(ctx, p, m.ui.helperEvent(p))
		}
		return activate(ctx, p, system)
	}
	return m.watch(ctx, *system, path, pin, input, replies, check.C, connect)
}

func (m *monitor) watch(ctx context.Context, system bool, path, pin string, input <-chan string,
	replies <-chan observation, ticks <-chan time.Time, connect connectFunc) (result error) {
	loginHint := func() {
		if !system && m.login == nil && m.manageLogin != nil && pin != "" {
			fmt.Println(msg("Start Connect at sign-in? Type login on + Enter. Check with login status or remove with login off.",
				"로그인할 때 자동으로 시작하려면 login on 입력 후 Enter를 누르세요. 확인은 login status, 해제는 login off입니다."))
		}
	}
	loginHint()
	var fault phone // Something on this laptop is in its way, and that is on screen.
	// say shows a state that is not a reason of All apps.
	say := func(state, detail string) {
		fault = phone{}
		if m.tunnels != nil {
			m.tunnels.problem = ""
		}
		m.ui.emit(state, detail)
	}
	if pin == "" {
		say("pairing", "")
	} else {
		say("searching", "")
	}
	var active connection
	stop := func() error {
		m.current.Store(nil)
		if active.close != nil {
			if err := active.stop(); err != nil {
				return err
			}
			say("disconnected", "")
		}
		return nil
	}
	defer func() {
		err := stop()
		if e := m.tunnels.end(); err == nil {
			err = e
		}
		if err != nil {
			result = err
		}
	}()
	// The rest is for All apps. While its tunnel is up, the helper judges the
	// phone and the link, and this loop judges the helper.
	var halted error // The reason why only the user can go on.
	show := func(state string, reason error) bool {
		text := reason.Error()
		if m.tunnels.problem == state+text {
			return false // On screen already, and nothing has changed since.
		}
		say(state, text)
		m.tunnels.problem = state + text
		fmt.Println(text)
		return true
	}
	ask := func() {
		if show("error", halted) {
			fmt.Println(msg("Press r + Enter to retry.", "다시 시도하려면 r + Enter를 누르세요."))
		}
	}
	// halt waits for the user. The helper, if there is one, waits too, unless
	// it has no privileges to offer or has not confirmed its cleanup.
	halt := func(reason error) {
		m.current.Store(nil)
		active, halted = connection{}, reason
		ask()
		if errors.Is(reason, adminNeeded) || errors.Is(reason, errCleanup) {
			if err := m.tunnels.end(); err != nil {
				halted = err
				ask()
			}
		}
	}
	// Ask twice. One failed system call is not a lost link.
	linked := func(p phone) bool { return m.links().contains(p) || m.links().contains(p) }
	// cause is the lost link for everything that failed while it went away.
	cause := func(reason error) error {
		if (localFault(reason) || errors.Is(reason, errApprovalEnded)) && !linked(active.phone) {
			return errPhoneSilent
		}
		return reason
	}
	// lose takes a tunnel down. It comes back without the user, unless that
	// takes another administrator prompt.
	lose := func(reason error) {
		reason = cause(reason)
		m.tunnels.backoff(active.phone)
		if text := m.tunnels.reason(reason); m.tunnels.once {
			halted = text
			ask()
		} else if localFault(reason) {
			show("error", text)
			fault = active.phone
		} else {
			show("disconnected", text)
		}
		m.current.Store(nil)
		if err := active.stop(); err != nil {
			halt(err)
			return
		}
		m.rediscover()
	}
	// drop ends a connection whose phone, link or session is gone.
	drop := func(reason error) error {
		if m.tunnels.opening() {
			lose(reason)
			return nil
		}
		return stop()
	}
	var entered string
	var warned bool
	var lastTry time.Time
	var failed, pending phone
	started := time.Now()
	var hint bool
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-m.tunnels.ended():
			opening, reason := m.tunnels.opening(), m.tunnels.gone()
			if opening {
				reason = cause(reason)
			}
			reason = m.tunnels.reason(reason)
			if opening || active.close == nil && halted == nil {
				halt(reason)
			} else if halted == nil {
				halted = reason // Shown when All apps is due after this browser session.
			}
		case err := <-m.tunnels.status():
			ready, reason := m.tunnels.answer(err)
			switch {
			case ready:
				say("tunnel", active.host)
				m.tunnels.show()
			case errors.Is(reason, adminNeeded), errors.Is(reason, errCleanup):
				halt(reason)
			case reason != nil:
				lose(reason)
			}
		case line, ok := <-input:
			if !ok {
				if m.ui != nil {
					return nil
				}
				input = nil
				if pin == "" && entered == "" {
					return errors.New(msg("Run in a terminal to enter the phone code.", "터미널에서 실행하여 휴대폰 코드를 입력하세요."))
				}
				continue
			}
			command := strings.ToLower(line)
			switch command {
			case "login on", "login off", "login status":
				if system || m.login != nil || m.manageLogin == nil {
					fmt.Println(msg("Login commands require a manual browser session in a terminal.", "터미널에서 일반 브라우저 모드로 직접 실행해야 로그인 설정을 변경할 수 있습니다."))
					continue
				}
				if pin == "" {
					fmt.Println(needPairing())
					continue
				}
				action := map[string]string{"login on": "enable", "login off": "disable", "login status": "status"}[command]
				if err := m.manageLogin(action); err != nil {
					fmt.Println(msg("Could not complete the login command.", "로그인 설정을 처리하지 못했습니다."), err)
				}
			case "pair":
				err := stop()
				if err == nil {
					err = m.tunnels.end()
				}
				if errors.Is(err, errCleanup) {
					halt(err)
					continue
				}
				if err != nil {
					return err
				}
				m.tunnels.forget()
				halted = nil
				if err := forgetPairing(path); err != nil {
					return err
				}
				pin, entered, warned = "", "", false
				failed, pending = phone{}, phone{}
				lastTry = time.Time{}
				m.rediscover()
				say("pairing", "")
				fmt.Println(msg("Previous phone registration cleared. Enter the new phone's 12-character code.", "이전 휴대폰 등록을 해제했습니다. 새 휴대폰의 코드 12자리를 입력하세요."))
			case "q":
				return nil
			case "r":
				if err := stop(); errors.Is(err, errCleanup) {
					halt(err)
					continue
				} else if err != nil {
					return err
				}
				lastTry = time.Time{}
				failed, pending = phone{}, phone{}
				m.tunnels.forget()
				halted = nil
				m.rediscover()
				if pin == "" {
					say("pairing", "")
				} else {
					say("searching", "")
				}
				fmt.Println(msg("Reconnecting…", "다시 연결합니다."))
			default:
				if pin != "" {
					fmt.Println(msg("Enter r to reconnect or q to quit.", "다시 연결하려면 r, 종료하려면 q를 입력하세요."))
					continue
				}
				entered = parseCode(line)
				warned = false
				if entered == "" {
					say("invalid", "")
					fmt.Println(msg("Check the code. It has 12 characters from 0–9 and A–F.", "숫자와 A~F로 구성된 12자리 코드를 확인하세요."))
				} else {
					m.rediscover()
					say("searching", "")
					fmt.Println(msg("Waiting for a reply from your phone…", "휴대폰 응답을 확인 중입니다."))
				}
			}
		case now := <-ticks:
			if m.login != nil {
				switch m.login.command() {
				case "stop":
					return nil
				case "reconnect":
					if err := stop(); err != nil {
						return err
					}
					lastTry = time.Time{}
					failed, pending = phone{}, phone{}
					m.rediscover()
					continue
				}
			}
			if !hint && now.Sub(started) >= 15*time.Second && active.close == nil {
				fmt.Println(msg("Check this laptop's Wi-Fi and Auto proxy discovery in the phone's settings. You can also restart with -host and the phone's IP.", "연결이 안 되면 노트북 Wi-Fi와 휴대폰 설정의 ‘프록시 자동 검색’을 확인하세요. -host 옵션에 휴대폰 IP를 지정해 다시 실행할 수도 있습니다."))
				hint = true
			}
			if fault != (phone{}) && !m.tunnels.opening() && !linked(fault) {
				show("disconnected", errPhoneSilent) // The link went away after the attempt.
			}
			if m.tunnels.silent() {
				lose(errHelperSilent)
				continue
			}
			if m.tunnels.up() {
				continue
			}
			if active.close != nil && (active.expired(now, system) || !linked(active.phone)) {
				if m.tunnels.opening() {
					lose(errPhoneSilent)
					continue
				}
				if err := stop(); err != nil {
					return err
				}
				m.rediscover()
				fmt.Println(msg("Disconnected. Proxy stopped. Reconnecting when the phone returns.", "연결이 끊겨 프록시 사용을 종료했습니다. 다시 연결되면 자동으로 시작합니다."))
			}
		case q := <-replies:
			if ctx.Err() != nil {
				return nil
			}
			// A reply can win select against the first tick after resume.
			// Expire before refresh so an old session cannot be extended.
			if !m.tunnels.up() && active.expired(time.Now(), system) {
				if err := drop(errPhoneSilent); err != nil {
					return err
				}
			}
			if elapsed(time.Now(), q.at, 3*time.Second) || !m.links().contains(q.phone) {
				continue
			}
			if q.liveness {
				// Delayed HTTP proofs can never activate or re-pair a session.
				if pin != "" && pin == q.pin && active.refresh(q) {
					m.update(&active)
				}
				continue
			}
			if pin == "" {
				if entered == "" {
					continue
				}
				if q.pin[:12] != entered {
					if !warned {
						say("invalid", "")
						fmt.Println(msg("No matching phone found. Check the code and re-enter it.", "입력한 코드와 일치하는 휴대폰을 찾지 못했습니다. 확인 후 다시 입력하세요."))
						warned = true
					}
					continue
				}
				if err := savePin(path, q.pin); err != nil {
					return err
				}
				pin = q.pin
				entered = ""
				fmt.Println(msg("Phone paired. This computer will recognize it automatically while zRelay Connect is running.", "휴대폰을 등록했습니다. 다음부터 이 휴대폰에 자동으로 연결됩니다."))
				loginHint()
			}
			if pin != q.pin {
				if !warned {
					fmt.Println(msg("Ignoring a different phone. If you changed phones, quit and run with -forget to pair again.", "다른 휴대폰의 응답은 무시합니다. 기기를 바꿨다면 종료 후 -forget 으로 등록을 해제하세요."))
					warned = true
				}
				continue
			}
			if active.refresh(q) {
				m.update(&active)
				continue
			}
			if m.tunnels.up() || m.tunnels.opening() && active.sameSession(q.phone) {
				continue // A tunnel stays on its link.
			}
			if active.close != nil {
				if err := drop(errNewSession); err != nil {
					return err
				}
				lastTry = time.Time{}
			}
			all := m.tunnels != nil && useAllApps(q.phone, system, m.login != nil)
			if all && halted != nil {
				ask()
				continue
			}
			if all && !m.tunnels.due(q.phone) {
				continue
			}
			// A temporary desktop startup failure must not strand a login
			// session. Never repeat system confirmation or retry a manual failure.
			interval := 5 * time.Second
			if pending == q.phone {
				interval = time.Second
			}
			if !all && (failed.sameSession(q.phone) && (system || m.login == nil || !elapsed(time.Now(), lastTry, time.Minute)) || time.Since(lastTry) < interval) {
				continue
			}
			if !m.links().contains(q.phone) {
				continue
			}
			lastTry = time.Now()
			if !useAllApps(q.phone, system, m.login != nil) {
				say("connecting", q.host)
			}
			cleanup, err := connect(ctx, q.phone, system)
			if err != nil {
				if ctx.Err() != nil {
					return nil
				}
				// Retry only on fresh discovery, leaving the input loop free to cancel.
				if wait, ok := err.(approvalPending); ok {
					if pending != q.phone {
						say("approval", wait.detail)
						if m.ui == nil {
							fmt.Println(msg("Check the device code and IP on the phone, then tap Allow once.",
								"휴대폰에서 기기 코드와 IP를 대조한 뒤 한 번 승인을 누르세요."), wait.detail)
						}
					}
					pending = q.phone
					if all {
						m.tunnels.wait(q.phone, retryFirst)
					}
					continue
				}
				pending = phone{}
				if all {
					m.tunnels.backoff(q.phone)
					switch err.(type) {
					case registrationError:
						if show("disconnected", err) {
							fmt.Println(msg("Manual setup page", "수동 연결 주소"), q.origin())
						}
					case phoneAction:
						show("error", err)
					default:
						halt(err)
					}
					continue
				}
				if _, ok := err.(registrationError); !ok {
					// Do not repeat system prompts or relaunch a failing browser.
					failed = q.phone
					say("error", err.Error())
					if m.login != nil {
						fmt.Println(msg("Browser unavailable. Retrying in a minute.", "브라우저를 열지 못했습니다. 1분 뒤 다시 시도합니다."), err)
					} else {
						fmt.Println(msg("Connection failed. Press r + Enter to retry.", "연결 실패. 다시 시도하려면 r + Enter를 누르세요."), err)
					}
				} else {
					say("disconnected", "")
					fmt.Println(msg("Connection failed. Retrying…", "연결 실패. 다시 시도합니다."), err)
				}
				fmt.Println(msg("Manual setup page", "수동 연결 주소"), q.origin())
				continue
			}
			hint = true
			failed, pending = phone{}, phone{}
			active = connection{q.phone, q.at, cleanup}
			if active.expired(time.Now(), system) || !linked(q.phone) {
				if err := drop(errPhoneSilent); err != nil {
					return err
				}
				continue
			}
			m.update(&active)
			if !useAllApps(q.phone, system, m.login != nil) {
				say("browser", q.host)
				fmt.Println(msg("Proxy ready. Check this laptop's IP on the phone before approving it.", "프록시 설정 완료. 휴대폰에서 이 노트북의 IP를 확인하고 승인하세요."))
			}
			if all && m.tunnels.problem != "" {
				continue // The reason stays the last thing to read.
			}
			fmt.Println(msg("Device approval page", "기기 승인 페이지"), q.origin())
			if m.login == nil {
				fmt.Println(msg("Press r + Enter to reconnect or q + Enter to quit.", "다시 연결하려면 r + Enter, 종료하려면 q + Enter."))
			} else {
				fmt.Println(msg("Use -autostart reconnect to reopen the browser.", "브라우저를 다시 열려면 -autostart reconnect를 실행하세요."))
			}
		}
	}
}
