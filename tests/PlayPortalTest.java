package ai.twolab.relay;

/** Same generated pages the laptop sees, with no helper or GitHub credentials. */
public final class PlayPortalTest {
    public static void main(String[] args) {
        int n=0;
        for(boolean ko:new boolean[]{false,true})for(int mode=1;mode<4;mode++){
            boolean http=(mode&1)!=0, https=(mode&2)!=0;
            RelayPage web=new RelayPage("192.168.49.1",8787,http,https,ko);
            for(LocalProxy.State state:LocalProxy.State.values()){
                String html=web.html("192.168.49.102",state);
                assert html.contains("http://192.168.49.1:8787/proxy.pac");
                assert html.contains("<details open") && !html.contains("github.com");
                assert !html.contains("/connect/") && !html.contains("id=\"connect\"");
                assert html.contains(ko?"자동 프록시 구성 주소와 수동 설정":"PAC address and manual setup");
                assert html.contains("id=\"webTest\"")==https;
                assert web.csp().contains("connect-src 'self'") && web.csp().contains("frame-ancestors 'none'");
                assert web.pac().contains("PROXY 192.168.49.1:8787");
                n++;
            }
        }
        System.out.println("PlayPortal PASS: "+n+" language, state and protocol combinations");
    }
}
