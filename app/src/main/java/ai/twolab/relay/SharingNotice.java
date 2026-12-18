package ai.twolab.relay;

/** Keep the text and the version of the choice in one place. Never record traffic. */
final class SharingNotice {
    private final boolean korean;
    SharingNotice(boolean korean){ this.korean=korean; }
    private String tr(String en,String ko){ return korean?ko:en; }
    static int version(boolean discovery,boolean http){
        return 100 + (discovery ? 1 : 0) + (http ? 2 : 0);
    }
    String message(boolean nearby,boolean discovery,boolean http){
        String permission=nearby
                ?tr("Allow Nearby devices to set up private Wi-Fi. Notifications let you stop sharing.",
                    "주변 기기 권한으로 전용 Wi-Fi를 열고 알림에 공유 종료 버튼을 표시합니다.")
                :tr("Android requires precise location permission for Wi-Fi setup. zRelay does not read your GPS coordinates.",
                    "Android는 Wi-Fi 설정에 정확한 위치 권한을 요구합니다. zRelay는 GPS 좌표를 읽지 않습니다.");
        String body=permission+tr(
                "\n\nzRelay forwards approved laptops’ web requests through this phone, even in the background. DNS providers can see destination names. Sites receive the requests and your network’s public IP. The local setup page uses HTTP. zRelay keeps no browsing history.",
                "\n\nzRelay는 승인된 노트북의 웹 요청을 백그라운드에서도 휴대전화 회선으로 중계합니다. DNS 제공자는 목적지 이름을 볼 수 있고 사이트에는 요청과 회선의 공인 IP가 전달됩니다. 로컬 설정 페이지는 HTTP를 사용합니다. 방문 내역은 저장하지 않습니다.");
        if(http)body+=tr("\n\nHTTP is enabled. Plain HTTP can expose the full request and response.",
                "\n\n일반 HTTP가 켜져 있어 암호화되지 않은 요청과 응답이 노출될 수 있습니다.");
        if(discovery)body+=tr("\n\nDiscovery shares an installation public key with devices on this Wi-Fi before approval.",
                "\n\n자동 연결은 승인 전에도 이 Wi-Fi의 기기에 설치별 공개 키를 전송합니다.");
        body+=tr("\n\nUse only where sharing is permitted. Data charges and sharing limits may apply. Tap Stop sharing to end the session.",
                "\n\n공유가 허용된 회선에서만 사용하세요. 데이터 요금과 공유 한도가 적용될 수 있습니다. ‘공유 종료’로 중지합니다.");
        return body;
    }
}
