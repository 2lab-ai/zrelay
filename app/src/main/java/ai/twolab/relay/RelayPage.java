package ai.twolab.relay;

import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.util.Arrays;
import java.util.Base64;
import java.util.Locale;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

/**
 * The laptop page and the page for another phone.
 * All variable HTML values come from the bound IPv4 socket or a closed set of states.
 */
final class RelayPage {
    /** An element names the views that show it. */
    private static final Pattern SHOW = Pattern.compile("data-show=\"([a-z ]+)\"(?:><h1>([^<]+))?");
    private final String template;
    private final String guestTemplate;
    private final String pac;
    private final String csp;

    final boolean korean;
    private final boolean http, https, allApps;

    RelayPage(String host, int port, boolean http, boolean https, boolean korean, ConnectDownloads downloads,
            boolean allApps) {
        this.korean = korean;
        this.http = http;
        this.https = https;
        this.allApps = allApps;
        // Both pages run the same script, so one hash covers them.
        csp = "default-src 'none'; connect-src 'self'; script-src 'sha256-" + hash(SCRIPT)
                + "'; style-src 'unsafe-inline'; img-src data:; base-uri 'none'; "
                + "form-action 'none'; frame-ancestors 'none'";
        template = bind(laptop(downloads), host, port);
        guestTemplate = bind(guest(), host, port);
        pac = pacScript(host + ":" + port, http, https);
    }

    private static String bind(String page, String host, int port) {
        // A word joiner keeps these names on one line without another font glyph.
        return page.replace("Wi-Fi", "Wi-\u2060Fi").replace("SHA-256", "SHA-\u2060256").replace("@host", escape(host)).replace("@port", Integer.toString(port));
    }

    /** full is true only when this laptop holds the wider All apps grant. */
    String html(String client, LocalProxy.State state, boolean full) {
        String name = name(state);
        return fill(template, client, name, full && allApps && state == LocalProxy.State.APPROVED ? "full" : name, false);
    }

    /** proxied reports how this request itself arrived. A browser sends the full URL only to its proxy. */
    String guestHtml(String client, LocalProxy.State state, boolean proxied) {
        String name = name(state);
        String view = state == LocalProxy.State.PENDING ? proxied ? "wait" : "proxy"
                : state == LocalProxy.State.APPROVED ? proxied ? "open" : "left" : name;
        return fill(guestTemplate, client, name, view, proxied);
    }

    private static String name(LocalProxy.State state) { return state.name().toLowerCase(Locale.ROOT); }

    private static String fill(String page, String client, String state, String view, boolean proxied) {
        StringBuffer shown = new StringBuffer();
        String title = "";
        Matcher part = SHOW.matcher(page);
        while (part.find()) {
            boolean here = Arrays.asList(part.group(1).split(" ")).contains(view);
            if (here && part.group(2) != null) title = part.group(2);
            part.appendReplacement(shown, here ? "$0" : "data-show=\"$1\" hidden" + (part.group(2) == null ? "" : "><h1>$2"));
        }
        return part.appendTail(shown).toString().replace("@title", title).replace("@view", view).replace("@state", state)
                .replace("@seen", proxied ? "yes" : "no").replace("@client", escape(client));
    }

