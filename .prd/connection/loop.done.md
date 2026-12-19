# 연결 상태와 복구 검증

## R1 — closed

- measured 5✅ 0🟡 0🔴 1🚪 0⚫ · closed rows W1–W5 · G1 실기기 확인은 별도로 유지한다.

### Closed rows

| ID | Source | Status | 확인 범위 | 근거 |
|---|---|---|---|---|
| W1 | T1 | ✅ | 저장소 설정 재조회 | 외부 기여자 전체 Actions 승인 필요, Secret Protection 활성화. Push protection은 별도 설정이다. |
| W2 | T3 | ✅ | 기본망 공백과 복구 | LinkGuardTest에서 일시적인 손실, 새 기본망, 네트워크 차단·해제, 정지, 오래된 콜백을 검사했다. |
| W3 | T3 | ✅ | 터널 복구와 종료 | TestTunnelRecoveryBounds, TestTunnelRecoveryCancelled, TestWatchDeadHelperAndExplicitRetry, TestChallengeFailurePolicy가 종료와 승인 검사를 포함해 통과했다. |
| W4 | T2 | ✅ | 분할 전송과 수용량 | TestPacketFlowHeadroom, TestPacketMedia, TestPacketLargeDatagram과 TestStreamWindow가 통과했다. 모의 HTTPS·UDP와 전용 창의 수명 검증이다. |
| W5 | T4 | ✅ | Mac 메뉴와 실제 망 검사 | [한·영 렌더링](https://github.com/2lab-ai/zrelay/actions/runs/50471148035)에서 상태 막대 138×20, 메뉴 영역 316×113, [실제 HTTPS 및 인터페이스 검사](https://github.com/2lab-ai/zrelay/actions/runs/50471333945/job/155732893150)에서 두 주소 응답과 전송량 샘플을 확인했다. |

### R1 측정

호스트에서 정책, 승인, 중계, 복구, 패키징, 경쟁 상태를 검사했다. Mac 러너에서 시스템 기본 경로를 쓰는 Tailscale 연결의 제어 서버 응답과 경로 복원 시간을 분리해 측정했다. [게이트웨이 확인](https://github.com/2lab-ai/zrelay/actions/runs/50471511942)에서는 SystemDial HTTPS 200과 인터페이스 복원이 3회 연속 통과했다. 실기기 잠금, 실제 플레이어·피어 연결 결과는 포함하지 않는다.

## R2 — closed

- measured 4✅ 0🟡 0🔴 1🚪 0⚫ · closed rows W6–W9 · G1 실기기 확인은 계속 열어 둔다.

### Closed rows

| ID | Source | Status | 확인 범위 | 근거 |
|---|---|---|---|---|
| W6 | T5 | ✅ | 동일 세션 내 Mac 경로 복원과 UDP 복구 | TestFastRouteRepair, TestPrimaryRepairBudget, TestManualRefreshControl로 복구 범위와 승인·중단을 확인했다. |
| W7 | T5 | ✅ | 이전 망 UDP 정리와 중계 수명 | UdpRelayTest와 TestPacketUDPReset, TestPacketUDPPressure, TestPacketUDPBlockedUpload에서 기존 TCP, 역방향 수신 및 중계 취소를 검사했다. |
| W8 | T5 | ✅ | 개별 피어 응답과 휴대전화 응답 분리 | TestLocalLatencyRequiresFreshApproval과 [Mac 앱 자체 검사](https://github.com/2lab-ai/zrelay/actions/runs/50473026587)에서 승인 상태, 주소와 결과 해석을 확인했다. |
| W9 | T6 | ✅ | 긴 응답 표시와 세션 시작 제한 | 10.132초 응답 예시의 밀리초 변환을 확인했다. TestNumericUDPHandshakeStall에서 숫자 주소의 초기 설정이 멎으면 3초 후 취소하고 새 연결을 수립했다. |

모의 서버가 초기 응답을 10.1초 늦춘 경우 기존 구현은 뒤늦게 첫 데이터를 보냈고 변경 후에는 보내지 않았다. 이 실험은 Tailscale 피어 지연의 원인이나 개선 폭을 입증하지 않는다.
