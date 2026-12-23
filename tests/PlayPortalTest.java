package ai.twolab.relay;

import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Base64;
import java.util.HashSet;
import java.util.List;
import java.util.Locale;
import java.util.Set;
import java.util.TreeSet;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

/** Exercise both pages with the packaged downloads and with missing assets. */
public final class PlayPortalTest {
    private static final String IP = "192.168.49.102";
    private static final int MAX_BYTES = 16_000;
    private static final Set<String> GUEST_VIEWS = set("proxy", "wait", "left", "open", "works", "trouble", "nonet",
            "blocked", "expired", "exhausted", "offline");
    private static final Set<String> LAPTOP_VIEWS = set("pending", "approved", "works", "trouble", "nonet", "full",
            "blocked", "expired", "exhausted", "offline");
    private static final Pattern PIECE = Pattern.compile("<(/?)([a-z0-9]+)([^>]*)>|([^<]+)");
    private static final Set<String> VOID = set("br", "wbr", "meta", "link"), INLINE = set("a", "b", "code", "span", "wbr");

    private static final Pattern JOINED = Pattern.compile("\\S [·|/→–—] \\S");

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

    /** What a person sees in one view, block by block. Disclosures count as open. */
    private static final class Seen {
        final List<String> texts = new ArrayList<>();
        int titles, sentences, filled;

        Seen(String html, String view) {
            StringBuilder text = new StringBuilder();
            List<Boolean> shown = new ArrayList<>();
            for (Matcher m = PIECE.matcher(html.substring(html.indexOf("<main "), html.indexOf("<script>"))); m.find();) {
                boolean parent = shown.isEmpty() || shown.get(shown.size() - 1);
                if (m.group(4) != null) {
                    if (parent) text.append(m.group(4));
                    continue;
                }
                String tag = m.group(2), rest = m.group(3);
                if (!INLINE.contains(tag)) flush(text);
                if (VOID.contains(tag)) continue;
                if (!m.group(1).isEmpty()) {
                    shown.remove(shown.size() - 1);
                    continue;
                }
                Matcher views = Pattern.compile("data-show=\"([a-z ]+)\"").matcher(rest);
                // The script may reveal the one download of this laptop, so it counts as a filled button here.
                boolean here = parent && !tag.equals("noscript") && !(rest.contains(" hidden") && rest.contains("id=\"record\""))
                        && (!views.find() || Arrays.asList(views.group(1).split(" ")).contains(view));
                shown.add(here);
                if (!here) continue;
                if (tag.equals("h1")) titles++;
                if (rest.contains("class=\"say\"")) sentences++;
                if (rest.contains("class=\"go\"")) filled++;
            }
            assert shown.isEmpty() : "unclosed element";
            flush(text);
        }

        private void flush(StringBuilder text) {
            if (text.toString().trim().length() > 0) texts.add(text.toString().trim());
            text.setLength(0);
        }
    }

    /** One headline, at most one sentence and one filled button, each fact once and no words joined with a separator. */
    private static void checkViews(String html, Set<String> views, Set<String> silent, Set<String> compare) {
        Set<String> found = new TreeSet<>();
        for (String list : all("data-show=\"([a-z ]+)\"", html)) found.addAll(Arrays.asList(list.split(" ")));
        assert found.equals(views) : found;
        for (String view : views) {
            Seen seen = new Seen(html, view);
            assert seen.titles == 1 && seen.filled <= 1 : view + seen.texts;
            assert seen.sentences == (silent.contains(view) ? 0 : 1) : view + " sentences " + seen.sentences;
            Set<String> once = new HashSet<>();
            int ip = 0;
            for (String text : seen.texts) {
                assert !JOINED.matcher(text).find() : view + ": " + text;
                assert once.add(text) || text.matches("Copy|복사|SHA-\u2060256") : view + " says twice: " + text;
                if (text.contains(IP)) ip++;
            }
            assert ip == (compare.contains(view) ? 1 : 0) : view + " shows the IP " + ip + " times";
        }
        // The phone marks what the current view hides, so the page is right without JavaScript.
        String view = all("data-view=\"([a-z]+)\"", html).iterator().next();
        for (Matcher m = Pattern.compile("data-show=\"([a-z ]+)\"( hidden)?").matcher(html); m.find();)
            assert (m.group(2) == null) == Arrays.asList(m.group(1).split(" ")).contains(view) : view + m.group();
        assert html.contains("[hidden]{display:none!important}");
        for (String text : all("(?:aria-label|data-(?:copied|manual|mac))=\"([^\"]*)\"", html)) assert !JOINED.matcher(text).find() : text;
        // Nothing is said by a drawing or a symbol alone.
        assert !html.contains("<svg") && !Pattern.compile("[↗✓✔→⚠]").matcher(html).find();
        assert count("ⓘ", html) == count("role=\"img\"", html);
        assert count("role=\"status\"", html) == 1 && count("<main ", html) == 1;
    }