    private static String escape(String value) {
        return value.replace("&", "&amp;").replace("<", "&lt;").replace(">", "&gt;")
                .replace("\"", "&quot;").replace("'", "&#39;");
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
            + "const [app, live, record, counters, more, own, retry, setup] = ['app', 'live', 'record', 'counters', 'more', 'own', 'retry', 'setup'].map(id => document.getElementById(id));\n"
            + "const guest = app.dataset.page === 'guest';\n"
            // The user agent stays on this device. It picks the steps, the download and the page for a phone.
            + "const ua = navigator.userAgent, mac = /Macintosh/.test(ua);\n"
            + "const os = /iPhone|iPad|iPod/.test(ua) || (mac && navigator.maxTouchPoints > 1) ? 'iphone'\n"
            + " : /Android/.test(ua) ? 'android' : /Windows NT/.test(ua) ? 'windows' : mac ? 'macos'\n"
            + " : /Linux/.test(ua) && !/CrOS/.test(ua) ? 'linux' : '';\n"
            // Connect does not run on a phone. Take it straight to its own steps.
            + "if (!guest && ['android', 'iphone'].includes(os)) location.replace('/guest');\n"
            // Show what this system needs and close the rest. An unknown system, or one without a file, sees everything.
            + "const mine = os && more.querySelector((own ? 'li' : '') + '[data-os=' + os + ']');\n"
            + "if (mine) {\n"
            + "  if (own) {\n"
            + "    const file = mine.querySelector('a');\n"
            + "    own.href = file.href; own.textContent = own.textContent.replace('*', file.textContent); own.hidden = false;\n"
            + "    if (os === 'macos') own.previousElementSibling.textContent = own.dataset.mac;\n"
            + "  } else document.getElementById('mine').append(mine);\n"
            + "  more.open = false;\n"
            + "}\n"
            // Plain HTTP pages have no Clipboard API. Select the value and use the copy command.
            + "const copies = document.querySelectorAll('[data-copy]'), copy = copies[0].textContent;\n"
            + "for (const button of copies) button.addEventListener('click', async () => {\n"
            + "  const field = document.getElementById(button.dataset.copy), choice = getSelection();\n"
            + "  choice.selectAllChildren(field);\n"
            + "  let copied = false;\n"
            + "  try {\n"
            + "    if (navigator.clipboard && window.isSecureContext) {\n"
            + "      await navigator.clipboard.writeText(field.textContent); copied = true;\n"
            + "    } else copied = document.execCommand('copy');\n"
            + "  } catch (_) {}\n"
            + "  for (const other of copies) other.textContent = copy;\n"
            + "  if (copied) { button.textContent = app.dataset.copied; choice.removeAllRanges(); }\n"
            + "  button.nextElementSibling.textContent = copied ? '' : app.dataset.manual;\n"
            + "  live.textContent = copied ? field.previousElementSibling.textContent + ' ' + app.dataset.copied : app.dataset.manual;\n"
            + "});\n"
            + "let state = app.dataset.view === 'full' ? 'full' : app.dataset.state;\n"
            + "let asked = 0, replies = 0, lost = 0, base = 0, cut = 0, cutBase = 0, failed = false;\n"
            + "function view() {\n"
            + "  if (state === 'approved') {\n"
            + "    if (cut > cutBase) return 'nonet';\n"
            + "    if (lost > base + (replies ? 4 : 0)) return 'trouble';\n"
            + "    if (replies) return 'works';\n"
            + "  }\n"
            + "  if (!guest || !['pending', 'approved'].includes(state)) return state;\n"
            + "  const proxied = app.dataset.proxy === 'yes' || asked > 0;\n"
            + "  return state === 'pending' ? proxied ? 'wait' : 'proxy' : proxied ? 'open' : 'left';\n"
            + "}\n"
            + "function show() {\n"
            + "  const next = view();\n"
            + "  record.hidden = state !== 'approved' || !failed;\n"
            + "  if (app.dataset.view === next) return;\n"
            + "  app.dataset.view = next;\n"
            // The steps for a browser come first until a site answers. Then they are one of the other ways.
            + "  if (setup && !guest) next === 'approved' ? more.before(setup) : more.firstElementChild.after(setup);\n"
            + "  for (const part of app.querySelectorAll('[data-show]')) part.hidden = !part.dataset.show.split(' ').includes(next);\n"
            + "  const words = [...app.querySelectorAll('div:not([hidden]) > h1, div:not([hidden]) > .say')].map(part => part.textContent);\n"
            + "  document.title = words[0];\n"
            + "  live.textContent = words.join('. ');\n"
            + "}\n"
            + "let tongue;\n"
            + "async function get(path, limit) {\n"
            + "  const controller = new AbortController(), timeout = setTimeout(() => controller.abort(), limit);\n"
            + "  try {\n"
            + "    const response = await fetch(path, {cache:'no-store', credentials:'omit', mode:'same-origin', redirect:'error', signal:controller.signal});\n"
            + "    if (!response.ok) throw Error();\n"
            + "    tongue = response.headers.get('content-language');\n"
            + "    return (await response.text()).trim();\n"
            + "  } finally { clearTimeout(timeout); }\n"
            + "}\n"
            // First line: requests come first and replies last. Each later line names one failure and its count.
            // A private address says nothing about the web, so it never counts as trouble.
            + "async function count() {\n"
            + "  if (state !== 'approved') { asked = replies = lost = base = cut = cutBase = 0; failed = false; return; }\n"
            + "  try {\n"
            + "    const lines = (await get('/diagnostics', 1800)).split('\\n');\n"
            + "    const numbers = (lines[0].match(/\\d+/g) || [0]).map(Number), answered = numbers[numbers.length - 1];\n"
            + "    asked = numbers[0];\n"
            + "    lost = cut = 0;\n"
            + "    for (const line of lines.slice(1)) {\n"
            + "      const n = Number((line.match(/\\d+$/) || [0])[0]);\n"
            + "      if (line.startsWith(app.dataset.off)) cut += n; else if (!line.startsWith(app.dataset.local)) lost += n;\n"
            + "    }\n"
            + "    if (answered !== replies) { replies = answered; base = lost; cutBase = cut; }\n"
            + "    failed = asked > 0 && lines.length > 1;\n"
            + "    const text = lines.join('\\n').replace(/ · /g, '\\n');\n"
            + "    if (counters.textContent !== text) counters.textContent = text;\n"
            + "  } catch (_) {}\n"
            + "}\n"
            + "let misses = 0, quick = 24, looks = 0, busy = false, again = false, timer;\n"
            // Ask how this page itself arrives, at most three times after the person returns
            // from Settings. An expired request needs a deliberate new one.
            + "async function look() {\n"
            + "  if (!guest || !looks || !['pending', 'approved'].includes(state)) return;\n"
            + "  looks--;\n"
            + "  try {\n"
            + "    const page = new DOMParser().parseFromString(await get('/guest', 3000), 'text/html');\n"
            + "    app.dataset.proxy = page.getElementById('app').dataset.proxy;\n"
            + "    if (app.dataset.proxy === 'yes') looks = 0;\n"
            + "  } catch (_) {}\n"
            + "}\n"
            + "async function update() {\n"
            + "  if (document.hidden) return;\n"
            // A question from before the tab slept can still be open. Its end must not cost another wait.
            + "  if (busy) { again = true; return; }\n"
            + "  busy = true; again = false; clearTimeout(timer);\n"
            + "  try {\n"
            + "    const grant = await get('/status', misses ? 1500 : 2500);\n"
            // Both pages report web access. Connect must still see the distinct grant on the wire.
            + "    const next = grant === 'web' ? 'approved' : grant === 'approved' && app.dataset.apps === 'yes' && !guest ? 'full' : grant;\n"
            + "    if (!['pending', 'approved', 'full', 'blocked', 'expired', 'exhausted'].includes(next)) throw Error();\n"
            // The phone changed its language. An expired request stays until a person asks again.
            + "    if (tongue && tongue !== document.documentElement.lang && next !== 'expired') { location.reload(); return; }\n"
            + "    state = next;\n"
            + "    await count();\n"
            + "    await look();\n"
            + "    misses = 0;\n"
            + "  } catch (_) {\n"
            + "    if (++misses > 1) state = 'offline';\n"
            + "  }\n"
            + "  show();\n"
            + "  busy = false;\n"
            // The page goes on by itself when the phone is back. Until then it asks after 2, 4, 8 and then every 15 seconds.
            + "  if (!document.hidden) timer = setTimeout(update, again ? 0 : misses > 1 ? Math.min(15000, 1000 * 2 ** (misses - 1))\n"
            + "    : misses || (state === 'pending' && quick-- > 0) ? 350 : 2000);\n"
            + "}\n"
            + "retry.addEventListener('click', async () => {\n"
            + "  retry.disabled = true; await update();\n"
            + "  setTimeout(() => { retry.disabled = false; }, 500);\n"
            + "});\n"
            + "const resume = () => { looks = 3; update(); };\n"
            + "document.addEventListener('visibilitychange', () => { if (document.hidden) clearTimeout(timer); else resume(); });\n"
            + "addEventListener('pageshow', event => { if (event.persisted) resume(); });\n"
            + "if (!document.hidden) timer = setTimeout(update, 250);";

    private String t(String en, String ko) { return korean ? ko : en; }

    // Mono by design. Words carry the state, never a color or a symbol.
    private static final String STYLE = "*{box-sizing:border-box}[hidden]{display:none!important}"
            + ":root{color-scheme:light dark;--paper:#f4f4f4;--ink:#101010;--muted:#565656;--hero:#101010;"
            + "font-family:-apple-system,BlinkMacSystemFont,\"Segoe UI\",\"Apple SD Gothic Neo\",\"Malgun Gothic\",sans-serif;"
            + "color:var(--ink);background:var(--paper);word-break:keep-all;overflow-wrap:break-word;line-height:1.55;"
            + "-webkit-text-size-adjust:100%;-webkit-tap-highlight-color:transparent}"
            + "@media(prefers-color-scheme:dark){:root{--paper:#080808;--ink:#f5f5f5;--muted:#b9b9b9;--hero:#202020}}"
            + "body,h1,h2,p,ol,ul{margin:0}main{max-width:40rem;margin:auto;padding:1rem 1rem 2rem}"
            + ".brand,main>#setup,details{padding:0 1.25rem}.brand{font-size:1.375rem;font-weight:800;letter-spacing:-.05em;margin-bottom:.75rem}"
            + ".hero{border-radius:1.125rem;background:var(--hero);color:#fff;padding:1.25rem}"
            + "h1{font-size:clamp(1.5rem,7vw,1.875rem);line-height:1.25;letter-spacing:-.03em;text-wrap:balance}h2{font-size:1.0625rem}"
            + ".say{margin-top:.375rem}.say,.hero small{color:#c4c4c4}small,.small{font-size:.875rem;color:var(--muted)}small{display:block}"
            + ".id{margin-top:1rem}.id b{font-size:clamp(.9375rem,7vw,1.75rem);line-height:1.2}b[dir]{white-space:nowrap;font-variant-numeric:tabular-nums}"
            + "#setup,details{margin-top:1.25rem}#setup>*+*,details>*+*,h2+ol{margin-top:.75rem}#mine,details>div[data-os]+*,*+h2{margin-top:1.5rem}"
            + ".value{display:flex;flex-wrap:wrap;align-items:center;gap:0 .75rem}.value small{flex:0 0 100%}"
            + ".value b{flex:1 1 auto;font-size:clamp(1rem,6.4vw,1.5rem);line-height:1.3;-webkit-user-select:all;user-select:all}"
            + ".value .url{flex:1 1 9rem;min-width:0;font-size:clamp(.875rem,4.4vw,1rem);font-weight:600;white-space:normal}"
            + ".note{flex:0 0 100%;font-weight:650}.note:empty{display:none}"
            + "button,.go{display:inline-flex;align-items:center;justify-content:center;min-height:2.75rem;min-width:6rem;padding:.5rem 1rem;border:1px solid;border-radius:.75rem;"
            + "font:inherit;font-weight:650;text-align:center;text-decoration:none;cursor:pointer;background:none;color:inherit;touch-action:manipulation}"
            + ".go{margin-top:1rem;min-height:3rem;width:100%;border-color:#fff;background:#fff;color:#101010}"
            + "button:active,.go:active,button:disabled{opacity:.6}@media(hover:hover){button:hover,.go:hover{opacity:.86}summary:hover{text-decoration:underline}}"
            + "a{color:inherit;text-underline-offset:.2em}.alt,li a{display:inline-flex;align-items:center;min-height:2.75rem}.alt{margin-right:1.25rem}"
            + "summary{min-height:2.75rem;padding:.5rem 0;font-weight:650;cursor:pointer;display:list-item;align-content:center}"
            + "ol{padding-left:1.5rem}li+li{margin-top:.375rem}ul{list-style:none;padding:0}ul li{display:flex;flex-wrap:wrap;justify-content:space-between;gap:0 1rem;margin:0}"
            + "#mine:empty,#mine h2,#mine p>b:first-child{display:none}#counters{white-space:pre-line;font-variant-numeric:tabular-nums}"
            + ":focus-visible{outline:3px solid currentColor;outline-offset:2px}"
            + ".sr{position:absolute;width:1px;height:1px;overflow:hidden;clip-path:inset(50%);white-space:nowrap}"
            + "@media(max-width:17rem){main{padding:.5rem}.hero{padding:.875rem}.brand,main>#setup,details{padding:0 .875rem}.value b{flex:0 0 100%}}"
            + "@media(forced-colors:active){.hero,.go{border:1px solid CanvasText}}";

    private static String view(String name, String title, String say, String next) {
        return "<div data-show=\"" + name + "\"><h1>" + title + "</h1>"
                + (say.isEmpty() ? "" : "<p class=\"say\">" + say + "</p>") + next + "</div>";
    }

    private String site(String style) {
        return "<a class=\"" + style + "\" target=\"_blank\" rel=\"noopener noreferrer\" href=\""
                + (https ? "https" : "http") + "://example.com/\">" + t("Open example.com", "example.com 열기") + "</a>";
    }

    private String value(String id, String label, String value, String style) {
        return "<div class=\"value\"><small>" + label + "</small><b id=\"" + id + "\"" + style + " dir=\"ltr\">" + value
                + "</b><button type=\"button\" aria-label=\"" + label + " " + t("copy", "복사") + "\" data-copy=\"" + id
                + "\">" + t("Copy", "복사") + "</button><p class=\"note\"></p></div>";
    }

    private String pacField() {
        return value("pac", t("PAC address", "PAC 주소"), "http://<wbr>@host:<wbr>@port/<wbr>proxy.pac", " class=\"url\"");
    }

    /** Most sites need HTTPS. Say so before a person blames the browser. */
    private String secure(String phone) {
        return https ? "" : t("Turn on HTTPS in zRelay settings on " + phone + " and share again to open most sites.",
                "대부분의 사이트를 열려면 " + phone + "의 zRelay 설정에서 HTTPS를 켜고 다시 공유하세요.");
    }

    /** Everything around the parts of one page. The states here mean the same on both pages. */
    private String page(boolean guest, String phone, String views, String parts, String moreViews, String more) {
        String home = guest ? "/guest" : "/", ip = "<p class=\"id\"><small>IP</small><b dir=\"ltr\">@client</b></p>";
        return "<!doctype html><html lang=\"" + t("en", "ko") + "\"><head><meta charset=\"utf-8\">"
            + "<meta http-equiv=\"x-dns-prefetch-control\" content=\"off\">"
            + "<meta name=\"viewport\" content=\"width=device-width,initial-scale=1\"><title>@title</title>"
            + "<link rel=\"icon\" href=\"data:,\"><style>" + STYLE + "</style><noscript><style>[data-copy]{display:none}</style></noscript></head><body>"
            + "<main id=\"app\" data-page=\"" + (guest ? "guest" : "laptop") + "\" data-state=\"@state\" data-view=\"@view\" data-proxy=\"@seen\" data-apps=\""
            + (allApps ? "yes" : "no") + "\" data-off=\"" + t("Offline", "인터넷 연결 없음") + "\" data-local=\"" + t("Address", "허용 주소 없음")
            + "\" data-copied=\"" + t("Copied", "복사됨") + "\" data-manual=\"" + t("Select the value and copy it.", "값을 선택해서 복사하세요.")
            + "\"><p class=\"brand\">zRelay</p><p id=\"live\" class=\"sr\" role=\"status\"></p><section class=\"hero\">" + views
            + view(guest ? "wait" : "pending", t("Allow on " + phone, phone + "에서 승인하세요"),
                    t("Allow only if the IP matches.", "IP가 같을 때만 승인하세요."), ip)
            + view("trouble", t("Websites do not answer", "웹사이트가 응답하지 않음"),
                    t("If example.com fails too, check mobile data on " + phone + ".",
                      "example.com도 안 열리면 " + phone + "의 모바일 데이터를 확인하세요."), site("go"))
            + view("nonet", t("No internet on " + phone, phone + "에 인터넷 없음"),
                    t("Turn on its mobile data.", phone + "의 모바일 데이터를 켜세요."), site("go"))
            + view("blocked", t("Blocked", "차단됨"), t("Unblock this IP on " + phone + ".", phone + "에서 이 IP의 차단을 해제하세요."), ip)
            + view("expired", t("Request expired", "요청 만료됨"), "",
                    "<a class=\"go\" href=\"" + home + "\">" + t("Ask again", "다시 요청") + "</a>")
            + view("exhausted", t("Data limit used up", "데이터 한도를 다 씀"),
                    t("Raise the limit on " + phone + ".", phone + "에서 한도를 늘리세요."), "")
            + view("offline", guest ? t("Sharing phone not found", "공유하는 휴대폰을 찾지 못함") : t("Phone not found", "휴대폰을 찾지 못함"),
                    guest ? t("Check that sharing is on, this phone is on its Wi-Fi and both values match.",
                            "공유가 켜져 있는지, 그 Wi-Fi에 연결했는지, 아래 두 값이 맞는지 확인하세요.")
                        : t("Turn on sharing on your phone and join its Wi-Fi.", "휴대폰에서 공유를 켜고 그 Wi-Fi에 연결하세요."),
                    "<button class=\"go\" type=\"button\" id=\"retry\">" + t("Retry", "다시 시도") + "</button>")
            + "<noscript><a class=\"alt\" href=\"" + home + "\">" + t("Check again", "상태 다시 확인") + "</a>"
            + (guest ? "" : "<a class=\"alt\" href=\"/guest\">" + t("Page for a phone", "휴대폰용 페이지") + "</a>") + "</noscript></section>"
            + parts + "<details id=\"more\" data-show=\"" + moreViews + "\" open><summary>"
            + t("Other ways to connect", "다른 연결 방법") + "</summary>" + more + "</details>"
            + "<details id=\"record\" hidden><summary>" + t("Connection record", "연결 기록") + "</summary><p id=\"counters\"></p></details>"
            + "</main><script>" + SCRIPT + "</script></body></html>";
    }

    /** For a phone that joined by QR and has no zRelay app. */
    private String guest() {
        String phone = t("the sharing phone", "공유하는 휴대폰");
        String views = view("proxy", t("Set the proxy", "프록시를 설정하세요"), "", "")
            + view("left", t("Now set the proxy", "이제 프록시를 설정하세요"), secure(phone), "")
            + view("open", t("Allowed", "승인됨"), secure(phone), site("go"))
            + view("works", t("Web connected", "웹 연결됨"), secure(phone), "");
        String setup = "<section id=\"setup\" data-show=\"proxy left offline\">"
            + value("server", t("Server (host name)", "서버 (호스트 이름)"), "@host", "") + value("port", t("Port", "포트"), "@port", "")
            + "<div id=\"mine\" data-show=\"proxy left\"></div><p data-show=\"left\">" + site("alt") + "</p><p class=\"small\" data-show=\"proxy\">IP <b dir=\"ltr\">@client</b></p></section>";
        String more = "<div data-os=\"android\"><h2>Android</h2><ol><li>"
            + t("In Wi-Fi settings, tap the gear next to this Wi-Fi, then <b>Edit</b> or <b>Advanced options</b> if you see them.",
                "Wi-Fi 설정에서 이 Wi-Fi 옆 톱니를 누르고, <b>수정</b>이나 <b>고급 옵션</b>이 보이면 누르세요.") + "</li><li>"
            + t("Set <b>Proxy</b> to <b>Manual</b>, enter both values and tap <b>Save</b>.",
                "<b>프록시</b>를 <b>수동</b>으로 바꾸고 두 값을 넣은 뒤 <b>저장</b>하세요.")
            + "</li></ol></div><div data-os=\"iphone\"><h2>" + t("iPhone and iPad", "iPhone, iPad") + "</h2><ol><li>"
            + t("In Wi-Fi settings, tap <span role=\"img\" aria-label=\"Info\">ⓘ</span> next to this Wi-Fi, then <b>Configure Proxy</b> at the bottom.",
                "Wi-Fi 설정에서 이 Wi-Fi 옆 <span role=\"img\" aria-label=\"정보\">ⓘ</span>를 누르고 맨 아래 <b>프록시 구성</b>을 여세요.") + "</li><li>"
            + t("Choose <b>Manual</b>, enter both values and tap <b>Save</b>.", "<b>수동</b>을 고르고 두 값을 넣은 뒤 <b>저장</b>하세요.")
            + "</li></ol></div>" + pacField() + "<p>"
            + t("For one address, choose <b>Proxy Auto-Config</b> on Android or <b>Automatic</b> on iPhone.",
                "주소 하나로 설정하려면 Android는 <b>프록시 자동 구성</b>, iPhone은 <b>자동</b>을 고르세요.") + "</p>";
        return page(true, phone, views, setup, "proxy left", more);
    }

    private String downloads(ConnectDownloads downloads) {
        if (!downloads.available()) return "";
        StringBuilder list = new StringBuilder("<h2>" + t("Download zRelay Connect", "zRelay Connect 다운로드") + "</h2>");
        if (!allApps) list.append("<p>").append(t("First turn on <b>All apps on laptops</b> on your phone and share again.",
                "먼저 휴대폰에서 <b>노트북의 모든 앱</b>을 켜고 다시 공유하세요.")).append("</p>");
        list.append("<ul>");
        String pc = t("Intel or AMD", "Intel, AMD");
        // The first file of a system is the one its page offers.
        for (String[] file : new String[][]{{"macos", "arm64", "Mac (" + t("Apple silicon", "Apple 실리콘") + ")"}, {"macos", "amd64", "Mac (Intel)"},
                {"windows", "amd64", "Windows (" + pc + ")"}, {"windows", "arm64", "Windows (ARM)"},
                {"linux", "amd64", "Linux (" + pc + ")"}, {"linux", "arm64", "Linux (ARM)"}}) {
            ConnectDownloads.File zip = downloads.archive(file[0], file[1]);
            if (zip != null) list.append("<li data-os=\"").append(file[0]).append("\"><a download href=\"").append(zip.path()).append("\">").append(file[2])
                    .append("</a><a download href=\"").append(zip.path()).append(".sha256\" aria-label=\"").append(file[2]).append(" SHA-256\">SHA-256</a></li>");
        }
        return list.append("</ul><p>").append(t("Downloads are not encrypted, so compare the SHA-256 with <b>Verify Connect download</b> on your phone before you open the file.",
                "다운로드는 암호화되지 않으니 파일을 열기 전에 SHA-256을 휴대폰의 <b>Connect 다운로드 검증</b>과 대조하세요.")).append("</p><p>")
                .append(t("If this laptop blocks the app, leave its protection on and connect only the browser.",
                    "노트북이 앱을 차단하면 보안 설정을 그대로 두고 브라우저만 연결하세요.")).append("</p>").toString();
    }

    private String laptop(ConnectDownloads downloads) {
        boolean app = allApps && downloads.available();
        String phone = t("your phone", "휴대폰");
        String protocols = http && https ? t("HTTP and HTTPS", "HTTP와 HTTPS") : http ? "HTTP" : "HTTPS";
        String views = (app ? view("approved", t("Get zRelay Connect", "zRelay Connect를 받으세요"),
                    t("Extract the whole ZIP and open zRelay.", "ZIP의 압축을 모두 풀고 zRelay를 여세요."),
                    "<a class=\"go\" id=\"own\" download hidden data-mac=\""
                        + t("Extract the ZIP and open zRelay, which appears in the menu bar.", "압축을 풀고 zRelay를 열면 메뉴 막대에 나타납니다.")
                        + "\">" + t("Download for *", "* 다운로드") + "</a>")
                : view("approved", t("Set the proxy", "프록시를 설정하세요"), secure(phone), ""))
            + view("works", t("Only the browser is connected", "브라우저만 연결됨"), secure(phone), "")
            + view("full", t("All apps allowed", "모든 앱 승인됨"), "", "");
        String check = "<p data-show=\"approved works\">" + site("alt") + "</p><p>" + t("Restore the old setting when you finish.", "다 쓰면 원래 설정으로 되돌리세요.") + "</p>";
        String steps = "<p data-os=\"macos\"><b>macOS</b> "
            + t("In System Settings under Network, Wi-Fi, Details, Proxies, turn on <b>Automatic proxy configuration</b> and paste the address.",
                "시스템 설정의 네트워크, Wi-Fi, 세부사항, 프록시에서 <b>자동 프록시 구성</b>을 켜고 주소를 붙여넣으세요.")
            + "</p><p data-os=\"windows\"><b>Windows</b> "
            + t("In Settings under Network &amp; internet, Proxy, turn on <b>Use setup script</b> and paste the address.",
                "설정의 네트워크 및 인터넷, 프록시에서 <b>설정 스크립트 사용</b>을 켜고 주소를 붙여넣으세요.")
            + "</p><p data-os=\"linux\"><b>Linux (GNOME)</b> "
            + t("In Settings under Network, Network proxy, choose <b>Automatic</b> and paste the address.",
                "설정의 네트워크, 네트워크 프록시에서 <b>자동</b>을 고르고 주소를 붙여넣으세요.")
            + "</p><p>" + t("To set " + protocols + " by hand, use server <b dir=\"ltr\">@host</b> and port <b>@port</b>.",
                protocols + "에 직접 입력할 값은 서버 <b dir=\"ltr\">@host</b>, 포트 <b>@port</b>입니다.") + "</p>";
        if (app) return page(false, phone, views, "", "approved works trouble nonet full",
            downloads(downloads) + "<h2>" + t("Browser only", "브라우저만 연결") + "</h2>" + pacField() + steps + check);
        return page(false, phone, views, "<section id=\"setup\" data-show=\"approved works trouble nonet\">" + pacField() + "<div id=\"mine\"></div>" + check + "</section>",
            "approved works trouble nonet", steps + downloads(downloads));
    }
}
