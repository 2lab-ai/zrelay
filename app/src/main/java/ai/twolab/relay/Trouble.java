package ai.twolab.relay;

/** Every failure names the place, what happened and the one action that fixes it. */
enum Trouble {
    // The session cannot start or has ended.
    WIFI_OFF(Hop.WIFI, Fix.WIFI_SETTINGS, "Wi-Fi is off", "Wi-Fi가 꺼져 있어요",
            "Turn Wi-Fi on without joining a network. Sharing then starts by itself.",
            "네트워크에 연결하지 말고 Wi-Fi만 켜세요. 공유가 이어서 시작돼요."),
    WIFI_JOINED(Hop.WIFI, Fix.WIFI_SETTINGS, "This phone is using another Wi-Fi", "휴대폰이 다른 Wi-Fi를 쓰고 있어요",
            "Tap that network, then Disconnect. Leave Wi-Fi on. Sharing then starts by itself.",
            "연결된 네트워크를 누르고 ‘연결 해제’를 누르세요. Wi-Fi는 켜 두세요. 공유가 이어서 시작돼요."),
    WIFI_BUSY(Hop.WIFI, Fix.RETRY, "Another connection holds the Wi-Fi", "다른 연결이 Wi-Fi를 쓰고 있어요",
            "Turn off the phone’s own hotspot, Wi-Fi Direct and screen casting, then retry.",
            "휴대폰의 기본 핫스팟, Wi-Fi Direct, 화면 미러링을 끄고 다시 시도하세요."),
    WIFI_CLOSING(Hop.WIFI, Fix.RETRY, "The last session is still closing", "이전 공유가 아직 끝나는 중이에요",
            "Wait a few seconds, then retry.", "몇 초 뒤에 다시 시도하세요."),
    WIFI_UNAVAILABLE(Hop.WIFI, Fix.RETRY, "The private Wi-Fi did not open", "전용 Wi-Fi가 열리지 않았어요",
            "Turn on Wi-Fi and Location, then retry. If it fails again, turn on the temporary hotspot in Settings.",
            "Wi-Fi와 위치를 켜고 다시 시도하세요. 계속 안 되면 설정에서 임시 핫스팟을 켜세요."),
    WIFI_SLOW(Hop.WIFI, Fix.RETRY, "The private Wi-Fi took too long to open", "전용 Wi-Fi가 제때 열리지 않았어요",
            "Turn off the phone’s own hotspot, then retry.", "휴대폰의 기본 핫스팟을 끄고 다시 시도하세요."),
    WIFI_LOST(Hop.WIFI, Fix.RETRY, "The private Wi-Fi stopped", "전용 Wi-Fi가 끊겼어요",
            "Start sharing again. Settings → Connection history shows when it stopped.",
            "공유를 다시 시작하세요. 끊긴 시각은 설정 → 연결 기록에 있어요."),
    WIFI_ENDED(Hop.WIFI, Fix.START, "Android closed the private Wi-Fi", "Android가 전용 Wi-Fi를 닫았어요",
            "Start sharing again when you need it.", "필요할 때 공유를 다시 시작하세요."),
    WIFI_CHANGED(Hop.WIFI, Fix.RETRY, "The private Wi-Fi changed", "전용 Wi-Fi가 바뀌었어요",
            "zRelay stopped to protect your devices. Start sharing again.",
            "기기를 보호하려고 공유를 멈췄어요. 공유를 다시 시작하세요."),
    WIFI_ADDRESS(Hop.WIFI, Fix.RETRY, "The private Wi-Fi has no clear address", "전용 Wi-Fi 주소를 정하지 못했어요",
            "Disconnect other networks, leave Wi-Fi on and retry.",
            "다른 네트워크 연결을 해제하고 Wi-Fi는 켜 둔 채 다시 시도하세요."),
    WIFI_RESTRICTED(Hop.PHONE, Fix.NONE, "This phone does not allow Wi-Fi sharing", "이 휴대폰은 Wi-Fi 공유가 막혀 있어요",
            "Ask whoever manages this phone.", "휴대폰 관리자에게 문의하세요."),
    NEARBY(Hop.PHONE, Fix.PERMISSIONS, "zRelay needs the Nearby devices permission", "주변 기기 권한이 필요해요",
            "Android uses it to open the private Wi-Fi.", "Android가 전용 Wi-Fi를 열 때 쓰는 권한이에요."),
    LOCATION(Hop.PHONE, Fix.PERMISSIONS, "zRelay needs the precise location permission", "정확한 위치 권한이 필요해요",
            "Android 11 and 12 also need Location turned on to open the private Wi-Fi.",
            "Android 11과 12에서는 위치도 켜야 전용 Wi-Fi가 열려요."),
    WIFI_PASSWORD(Hop.PHONE, Fix.RETRY, "The saved Wi-Fi password cannot be read", "저장된 Wi-Fi 암호를 읽지 못했어요",
            "Unlock the phone and retry. If it fails again, choose Settings → New password → Save.",
            "잠금을 풀고 다시 시도하세요. 계속 안 되면 설정 → 새 암호 만들기 → 저장을 선택하세요."),
    PORT(Hop.PHONE, Fix.SETTINGS, "Another app uses the same port", "다른 앱이 같은 포트를 쓰고 있어요",
            "Close the other sharing app or choose another port.", "다른 공유 앱을 닫거나 포트를 바꾸세요."),
    BLOCKED_START(Hop.PHONE, Fix.RETRY, "Android did not let sharing start", "Android가 공유를 시작하지 못하게 했어요",
            "Keep this screen open and retry.", "이 화면을 연 채로 다시 시도하세요."),
    BACKGROUND(Hop.PHONE, Fix.SETTINGS, "Android blocks sharing in the background", "Android가 백그라운드 공유를 막았어요",
            "Allow background use, or turn off Keep sharing when locked.",
            "백그라운드 사용을 허용하거나 잠금 상태에서 공유 유지를 끄세요."),
    EDITED(Hop.PHONE, Fix.START, "Wi-Fi or settings changed", "Wi-Fi나 설정이 바뀌었어요",
            "Start sharing again to use the new settings.", "새 설정으로 공유를 다시 시작하세요."),
    TIMER(Hop.PHONE, Fix.START, "The sharing timer ended", "정해 둔 공유 시간이 끝났어요",
            "Start sharing again when you need it.", "필요할 때 공유를 다시 시작하세요."),
    // The session is on, but something on the path is not.
    QUOTA(Hop.PHONE, Fix.ADD_DATA, "The data limit is used up", "데이터 한도를 다 썼어요",
            "Devices wait until you add more. Your carrier allowance stays the same.",
            "한도를 늘릴 때까지 기기가 기다려요. 통신사 데이터는 늘어나지 않아요."),
    CHECKING(Hop.WIFI, Fix.NONE, "Checking the private Wi-Fi", "전용 Wi-Fi를 확인하고 있어요",
            "New connections wait a moment.", "새 연결은 잠시 기다려요."),
    NO_INTERNET(Hop.DATA, Fix.INTERNET, "This phone has no internet", "휴대폰에 인터넷이 없어요",
            "Turn on mobile data. Connected devices continue on their own.",
            "모바일 데이터를 켜세요. 연결된 기기는 저절로 이어져요."),
    DISCOVERY(Hop.LAPTOP, Fix.RESTART, "Laptops cannot find this phone", "노트북이 이 휴대폰을 찾지 못해요",
            "Restart sharing. Another phone can still use the web.",
            "공유를 다시 시작하세요. 다른 휴대폰은 웹을 계속 쓸 수 있어요.");

