package ai.twolab.relay;

import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.util.Base64;
import java.util.Locale;

/** All variable HTML values come from the bound IPv4 socket or a closed set of states. */
final class RelayPage {
    private final String template;
    private final String pac;
    private final String csp;

    private final boolean korean, fullTunnel;

    RelayPage(String host, int port, boolean http, boolean https) {
        this(host, port, http, https, false);
    }

    RelayPage(String host, int port, boolean http, boolean https, boolean korean) {
        this(host, port, http, https, korean, ConnectDownloads.NONE);
    }

    RelayPage(String host, int port, boolean http, boolean https, boolean korean, ConnectDownloads downloads) {
        this(host, port, http, https, korean, downloads, false);
    }

    RelayPage(String host, int port, boolean http, boolean https, boolean korean, ConnectDownloads downloads,
            boolean fullTunnel) {
        this.korean = korean;
        this.fullTunnel = fullTunnel;
        String protocols = fullTunnel ? "TCP · UDP" : http && https ? "HTTP · HTTPS" : http ? "HTTP" : "HTTPS";
        String script = downloads.available() ? SCRIPT + PLATFORM_SCRIPT : SCRIPT;
        csp = "default-src 'none'; connect-src 'self'; script-src 'sha256-"
                + hash(script) + "'; style-src 'unsafe-inline'; img-src data:; base-uri 'none'; "
                + "form-action 'none'; frame-ancestors 'none'";
        template = content(https, downloads).replace("@host", host).replace("@port", Integer.toString(port))
                .replace("@protocols", protocols).replace("@script", script);
        pac = pacScript(host + ":" + port, http, https);
    }

    String html(String client, LocalProxy.State state) {
        return template.replace("@client", client).replace("@state", state.name().toLowerCase(Locale.ROOT));
    }

    String pac() { return pac; }
    String csp() { return csp; }

    // No DNS queries in PAC. The phone rejects disabled web protocols with a local 403.
    // Never add a DIRECT fallback to a public web route when the phone is unreachable.
    private static String pacScript(String authority, boolean http, boolean https) {
        return "function FindProxyForURL(url, host) {\n"
                + "  var scheme = url.split(':')[0].toLowerCase();\n"
                + "  host = host.toLowerCase().replace(/\\.$/, '').replace(/^\\[|\\]$/g, '');\n"
                + "  if (host.indexOf(':') >= 0) {\n"
                + "    if (!/^[23][a-f0-9]{3}:/.test(host)) return 'DIRECT';\n"
                + "  } else if (host.indexOf('.') < 0 || /(^|\\.)(local|localhost|home\\.arpa)$/.test(host)) return 'DIRECT';\n"
                + "  if (/^\\d+\\.\\d+\\.\\d+\\.\\d+$/.test(host) && "
                + "/^(0|10|127|169\\.254|172\\.(1[6-9]|2\\d|3[01])|192\\.168|100\\.(6[4-9]|[789]\\d|1[01]\\d|12[0-7]))\\./.test(host)) return 'DIRECT';\n"
                + "  if (" + (http ? "scheme === 'http'" : "false") + " || "
                + (https ? "scheme === 'https'" : "false") + ") return 'PROXY " + authority + "';\n"
                + (http && https ? "" : "  if (scheme === '" + (http ? "https" : "http")
                    + "') return 'PROXY " + authority + "'; // Disabled. Reject on phone.\n")
                + "  return 'DIRECT';\n}\n";
    }

    private static String hash(String script) {
        try {
            byte[] bytes = MessageDigest.getInstance("SHA-256").digest(script.getBytes(StandardCharsets.UTF_8));
            return Base64.getEncoder().encodeToString(bytes);
        } catch (NoSuchAlgorithmException unreachable) {
            throw new AssertionError(unreachable);
        }
    }

