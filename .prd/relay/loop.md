Status: in-progress

## R3 · 실제 단말에서 확인할 항목

2026-12-17 | 기준 브랜치 main | [에뮬레이터와 자동 빌드 검증 기록](loop.done.md)

| ID | Status | 범위 | 브랜치와 워크트리 | 검증 |
|---|---|---|---|---|
| G1 | 🚪 | 실제 단말 | main · 저장소 루트 | 고정 Wi-Fi와 잠금 중 실기기 전송, 복수 노트북에서 연결 확인 |

1. 실기기에서 모바일 데이터를 켜고 zRelay의 Wi-Fi를 연다. 노트북 두 대의 IP를 각각 확인하고, 승인 전에는 웹 중계가 거부되는지 확인한다.
2. 각각 승인한 뒤 HTTP·HTTPS를 열고 두 주소의 전송량을 비교한다. 하나만 차단해 다른 기기의 웹 접속이 유지되는지 확인한다.
3. 공유 종료 후 노트북의 프록시를 원복한다. 다음 세션에서 이전 승인이 사라졌는지 확인한다.
4. Wi-Fi Direct 모드에서 이름과 암호가 공유 재시작 후에도 유지되는지, 암호 변경 후에는 이전 암호로 접속되지 않는지 확인한다.
5. 화면을 잠그고 실제 모바일 데이터로 전송한다. 잠금 직후, 2분 후, 30분 후에 연결과 절전 상태를 기록한다. 실제 단말이 없어 이 항목은 열어 둔다.

노트북에서 Connect를 실행해 휴대전화를 등록한 다음, 별도 창에서 `-check 2m`과 `-check 30m`으로 잠금 중 서명된 응답을 확인한다. 기기와의 통신은 모바일 인터넷 전송과 따로 점검한다. 통신사 과금 분류는 앱에서 검증할 수 없다.

프리뷰 5 실기기 확인에서는 폰에서 열린 사이트와 같은 주소를 맥에서 새로 열고 요청·연결·응답 수와 실패 단계를 비교한다. 같은 사이트를 Connect가 연 전용 창에서도 비교한다. [웹 연결 검증 기준](../05-web.md)

## R9 · 2026-12-18

| ID | Source | Status | Scope | Branch |
|---|---|---|---|---|
| W16 | 06 T24 | 🟡 | Rewrite the bilingual declaration and research note | main |
| W17 | 06 T25 | 🟡 | Independent concurrent devices | main |
| W18 | 06 T26 | 🟡 | Optional HTTPS checkpoints | main |
| W19 | 06 T27 | 🟡 | Verify the signed private release | main |
| W20 | 06 T28 | 🟡 | English and Korean project entry points | main |
| W21 | 06 T29 | 🟡 | Latency and forwarding | main |
| W22 | 06 T30 | 🟡 | Repeat login and monochrome UI | main |
| W23 | 06 T31 | 🟡 | Technical explanation and demo | main |