    enum Hop {
        PHONE("Phone", "휴대폰"), WIFI("Wi-Fi", "Wi-Fi"), DATA("Mobile data", "모바일 데이터"), LAPTOP("Laptop", "노트북");
        private final String en, ko;
        Hop(String en, String ko) { this.en = en; this.ko = ko; }
        String name(boolean korean) { return korean ? ko : en; }
    }

    enum Fix {
        RETRY("Retry", "다시 시도"), START("Start sharing", "공유 시작"), WIFI_SETTINGS("Open Wi-Fi settings", "Wi-Fi 설정 열기"),
        PERMISSIONS("Open app permissions", "앱 권한 열기"), SETTINGS("Open Settings", "설정 열기"),
        INTERNET("Open internet settings", "인터넷 설정 열기"), ADD_DATA("Add 1 GB", "1 GB 추가"),
        RESTART("Restart sharing", "공유 다시 시작"), NONE("", "");
        private final String en, ko;
        Fix(String en, String ko) { this.en = en; this.ko = ko; }
        String label(boolean korean) { return korean ? ko : en; }
    }

    final Hop hop;
    final Fix fix;
    private final String title, titleKo, detail, detailKo;

    Trouble(Hop hop, Fix fix, String title, String titleKo, String detail, String detailKo) {
        this.hop = hop;
        this.fix = fix;
        this.title = title;
        this.titleKo = titleKo;
        this.detail = detail;
        this.detailKo = detailKo;
    }

    String title(boolean korean) { return korean ? titleKo : title; }
    String detail(boolean korean) { return korean ? detailKo : detail; }
}
