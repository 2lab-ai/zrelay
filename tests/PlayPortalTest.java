package ai.twolab.relay;

/** Exercise the laptop page with the packaged downloads and with missing assets. */
public final class PlayPortalTest {
    public static void main(String[] args) {
        int n=0;
        for(ConnectDownloads downloads:new ConnectDownloads[]{ConnectDownloadsTest.fullCatalog(),ConnectDownloads.NONE})
        for(boolean full:new boolean[]{false,true})
        for(boolean ko:new boolean[]{false,true})for(int mode=1;mode<4;mode++){
            boolean http=(mode&1)!=0, https=(mode&2)!=0;
            if(full&&!https)continue;
            RelayPage web=new RelayPage("192.168.49.1",8787,http,https,ko,downloads,full);
            for(LocalProxy.State state:LocalProxy.State.values()){
                String html=web.html("192.168.49.102",state);
                assert html.contains("http://192.168.49.1:8787/proxy.pac");
                assert html.contains("<details open") && !html.contains("github.com");
                assert html.contains("/connect/")==downloads.available();
                assert html.contains("id=\"connect\"")==downloads.available();
                assert html.contains(ko?"자동 프록시 구성 주소와 수동 설정":"PAC address and manual setup");
                assert html.contains("id=\"webTest\"")==https;
                assert html.contains("TCP · UDP")==full && !html.contains("/tunnel");
                assert html.contains("wintun.dll")== (full && downloads.available());
                assert html.contains("sudo ./zRelay-Connect -full")== (full && downloads.available());
                assert html.contains("zRelay-Connect.exe -full")== (full && downloads.available());
                assert web.csp().contains("connect-src 'self'") && web.csp().contains("frame-ancestors 'none'");
                assert web.pac().contains("PROXY 192.168.49.1:8787");
                n++;
            }
        }
        System.out.println("PlayPortal PASS: "+n+" asset, language, state and protocol combinations");
    }
}