    private static void checkWords(String html, boolean ko) {
        assert html.getBytes(StandardCharsets.UTF_8).length < MAX_BYTES : html.getBytes(StandardCharsets.UTF_8).length;
        if (ko) assert !html.contains("휴대전화") && !html.contains("게스트") && !html.contains("중계");
        else assert !Pattern.compile("\\p{IsHangul}").matcher(html).find();
        assert !html.contains("@") || !Pattern.compile("@(host|port|client|state|view|seen|title)").matcher(html).find();
        // Without JavaScript nothing can copy. Every part stays open and one link asks again.
        assert html.contains("<noscript><style>[data-copy]{display:none}") && html.contains("<noscript><a class=\"alt\"");
        assert html.contains("<details id=\"more\"") && html.contains(" open><summary>");
        // Whoever cannot open a site needs the other ways most. All ports can be allowed before the download.
        assert html.contains("<details id=\"more\" data-show=\"proxy left\"") || html.contains("<details id=\"more\" data-show=\"approved works trouble nonet" + (html.contains("id=\"own\"") ? " full\"" : "\""));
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
                boolean app = allApps && downloads.available();
                assert html.contains("/connect/") == downloads.available();
                assert html.contains("class=\"go\" id=\"own\" download hidden") == app;
                assert html.contains("href=\"/guest\"");
                assert html.contains((ko ? "서버 " : "server ") + "<b dir=\"ltr\">192.168.49.1</b>") && html.contains("<b>8787</b>");
                assert html.contains(ko ? "다 쓰면 원래 설정으로" : "Restore the old setting when you finish");
                checkViews(html, LAPTOP_VIEWS, !app && https ? set("approved", "works", "full", "expired")
                        : https ? set("works", "full", "expired") : set("full", "expired"), set("pending", "blocked"));

                String guest = web.guestHtml(IP, state, flag);
                assert guest.contains("data-state=\"" + name + "\"") && guest.contains("data-proxy=\"" + (flag ? "yes" : "no") + "\"");
                assert guest.contains("data-view=\"" + (pending ? flag ? "wait" : "proxy" : approved ? flag ? "open" : "left" : name) + "\"");
                assert guest.contains("<b id=\"server\" dir=\"ltr\">192.168.49.1</b>") && guest.contains("data-copy=\"server\"");
                assert guest.contains("<b id=\"port\" dir=\"ltr\">8787</b>") && guest.contains("data-copy=\"port\"");
                assert guest.replace("<wbr>", "").contains("http://192.168.49.1:8787/proxy.pac");
                for (String label : ko ? new String[]{"고급 옵션", "프록시 구성", "프록시 자동 구성", "수동"}
                        : new String[]{"Advanced options", "Configure Proxy", "Proxy Auto-Config", "Manual"}) assert guest.contains("<b>" + label + "</b>") : label;
                assert !guest.contains("/connect/") && !guest.contains("zRelay Connect") && !guest.contains("노트북") && !guest.contains("laptop");
                checkViews(guest, GUEST_VIEWS, https ? set("proxy", "left", "open", "works", "expired") : set("proxy", "expired"),
                        set("proxy", "wait", "blocked"));

                for (String page : new String[]{html, guest}) {
                    checkScript(web, page);
                    checkWords(page, ko);
                    checkCounters(page, ko);
                    assert page.contains(IP + "</b>") && !page.contains("github.com");
                    assert page.contains("<details id=\"record\" hidden>");
                    assert page.contains("href=\"" + (https ? "https" : "http") + "://example.com/\"");
                    assert page.contains(ko ? "HTTPS를 켜고" : "Turn on HTTPS") != https;
                    largest = Math.max(largest, page.getBytes(StandardCharsets.UTF_8).length);
                }
                n++;
            }
        }
        System.out.println("PlayPortal PASS: other phone and laptop pages across " + n
                + " asset, language, state, proxy and protocol combinations, largest page " + largest + " bytes");
    }
}
