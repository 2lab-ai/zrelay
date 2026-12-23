package ai.twolab.relay;

import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.util.Arrays;
import java.util.Base64;
import java.util.HashSet;
import java.util.Locale;
import java.util.Set;
import java.util.TreeSet;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

/** Exercise both pages with the packaged downloads and with missing assets. */
public final class PlayPortalTest {
    private static final String IP = "192.168.49.102";
    private static final int MAX_BYTES = 24_000;
    private static final Set<String> GUEST_VIEWS = set("proxy", "wait", "left", "open", "works", "trouble", "nonet",
            "blocked", "expired", "exhausted", "offline");
    private static final Set<String> LAPTOP_VIEWS = set("pending", "approved", "works", "trouble", "nonet", "full",
            "blocked", "expired", "exhausted", "offline");

    private static Set<String> set(String... values) { return new TreeSet<>(Arrays.asList(values)); }

    private static Set<String> all(String regex, String text) {
        Set<String> found = new TreeSet<>();
        for (Matcher m = Pattern.compile(regex).matcher(text); m.find();) found.add(m.group(1));
        return found;
    }

    private static int count(String part, String text) { return text.split(Pattern.quote(part), -1).length - 1; }

    /** The page may talk to this phone only, with one inline script that the policy header names. */
    private static void checkScript(RelayPage page, String html) throws Exception {
        String js = html.substring(html.indexOf("<script>") + 8, html.indexOf("</script>"));
        byte[] digest = MessageDigest.getInstance("SHA-256").digest(js.getBytes(StandardCharsets.UTF_8));
        assert page.csp().contains("'sha256-" + Base64.getEncoder().encodeToString(digest) + "'");
        assert page.csp().startsWith("default-src 'none'; connect-src 'self'; script-src 'sha256-");
        assert page.csp().contains("frame-ancestors 'none'") && page.csp().contains("form-action 'none'");
        assert count("<script", html) == 1 && !html.contains(" src=") && !html.contains("url(") && !html.contains("@import");
        assert all("(<link [^>]*>)", html).equals(set("<link rel=\"icon\" href=\"data:,\">"));
        assert count("fetch(", js) == 1 && js.contains("mode:'same-origin'") && js.contains("credentials:'omit'");
        assert all("await get\\('([^']*)'", js).equals(set("/status", "/diagnostics", "/guest"));
        assert !js.contains("http:") && !js.contains("https:") && !js.contains("sendBeacon") && !js.contains("XMLHttpRequest");
        // The device name sorts the instructions and picks the page for a phone. It never leaves the page.
        assert count("navigator.userAgent", js) == 1 && count("navigator.maxTouchPoints", js) == 1;
        assert js.contains("grant === 'web' ? 'approved' : grant");
        assert all("location\\.[a-z]+\\('([^']*)'", js).equals(set("/guest")) && count("location", js) == 2;
        // The page loads again when the phone changes its language. An expired request never renews itself that way.
        assert js.contains("tongue !== document.documentElement.lang && next !== 'expired') { location.reload(); return; }");
        assert js.contains("if (document.hidden) clearTimeout(timer)");
        // A phone that does not answer is asked again after 2, 4, 8 and then every 15 seconds. Any answer starts over.
        assert js.contains("misses > 1 ? Math.min(15000, 1000 * 2 ** (misses - 1))") && js.contains("misses = 0;");
        // Retry and a return to the tab ask at once, also when the last question is still open.
        assert js.contains("if (busy) { again = true; return; }") && js.contains("again ? 0 :");
        for (String link : all("href=\"([^\"]*)\"", html))
            assert link.startsWith("/") || link.equals("data:,") || link.matches("https?://example\\.com/") : link;
    }

    /** Each view has one headline, one sentence of help and at most one primary action. */
    private static void checkViews(String html, Set<String> views, int steps) {
        assert all("<div data-show=\"([a-z]+)\"", html).equals(views) : all("<div data-show=\"([a-z]+)\"", html);
        String hero = html.substring(html.indexOf("<section class=\"hero\">"), html.indexOf("</section>"));
        for (String block : hero.split("<div data-show=")) {
            if (!block.startsWith("\"")) continue;
            assert count("<h1>", block) == 1 && count("class=\"say\"", block) == 1 && count("<svg", block) == 1 : block;
            assert count("class=\"go\"", block) <= 1 : block;
            assert block.matches("(?s)\"[a-z]+\" data-steps=\"[dnxop]{" + steps + "}\".*") : block;
        }
        for (String view : views) assert html.contains("[data-view=" + view + "] [data-show=" + view + "]") : view;
        assert count("role=\"status\"", html) == 1 && count("<main ", html) == 1;
    }

    private static void checkWords(String html, boolean ko) {
        assert html.getBytes(StandardCharsets.UTF_8).length < MAX_BYTES : html.getBytes(StandardCharsets.UTF_8).length;
        if (ko) assert !html.contains("휴대전화") && !html.contains("게스트") && !html.contains("중계");
        else assert !Pattern.compile("\\p{IsHangul}").matcher(html).find();
        assert !html.contains("@") || !Pattern.compile("@(host|port|client|state|view|seen|steps|title|protocols)").matcher(html).find();
        // Without JavaScript nothing on the page may promise to change or to copy.
        assert html.contains("<noscript><style>[data-copy],.js,#record{display:none!important}");
        assert html.contains("<noscript><a class=\"alt\"");
    }

