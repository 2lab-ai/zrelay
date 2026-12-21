package ai.twolab.relay;

/** Keep the text and the version of the choice in one place. Never record traffic. */
final class SharingNotice {
    private final boolean korean;
    SharingNotice(boolean korean){ this.korean=korean; }
    private String tr(String en,String ko){ return korean?ko:en; }
    static boolean required(boolean accepted,boolean wifiPermissionGranted){
        return !accepted || !wifiPermissionGranted;
    }
    static int version(boolean discovery,boolean http,boolean extended){
        if (discovery && extended) return http ? 702 : 700;
        return (discovery ? 220 : 200) + (http ? 2 : 0) + (extended ? 300 : 0);
    }
    String message(boolean nearby,boolean discovery,boolean http,boolean extended){
        String permission=nearby
                ?tr("Allow Nearby devices to set up private Wi-Fi. Notifications let you stop sharing.",
                    "주변 기기 권한으로 전용 Wi-Fi를 열고 알림에 공유 종료 버튼을 표시합니다.")
                :tr("Android requires precise location permission for Wi-Fi setup. zRelay does not read your GPS coordinates.",
                    "Android는 Wi-Fi 설정에 정확한 위치 권한을 요구합니다. zRelay는 GPS 좌표를 읽지 않습니다.");
        String body=permission+tr(
                "\n\nzRelay uses the laptop’s local IP to approve access and count usage. This phone forwards its web requests even in the background. DNS providers can see site names. Websites receive requests and the public IP of your connection. Local setup uses HTTP.",
                "\n\nzRelay는 노트북의 로컬 IP로 연결을 승인하고 사용량을 집계합니다. 승인한 기기의 웹 요청은 백그라운드에서도 휴대전화로 중계됩니다. DNS 제공자는 사이트 이름을 볼 수 있고 웹사이트에는 요청과 회선의 공인 IP가 전달됩니다. 로컬 설정은 HTTP를 사용합니다.");
        if(http)body+=tr("\n\nHTTP is enabled. Plain HTTP can expose the full request and response.",
                "\n\n일반 HTTP가 켜져 있어 암호화되지 않은 요청과 응답이 노출될 수 있습니다.");
        if(extended)body+=tr("\n\nAll approved laptops can send ICMP Echo requests and use TCP and UDP ports 1–65535 on public hosts, even in the background. This includes 80 and 443 regardless of web settings. The phone tells approved laptops the connection limit and whether multiple streams can share one connection. Servers see your public IP. zRelay adds no encryption.",
                "\n\n승인한 모든 노트북이 백그라운드에서도 공인 주소로 ICMP Echo 요청을 보내고 TCP·UDP 1~65535번 포트를 사용할 수 있습니다. 웹 설정과 관계없이 80번과 443번도 포함됩니다. 휴대폰은 승인한 노트북에 동시 연결 한도와 여러 통신이 한 연결을 공유할 수 있는지 알립니다. 서버에 회선의 공인 IP가 전달되며 zRelay는 데이터를 별도로 암호화하지 않습니다.");
        if(discovery)body+=tr("\n\nDiscovery shares an installation public key with devices on this Wi-Fi before approval. It also serves proxy settings via WPAD on local port 80 when available. Forwarding requires your approval.",
                "\n\n자동 검색은 승인 전에도 이 Wi-Fi의 기기에 설치별 공개 키를 전송합니다. 로컬 80번 포트를 사용할 수 있으면 WPAD로 프록시 설정을 제공합니다. 승인한 기기의 요청만 중계합니다.");
        if(discovery&&extended)body+=tr(
                "\n\nAll apps is on. Connect routes laptop internet traffic through this phone after administrator approval on each connection. Cloudflare DNS (1.1.1.1 and 1.0.0.1) can see the names you look up. A temporary identifier lets UDP traffic to several servers share one source port on the phone. Remember this Mac saves its public key fingerprint for automatic phone approval until you forget or block it.",
                "\n\n‘모든 앱’이 켜져 있습니다. 연결할 때마다 노트북에서 관리자 권한을 허용하면 Connect가 인터넷 통신을 이 휴대전화로 보냅니다. Cloudflare DNS(1.1.1.1 및 1.0.0.1)는 조회한 도메인 이름을 볼 수 있습니다. 여러 서버로 보내는 UDP 통신이 휴대전화의 출발지 포트를 공유할 수 있도록 임시 식별자를 사용합니다. ‘이 Mac 기억’을 선택하면 자동 승인을 위해 해당 기기를 잊거나 차단할 때까지 공개키 지문을 저장합니다.");
        body+=tr("\n\nThe phone stores the last 10 service events for troubleshooting. It saves no browsing history. Tap Stop sharing to end the session.",
                "\n\n문제 진단을 위해 최근 서비스 이벤트 10건을 휴대전화에 저장합니다. 방문 기록은 남기지 않습니다. ‘공유 종료’로 중지합니다.");
        return body;
    }
}
