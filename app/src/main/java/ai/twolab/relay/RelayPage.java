package ai.twolab.relay;

import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.util.Base64;
import java.util.Locale;

/**
 * The laptop page and the page for another phone.
 * All variable HTML values come from the bound IPv4 socket or a closed set of states.
 */
final class RelayPage {
    private final String template;
    private final String guestTemplate;
    private final String pac;
    private final String csp;

    final boolean korean;
    private final boolean https, allApps;
    private final String protocols;

    RelayPage(String host, int port, boolean http, boolean https) {
        this(host, port, http, https, false);
    }

    RelayPage(String host, int port, boolean http, boolean https, boolean korean) {
        this(host, port, http, https, korean, ConnectDownloads.NONE);
    }

    RelayPage(String host, int port, boolean http, boolean https, boolean korean, ConnectDownloads downloads) {
        this(host, port, http, https, korean, downloads, true);
    }

    RelayPage(String host, int port, boolean http, boolean https, boolean korean, ConnectDownloads downloads,
            boolean allApps) {
        this.korean = korean;
        this.https = https;
        this.allApps = allApps;
        protocols = http && https ? "HTTP · HTTPS" : http ? "HTTP" : "HTTPS";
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
        String view = full && allApps && state == LocalProxy.State.APPROVED ? "full" : name;
        return fill(template, LAPTOP_STEPS, client, name, view, false);
    }

    /** proxied reports how this request itself arrived. A browser sends the full URL only to its proxy. */
    String guestHtml(String client, LocalProxy.State state, boolean proxied) {
        String name = name(state);
        String view = state == LocalProxy.State.PENDING ? proxied ? "wait" : "proxy"
                : state == LocalProxy.State.APPROVED ? proxied ? "open" : "left" : name;
        return fill(guestTemplate, GUEST_STEPS, client, name, view, proxied);
    }

    private static String name(LocalProxy.State state) { return state.name().toLowerCase(Locale.ROOT); }