    /** The page tells the phone's missing internet from a private address by the names in the counters. */
    private static void checkCounters(String html, boolean ko) {
        LocalProxy.Progress counts = new LocalProxy.Progress();
        counts.request();
        for (LocalProxy.Problem step : LocalProxy.Problem.values()) counts.fail(step);
        String[] lines = counts.describe(ko).split("\n");
        assert lines.length == 1 + LocalProxy.Problem.values().length;
        for (String[] pair : new String[][]{{"off", "OFFLINE"}, {"local", "ADDRESS"}}) {
            String name = all("data-" + pair[0] + "=\"([^\"]*)\"", html).iterator().next();
            Set<String> matching = new HashSet<>();
            for (int i = 1; i < lines.length; i++) if (lines[i].startsWith(name)) matching.add(LocalProxy.Problem.values()[i - 1].name());
            assert matching.equals(new HashSet<>(Arrays.asList(pair[1]))) : name + matching;
        }
    }

    public static void main(String[] args) throws Exception {
        int n = 0, largest = 0;
        for (ConnectDownloads downloads : new ConnectDownloads[]{ConnectDownloadsTest.fullCatalog(), ConnectDownloads.NONE})
        for (boolean ko : new boolean[]{false, true}) for (int mode = 1; mode < 4; mode++) for (boolean allApps : new boolean[]{false, true}) {
            boolean http = (mode & 1) != 0, https = (mode & 2) != 0;
            RelayPage web = new RelayPage("192.168.49.1", 8787, http, https, ko, downloads, allApps);
            assert web.pac().contains("PROXY 192.168.49.1:8787");
            for (LocalProxy.State state : LocalProxy.State.values()) for (boolean flag : new boolean[]{false, true}) {
                String name = state.name().toLowerCase(Locale.ROOT);
                boolean pending = state == LocalProxy.State.PENDING, approved = state == LocalProxy.State.APPROVED;

                String html = web.html(IP, state, flag);
                assert html.contains("data-state=\"" + name + "\"");
                assert html.contains("data-view=\"" + (approved && flag && allApps ? "full" : name) + "\"");
                assert html.replace("<wbr>", "").contains("http://192.168.49.1:8787/proxy.pac");
                assert html.contains("/connect/") == downloads.available();
                assert html.contains("id=\"connect\"") == downloads.available();
                assert html.contains("id=\"phone\"") && html.contains("href=\"/guest\"");
                assert html.contains("<details class=\"card\" id=\"proxy\"" + (allApps && downloads.available() ? ">" : " open>"));
                assert html.contains(ko ? "모든 앱은 Connect에서 별도 승인이 필요" : "All apps needs its own approval in Connect");
                assert html.contains(ko ? "이동통신사의 공유 한도" : "carrier’s sharing limit");
                checkViews(html, LAPTOP_VIEWS, 3);

                String guest = web.guestHtml(IP, state, flag);
                assert guest.contains("data-state=\"" + name + "\"") && guest.contains("data-proxy=\"" + (flag ? "yes" : "no") + "\"");
                assert guest.contains("data-view=\"" + (pending ? flag ? "wait" : "proxy" : approved ? flag ? "open" : "left" : name) + "\"");
                assert guest.contains("<b id=\"server\" dir=\"ltr\">192.168.49.1</b>") && guest.contains("data-copy=\"server\" data-note=\"valueNote\"");
                assert guest.contains("<b id=\"port\" dir=\"ltr\">8787</b>") && guest.contains("data-copy=\"port\" data-note=\"valueNote\"");
                assert guest.replace("<wbr>", "").contains("http://192.168.49.1:8787/proxy.pac");
                assert guest.contains(ko ? "QR은 Wi-\u2060Fi 연결까지만" : "The QR joins the Wi-\u2060Fi only");
                assert guest.contains(ko ? "프록시 → 수동" : "Proxy → Manual") && guest.contains(ko ? "프록시 구성 → 수동" : "Configure Proxy → Manual");
                assert guest.contains(ko ? "프록시를 따르는 앱" : "Only apps that use this proxy");
                assert guest.contains(ko ? "응답 수" : "Reply counts");
                assert !guest.contains("/connect/") && !guest.contains("zRelay Connect") && !guest.contains("노트북") && !guest.contains("laptop");
                checkViews(guest, GUEST_VIEWS, 4);

                String protocols = http && https ? "HTTP · HTTPS" : http ? "HTTP" : "HTTPS";
                for (String page : new String[]{html, guest}) {
                    checkScript(web, page);
                    checkWords(page, ko);
                    checkCounters(page, ko);
                    assert page.contains(IP + "</b>") && page.contains("id=\"counters\"") && !page.contains("github.com");
                    assert page.contains((ko ? "허용된 방식: " : "Allowed here: ") + protocols + "</p>");
                    assert page.contains("href=\"" + (https ? "https" : "http") + "://example.com/\"");
                    assert page.contains("id=\"limits\"") != https;
                    largest = Math.max(largest, page.getBytes(StandardCharsets.UTF_8).length);
                }
                n++;
            }
        }
        System.out.println("PlayPortal PASS: other phone and laptop pages across " + n
                + " asset, language, state, proxy and protocol combinations, largest page " + largest + " bytes");
    }
}
