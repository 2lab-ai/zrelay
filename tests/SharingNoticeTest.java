package ai.twolab.relay;
import java.util.HashSet;

public final class SharingNoticeTest {
    public static void main(String[] args) {
        assert SharingNotice.required(false,false);
        assert SharingNotice.required(false,true);
        assert SharingNotice.required(true,false);
        assert !SharingNotice.required(true,true);
        HashSet<Integer> versions=new HashSet<>();
        for(int mask=0;mask<8;mask++){
            boolean discovery=(mask&1)!=0, http=(mask&2)!=0, extended=(mask&4)!=0;
            int version=SharingNotice.version(discovery,http,extended);
            assert version!=0 && versions.add(version) && versions.add(version+10);
            for(boolean ko:new boolean[]{true,false}) for(boolean nearby:new boolean[]{true,false}){
                String body=new SharingNotice(ko).message(nearby,discovery,http,extended);
                assert body.contains(ko?"주변 기기":"Nearby devices")==nearby;
                assert body.contains(ko?"정확한 위치":"precise location")!=nearby;
                assert body.contains(ko?"일반 HTTP":"Plain HTTP")==http;
                assert body.contains(ko?"웹만":"web only");
                assert body.contains(ko?"프록시":"proxy");
                assert body.contains(ko?"Wi-Fi 암호":"Wi-Fi password");
                assert body.contains(ko?"서명":"signed")== (discovery && extended);
                assert body.contains(ko?"수동 연결":"manual connection")== (!discovery && extended);
                assert body.contains(ko?"설정 → 고급":"Settings → Advanced")==http;
                assert body.contains(ko?"공개 키":"public key")==discovery;
                assert body.contains("WPAD")==discovery;
                assert body.contains("80")== (discovery||extended);
                assert body.contains("443")==extended && body.contains("TCP")==extended;
                assert body.contains("UDP")==extended && body.contains("ICMP Echo")==extended;
                assert body.contains(ko?"1~65535":"1–65535")==extended;
                boolean full=extended&&discovery;
                assert body.contains(ko?"모든 앱":"All apps")==full;
                assert body.contains(ko?"관리자":"administrator")==full;
                assert body.contains(ko?"이 Mac 기억":"Remember this Mac")==full;
                assert body.contains("Cloudflare")==full && body.contains("1.1.1.1")==full && body.contains("1.0.0.1")==full;
                assert body.contains(ko?"별도로 암호화":"adds no encryption")==extended;
                assert body.contains(ko?"공유 종료":"Stop sharing") && body.contains("DNS");
                assert body.contains(ko?"로컬 IP":"local IP");
                assert body.contains(ko?"10건":"10 service events");
                assert body.contains(ko?"백그라운드":"background");
                assert body.contains(ko?"공유가 허용된 회선":"where sharing is allowed");
                for(String other:new String[]{"휴대전화","핸드폰","스마트폰","게스트","중계","guest","Guest"})assert !body.contains(other);
                for(String[] part:new SharingNotice(ko).parts(nearby,discovery,http,extended)){
                    assert part.length==2 && !part[0].isEmpty() && part[0].length()<=40 : "short titles";
                    assert body.contains(part[0]+"\n"+part[1]) : "the screen and the notice share every part";
                }
            }
        }
        assert versions.size()==16;
        System.out.println("SharingNotice PASS: 32 locale, permission and mode combinations, 16 separate choices");
    }
}