    private String fill(String page, String[] labels, String client, String state, String view, boolean proxied) {
        String mark = "data-show=\"" + view + "\" data-steps=\"";
        int at = page.indexOf(mark) + mark.length();
        String marks = page.substring(at, at + labels.length / 2);
        int head = page.indexOf("<h1>", at) + 4;
        String title = page.substring(head, page.indexOf("</h1>", head));
        return page.replace("@title", title).replace("@steps", steps(labels, marks, proxied))
                .replace("@view", view).replace("@state", state).replace("@seen", proxied ? "yes" : "no")
                .replace("@client", escape(client));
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
            + "const app = document.getElementById('app'), live = document.getElementById('live');\n"
            + "const counters = document.getElementById('counters'), steps = document.getElementById('steps');\n"
            + "const guest = app.dataset.page === 'guest', words = app.dataset.words.split('|');\n"
            // The user agent stays on this device. It sorts the instructions and picks the page for a phone.
            + "const ua = navigator.userAgent, mac = /Macintosh/.test(ua);\n"
            + "const os = /iPhone|iPad|iPod/.test(ua) || (mac && navigator.maxTouchPoints > 1) ? 'iphone'"
            + " : /Android/.test(ua) ? 'android' : /Windows NT/.test(ua) ? 'windows' : mac ? 'macos'"
            + " : /Linux/.test(ua) && !/CrOS/.test(ua) ? 'linux' : '';\n"
            // Connect does not run on a phone. Take it straight to its own steps.
            + "if (!guest && ['android', 'iphone'].includes(os)) location.replace('/guest');\n"
            + "for (const list of document.querySelectorAll('[data-pick]')) {\n"
            + "  const mine = os && list.querySelector('[data-os=' + os + ']');\n"
            + "  if (mine) list.prepend(mine);\n"
            + "  if (os) for (const item of list.querySelectorAll('details')) item.open = item === mine;\n"
            + "}\n"
            // Plain HTTP pages have no Clipboard API. Select the value and use the copy command.
            + "for (const button of document.querySelectorAll('[data-copy]')) button.addEventListener('click', async () => {\n"
            + "  const field = document.getElementById(button.dataset.copy), note = document.getElementById(button.dataset.note);\n"
            + "  const choice = getSelection();\n"
            + "  choice.selectAllChildren(field);\n"
            + "  let copied = false;\n"
            + "  try {\n"
            + "    if (navigator.clipboard && window.isSecureContext) {\n"
            + "      await navigator.clipboard.writeText(field.textContent); copied = true;\n"
            + "    } else copied = document.execCommand('copy');\n"
            + "  } catch (_) {}\n"
            + "  for (const other of document.querySelectorAll('[data-copy]')) other.textContent = app.dataset.idle;\n"
            + "  if (copied) { button.textContent = app.dataset.copied; choice.removeAllRanges(); }\n"
            + "  note.textContent = copied ? '' : app.dataset.manual;\n"
            + "  live.textContent = copied ? field.previousElementSibling.textContent + ' ' + app.dataset.copied : app.dataset.manual;\n"
            + "});\n"
            + "let state = app.dataset.view === 'full' ? 'full' : app.dataset.state;\n"
            + "let asked = 0, replies = 0, lost = 0, base = 0, cut = 0, cutBase = 0;\n"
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
            + "  if (app.dataset.view === next) return;\n"
            + "  app.dataset.view = next;\n"
            + "  const block = app.querySelector('[data-show=' + next + ']');\n"
            + "  const title = block.querySelector('h1').textContent;\n"
            + "  document.title = title + ' · zRelay';\n"
            + "  live.textContent = title + '. ' + block.querySelector('.say').textContent;\n"
            + "  [...steps.children].forEach((step, i) => {\n"
            + "    let mark = block.dataset.steps[i];\n"
            + "    if (mark === 'p') mark = app.dataset.proxy === 'yes' || asked ? 'd' : 'o';\n"
            + "    step.className = mark;\n"
            + "    step.lastElementChild.textContent = words['dnxo'.indexOf(mark)];\n"
            + "  });\n"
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
            + "  if (state !== 'approved') { asked = replies = lost = base = cut = cutBase = 0; return; }\n"
            + "  try {\n"
            + "    const text = await get('/diagnostics', 1800), lines = text.split('\\n');\n"
            + "    const numbers = (lines[0].match(/\\d+/g) || [0]).map(Number), answered = numbers[numbers.length - 1];\n"
            + "    asked = numbers[0];\n"
            + "    lost = cut = 0;\n"
            + "    for (const line of lines.slice(1)) {\n"
            + "      const n = Number((line.match(/\\d+$/) || [0])[0]);\n"
            + "      if (line.startsWith(app.dataset.off)) cut += n; else if (!line.startsWith(app.dataset.local)) lost += n;\n"
            + "    }\n"
            + "    if (answered !== replies) { replies = answered; base = lost; cutBase = cut; }\n"
            + "    if (counters.textContent !== text) counters.textContent = text;\n"
            + "  } catch (_) { counters.textContent = counters.dataset.error; }\n"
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
            + "const retry = document.getElementById('retry');\n"
            + "retry.addEventListener('click', async () => {\n"
            + "  retry.disabled = true; await update();\n"
            + "  setTimeout(() => { retry.disabled = false; }, 500);\n"
            + "});\n"
            + "const resume = () => { looks = 3; update(); };\n"
            + "document.addEventListener('visibilitychange', () => { if (document.hidden) clearTimeout(timer); else resume(); });\n"
            + "addEventListener('pageshow', event => { if (event.persisted) resume(); });\n"
            + "if (!document.hidden) timer = setTimeout(update, 250);";

    private String t(String en, String ko) { return korean ? ko : en; }

    // Mono by design. A shape and a word always carry the state, never a color.
    private static final String STYLE = "*,:before{box-sizing:border-box}"
            + ":root{color-scheme:light dark;--paper:#f4f4f4;--ink:#101010;--card:#fff;--soft:#ececec;--line:#dcdcdc;--muted:#565656;"
            + "--hero:#101010;--on:#fff;--dim:#c4c4c4;--rule:#4a4a4a;"
            + "font-family:-apple-system,BlinkMacSystemFont,\"Segoe UI\",\"Apple SD Gothic Neo\",\"Malgun Gothic\",sans-serif;"
            + "color:var(--ink);background:var(--paper);word-break:keep-all;overflow-wrap:break-word;line-height:1.55;"
            + "-webkit-text-size-adjust:100%;-webkit-tap-highlight-color:transparent}"
            + "@media(prefers-color-scheme:dark){:root{--paper:#080808;--ink:#f5f5f5;--card:#181818;--soft:#2b2b2b;--line:#3a3a3a;--muted:#b9b9b9;--hero:#202020;--rule:#5a5a5a}}"
            + "body,h1,h2,p,ol,ul{margin:0}main{max-width:35rem;margin:auto;padding:1rem 1rem 2rem}"
            + "header{display:flex;justify-content:space-between;align-items:baseline;flex-wrap:wrap;gap:0 .75rem;padding:0 .25rem .75rem}"
            + ".brand{font-size:1.375rem;font-weight:800;letter-spacing:-.05em}small,.small{font-size:.875rem;color:var(--muted)}"
            + ".hero{border-radius:1.125rem;background:var(--hero);color:var(--on);padding:1.125rem 1.25rem 1.375rem}"
            + "#steps{display:flex;list-style:none;padding:0 0 1rem;margin-bottom:1.125rem;border-bottom:1px solid var(--rule)}"
            + "#steps li{flex:1;min-width:0;text-align:center;font-size:.8125rem;color:var(--dim);position:relative}"
            + "#steps li:before{content:\"\";display:flex;align-items:center;justify-content:center;width:1.75rem;height:1.75rem;"
            + "margin:0 auto .25rem;border:2px solid var(--dim);border-radius:50%;font-weight:700;line-height:1;background:var(--hero);position:relative;z-index:1}"
            + "#steps li+li:after{content:\"\";position:absolute;top:.8125rem;right:50%;width:100%;border-top:2px solid var(--rule)}"
            + "#steps .d:before{content:\"\\2713\";background:var(--on);border-color:var(--on);color:#101010}"
            + "#steps .n,#steps .x{color:var(--on);font-weight:700}#steps .n:before{border:.5625rem solid var(--on)}"
            + "#steps .x:before{content:\"!\";border-color:var(--on);border-radius:.375rem}"
            + ".lamp{display:flex;align-items:center;gap:.5rem;font-size:.9375rem;font-weight:650;color:var(--on)}"
            + ".lamp svg{width:1.25rem;height:1.25rem;flex:none}"
            + "svg{fill:none;stroke:currentColor;stroke-width:2.2;stroke-linecap:round;stroke-linejoin:round}"
            + "h1{font-size:clamp(1.5rem,7vw,1.875rem);line-height:1.25;letter-spacing:-.03em;margin:.5rem 0 .375rem}h1,h2{text-wrap:balance}"
            + "h2{font-size:1.125rem;letter-spacing:-.02em}.hero p{color:var(--dim)}"
            + ".id{display:block;margin-top:.875rem;padding:.625rem .875rem;border-radius:.75rem;border:1px solid var(--rule)}"
            + ".id small{display:block;color:var(--dim)}.id b{font-size:clamp(.9375rem,7vw,1.75rem);line-height:1.2}"
            + ".card{margin-top:.75rem;border:1px solid var(--line);border-radius:1.125rem;padding:1.125rem 1.25rem;background:var(--card)}"
            + ".card p+p,ul+p,.card ol,.card ul,.card details p{margin-top:.5rem}details.card{padding:.375rem 1.25rem}"
            + ".value{display:flex;flex-wrap:wrap;align-items:center;gap:0 .75rem;padding:.375rem 0;border-bottom:1px solid var(--line)}"
            + ".value span{flex:0 0 100%;font-size:.875rem;color:var(--muted)}b[dir]{white-space:nowrap;font-variant-numeric:tabular-nums}"
            + ".value b{flex:1 1 auto;font-size:clamp(1rem,6.4vw,1.5rem);line-height:1.3;-webkit-user-select:all;user-select:all}"
            + ".value .url{flex:1 1 9rem;min-width:0;font-size:clamp(.875rem,4.4vw,1rem);font-weight:600;white-space:normal}"
            + ".note{font-weight:650;color:var(--ink)}.note:empty{display:none}"
            + "button,.go{display:inline-flex;align-items:center;justify-content:center;min-height:2.75rem;padding:.5rem 1.125rem;border:0;border-radius:.75rem;"
            + "font:inherit;font-weight:650;text-align:center;text-decoration:none;cursor:pointer;background:var(--ink);color:var(--card);touch-action:manipulation}"
            + ".hero .go{margin-top:1rem;min-height:3rem;width:100%;background:var(--on);color:#101010}.wide{width:100%;min-height:3rem;margin:.375rem 0}"
            + "button:active,.go:active,button:disabled{opacity:.6}@media(hover:hover){button:hover,.go:hover{opacity:.86}summary:hover{text-decoration:underline}}"
            + "a{color:inherit;text-underline-offset:.2em}.alt{display:inline-flex;align-items:center;min-height:2.75rem;font-size:.9375rem}"
            + "summary{min-height:2.75rem;padding:.5rem 0;font-weight:650;cursor:pointer;display:list-item;align-content:center}"
            + "details+details,.sep{border-top:1px solid var(--line)}details[open]{padding-bottom:.75rem}"
            + "ol,ul{padding-left:1.5rem}.card li{padding-left:.125rem}.card li+li{margin-top:.375rem}.card li svg{width:1.125rem;height:1.125rem;vertical-align:-.2em}"
            + "code{background:var(--soft);padding:.125rem .375rem;border-radius:.375rem;font-size:.9375em}"
            + "#counters{white-space:pre-line;font-weight:650;font-variant-numeric:tabular-nums}footer{padding:1rem .25rem 0}footer p+p{margin-top:.25rem}"
            + ":focus-visible{outline:3px solid currentColor;outline-offset:2px}"
            + ".sr{position:absolute;width:1px;height:1px;overflow:hidden;clip-path:inset(50%);white-space:nowrap}"
            + "@media(max-width:17rem){main{padding:.5rem}.hero,.card{padding:.875rem}.id{padding:.5rem}"
            + "#steps li{font-size:.6875rem}#steps li:before{width:1.25rem;height:1.25rem}#steps .n:before{border-width:.375rem}#steps li+li:after{top:.5625rem}}"
            + "[data-show]{display:none}"
            + "@media(forced-colors:active){.hero,.card,.id,button,.go{border:1px solid CanvasText}}";

    /** Show an element only in the listed views. Without these rules every card would stay visible. */
    private static String only(String selector, String... views) {
        StringBuilder rule = new StringBuilder("main:not(:is(");
        for (int i = 0; i < views.length; i++)
            rule.append(i == 0 ? "" : ",").append("[data-view=").append(views[i]).append(']');
        return rule.append(")) :is(").append(selector).append("){display:none}").toString();
    }

    private static String each(String... views) {
        StringBuilder rule = new StringBuilder();
        for (String view : views)
            rule.append(rule.length() == 0 ? "" : ",").append("[data-view=").append(view).append("] [data-show=").append(view).append(']');
        return rule.append("{display:block}").toString();
    }

    private static String icon(String shape) {
        String path = shape.equals("ok") ? "<path d=\"M4 12.5l5.5 5.5L20 7\"/>"
                : shape.equals("wait") ? "<circle cx=\"12\" cy=\"12\" r=\"9.5\"/><path d=\"M12 6.5V12l3.5 2\"/>"
                : shape.equals("gear") ? "<circle cx=\"12\" cy=\"12\" r=\"9\" stroke-width=\"4\" stroke-linecap=\"butt\" stroke-dasharray=\"3.6 3.47\"/>"
                    + "<circle cx=\"12\" cy=\"12\" r=\"5.6\" stroke-width=\"4\"/>"
                : shape.equals("do") ? "<path d=\"M4 12h15M13 6l6 6-6 6\"/>"
                : shape.equals("stop") ? "<circle cx=\"12\" cy=\"12\" r=\"9.5\"/><path d=\"M5.5 5.5l13 13\"/>"
                : "<path d=\"M12 3L22 20.5H2zM12 10v4.5M12 17.6v.1\"/>";
        return "<svg viewBox=\"0 0 24 24\" aria-hidden=\"true\">" + path + "</svg>";
    }

    // Steps use one letter each: done, now, problem, open, and p for a proxy the phone may not have seen.
    private static String view(String id, String steps, String icon, String hop, String title, String say, String next) {
        return "<div data-show=\"" + id + "\" data-steps=\"" + steps + "\"><div class=\"lamp\">" + icon(icon) + hop
                + "</div><h1>" + title + "</h1><p class=\"say\">" + say + "</p>" + next + "</div>";
    }

    private static final String[] GUEST_STEPS =
            {"Wi-Fi", "Wi-Fi", "Proxy", "프록시", "Allow", "승인", "Web", "웹"};
    private static final String[] LAPTOP_STEPS = {"Wi-Fi", "Wi-Fi", "Allow", "승인", "Internet", "인터넷"};

    private String word(char mark) {
        return mark == 'd' ? t("done", "완료") : mark == 'n' ? t("now", "지금 할 일")
                : mark == 'x' ? t("problem", "문제") : t("later", "아직");
    }

    private String steps(String[] labels, String marks, boolean proxied) {
        StringBuilder list = new StringBuilder();
        for (int i = 0; i < marks.length(); i++) {
            char mark = marks.charAt(i) == 'p' ? proxied ? 'd' : 'o' : marks.charAt(i);
            list.append("<li class=\"").append(mark).append("\">").append(labels[2 * i + (korean ? 1 : 0)])
                    .append(" <span class=\"sr\">").append(word(mark)).append("</span></li>");
        }
        return list.toString();
    }

    private String start(String page, String name, String style, String views) {
        return "<!doctype html><html lang=\"" + t("en", "ko") + "\"><head><meta charset=\"utf-8\">"
            + "<meta http-equiv=\"x-dns-prefetch-control\" content=\"off\">"
            + "<meta name=\"viewport\" content=\"width=device-width,initial-scale=1\"><title>@title · zRelay</title>"
            + "<link rel=\"icon\" href=\"data:,\"><style>" + STYLE + style + "</style><noscript><style>"
            + "[data-copy],.js,#record{display:none!important}#phone{display:block!important}</style></noscript></head><body>"
            + "<main id=\"app\" data-page=\"" + page + "\" data-state=\"@state\" data-view=\"@view\" data-proxy=\"@seen\" data-apps=\""
            + (allApps ? "yes" : "no") + "\" data-words=\"" + word('d') + "|" + word('n') + "|" + word('x') + "|" + word('o')
            + "\" data-off=\"" + t("Offline", "인터넷 연결 없음") + "\" data-local=\"" + t("Address", "허용 주소 없음")
            + "\" data-idle=\"" + t("Copy", "복사") + "\" data-copied=\"" + t("Copied ✓", "복사됨 ✓") + "\" data-manual=\""
            + t("Copying did not work. Touch and hold the value, or select it, then copy.",
                "복사하지 못했어요. 값을 길게 누르거나 선택해서 복사하세요.")
            + "\"><header><span class=\"brand\">zRelay</span><small>" + name + "</small></header>"
            + "<p id=\"live\" class=\"sr\" role=\"status\"></p>"
            + "<section class=\"hero\"><ol id=\"steps\" aria-label=\"" + t("Progress", "진행 상황") + "\">@steps</ol>"
            + views + "<noscript><a class=\"alt\" href=\"" + (page.equals("guest") ? "/guest" : "/") + "\">"
            + t("Check again", "상태 다시 확인") + "</a></noscript></section>";
    }

    private String end(String footer) {
        return "<footer class=\"small\">" + footer + "</footer></main><script>" + SCRIPT + "</script></body></html>";
    }

    private String identity(String label) {
        return "<span class=\"id\"><small>" + label + "</small><b dir=\"ltr\">@client</b></span>";
    }

    private String value(String id, String label, String value, String note, String style) {
        return "<div class=\"value\"><span>" + label + "</span><b id=\"" + id + "\"" + style + " dir=\"ltr\">" + value
                + "</b><button type=\"button\" aria-label=\"" + label + " " + t("copy", "복사") + "\" data-copy=\"" + id
                + "\" data-note=\"" + note + "\">" + t("Copy", "복사") + "</button></div>";
    }

    private String pacField() {
        return value("pac", t("PAC address", "PAC 주소"), "http://<wbr>@host:<wbr>@port/<wbr>proxy.pac", "pacNote", " class=\"url\"")
                + "<p class=\"note\" id=\"pacNote\"></p>";
    }

    /** Only the script can keep this promise. */
    private static String js(String text) { return "<span class=\"js\">" + text + "</span>"; }

    private String site(String style, String label) {
        return "<a class=\"" + style + "\" target=\"_blank\" rel=\"noopener noreferrer\" href=\""
                + (https ? "https" : "http") + "://example.com/\">" + label + "</a>";
    }

    private String retry(String id, String href, String label) {
        return id == null ? "<a class=\"go\" href=\"" + href + "\">" + label + "</a>"
                : "<button class=\"go\" type=\"button\" id=\"" + id + "\">" + label + "</button>";
    }

    /** Most sites need HTTPS. Say so before a person blames the browser. */
    private String limits(String phone, String phoneKo) {
        if (https) return "";
        return "<section class=\"card\" id=\"limits\"><div class=\"lamp\" style=\"color:inherit\">" + icon("warn")
                + t("HTTPS is off", "HTTPS가 꺼져 있어요") + "</div><p>"
                + t("Most sites will not open. Turn HTTPS on in zRelay settings on " + phone + ", then share again.",
                    "대부분의 사이트가 열리지 않아요. " + phoneKo + "의 zRelay 설정에서 HTTPS를 켜고 다시 공유하세요.")
                + "</p></section>";
    }

    private String record(String help) {
        return "<details id=\"record\" class=\"card\"><summary>" + t("Connection record", "연결 기록") + "</summary><p>"
                + t("Allowed here: ", "허용된 방식: ") + protocols + "</p><p id=\"counters\" data-error=\""
                + t("Reading the record again…", "기록을 다시 불러오고 있어요.") + "\">"
                + t("Checking requests…", "요청을 확인하고 있어요.") + "</p><p class=\"small\">" + help + "</p></details>";
    }

    /** For a phone that joined by QR and has no zRelay app. */
    private String guest() {
        String mine = t("This phone", "이 휴대폰");
        String style = each("proxy", "wait", "left", "open", "works", "trouble", "nonet", "blocked", "expired", "exhausted", "offline")
                + only("#setup", "proxy", "left", "offline") + only("#limits,#record", "open", "left", "works", "trouble", "nonet");
        String views = view("proxy", "dnoo", "do", t("Proxy · To do", "프록시 · 할 일"),
                    t("Set the proxy", "프록시를 설정하세요"),
                    t("The QR joins the Wi-Fi only. Set this once by hand, then come back here.",
                      "QR은 Wi-Fi 연결까지만 해 줍니다. 이 설정은 처음 한 번 직접 하고 이 화면으로 돌아오세요."), "")
            + view("wait", "ddno", "wait", t("Approval · Waiting", "승인 · 기다리는 중"),
                    t("Tap Allow on the sharing phone", "공유하는 휴대폰에서 승인을 누르세요"),
                    t("Check that zRelay shows the same number. ", "zRelay에 같은 번호가 보이는지 확인하세요. ")
                        + js(t("This page updates by itself.", "이 화면은 저절로 바뀝니다.")), identity(mine))
            + view("left", "dndo", "do", t("Allowed · Proxy not seen yet", "승인 완료 · 프록시는 아직 안 보여요"),
                    t("Now set the proxy", "이제 프록시를 설정하세요"),
                    t("Enter the two values below. Already done? Open a website to check.",
                      "아래 두 값을 넣으세요. 이미 넣었다면 웹사이트를 열어 확인하세요."),
                    site("alt", t("Open example.com ↗", "example.com 열기 ↗")))
            + view("open", "dddn", "ok", t("Allowed · Proxy on", "승인 완료 · 프록시 켜짐"),
                    t("Open a website", "웹사이트를 여세요"),
                    js(t("This page tells you when the first reply arrives.", "첫 응답이 오면 이 화면에 표시됩니다.")),
                    site("go", t("Open example.com", "example.com 열기")))
            + view("works", "dddd", "ok", t("Web · Connected", "웹 · 연결됨"),
                    t("The web works", "웹이 열려요"),
                    t("Use your browser as usual.", "평소처럼 브라우저를 쓰세요."), "")
            + view("trouble", "dddx", "warn", t("Website · No reply", "웹사이트 · 응답 없음"),
                    t("Websites do not answer", "웹사이트가 응답하지 않아요"),
                    t("Requests reach the sharing phone. If example.com fails too, check mobile data there.",
                      "요청은 공유하는 휴대폰까지 갔어요. example.com도 안 열리면 그 휴대폰의 모바일 데이터를 확인하세요."),
                    site("go", t("Retry with example.com", "example.com으로 다시 시도")))
            + view("nonet", "dddx", "warn", t("Mobile data · No internet", "모바일 데이터 · 인터넷 없음"),
                    t("The sharing phone has no internet", "공유하는 휴대폰에 인터넷이 없어요"),
                    t("Turn on mobile data on that phone, then retry.", "그 휴대폰의 모바일 데이터를 켜고 다시 시도하세요."),
                    site("go", t("Retry with example.com", "example.com으로 다시 시도")))
            + view("blocked", "dpxo", "stop", t("Approval · Blocked", "승인 · 차단됨"),
                    t("This phone is blocked", "이 휴대폰이 차단됐어요"),
                    t("On the sharing phone, tap Unblock for this number, then allow it.",
                      "공유하는 휴대폰에서 이 번호의 차단을 해제한 뒤 승인하세요."), identity(mine))
            + view("expired", "dpxo", "wait", t("Approval · Expired", "승인 · 요청 만료"),
                    t("The request expired", "승인 요청이 만료됐어요"),
                    t("Ask again, then tap Allow on the sharing phone.", "다시 요청한 뒤 공유하는 휴대폰에서 승인하세요."),
                    retry(null, "/guest", t("Ask again", "다시 요청")))
            + view("exhausted", "dpdx", "stop", t("Data limit · Reached", "데이터 한도 · 도달"),
                    t("The data limit is used up", "데이터 한도를 모두 썼어요"),
                    t("Raise the limit in zRelay on the sharing phone.", "공유하는 휴대폰의 zRelay에서 한도를 늘리세요."), "")
            + view("offline", "xooo", "warn", t("Wi-Fi · Disconnected", "Wi-Fi · 끊김"),
                    t("The sharing phone does not answer", "공유하는 휴대폰이 응답하지 않아요"),
                    t("Check that sharing is on and this phone is on the zRelay Wi-Fi. Just set the proxy? Compare both values below.",
                      "공유가 켜져 있는지, 이 휴대폰이 zRelay Wi-Fi에 있는지 확인하세요. 방금 프록시를 넣었다면 아래 두 값과 비교하세요."),
                    retry("retry", null, t("Retry", "다시 시도")));
        return start("guest", t("Connect this phone", "이 휴대폰 연결"), style, views)
            + "<section class=\"card\" id=\"setup\"><h2>" + t("Two values for this Wi-Fi", "이 Wi-Fi에 넣을 두 값") + "</h2>"
            + value("server", t("Server (host name)", "서버 (호스트 이름)"), "@host", "valueNote", "")
            + value("port", t("Port", "포트"), "@port", "valueNote", "")
            + "<p class=\"note\" id=\"valueNote\"></p><div data-pick>"
            + "<details open data-os=\"android\"><summary>Android</summary><ol><li>"
            + t("Open <b>Settings</b>, then the <b>Wi-Fi</b> list.", "<b>설정</b>에서 <b>Wi-Fi</b> 목록을 여세요.")
            + "</li><li>"
            + t("Tap the gear " + icon("gear") + " next to the connected Wi-Fi. Choose <b>Proxy → Manual</b>.",
                "연결된 Wi-Fi 옆 톱니 " + icon("gear") + "를 누르고 <b>프록시 → 수동</b>을 고르세요.")
            + "</li><li>"
            + t("Enter <b>Proxy hostname</b> and <b>Proxy port</b>. Tap <b>Save</b>.",
                "<b>프록시 호스트 이름</b>과 <b>프록시 포트</b>를 넣고 <b>저장</b>하세요.")
            + "</li></ol><p class=\"small\">"
            + t("No Proxy item? Open <b>Edit</b> or <b>Advanced options</b> first. Names differ a little between makers.",
                "프록시가 안 보이면 <b>수정</b>이나 <b>고급 옵션</b>을 먼저 여세요. 제조사마다 이름이 조금 달라요.")
            + "</p></details><details data-os=\"iphone\"><summary>iPhone · iPad</summary><ol><li>"
            + t("Open <b>Settings → Wi-Fi</b>. Tap ⓘ next to the connected Wi-Fi.",
                "<b>설정 → Wi-Fi</b>에서 연결된 Wi-Fi 옆 ⓘ를 누르세요.")
            + "</li><li>"
            + t("At the bottom, choose <b>Configure Proxy → Manual</b>.", "맨 아래 <b>프록시 구성 → 수동</b>을 고르세요.")
            + "</li><li>"
            + t("Enter <b>Server</b> and <b>Port</b>. Tap <b>Save</b>.", "<b>서버</b>와 <b>포트</b>를 넣고 <b>저장</b>하세요.")
            + "</li></ol></details></div><details><summary>"
            + t("Paste one address instead (PAC)", "주소 하나로 설정하기 (PAC)") + "</summary><p>"
            + t("Android: <b>Proxy Auto-Config</b>. iPhone: <b>Automatic</b>. This page sees it after your first website.",
                "Android는 <b>프록시 자동 구성</b>, iPhone은 <b>자동</b>을 고르세요. 첫 웹사이트를 연 뒤에 여기서 확인됩니다.")
            + "</p>" + pacField() + "</details><p class=\"small sep\" style=\"padding-top:.75rem\">"
            + t("Number of this phone on the sharing phone: <b dir=\"ltr\">@client</b>",
                "공유하는 휴대폰의 승인 목록에 보이는 번호: <b dir=\"ltr\">@client</b>")
            + "</p></section>" + limits("the sharing phone", "공유하는 휴대폰")
            + record(t("If Requests stays at 0, check the proxy. Reply counts connections that received data, even if the page did not finish loading.",
                "요청 수가 0이면 프록시를 확인하세요. 페이지가 다 열리지 않아도 데이터를 받으면 응답 수가 늘어요."))
            + end("<p>" + t("Only apps that use this proxy can browse. The setting applies to this Wi-Fi only. Turn it off when you finish.",
                "프록시를 따르는 앱에서만 웹을 쓸 수 있어요. 설정은 이 Wi-Fi에만 적용됩니다. 다 쓰면 끄세요.") + "</p>");
    }

    private String choice(ConnectDownloads.File zip, String label, String style) {
        return "<a class=\"" + style + "\" download href=\"" + zip.path() + "\">" + label + " · "
                + String.format(Locale.ROOT, "%.1f", zip.size / 1000000.0) + " MB</a>";
    }

    private String platform(ConnectDownloads downloads, String os, String title, String first, String firstName,
            String second, String secondName, String steps, String more) {
        ConnectDownloads.File main = downloads.archive(os, first), other = downloads.archive(os, second);
        if (main == null && other == null) return "";
        String mainLabel = t("Download", "다운로드") + " · " + (main == null ? secondName : firstName);
        return "<details open data-os=\"" + os + "\"><summary>" + title + "</summary>"
                + choice(main == null ? other : main, mainLabel, "go wide")
                + (main == null || other == null ? "" : choice(other, t("Get the " + secondName + " file", secondName + "용 받기"), "alt"))
                + "<ol>" + steps + "</ol><p class=\"small\">" + more + "</p></details>";
    }

    private static String sums(ConnectDownloads downloads) {
        StringBuilder list = new StringBuilder("<ul>");
        for (String os : new String[]{"macos", "windows", "linux"}) for (String cpu : new String[]{"arm64", "amd64"}) {
            ConnectDownloads.File zip = downloads.archive(os, cpu);
            if (zip != null) list.append("<li><a class=\"alt\" download href=\"").append(zip.path())
                    .append(".sha256\">SHA-256 · ").append(os).append('-').append(cpu).append("</a></li>");
        }
        return list.append("</ul>").toString();
    }

    private String connect(ConnectDownloads downloads) {
        if (!downloads.available()) return "";
        String pair = t("<li>Select <b>Connect</b>. The first time, enter the 12-character phone code.</li><li>Match the Connect code and laptop IP on the phone and tap <b>Allow once</b>.</li>",
                "<li><b>연결</b>을 누르세요. 처음이면 휴대폰 코드 12자리를 넣으세요.</li><li>휴대폰에서 Connect 코드와 노트북 IP가 같으면 <b>한 번 승인</b>을 누르세요.</li>");
        String body = "<div data-pick>"
            + platform(downloads, "macos", "macOS", "arm64", t("Apple silicon", "Apple 실리콘"), "amd64", "Intel Mac",
                "<li>" + t("Extract the ZIP and open <code>zRelay.app</code>. It appears in the menu bar.",
                    "압축을 풀고 <code>zRelay.app</code>을 여세요. 상단 메뉴 막대에 나타납니다.") + "</li><li>"
                + t("Select <b>Connect</b>.", "<b>연결</b>을 누르세요.") + "</li><li>"
                + t("Match the Mac code and IP on the phone and tap <b>Allow once</b>.",
                    "휴대폰에서 Mac 기기 코드와 IP가 같으면 <b>한 번 승인</b>을 누르세요.") + "</li>",
                t("The Mac asks for administrator access once and not again until you disconnect.",
                  "Mac이 관리자 권한을 한 번 묻습니다. 연결을 해제할 때까지 다시 묻지 않아요."))
            + platform(downloads, "windows", "Windows", "amd64", "Intel / AMD · x64", "arm64", "ARM64",
                "<li>" + t("Extract the whole ZIP and open <code>zRelay.exe</code>.",
                    "ZIP 전체의 압축을 풀고 <code>zRelay.exe</code>를 여세요.") + "</li>" + pair,
                t("Windows asks for administrator access. Keep the included Wintun file in the same folder.",
                  "Windows가 관리자 권한을 묻습니다. 함께 든 Wintun 파일은 같은 폴더에 두세요."))
            + platform(downloads, "linux", "Linux", "amd64", "Intel / AMD · x64", "arm64", "ARM64",
                "<li>" + t("Extract the ZIP and open <code>zrelay</code>.", "압축을 풀고 <code>zrelay</code>를 여세요.")
                + "</li>" + pair,
                t("Linux asks for administrator access. It needs GTK 3.24 and systemd-resolved.",
                  "Linux가 관리자 권한을 묻습니다. GTK 3.24와 systemd-resolved가 필요합니다."))
            + "</div><details><summary>" + t("Check the file before you open it", "열기 전에 파일 확인하기") + "</summary><p>"
            + t("The download over this Wi-Fi is not encrypted. Compare the ZIP’s SHA-256 with <b>Verify Connect download</b> on the phone. If the laptop blocks the app, keep its protection on and use the browser setup below.",
                "이 Wi-Fi로 받는 파일은 암호화되지 않아요. ZIP의 SHA-256을 휴대폰의 <b>Connect 다운로드 검증</b>과 대조하세요. 노트북이 앱을 차단하면 보안 설정은 그대로 두고 아래 브라우저 설정을 쓰세요.")
            + "</p>" + sums(downloads) + "</details>";
        if (allApps) return "<section class=\"card\" id=\"connect\"><h2>" + t("Download zRelay Connect", "zRelay Connect 다운로드")
            + "</h2><p class=\"small\">" + t("Straight from the phone. No internet needed.", "휴대폰에서 바로 받아요. 인터넷이 없어도 됩니다.")
            + "</p>" + body + "</section>";
        return "<details class=\"card\" id=\"connect\"><summary>" + t("Download zRelay Connect", "zRelay Connect 다운로드")
            + "</summary><p>" + t("<b>All apps</b> is off on the phone. Turn it on there and share again to use every app through Connect. With <b>Auto proxy discovery</b> on, terminal Connect opens a separate browser only.",
                "휴대폰에서 <b>모든 앱</b>이 꺼져 있어요. Connect로 모든 앱을 쓰려면 휴대폰에서 켜고 다시 공유하세요. <b>프록시 자동 검색</b>을 켜 두면 터미널 Connect가 별도 브라우저만 엽니다.")
            + "</p>" + body + "</details>";
    }

    private String laptop(ConnectDownloads downloads) {
        boolean app = allApps && downloads.available();
        String mine = t("This laptop", "이 노트북");
        String style = "main{max-width:42rem}"
                + each("pending", "approved", "works", "trouble", "nonet", "full", "blocked", "expired", "exhausted", "offline")
                + only("#connect,#proxy,#record,#limits", "approved", "works", "trouble", "nonet")
                + "#phone{display:none}";
        String views = view("pending", "dno", "wait", t("Approval · Waiting", "승인 · 기다리는 중"),
                    t("Tap Allow on your phone", "휴대폰에서 승인을 누르세요"),
                    t("Check that zRelay shows the same number. ", "zRelay에 같은 번호가 보이는지 확인하세요. ")
                        + js(t("The next step opens here by itself.", "승인하면 다음 단계가 저절로 열립니다.")), identity(mine))
            + view("approved", "ddn", "do", t("Allowed · Internet not set up yet", "승인 완료 · 인터넷 설정 전"),
                    app ? t("Get zRelay Connect", "zRelay Connect를 받아 여세요") : t("Set up your browser", "브라우저를 설정하세요"),
                    app ? t("It lets every app on this laptop use the phone’s internet.",
                            "이 노트북의 모든 앱이 휴대폰 인터넷을 쓰게 해 줍니다.")
                        : allApps ? t("This phone has no Connect files. The web works through a proxy.",
                            "이 휴대폰에는 Connect 파일이 없어요. 웹은 프록시로 쓸 수 있습니다.")
                        : t("All apps is off on the phone, so only the web is shared.",
                            "휴대폰에서 모든 앱이 꺼져 있어 웹만 공유됩니다."), "")
            + view("works", "ddd", "ok", t("Web · Connected", "웹 · 연결됨"), t("The web works", "웹이 열려요"),
                    app ? t("Only apps that use the proxy are online. Connect covers all apps.",
                            "프록시를 따르는 앱만 인터넷을 씁니다. 모든 앱은 Connect로 쓰세요.")
                        : t("Only apps that use the proxy are online.", "프록시를 따르는 앱만 인터넷을 씁니다."), "")
            + view("trouble", "ddx", "warn", t("Website · No reply", "웹사이트 · 응답 없음"),
                    t("Websites do not answer", "웹사이트가 응답하지 않아요"),
                    t("Requests reach the phone. If example.com fails too, check its mobile data.",
                      "요청은 휴대폰까지 갔어요. example.com도 안 열리면 휴대폰의 모바일 데이터를 확인하세요."),
                    site("go", t("Retry with example.com", "example.com으로 다시 시도")))
            + view("nonet", "ddx", "warn", t("Mobile data · No internet", "모바일 데이터 · 인터넷 없음"),
                    t("The phone has no internet", "휴대폰에 인터넷이 없어요"),
                    t("Turn on its mobile data, then retry.", "휴대폰의 모바일 데이터를 켜고 다시 시도하세요."),
                    site("go", t("Retry with example.com", "example.com으로 다시 시도")))
            + view("full", "ddd", "ok", t("All apps · Allowed", "모든 앱 · 승인됨"),
                    t("All apps are allowed", "모든 앱이 승인됐어요"),
                    t("Keep Connect running. It shows the connection. Nothing else to do here.",
                      "Connect를 켜 두세요. 연결 상태도 거기에 나옵니다. 여기서 더 할 일은 없어요."), "")
            + view("blocked", "dxo", "stop", t("Approval · Blocked", "승인 · 차단됨"),
                    t("This laptop is blocked", "이 노트북이 차단됐어요"),
                    t("On the phone, tap Unblock for this number, then allow it.",
                      "휴대폰에서 이 번호의 차단을 해제한 뒤 승인하세요."), identity(mine))
            + view("expired", "dxo", "wait", t("Approval · Expired", "승인 · 요청 만료"),
                    t("The request expired", "승인 요청이 만료됐어요"),
                    t("Ask again, then tap Allow on the phone.", "다시 요청한 뒤 휴대폰에서 승인하세요."),
                    retry(null, "/", t("Ask again", "다시 요청")))
            + view("exhausted", "ddx", "stop", t("Data limit · Reached", "데이터 한도 · 도달"),
                    t("The data limit is used up", "데이터 한도를 모두 썼어요"),
                    t("Raise the limit in zRelay on the phone.", "휴대폰의 zRelay에서 한도를 늘리세요."), "")
            + view("offline", "xoo", "warn", t("Wi-Fi · Disconnected", "Wi-Fi · 끊김"),
                    t("The phone does not answer", "휴대폰이 응답하지 않아요"),
                    t("Join the zRelay Wi-Fi again. If the phone shows a new address, open that one.",
                      "zRelay Wi-Fi에 다시 연결하세요. 휴대폰에 새 주소가 보이면 그 주소를 여세요."),
                    retry("retry", null, t("Retry", "다시 시도")));
        return start("laptop", t("Connect this laptop", "이 노트북 연결"), style, views)
            + "<section class=\"card\" id=\"phone\"><h2>" + t("Is this a phone?", "휴대폰에서 열었나요?") + "</h2><a class=\"alt\" href=\"/guest\">"
            + t("Connect this phone", "이 휴대폰 연결하기") + "</a></section>"
            + (app ? connect(downloads) : "") + limits("the phone", "휴대폰")
            + "<details class=\"card\" id=\"proxy\"" + (app ? "" : " open") + "><summary>"
            + (app ? t("Browser only, without Connect", "Connect 없이 브라우저만 쓰기") : t("Browser proxy", "브라우저 프록시")) + "</summary><p>"
            + t("Note your current proxy settings, then paste this address.", "지금 프록시 설정을 적어 둔 뒤 이 주소를 붙여넣으세요.")
            + "</p>" + pacField() + "<ul data-pick><li data-os=\"macos\"><b>macOS</b> "
            + t("System Settings → Network → Wi-Fi → Details → Proxies → <b>Automatic proxy configuration</b>",
                "시스템 설정 → 네트워크 → Wi-Fi → 세부사항 → 프록시 → <b>자동 프록시 구성</b>")
            + "</li><li data-os=\"windows\"><b>Windows</b> "
            + t("Settings → Network &amp; internet → Proxy → <b>Use setup script</b>",
                "설정 → 네트워크 및 인터넷 → 프록시 → <b>설정 스크립트 사용</b>")
            + "</li><li data-os=\"linux\"><b>Linux (GNOME)</b> "
            + t("Settings → Network → Network proxy → <b>Automatic</b>", "설정 → 네트워크 → 네트워크 프록시 → <b>자동</b>")
            + "</li></ul><p>" + t("By hand: <b>@protocols</b> proxy, server <b dir=\"ltr\">@host</b>, port <b>@port</b>.",
                "직접 입력: <b>@protocols</b> 프록시, 서버 <b dir=\"ltr\">@host</b>, 포트 <b>@port</b>").replace("@protocols", protocols)
            + "</p>" + site("alt", t("Then open example.com ↗", "설정했으면 example.com 열기 ↗")) + "<p class=\"small\">"
            + t("Put your old settings back when you finish.", "다 쓰면 원래 설정으로 되돌리세요.") + "</p></details>"
            + (app ? "" : connect(downloads))
            + record(t("If Requests stays at 0 after you open a site, check this browser’s proxy. DNS and address errors are about the site’s name or a restricted destination. TCP failures mean the phone could not connect. No reply means nothing came back after connecting. All apps needs its own approval in Connect.",
                "사이트를 열어도 요청 수가 0이면 브라우저의 프록시를 확인하세요. DNS와 주소 오류는 사이트 이름이나 제한된 목적지 문제입니다. TCP 실패는 휴대폰이 연결하지 못한 것이고, 무응답은 연결 뒤에 받은 데이터가 없는 것입니다. 모든 앱은 Connect에서 별도 승인이 필요합니다."))
            + end("<p>" + t("Your carrier’s sharing limit may apply.", "이동통신사의 공유 한도가 적용될 수 있어요.") + "</p>");
    }
}
