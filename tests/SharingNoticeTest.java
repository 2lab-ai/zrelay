package ai.twolab.relay;
import java.util.HashSet;

public final class SharingNoticeTest {
    public static void main(String[] args) {
        assert SharingNotice.required(false,false);
        assert SharingNotice.required(false,true);
        assert SharingNotice.required(true,false);
        assert !SharingNotice.required(true,true);
        HashSet<Integer> versions=new HashSet<>();
        for(int mask=0;mask<4;mask++){
            boolean discovery=(mask&1)!=0, http=(mask&2)!=0;
            int version=SharingNotice.version(discovery,http);
            assert version!=0 && versions.add(version);
            for(boolean ko:new boolean[]{true,false}) for(boolean nearby:new boolean[]{true,false}){
                String body=new SharingNotice(ko).message(nearby,discovery,http);
                assert body.contains(ko?"주변 기기":"Nearby devices")==nearby;
                assert body.contains(ko?"정확한 위치":"precise location")!=nearby;
                assert body.contains(ko?"일반 HTTP":"Plain HTTP")==http;
                assert body.contains(ko?"공개 키":"public key")==discovery;
                assert body.contains("WPAD")==discovery && body.contains("80")==discovery;
                assert body.contains(ko?"공유 종료":"Stop sharing") && body.contains("DNS");
                assert body.contains(ko?"로컬 IP":"local IP");
                assert body.contains(ko?"10건":"10 service events");
                assert body.contains(ko?"백그라운드":"background");
            }
        }
        assert versions.size()==4;
        System.out.println("SharingNotice PASS: 16 locale, permission and mode combinations, 4 separate choices");
    }
}