    private static final String SCRIPT = "'use strict';\n"
            + "const hero = document.getElementById('hero');\n"
            + "const pac = document.getElementById('pac');\n"
            + "const result = document.getElementById('result');\n"
            + "document.getElementById('copy').addEventListener('click',async () => {\n"
            + "  pac.focus(); pac.select();\n"
            + "  let copied = false;\n"
            + "  try {\n"
            + "    if (navigator.clipboard && window.isSecureContext) {\n"
            + "      await navigator.clipboard.writeText(pac.value); copied = true;\n"
            + "    } else copied = document.execCommand('copy');\n"
            + "  } catch (_) {}\n"
            + "  result.textContent = copied ? result.dataset.success : result.dataset.manual;\n"
            + "});\n"
            + "const counters = document.getElementById('counters');\n"
            + "const test = document.getElementById('webTest');\n"
            + "if (test) test.addEventListener('click', () => {\n"
            + "  if (hero.dataset.state !== 'approved') return;\n"
            + "  const link = document.createElement('a');\n"
            + "  link.target = '_blank'; link.rel = 'noopener noreferrer';\n"
            + "  link.href = test.dataset.url; link.click();\n"
            + "});\n"
            + "let pending = null;\n"
            + "async function diagnostics(approved) {\n"
            + "  if (pending) pending.abort();\n"
            + "  pending = null;\n"
            + "  if (!approved) { counters.textContent = ''; return; }\n"
            + "  if (document.hidden) return;\n"
            + "  const controller = pending = new AbortController();\n"
            + "  const timeout = setTimeout(() => controller.abort(), 1800);\n"
            + "  try {\n"
            + "    const response = await fetch('/diagnostics', {cache:'no-store', credentials:'omit', mode:'same-origin', redirect:'error', signal:controller.signal});\n"
            + "    if (!response.ok) throw Error();\n"
            + "    const value = (await response.text()).trim();\n"
            + "    if (!value) throw Error();\n"
            + "    if (pending === controller && counters.textContent !== value) counters.textContent = value;\n"
            + "  } catch (_) {\n"
            + "    if (pending === controller) counters.textContent = counters.dataset.error;\n"
            + "  } finally {\n"
            + "    clearTimeout(timeout);\n"
            + "    if (pending === controller) pending = null;\n"
            + "  }\n"
            + "}\n"
            + "let failures = 0, pendingChecks = 0, timer, checking = false;\n"
            + "async function update() {\n"
            + "  if (checking) return;\n"
            + "  checking = true; clearTimeout(timer);\n"
            + "  const controller = new AbortController();\n"
            + "  const timeout = setTimeout(() => controller.abort(), 3500);\n"
            + "  try {\n"
            + "    const response = await fetch('/status', {cache:'no-store', credentials:'omit', redirect:'error', signal:controller.signal});\n"
            + "    const state = await response.text();\n"
            + "    if (!response.ok || !['pending','approved','blocked','expired','exhausted'].includes(state)) throw Error();\n"
            + "    if (hero.dataset.state !== state) hero.dataset.state = state;\n"
            + "    failures = 0;\n"
            + "    diagnostics(state === 'approved');\n"
            + "  } catch (_) {\n"
            + "    diagnostics(false);\n"
            + "    if (++failures >= 2) hero.dataset.state = 'offline';\n"
            + "  } finally {\n"
            + "    clearTimeout(timeout);\n"
            + "    checking = false;\n"
            + "    const fast = !document.hidden && hero.dataset.state === 'pending' && pendingChecks++ < 24;\n"
            + "    timer = setTimeout(update, document.hidden ? 9000 : fast ? 350 : 2000);\n"
            + "  }\n"
            + "}\n"
            + "document.addEventListener('visibilitychange', () => { if (!document.hidden) update(); });\n"
            + "timer = setTimeout(update, hero.dataset.state === 'pending' ? 250 : 1000);";

    // Browser UA strings often hide CPU type. Keep both choices, even on an apparent Intel Mac.
    private static final String PLATFORM_SCRIPT = "\nconst ua = navigator.userAgent || '';\n"
            + "const mobile = /Android|iPhone|iPad|iPod|CrOS|Mobile/i.test(ua)"
            + " || (/Macintosh/i.test(ua) && navigator.maxTouchPoints > 1);\n"
            + "const os = mobile ? '' : /Windows NT/i.test(ua) ? 'windows'"
            + " : /Macintosh|Mac OS X/i.test(ua) ? 'macos' : /Linux/i.test(ua) ? 'linux' : '';\n"
            + "const files = document.getElementById('platforms');\n"
            + "const match = files.querySelector('[data-os=\"' + os + '\"]');\n"
            + "if (match) {\n"
            + "  files.prepend(match);\n"
            + "  for (const group of files.children) group.open = group === match;\n"
            + "}\n";

