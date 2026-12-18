# 기본 핫스팟이 안 될 때 zRelay로 웹이 열리는 이유

[English](HOW-IT-WORKS.md) · [노트북 연결](CONNECT.md#첫-연결) · [연결 진단](CONNECT.md#승인했는데-사이트가-안-열릴-때)

휴대폰에서는 사이트가 열리는데 기본 핫스팟에 연결한 노트북에서는 열리지 않을 때가 있습니다. **zRelay를 쓰면 휴대폰 앱이 노트북 브라우저의 요청을 받아 사이트에 직접 연결합니다.** 기본 핫스팟 경로에 문제가 있어도 휴대폰 앱에서 인터넷을 쓸 수 있다면 이 방법으로 웹에 접속할 수 있습니다. 어느 데이터 한도에서 차감됐는지는 통신사의 집계로 확인해야 합니다.

## 누가 사이트에 연결하나

| 구분 | 안드로이드 기본 핫스팟 | zRelay 기본 설정 |
|---|---|---|
| 노트북 | 사이트에 TCP 연결을 엽니다. | 휴대폰의 프록시에 TCP 연결을 엽니다. |
| 휴대폰 | 노트북의 IP 패킷을 전달합니다. IPv4에서는 주소를 변환합니다. | 노트북과의 연결을 받고 사이트에 별도의 TCP 연결을 엽니다. |
| 적용 범위 | 핫스팟을 인터넷 연결에 쓰는 앱 | 프록시 설정을 따르는 앱의 외부 HTTPS 연결(443번 포트) |

안드로이드의 [테더링 문서](https://source.android.com/docs/core/ota/modular-system/tethering)에서 기본 핫스팟의 주소 변환 방식을 확인할 수 있습니다. zRelay는 [Wi-Fi Direct](../app/src/main/java/ai/twolab/relay/DirectGroup.java)로 노트북과 휴대폰을 연결합니다. 노트북에서는 PAC 주소를 사용하거나 프록시를 직접 설정합니다. 승인한 노트북에서는 인터넷 연결 전에도 전용 Wi-Fi로 [휴대폰에서 Connect를 받을 수 있습니다](PROXY-SETUP.ko.md). **프록시 자동 검색**을 켜면 Connect가 등록한 휴대폰의 응답 서명을 확인하고 macOS, Windows, Linux에서 [전용 브라우저 창에 프록시를 설정](../desktop/os_browser.go)합니다. 전용망의 안내 페이지는 HTTP로 열립니다. 외부 사이트에 일반 HTTP 80번 포트로 연결하려면 휴대폰에서 별도로 켜야 합니다. 이 웹 모드에서는 프록시를 따르는 통신만 중계합니다. SSH로 Git을 쓰거나 UDP를 보내는 앱을 연결하려면 [전체 터널](CONNECT.md#전체-터널)을 선택하세요.

## HTTPS 페이지 하나를 열 때 생기는 두 개의 TCP 연결

```mermaid
sequenceDiagram
    participant B as 노트북 브라우저
    participant P as 휴대폰의 zRelay
    participant N as 안드로이드 네트워크
    participant W as 웹사이트
    B->>P: CONNECT example.com:443
    P->>P: 노트북 승인과 한도 확인
    P->>N: 기본 연결망에서 도메인 조회
    N-->>P: 주소 목록
    P->>W: 허용한 주소에 TCP 연결 시도
    alt TCP 연결 성공
        P-->>B: 200 Connection Established
        B->>W: 터널을 통해 TLS 연결
        W-->>B: 터널을 통해 암호화된 응답 전달
    else TCP 연결 실패
        P-->>B: 502 Bad Gateway
    end
```

[RelayService](../app/src/main/java/ai/twolab/relay/RelayService.java)는 안드로이드에 앱의 [기본 연결망](https://developer.android.com/reference/android/net/ConnectivityManager#getActiveNetwork())을 묻습니다. 모바일 데이터, Wi-Fi, VPN 중 현재 선택된 [네트워크](https://developer.android.com/reference/android/net/Network)에서 도메인 주소를 조회하고 외부 연결을 엽니다. [Upstream](../app/src/main/java/ai/twolab/relay/Upstream.java)은 주소를 하나씩 검사합니다. IPv4와 IPv6를 모두 쓸 수 있고 첫 TCP 연결이 225ms 안에 끝나지 않으면 다른 쪽 연결도 시도할 수 있습니다. 실제 요청 데이터는 먼저 성공한 연결로만 보냅니다.

[LocalProxy](../app/src/main/java/ai/twolab/relay/LocalProxy.java)는 [HTTP CONNECT 표준 제9.3.6절](https://www.rfc-editor.org/rfc/rfc9110.html#section-9.3.6)에 따라 터널을 엽니다. 프록시는 접속할 호스트와 포트를 알 수 있습니다. 터널이 열리면 브라우저가 사이트의 인증서를 검증하고 zRelay는 암호화된 데이터를 양쪽으로 전달합니다. 일반 HTTP에는 이런 암호화가 없습니다.

**승인**은 휴대폰이 노트북의 사용을 허락했다는 뜻입니다. **CONNECT 200**은 터널이 열렸다는 뜻이고 사이트의 HTTP 응답은 그 뒤에 옵니다. **CONNECT 502**가 나오면 [노트북별 진단 수치](CONNECT.md#승인했는데-사이트가-안-열릴-때)에서 도메인 조회 실패, 허용 주소 없음, 외부 연결 실패를 구분할 수 있습니다.

## 전체 터널을 켜면 달라지는 점

**설정 → 프록시 → 전체 터널**을 켜면 승인된 모든 IP에서 공개 인터넷의 TCP·UDP 포트에 연결할 수 있습니다. 노트북에서 Connect를 `-full` 옵션으로 실행하고 관리자가 동의하면 가상 네트워크 인터페이스를 만들고 경로와 DNS를 변경합니다. 휴대폰은 노트북의 승인 상태를 확인하며 Connect는 등록된 휴대폰의 공개 키로 검색 응답의 서명을 확인합니다.

| 통신 | 전달 방식 |
|---|---|
| TCP | [Connect](../desktop/tunnel_relay.go)가 목적지별로 휴대폰에 HTTP CONNECT 연결을 엽니다. 공개 포트 1~65535번을 지원하므로 SSH 22번도 포함됩니다. TLS와 SSH는 양 끝에서 암호화됩니다. 이 모드에서는 웹용 HTTP 스위치를 꺼도 80번 포트로 가는 평문 통신은 허용됩니다. |
| UDP | 승인 후 Connect가 로컬 HTTP로 세션 토큰을 요청합니다. [휴대폰](../app/src/main/java/ai/twolab/relay/TunnelDatagrams.java)은 발신자와 토큰을 확인하고 공개 주소와 포트로 데이터그램을 보냅니다. 응답은 요청을 보낸 쪽으로 돌려줍니다. |
| DNS | 노트북의 DNS 요청을 터널로 보냅니다. 기본 서버는 [Cloudflare의 1.1.1.1](https://developers.cloudflare.com/1.1.1.1/privacy/public-dns-resolver/)입니다. `-dns`로 다른 DNS 서버의 공인 IPv4 주소를 지정할 수 있습니다. 자체 DNS 설정을 쓰는 앱도 있습니다. |
| IPv4 핑 | [Android](../app/src/main/java/ai/twolab/relay/AndroidTunnelUplink.java)에서 `SOCK_DGRAM` 핑 소켓으로 실제 ICMP 에코 요청을 보냅니다. 휴대폰 정책이나 회선, 목적지에 따라 응답을 받지 못할 수 있습니다. 다른 ICMP 동작은 지원하지 않습니다. |

중계 대상에서 사설 주소는 제외하며 외부에서 들어오는 포트 포워딩은 제공하지 않습니다. 노트북에 로컬 경로가 있으면 근처 기기로 직접 연결될 수 있습니다. 실제 동작은 라우팅, 드라이버와 휴대폰의 인터넷 연결에 따라 달라집니다. 세션 토큰은 접근 여부를 확인하며 내용을 암호화하지 않습니다. 전용 Wi-Fi 구간에 VPN 암호화가 추가되거나 다른 인터페이스를 통한 통신이 차단되지는 않습니다.

## 공유 데이터가 차감될까

[SKT 베스트 109(유튜브 프리미엄)](https://m.tworld.co.kr/product/callplan?prod_id=NA00009801)는 기본 데이터 무제한과 공유·테더링 통합 한도 100GB를 명시합니다. 데이터 선물이나 함께쓰기 등도 같은 한도에 포함됩니다. 휴대폰 앱에서 별도 연결을 열어도 통신사의 사용량 분류는 zRelay가 결정할 수 없습니다. 요금제 조건은 그대로 적용되며 한도 소진 후 접속 여부는 검증되지 않았습니다.

현재 설정을 유지한 채 한도가 남아 있을 때 평소 하던 작업으로 확인할 수 있습니다.

1. zRelay에 **휴대전화 연결망 · 모바일 데이터**가 표시되는지 확인합니다. 다른 기기의 사용이 적은 시간에 시각과 T world의 공유 가능 잔량, 해당 노트북의 **받음**과 **보냄**을 기록합니다.
2. 프록시를 설정한 브라우저에서 평소 작업을 잠깐 진행합니다. 공유를 재시작하지 않은 상태에서 노트북의 두 수치가 얼마나 늘었는지 확인합니다.
3. 작업 직후와 시간이 지난 뒤에 T world를 새로고침해 잔량을 비교합니다. 다른 기기의 사용량, 집계 지연, 표시 단위에 따른 반올림을 함께 고려합니다.

**가상의 예시입니다.** 공유 60GB, 공유 가능 40GB가 표시됐다면 통합 한도는 100GB입니다. 나중에 잔량이 39.98GB로 보이면 화면상 차이는 약 20MB입니다. 그 수치만으로 어느 앱이 쓴 데이터인지 특정할 수 없습니다. 잔량이 그대로여도 반올림이나 집계 지연의 영향일 수 있습니다. zRelay는 프록시를 통과한 바이트를 세므로 통신사 수치와 차이가 날 수 있습니다. 확인을 위해 대용량 파일을 받거나 한도를 소진할 필요는 없습니다.

## 파일을 전송할 때

zRelay는 방향별로 초반 32 KiB 이상을 일반 방식으로 보낸 뒤, 지원되는 연결에서 소켓과 소켓 사이에 커널 파이프를 둡니다. 전송 본문을 매번 자바 배열로 읽어 올 필요가 줄어듭니다. ARM64에서는 이 구간을 어셈블리로 처리합니다. 운영체제 내부나 장치에서도 복사가 전혀 없다고 보장할 수는 없습니다.

앱에서 세션 한도를 설정하면 전송 전에 남은 바이트를 확인하도록 일반 방식을 유지합니다. 이 설정은 통신사의 데이터 분류를 바꾸지 않습니다. [데이터 전송 경로와 제약](PERFORMANCE.md#data-path)
