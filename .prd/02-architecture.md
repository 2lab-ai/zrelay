Status: in-progress

> 2026-12-17 · [03-connect](03-connect.md) supersedes the two-device restriction and the original manual setup.

# Android와 노트북의 연결 경계

2026-12-17

- MainActivity는 한국어 단일 화면에서 권한, 임시 Wi-Fi 정보, 승인 목록과 사용량을 보여 준다. 운영자는 휴대전화에서만 상태를 바꾼다.
- RelayService는 사용자가 시작한 connectedDevice 포그라운드 서비스다. LocalOnlyHotspot 예약을 보관하고 생성 전후의 사설 IPv4를 비교한다. AP 경계가 모호하거나 사라지면 중계하지 않는다. 전체 인터페이스를 수신 주소로 쓰지 않는다.
- LocalProxy는 Wi-Fi 주소 하나에서만 수신한다. Gate는 동일 서브넷과 이 세션의 명시적 승인을 검사한다. 최대 두 개의 동시 승인, 세션별 차단과 철회, 유휴 승인 만료를 사용한다. IP 주소는 장치의 영구 식별 수단이 아니다.
- Dialer는 휴대전화의 인터넷 연결에서 DNS를 해석한다. 모든 결과를 검사하고 공인 유니캐스트 주소에만 직접 연결한다. 내부망, 루프백, 링크 로컬과 특수 주소를 거절한다. 우회용 패킷 변조가 없다.
- HTTP는 포트 80, CONNECT는 443으로 한정한다. HTTPS는 바이트 터널이며 인증서를 설치하지 않는다. URL, 본문, 비밀번호, 기기 목록은 디스크에 기록하지 않는다.
- Android SDK 35, Java 8 문법, JDK 17 이상과 표준 SDK 도구로 빌드한다. 앱에 별도 런타임 의존성은 없다. CI에서 테스트·서명·검증·해시 생성을 수행한다. 서명 비밀은 Git에 넣지 않는다. 영구 키 미설정 시 테스트 서명임을 표시한다.