    private static final String DOWNLOAD_STYLE =
              "#hero:not([data-state=approved])~#connect .files,#hero[data-state=approved]~#connect .notice,"
            + "#hero:not([data-state=approved]):not([data-state=pending])~#connect{display:none}"
            + "#platforms{margin:12px 0;border-bottom:1px solid var(--line)}"
            + "#platforms details{padding:10px 0;border-top:1px solid var(--line)}"
            + "#platforms summary{font-size:16px}.choices{display:flex;flex-wrap:wrap;gap:10px;margin:10px 0}"
            + ".choices div{flex:1 1 220px}.choices a{font-size:13px;color:var(--muted);text-underline-offset:3px}"
            + ".choices .zip{display:block;text-align:center;font-size:15px;text-decoration:none;margin-bottom:4px;"
            + "padding:11px;border-radius:9px;font-weight:650;color:var(--surface);background:var(--ink)}"
            + ".zip:hover{opacity:.85}.files code{background:var(--soft);padding:3px 5px;border-radius:4px}";

    private String t(String en, String ko) { return korean ? ko : en; }

    private String choice(ConnectDownloads.File zip, String label) {
        if (zip == null) return "";
        return "<div><a class=\"zip\" download href=\"" + zip.path() + "\">↓ " + label
                + "</a><small>ZIP · " + String.format(Locale.ROOT, "%.1f", zip.size / 1000000.0)
                + " MB　</small><a download href=\"" + zip.path() + ".sha256\" aria-label=\""
                + zip.name + " SHA-256\">SHA-256</a></div>";
    }

    private String platform(ConnectDownloads downloads, String os, String title) {
        ConnectDownloads.File arm = downloads.archive(os, "arm64");
        ConnectDownloads.File x64 = downloads.archive(os, "amd64");
        if (arm == null && x64 == null) return "";
        String choices = os.equals("macos")
                ? choice(arm, t("Apple silicon · ARM64", "Apple 실리콘 · ARM64")) + choice(x64, "Intel · x64")
                : choice(x64, "Intel / AMD · x64") + choice(arm, "ARM64");
        String command = os.equals("windows") ? ".\\zRelay-Connect.exe" : "./zRelay-Connect";
        if (fullTunnel && !os.equals("windows")) command = "sudo " + command;
        String requirements = "";
        if (fullTunnel && os.equals("windows")) requirements = t(
                " Use Administrator PowerShell. Place the official signed wintun.dll for your processor next to the EXE. The ZIP excludes this driver.",
                " 관리자 PowerShell을 사용하세요. 프로세서에 맞는 공식 서명된 wintun.dll을 EXE 옆에 두세요. 드라이버는 별도로 필요합니다.");
        if (fullTunnel && os.equals("linux")) requirements = t(
                " Requires /dev/net/tun, iproute2 and resolvectl with systemd-resolved.",
                " /dev/net/tun, iproute2, systemd-resolved 및 resolvectl이 필요합니다.");
        return "<details open data-os=\"" + os + "\"><summary>" + title
                + "</summary><div class=\"choices\">" + choices + "</div><p>"
                + t("Unzip, then run this in the extracted folder using a terminal.",
                    "압축을 풀고 해당 폴더에서 터미널을 열어 실행하세요.")
                + requirements + " <code>" + command + (fullTunnel ? " -full" : "") + t("", " -lang ko") + "</code></p></details>";
    }

