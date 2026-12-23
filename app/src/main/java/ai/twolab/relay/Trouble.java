package ai.twolab.relay;

/** Every failure says what is wrong and offers one action. A sentence follows only when the action needs one. */
enum Trouble {
    // The session cannot start or has ended.
    WIFI_OFF(Fix.WIFI_SETTINGS, "Wi-Fi is off", "Wi-Fi가 꺼져 있어요",
            "Turn Wi-Fi on without joining a network.", "네트워크에 연결하지 말고 Wi-Fi만 켜세요."),
    WIFI_JOINED(Fix.WIFI_SETTINGS, "This phone is using another Wi-Fi", "휴대폰이 다른 Wi-Fi를 쓰고 있어요",
            "Disconnect from that network, but leave Wi-Fi on.", "그 네트워크만 연결 해제하고 Wi-Fi는 켜 두세요."),
    WIFI_BUSY(Fix.RETRY, "Another connection holds the Wi-Fi", "다른 연결이 Wi-Fi를 쓰고 있어요",
            "Turn off the phone’s own hotspot, Wi-Fi Direct and screen casting.", "휴대폰의 기본 핫스팟, Wi-Fi Direct, 화면 미러링을 끄세요."),
    WIFI_CLOSING(Fix.RETRY, "The last session is still closing", "이전 공유가 아직 끝나는 중이에요",
            "Wait a few seconds.", "몇 초만 기다리세요."),
    WIFI_UNAVAILABLE(Fix.RETRY, "The private Wi-Fi did not open", "전용 Wi-Fi가 열리지 않았어요",
            "Turn on Wi-Fi and Location, or use the temporary hotspot in Settings.", "Wi-Fi와 위치를 켜거나 설정에서 임시 핫스팟을 켜세요."),
    WIFI_SLOW(Fix.RETRY, "The private Wi-Fi took too long to open", "전용 Wi-Fi가 제때 열리지 않았어요",
            "Turn off the phone’s own hotspot.", "휴대폰의 기본 핫스팟을 끄세요."),
    WIFI_LOST(Fix.RETRY, "The private Wi-Fi stopped", "전용 Wi-Fi가 끊겼어요", "", ""),
    WIFI_ENDED(Fix.START, "Android closed the private Wi-Fi", "Android가 전용 Wi-Fi를 닫았어요", "", ""),
    WIFI_CHANGED(Fix.RETRY, "The private Wi-Fi changed", "전용 Wi-Fi가 바뀌었어요", "", ""),
    WIFI_ADDRESS(Fix.RETRY, "The private Wi-Fi has no clear address", "전용 Wi-Fi 주소를 정하지 못했어요",
            "Disconnect other networks, but leave Wi-Fi on.", "다른 네트워크는 연결 해제하고 Wi-Fi는 켜 두세요."),
    WIFI_RESTRICTED(Fix.START, "This phone does not allow Wi-Fi sharing", "이 휴대폰은 Wi-Fi 공유가 막혀 있어요",
            "Ask whoever manages this phone.", "휴대폰 관리자에게 문의하세요."),
    NEARBY(Fix.PERMISSIONS, "zRelay needs the Nearby devices permission", "주변 기기 권한이 필요해요", "", ""),
    LOCATION(Fix.PERMISSIONS, "zRelay needs the precise location permission", "정확한 위치 권한이 필요해요",
            "Turn on Location too.", "위치도 켜세요."),
    WIFI_PASSWORD(Fix.RETRY, "The saved Wi-Fi password cannot be read", "저장된 Wi-Fi 암호를 읽지 못했어요",
            "Unlock the phone, or create a new password in Settings.", "휴대폰 잠금을 풀거나 설정에서 새 암호를 만드세요."),
    PORT(Fix.SETTINGS, "Another app uses the same port", "다른 앱이 같은 포트를 쓰고 있어요", "Choose another port.", "포트를 바꾸세요."),
    BLOCKED_START(Fix.RETRY, "Android did not let sharing start", "Android가 공유를 시작하지 못하게 했어요",
            "Keep this screen open.", "이 화면을 연 채로 두세요."),
    BACKGROUND(Fix.SETTINGS, "Android blocks sharing in the background", "Android가 백그라운드 공유를 막았어요",
            "Turn on Exempt from battery saving, or turn off Keep sharing when locked.", "절전 예외를 켜거나 잠금 상태에서 공유 유지를 끄세요."),
    EDITED(Fix.START, "Wi-Fi or settings changed", "Wi-Fi나 설정이 바뀌었어요", "", ""),
    TIMER(Fix.START, "The sharing timer ended", "정해 둔 공유 시간이 끝났어요", "", ""),
    // The session is on, but something on the path is not.
    QUOTA(Fix.ADD_DATA, "The data limit is used up", "데이터 한도를 다 썼어요", "", ""),
    CHECKING(Fix.NONE, "Checking the private Wi-Fi", "전용 Wi-Fi를 확인하고 있어요", "", ""),
    NO_INTERNET(Fix.INTERNET, "This phone has no internet", "휴대폰에 인터넷이 없어요", "Turn on mobile data.", "모바일 데이터를 켜세요."),
    DISCOVERY(Fix.RESTART, "Laptops cannot find this phone", "노트북이 이 휴대폰을 찾지 못해요", "", "");

    enum Fix {
        RETRY("Retry", "다시 시도"), START("Start sharing", "공유 시작"), WIFI_SETTINGS("Open Wi-Fi settings", "Wi-Fi 설정 열기"),
        PERMISSIONS("Open app permissions", "앱 권한 열기"), SETTINGS("Open Settings", "설정 열기"),
        INTERNET("Open internet settings", "인터넷 설정 열기"), ADD_DATA("Add 1 GB", "1 GB 추가"),
        RESTART("Restart sharing", "공유 다시 시작"), EXEMPT("Turn off battery saving for zRelay", "절전 예외 허용"), NONE("", "");
        private final String en, ko;
        Fix(String en, String ko) { this.en = en; this.ko = ko; }
        String label(boolean korean) { return korean ? ko : en; }
    }

    final Fix fix;
    private final String title, titleKo, detail, detailKo;

    Trouble(Fix fix, String title, String titleKo, String detail, String detailKo) {
        this.fix = fix;
        this.title = title;
        this.titleKo = titleKo;
        this.detail = detail;
        this.detailKo = detailKo;
    }

    String title(boolean korean) { return korean ? titleKo : title; }
    String detail(boolean korean) { return korean ? detailKo : detail; }
}
