Status: in-progress

## R3 · 실제 단말에서 확인할 항목

2026-12-17 | 기준 브랜치 main | [에뮬레이터와 자동 빌드 검증 기록](loop.done.md)

| ID | Status | 범위 | 브랜치와 워크트리 | 검증 |
|---|---|---|---|---|
| G1 | 🚪 | 실제 단말 | main · 저장소 루트 | 노트북 두 대에서 연결 확인 |

1. 실기기에서 모바일 데이터를 켜고 zRelay의 Wi-Fi를 연다. 노트북 두 대의 IP를 각각 확인하고, 승인 전에는 웹 중계가 거부되는지 확인한다.
2. 각각 승인한 뒤 HTTP·HTTPS를 열고 두 주소의 전송량을 비교한다. 하나만 차단해 다른 기기의 웹 접속이 유지되는지 확인한다.
3. 공유 종료 후 노트북의 프록시를 원복한다. 다음 세션에서 이전 승인이 사라졌는지 확인한다.

통신사 과금 분류는 앱에서 검증할 수 없다.

## R4 · Public preview

| ID | Status | Scope | Branch | Proof |
|---|---|---|---|---|
| W4 | 🟡 | Discovery, approval page and laptop companion | main | protocol, replay, browser scoping |
| W5 | 🟡 | Settings, languages and client policy | main | Android and socket tests |
| W6 | 🟡 | Rights, project comparison and throughput | main | docs and live benchmark |
| G3 | 🟡 | Public MIT preview | main | downloadable assets and checksums |