    private String downloadCard(ConnectDownloads downloads) {
        if (!downloads.available()) return "";
        return "<section class=\"card\" id=\"connect\"><h2>"
                + t("Download zRelay Connect", "zRelay Connect 다운로드") + "</h2><p class=\"notice\">"
                + t("Approve this laptop to download directly from your phone.",
                    "휴대전화에서 이 노트북을 승인하면 바로 내려받을 수 있어요.")
                + "</p><div class=\"files\"><p>"
                + t("Choose your processor. The ZIP comes from your phone over Wi-Fi, even when you’re offline.",
                    "노트북의 프로세서를 선택하세요. 인터넷 없이도 Wi-Fi로 휴대전화에서 ZIP을 바로 받아요.")
                + "</p><div id=\"platforms\">"
                + platform(downloads, "macos", "macOS") + platform(downloads, "windows", "Windows")
                + platform(downloads, "linux", "Linux") + "</div><p>"
                + (fullTunnel
                    ? t("Full tunnel changes laptop routes and DNS. Run the verified program as administrator. Review the changes, type <b>yes</b> to accept and enter the phone’s pairing code when prompted.",
                        "전체 터널은 노트북의 네트워크 경로와 DNS를 변경합니다. 검증한 프로그램을 관리자 권한으로 실행하세요. 변경 내용을 확인한 뒤 동의하면 <b>yes</b>를 입력하고 요청 시 휴대전화의 페어링 코드를 입력하세요.")
                    : t("On your phone, turn on <b>Auto proxy discovery</b> before starting Wi-Fi. Enter the phone’s pairing code in the terminal to open a dedicated browser window.",
                        "휴대전화에서 <b>프록시 자동 검색</b>을 켜고 Wi-Fi를 시작하세요. 터미널에 휴대전화의 페어링 코드를 입력하면 전용 브라우저 창이 열려요."))
                + "</p><p><small>"
                + t("Local HTTP downloads are unencrypted. Before opening the ZIP, check its SHA-256 using <b>Verify Connect download</b> on the phone.",
                    "로컬 HTTP 다운로드는 암호화되지 않아요. 압축을 풀기 전에 휴대전화의 <b>Connect 다운로드 검증</b>에서 ZIP의 SHA-256을 대조하세요.")
                + "</small></p></div></section>";
    }

