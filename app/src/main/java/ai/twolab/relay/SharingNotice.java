package ai.twolab.relay;

/** Keep the text and the version of the choice in one place. Never record traffic. */
final class SharingNotice {
    private final boolean korean;
    SharingNotice(boolean korean){ this.korean=korean; }
    private String tr(String en,String ko){ return korean?ko:en; }
    static boolean required(boolean accepted,boolean wifiPermissionGranted){
        return !accepted || !wifiPermissionGranted;
    }
    static int version(boolean discovery,boolean http,boolean fullTunnel){
        return (discovery ? 220 : 200) + (http ? 2 : 0) + (fullTunnel ? 40 : 0);
    }
    String message(boolean nearby,boolean discovery,boolean http,boolean fullTunnel){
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
        if(fullTunnel)body+=tr("\n\nFull tunnel lets every approved laptop send app traffic through this phone in the background, including DNS, public TCP and UDP ports, and IPv4 ping where available. Destinations see your public IP. The tunnel adds no encryption, even with the HTTP proxy off. Data charges may apply. Approve only trusted devices.",
                "\n\n전체 터널은 승인한 모든 노트북의 앱 통신과 DNS 요청을 백그라운드에서도 중계합니다. 인터넷의 공개 TCP·UDP 포트와 지원되는 IPv4 핑을 허용합니다. 상대 서버에 회선의 공인 IP가 표시됩니다. HTTP 프록시를 꺼도 터널 자체는 암호화를 제공하지 않습니다. 데이터 요금이 부과될 수 있으니 신뢰하는 기기만 승인하세요.");
        if(discovery)body+=tr("\n\nDiscovery shares an installation public key with devices on this Wi-Fi before approval. It also serves proxy settings via WPAD on local port 80 when available. Forwarding requires your approval.",
                "\n\n자동 검색은 승인 전에도 이 Wi-Fi의 기기에 설치별 공개 키를 전송합니다. 로컬 80번 포트를 사용할 수 있으면 WPAD로 프록시 설정을 제공합니다. 웹 요청은 승인한 기기만 중계합니다.");
        body+=tr("\n\nThe phone stores the last 10 service events for troubleshooting. It saves no browsing history. Tap Stop sharing to end the session.",
                "\n\n문제 진단을 위해 최근 서비스 이벤트 10건을 휴대전화에 저장합니다. 방문 기록은 남기지 않습니다. ‘공유 종료’로 중지합니다.");
        return body;
    }
}
