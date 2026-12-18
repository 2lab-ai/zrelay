Status: in-progress

# Android와 노트북의 연결 경계

[사용 흐름](01-spec.md) · [선택적 자동 연결](03-connect.md) · [세션 유지](04-continuity.md)

## 휴대폰

- MainActivity는 영어로 시작하고 SettingsActivity에서 한국어로 전환할 수 있다. 기기 승인과 차단은 휴대폰에서만 처리한다.
- SharingNotice는 권한 요청에 앞서 웹 중계, 로컬 설정과 백그라운드 동작을 설명한다. 일반 HTTP나 자동 검색 설정을 바꾸면 RelaySettings가 저장된 동의를 무효화한다. RelayService는 현재 동의 범위를 확인한 후에만 공유를 시작한다.
- RelaySettings는 Wi-Fi Direct 이름과 암호를 저장하고 Android Keystore 키로 암호를 보호한다. 임시 모드에서는 Android의 LocalOnlyHotspot이 부여한 이름과 암호를 사용하고 저장한 값을 보존한다.
- RelayService는 사용자가 시작한 connectedDevice 포그라운드 서비스다. DirectGroup은 그룹 소유권과 이름, 인터페이스를 확인한다. 임시 모드에서는 핫스팟 생성 전후의 사설 IPv4를 비교한다. 확인한 주소에서만 수신하며 주소나 소유자가 달라지면 종료한다.
- 잠금 중 공유가 켜져 있으면 공유 중에만 부분 WakeLock을 갱신한다. LinkGuard는 일시적 조회 실패와 실제 인터페이스 소실을 구분한다. SessionRecovery는 같은 부팅에서 준비를 마친 저장형 세션만 복구 대상으로 삼는다. 복구 시 모든 IP를 다시 승인해야 한다.
- NetworkPolicy는 로컬 서브넷과 세션별 IP 승인을 검사한다. IP가 재할당될 수 있으므로 사용하지 않는 주소는 차단한다. 승인 만료 시간의 기본값은 0분으로 자동 만료를 끈다.
- LocalProxy의 동시 TCP 연결 기본값은 128개이고 설정 범위는 16~192개다. SessionMeter는 모든 노트북의 전송량을 합산하고 사용자가 정한 데이터 한도에 도달하면 중계를 일시 중지한다.
- Dialer는 휴대폰의 인터넷망으로 DNS를 조회한 뒤 공인 유니캐스트 주소만 허용한다. 기본 CONNECT는 443, 선택한 일반 HTTP는 80으로 한정한다. 모든 TCP·UDP 포트를 허용하면 CONNECT와 ZUDP로 1~65535번에 연결한다. UDP 소켓은 같은 인터넷망에 묶고 지정한 IP와 포트에서 오는 응답만 받는다. TLS를 복호화하거나 방문 URL과 본문을 저장하지 않는다.

## 노트북

- 로컬 설정 페이지에서 자신의 IP와 승인 상태, PAC 주소, 수동 설정값을 확인한다. PAC와 수동 설정 중 한 가지를 적용한다.
- 수동 전달은 명시한 전용망 주소와 포트에 연결한다. 지정한 루프백 포트에서만 수신한다. 송신자별 UDP 메시지는 로컬 TCP 터널에서만 길이로 구분하며 휴대전화에서 실제 UDP로 나간다.
- 자동 검색을 허용한 경우 Connect는 최초 등록한 휴대폰의 공개 키로 서명된 응답을 확인한다. 검증을 통과한 세션에서만 전용 브라우저에 프록시를 적용한다. 안내 페이지는 휴대폰 설정에 따라 열린다.
- 로그인 시 실행은 사용자가 등록한 경우에만 macOS LaunchAgent 또는 Windows 시작프로그램으로 동작한다. 시스템 프록시 변경은 수동 실행 중 별도 동의를 받은 시스템 모드에서만 허용하며 설정 충돌을 확인하고 종료 시 원복한다.

## 빌드

Android SDK, JDK와 NDK로 앱을 빌드하고 Go 표준 라이브러리로 Connect를 만든다. [APK 및 Connect](../docs/BUILD.md)와 [Play 앱 번들](../docs/PLAY-BUILD.md)의 검증 절차를 분리한다. 비밀 키는 소스와 배포 파일에 넣지 않는다.