    private String content(boolean https, ConnectDownloads downloads) {
        return "<!doctype html><html "
            + t("lang=\"en\"",
                "lang=\"ko\"")
            + "><head><meta charset=\"utf-8\"><meta http-equiv=\"x-dns-prefetch-control\" content=\"off\"><meta name=\"viewport\" content=\"width=device-width,initial-scale=1\"><title>zRelay · "
            + t("Laptop setup",
                "노트북 연결")
            + "</title><link rel=\"icon\" href=\"data:,\"><style>*{box-sizing:border-box}"
            + ":root{color-scheme:light dark;--paper:#f7f7f7;--ink:#101010;--surface:#fff;--soft:#efefef;--line:#e3e3e3;--muted:#575757;"
            + "font-family:-apple-system,BlinkMacSystemFont,\"Segoe UI\",\"Apple SD Gothic Neo\",\"Malgun Gothic\",sans-serif;"
            + "color:var(--ink);background:var(--paper);word-break:keep-all;overflow-wrap:anywhere;line-height:1.62}"
            + "@media(prefers-color-scheme:dark){:root{--paper:#080808;--ink:#f7f7f7;--surface:#181818;--soft:#2c2c2c;--line:#383838;--muted:#b9b9b9}}"
            + "body{margin:0}main{max-width:860px;margin:auto;padding:clamp(18px,5vw,60px) 20px}"
            + "header,.split,.copy{display:flex;align-items:center;justify-content:space-between;gap:12px}header{margin-bottom:24px}"
            + ".brand{font-size:26px;letter-spacing:-1.3px;line-height:1;font-weight:800}small,footer{font-size:13px;color:var(--muted)}"
            + ".hero{position:relative;overflow:hidden;border-radius:16px;background:#101010;border:1px solid #262626;color:#fff;padding:clamp(25px,5vw,40px)}"
            + ".lamp{display:inline-flex;align-items:center;gap:9px;font-size:13px;font-weight:650}"
            + ".lamp:before{content:\"\";width:7px;height:7px;border:1.5px solid currentColor;border-radius:50%}"
            + ".hero[data-state=approved] .lamp:before{background:currentColor}"
            + ".hero:is([data-state=expired],[data-state=exhausted]) .lamp:before{border-radius:1px;transform:rotate(45deg)}"
            + ".hero:is([data-state=blocked],[data-state=offline]) .lamp:before{border-radius:1px;background:currentColor}"
            + "h1{font-size:clamp(25px,4.6vw,36px);line-height:1.26;letter-spacing:-.045em;margin:14px 0 9px;text-wrap:balance}"
            + "h2,summary{font-size:18px;letter-spacing:-.025em;font-weight:700}h2,p{margin:0}"
            + "p,li{font-size:15px;color:var(--muted)}.hero p{color:#dedede}.hero svg{width:84px;height:auto;color:#fff;flex-shrink:0}"
            + ".info{display:flex;gap:12px 40px;flex-wrap:wrap;border-top:1px solid #424242;margin-top:28px;padding-top:19px}"
            + ".info small{display:block;color:#b9b9b9;margin-bottom:2px}.info strong{font-variant-numeric:tabular-nums;font-size:18px}"
            + ".card{margin-top:14px;border:1px solid var(--line);border-radius:14px;padding:22px 26px;background:var(--surface)}"
            + ".card p{margin-top:7px}summary{cursor:pointer}summary::marker{font-size:.8em}summary:hover,footer a:hover{text-decoration:underline}"
            + "#hero:not([data-state=approved])~#diagnostics{display:none}#diagnostics .split{flex-wrap:wrap;gap:6px 12px}"
            + (downloads.available() ? DOWNLOAD_STYLE : "")
            + "#webTest{padding:9px 14px;font-size:14px}#counters{white-space:pre-line;overflow-wrap:anywhere;font-variant-numeric:tabular-nums;font-weight:600;color:var(--ink)}"
            + "#diagnostics summary{font-size:14px;margin-top:9px;color:var(--muted)}.copy{margin-top:14px;gap:8px}"
            + "input,button{font:inherit;font-size:14px;border-radius:9px;padding:12px;border:1px solid var(--line)}"
            + "input{background:var(--soft);color:var(--ink);min-width:0;flex:1}button{background:var(--ink);border-color:var(--ink);color:var(--surface);font-weight:650;cursor:pointer;padding:12px 20px}"
            + "button:hover{opacity:.85}button:active{opacity:.72}button:focus-visible,summary:focus-visible,input:focus-visible,a:focus-visible{outline:2px solid var(--ink);outline-offset:3px}"
            + "ol{padding-left:22px;margin:12px 0}li{padding-left:4px}li+li{margin-top:7px}footer{padding:18px 3px}footer a{color:var(--ink);text-underline-offset:3px}"
            + ".copymsg{display:block;margin:6px 0;color:var(--ink)}[data-show]{display:none}"
            + "[data-state=pending] [data-show=pending],[data-state=approved] [data-show=approved],[data-state=blocked] [data-show=blocked],"
            + "[data-state=expired] [data-show=expired],[data-state=exhausted] [data-show=exhausted],[data-state=offline] [data-show=offline]{display:block}"
            + "@media(max-width:650px){.hero svg{display:none}.card{padding:18px 20px}.info{column-gap:18px}.hero{padding:24px 21px}.info strong{font-size:16px}"
            + ".brand{font-size:23px}main{padding:22px 14px}header{margin:0 3px 18px}.copy{flex-wrap:wrap}button{padding:12px 14px}}"
            + "@media(max-width:400px){.copy input,.copy button{width:100%;flex-basis:100%}}"
            + "@media(forced-colors:active){.hero,.card{border-color:CanvasText}.lamp:before{border-color:CanvasText}}"
            + "</style></head><body><main>"
            + "<header><span class=\"brand\">zRelay</span><small>2lab.ai　/　"
            + t("Laptop setup",
                "노트북 연결")
            + "</small></header><section class=\"hero\" id=\"hero\" data-state=\"@state\"><div class=\"split\"><div role=\"status\" aria-live=\"polite\" aria-atomic=\"true\">"
            + "<div data-show=\"pending\"><span class=\"lamp\">"
            + t("Awaiting approval",
                "승인 대기")
            + "</span><h1>"
            + t("Approve on your phone",
                "휴대전화에서 승인하세요")
            + "</h1><p>"
            + t("In zRelay, approve the laptop IP shown below.<br>This page updates automatically.",
                "zRelay의 기기 승인 목록에서 아래 노트북 IP를 찾고 승인하세요.<br>승인되면 이 화면이 자동으로 바뀝니다.")
            + "</p></div><div data-show=\"approved\"><span class=\"lamp\">"
            + t("Approved",
                "승인 완료")
            + "</span><h1>"
            + t("Your phone approved this laptop",
                "휴대전화가 이 노트북을 승인했어요")
            + "</h1><p>"
            + (fullTunnel
                ? t("Full tunnel is enabled on your phone. Use Connect with <b>-full</b> to route laptop apps. PAC and manual settings apply to compatible web apps only.",
                    "휴대전화에서 전체 터널을 켰습니다. 노트북 앱의 통신을 중계하려면 Connect에 <b>-full</b> 옵션을 지정하세요. PAC와 수동 설정은 프록시를 지원하는 웹 앱에만 적용됩니다.")
                : t("Set up the proxy below, then open a website to check your connection. With zRelay Connect, use the separate browser window.",
                    "아래에서 프록시를 설정한 뒤 웹사이트를 열어 확인하세요. zRelay Connect를 쓰면 전용 브라우저 창에서 확인하세요."))
            + "</p></div><div data-show=\"blocked\"><span class=\"lamp\">"
            + t("Blocked",
                "차단됨")
            + "</span><h1>"
            + t("Web access paused",
                "공유가 중지됐어요")
            + "</h1><p>"
            + t("Check and approve this laptop’s IP on your phone to reconnect.",
                "다시 사용하려면 휴대전화에서 이 노트북의 IP를 확인하고 승인하세요.")
            + "</p></div><div data-show=\"expired\"><span class=\"lamp\">"
            + t("Request expired",
                "요청 만료")
            + "</span><h1>"
            + t("Request approval again",
                "승인을 다시 요청하세요")
            + "</h1><p>"
            + t("Reload this page to send a new request to your phone.",
                "이 페이지를 새로고침하면 휴대전화에 승인 요청이 다시 표시됩니다.")
            + "</p></div><div data-show=\"exhausted\"><span class=\"lamp\">"
            + t("Data limit reached",
                "한도 도달")
            + "</span><h1>"
            + t("Sharing is paused",
                "중계 한도를 모두 썼어요")
            + "</h1><p>"
            + t("Increase the limit in zRelay on your phone to continue.",
                "계속 사용하려면 휴대전화의 zRelay에서 중계 한도를 늘리세요.")
            + "</p></div><div data-show=\"offline\"><span class=\"lamp\">"
            + t("No response",
                "응답 없음")
            + "</span><h1>"
            + t("Check the Wi-Fi connection",
                "휴대전화 연결을 확인하세요")
            + "</h1><p>"
            + t("Make sure zRelay Wi-Fi is on. If the address changed, open the new one.",
                "전용 Wi-Fi가 켜져 있는지 확인하세요. 주소가 바뀌었다면 새 주소를 여세요.")
            + "</p></div></div><svg viewBox=\"0 0 100 100\" aria-hidden=\"true\" fill=\"none\" stroke=\"currentColor\" stroke-width=\"6\" stroke-linecap=\"round\">"
            + "<path d=\"M7 36Q50 0 93 36M21 51Q50 27 79 51M35 66Q50 54 65 66\"/><circle cx=\"50\" cy=\"81\" r=\"5\" fill=\"currentColor\" stroke=\"none\"/></svg></div>"
            + "<div class=\"info\"><div><small>"
            + t("Laptop IP",
                "이 노트북 IP")
            + "</small><strong class=\"ip\">@client</strong></div><div><small>"
            + t("Phone IP",
                "휴대전화 IP")
            + "</small><strong>@host</strong></div><div><small>"
            + t("Port",
                "포트")
            + "</small><strong>@port</strong></div><div><small>"
            + t("Protocols",
                "허용 방식")
            + "</small><strong>@protocols</strong></div></div></section>"
            + downloadCard(downloads)
            + "<section class=\"card\" id=\"diagnostics\"><div class=\"split\"><h2>"
            + t("This laptop’s web traffic", "이 노트북의 웹 연결")
            + "</h2>"
            + (https ? "<button id=\"webTest\" type=\"button\" data-url=\"https://example.com/\">"
                + t("Open example.com ↗", "example.com 열기 ↗") + "</button>" : "")
            + "</div><p id=\"counters\" data-error=\""
            + t("Couldn’t read the counters. Retrying…", "통계를 불러올 수 없어 다시 시도하고 있어요.")
            + "\">" + t("Checking requests…", "요청을 확인하고 있어요.") + "</p>"
            + "<details><summary>" + t("How to read these numbers", "연결이 안 될 때 확인할 항목") + "</summary><p>"
            + t("Open a new site. If Requests stays flat, check this browser’s proxy. DNS or address errors point to name resolution or a restricted destination. TCP failures mean the phone couldn’t connect. No reply means no data came back after connecting. Reply counts received data, even if the page didn’t load.",
                "새 사이트를 열어도 요청 수가 그대로라면 브라우저의 프록시 설정을 확인하세요. DNS 오류는 주소 조회 실패, 주소 오류는 목적지 제한을 뜻합니다. TCP 실패는 연결을 맺지 못한 경우이고, 무응답은 연결 후 받은 데이터가 없는 경우예요. 응답이 있어도 페이지가 끝까지 열리지 않을 수 있어요.")
            + "</p></details></section><details open class=\"card\"><summary>"
            + t("PAC address and manual setup",
                "자동 프록시 구성 주소와 수동 설정")
            + "</summary><p>"
            + t("Save your existing proxy settings. Use the PAC address below or enter the proxy manually.",
                "기존 설정을 기록한 후 아래 PAC 주소를 네트워크 설정에 입력하거나 프록시를 직접 설정하세요.")
            + "</p><div class=\"copy\"><input id=\"pac\" aria-label=\""
            + t("PAC address",
                "자동 프록시 구성 주소")
            + "\" readonly value=\"http://@host:@port/proxy.pac\"><button id=\"copy\" type=\"button\">"
            + t("Copy URL",
                "주소 복사")
            + "</button></div><small class=\"copymsg\" id=\"result\" data-success=\""
            + t("Address copied.",
                "주소를 복사했어요.")
            + "\" data-manual=\""
            + t("Press ⌘C or Ctrl+C to copy the selected address.",
                "선택한 주소를 ⌘C 또는 Ctrl+C로 복사하세요.")
            + "\" role=\"status\"></small><ol><li><b>Mac</b>　"
            + t("Go to System Settings → Network → Wi-Fi → Details → Proxies → Automatic proxy configuration and enter the URL.",
                "시스템 설정 → 네트워크 → Wi-Fi → 세부사항 → 프록시 → 자동 프록시 구성에서 URL을 입력하세요.")
            + "</li><li><b>Windows</b>　"
            + t("Go to Settings → Network & internet → Proxy → Use setup script and enter the script address.",
                "설정 → 네트워크 및 인터넷 → 프록시 → 설정 스크립트 사용에서 스크립트 주소를 입력하세요.")
            + "</li><li><b>Linux (GNOME)</b>　"
            + t("Go to Network → Network proxy → Automatic and enter the URL.",
                "네트워크 → 네트워크 프록시 → 자동에서 URL을 입력하세요.")
            + "</li></ol><p>"
            + t("For manual <b>@protocols</b> setup, use <b>@host</b> as the server and <b>@port</b> as the port. Restore your original proxy settings when done.",
                "수동 설정은 <b>@protocols</b> 프록시 서버에 <b>@host</b>, 포트에 <b>@port</b>를 입력하세요. 공유를 마치면 기존 설정으로 복원하세요.")
            + "</p></details><footer>"
            + t("This page shows phone approval status. Carrier sharing limits may apply.",
                "이 화면은 휴대전화의 승인 상태를 표시합니다. 이동통신사 공유 한도가 적용될 수 있어요.")
            + "</footer></main><script>@script</script></body></html>";
    }
}
