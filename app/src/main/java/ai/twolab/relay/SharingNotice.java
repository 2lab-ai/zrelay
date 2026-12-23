package ai.twolab.relay;

import java.util.ArrayList;
import java.util.List;

/** Keep the text and the version of the choice in one place. Never record traffic. */
final class SharingNotice {
    private final boolean korean;
    SharingNotice(boolean korean){ this.korean=korean; }
    private String tr(String en,String ko){ return korean?ko:en; }
    static boolean required(boolean accepted,boolean wifiPermissionGranted){
        return !accepted || !wifiPermissionGranted;
    }
    static int version(boolean discovery,boolean http,boolean extended){
        // The first digit stands for the facts below. Raise it when the notice gains one, so that
        // everyone reads it again. New words for the same facts keep it. The next ten are for Nearby devices.
        return 900 + (discovery ? 1 : 0) + (http ? 2 : 0) + (extended ? 4 : 0);
    }
    /** Each part is a short title and its text. Every fact stays on the consent screen. */
    List<String[]> parts(boolean nearby,boolean discovery,boolean http,boolean extended){
        List<String[]> all=new ArrayList<>();
        all.add(new String[]{tr("Permission","권한"),nearby
                ?tr("Allow Nearby devices to set up private Wi-Fi. Notifications show requests and let you stop sharing.",
                    "주변 기기 권한으로 전용 Wi-Fi를 엽니다. 알림으로 승인 요청과 공유 종료 버튼을 보여 줍니다.")
                :tr("Android requires precise location permission for Wi-Fi setup. zRelay does not read your GPS coordinates.",
                    "Android는 Wi-Fi 설정에 정확한 위치 권한을 요구합니다. zRelay는 GPS 좌표를 읽지 않습니다.")});
        all.add(new String[]{tr("You approve each device","기기마다 직접 승인합니다"),tr(
                "The QR includes your Wi-Fi password. Show it only to trusted devices. Other phones and browsers you allow can use the web only, in apps that use the Wi-Fi proxy. zRelay uses each device’s local IP to approve access and count usage.",
                "QR에 Wi-Fi 암호가 들어 있습니다. 신뢰하는 기기에만 보여 주세요. 승인한 다른 휴대폰과 브라우저는 Wi-Fi 프록시를 통해 웹만 쓸 수 있습니다. zRelay는 기기별 로컬 IP로 연결을 승인하고 사용량을 집계합니다.")});
        if(http)all.add(new String[]{tr("Plain HTTP is on","일반 HTTP가 켜져 있습니다"),tr(
                "Plain HTTP can expose requests and responses. You can turn it off in Settings → Advanced.",
                "일반 HTTP는 요청과 응답이 노출될 수 있습니다. 설정 → 고급에서 끌 수 있습니다.")});
        all.add(new String[]{tr("Where requests go","요청이 가는 곳"),tr(
                "This phone forwards approved requests even in the background. DNS providers can see site names. Websites receive requests and your public IP. Local setup uses HTTP.",
                "휴대폰은 백그라운드에서도 승인한 요청을 대신 보내고 응답을 전달합니다. DNS 제공자는 사이트 이름을 볼 수 있고 웹사이트에는 요청과 회선의 공인 IP가 전달됩니다. 로컬 설정은 HTTP를 사용합니다.")});
        if(extended)all.add(new String[]{tr("What an approved laptop can reach","승인한 노트북이 쓸 수 있는 것"),(discovery
                ?tr("Match the device code and IP in Connect before approving the signed laptop request on this phone.",
                    "노트북의 Connect와 이 휴대폰에 표시된 기기 코드와 IP가 일치할 때만 서명된 요청을 승인하세요.")
                :tr("With discovery off, confirm a laptop’s manual connection separately to allow more than web access.",
                    "자동 검색을 끈 경우 웹 이외의 통신은 노트북의 수동 연결을 별도로 승인해야 합니다."))
            +tr(" This gives the laptop access to public hosts over ICMP Echo and TCP and UDP ports 1–65535, including 80 and 443 regardless of web settings. The phone shares connection limits and stream support. zRelay adds no encryption.",
                " 이 승인은 공인 주소로 ICMP Echo와 TCP·UDP 1~65535번 포트를 허용합니다. 웹 설정과 관계없이 80번과 443번도 포함됩니다. 휴대폰은 동시 연결 한도와 연결 공유 지원 여부를 알려 주며 데이터를 별도로 암호화하지 않습니다.")});
        if(discovery)all.add(new String[]{tr("How laptops find this phone","노트북이 이 휴대폰을 찾는 방법"),tr(
                "Discovery shares an installation public key with devices on this Wi-Fi before approval. It also serves proxy settings via WPAD on local port 80 when available. Forwarding requires your approval.",
                "자동 검색은 승인 전에도 이 Wi-Fi의 기기에 설치별 공개 키를 전송합니다. 로컬 80번 포트를 사용할 수 있으면 WPAD로 프록시 설정을 제공합니다. 승인한 기기의 요청만 인터넷으로 보냅니다.")});
        if(discovery&&extended)all.add(new String[]{tr("All apps is on","‘모든 앱’이 켜져 있습니다"),tr(
                "Connect routes laptop internet traffic through this phone after administrator approval on the laptop. Cloudflare DNS (1.1.1.1 and 1.0.0.1) can see the names you look up. A temporary identifier lets UDP traffic to several servers share one source port on the phone. Remember this Mac saves its public key fingerprint for automatic phone approval until you forget or block it.",
                "노트북에서 관리자 권한을 허용하면 Connect가 인터넷 통신을 이 휴대폰으로 보냅니다. Cloudflare DNS(1.1.1.1 및 1.0.0.1)는 조회한 도메인 이름을 볼 수 있습니다. 여러 서버로 보내는 UDP 통신이 휴대폰의 출발지 포트를 공유할 수 있도록 임시 식별자를 사용합니다. ‘이 Mac 기억’을 선택하면 자동 승인을 위해 해당 기기를 잊거나 차단할 때까지 공개키 지문을 저장합니다.")});
        all.add(new String[]{tr("What this phone keeps","이 휴대폰에 남는 것"),tr(
                "The phone stores the last 10 service events for troubleshooting. It saves no browsing history. Tap Stop sharing to end the session. Use this only where sharing is allowed. Data charges and carrier limits may apply.",
                "문제 진단을 위해 최근 서비스 이벤트 10건을 휴대폰에 저장합니다. 방문 기록은 남기지 않습니다. ‘공유 종료’로 중지합니다. 공유가 허용된 회선에서만 사용하세요. 데이터 요금과 공유 한도가 적용될 수 있습니다.")});
        return all;
    }
    String message(boolean nearby,boolean discovery,boolean http,boolean extended){
        StringBuilder body=new StringBuilder();
        for(String[] part:parts(nearby,discovery,http,extended)){
            if(body.length()>0)body.append("\n\n");
            body.append(part[0]).append('\n').append(part[1]);
        }
        return body.toString();
    }
}
