package ai.twolab.relay;

import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.util.Base64;
import java.util.Locale;

/** Exercise both pages with the packaged downloads and with missing assets. */
public final class PlayPortalTest {
    private static void checkScript(RelayPage page, String html) throws Exception {
        String js = html.substring(html.indexOf("<script>") + 8, html.indexOf("</script>"));
        byte[] digest = MessageDigest.getInstance("SHA-256").digest(js.getBytes(StandardCharsets.UTF_8));
        assert page.csp().contains("'sha256-" + Base64.getEncoder().encodeToString(digest) + "'");
        assert js.contains("fetch('/status'") && js.contains("fetch('/diagnostics'");
        assert js.contains("grant === 'web' ? 'approved' : grant");
        assert !js.contains("fetch('http") && !html.contains("<script src=");
        assert html.contains("data-copy=\"pac\" data-result=\"result\"");
    }

    public static void main(String[] args) throws Exception {
        int n=0;
        for(ConnectDownloads downloads:new ConnectDownloads[]{ConnectDownloadsTest.fullCatalog(),ConnectDownloads.NONE})
        for(boolean ko:new boolean[]{false,true})for(int mode=1;mode<4;mode++){
            boolean http=(mode&1)!=0, https=(mode&2)!=0;
            RelayPage web=new RelayPage("192.168.49.1",8787,http,https,ko,downloads);
            for(LocalProxy.State state:LocalProxy.State.values()){
                String html=web.html("192.168.49.102",state);
                assert html.contains("http://192.168.49.1:8787/proxy.pac");
                assert html.contains("<details open") && !html.contains("github.com");
                assert html.contains("/connect/")==downloads.available();
                assert html.contains("id=\"connect\"")==downloads.available();
                assert html.contains(ko?"자동 프록시 구성 주소와 수동 설정":"PAC address and manual setup");
                assert html.contains(ko?"별도 승인이 필요":"requires separate approval");
                assert html.contains("id=\"webTest\"")==https;
                assert web.csp().contains("connect-src 'self'") && web.csp().contains("frame-ancestors 'none'");
                assert web.pac().contains("PROXY 192.168.49.1:8787");
                checkScript(web,html);
                String guest=web.guestHtml("192.168.49.102",state);
                checkScript(web,guest);
                assert guest.contains("data-state=\""+state.name().toLowerCase(Locale.ROOT)+"\"");
                for (LocalProxy.State s:LocalProxy.State.values())
                    assert guest.contains("data-show=\""+s.name().toLowerCase(Locale.ROOT)+"\"");
                assert guest.contains("data-show=\"offline\"") && guest.contains("id=\"counters\"");
                assert guest.contains("192.168.49.102</h1>") && guest.contains("value=\"192.168.49.1\"");
                assert guest.contains("data-copy=\"server\" data-result=\"hostResult\"");
                assert guest.contains("<strong>8787</strong>") && guest.contains("http://192.168.49.1:8787/proxy.pac");
                String protocols = http && https ? "HTTP · HTTPS" : http ? "HTTP" : "HTTPS";
                assert guest.contains("<small>"+protocols+"</small>") && guest.contains("id=\"webTest\"")==https;
                assert guest.contains(ko?"프록시 → 수동":"Proxy → Manual");
                assert guest.contains(ko?"프록시를 따르는 앱":"Only apps that use this proxy");
                assert guest.contains(ko?"응답 수":"Reply counts");
                assert !guest.contains("navigator.userAgent") && !guest.contains("/connect/")
                        && !guest.contains("zRelay Connect") && !guest.contains("노트북") && !guest.contains("laptop");
                n++;
            }
        }
        System.out.println("PlayPortal PASS: guest and desktop pages across "+n+" asset, language, state and protocol combinations");
    }
}
