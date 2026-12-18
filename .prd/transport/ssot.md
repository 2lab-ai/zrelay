# 의도와 결정

## SSOT-LIST

~~~json
"2lab-ai/zRelay 참고하고 다음의 기능 추가해줘 \n\n지금은 http, https만  프락시 하고 있는제 모든 tcp, udp 포트 사용할수 있게 해주고 icmp도 사용할수 있도록 구현해줘 "
~~~

작업 지침은 2lab-ai/soma-work의 using-dotprd, using-epic-tasks, using-intentfirst를 따른다.

~~~text
스킬들 못찾으면 2lab-ai/soma-work에서 찾으면됨
~~~

## INTENT-LIST · INTENT-TASK-TREE

- I1 — 웹 외의 앱에서도 휴대전화 인터넷을 사용한다(추론). I1.1 ← T1 [build] [rev] 모든 TCP 포트 #2. I1.2 ← T2 [build] [rev] 모든 UDP 포트와 로컬 포트 전달 #3, #2에 의존한다.
- I2 — ICMP로 도달 여부를 확인한다(추론). I2.1 ← T3 [build] [rev] ICMP Echo #4, #3에 의존한다.
- I1.3 ← (intent-derived) [reuse] [rev] 기존 기기 승인, 주소 검사, 한도와 차단을 유지한다.

## 범위

T1과 T2는 첫 지시의 ‘모든 tcp, udp 포트’, T3은 ‘icmp도 사용할수 있도록’에서 가져왔다. 두 번째 지시는 작업 지침 위치를 보완한다. #1의 계약을 따른다. 브라우저 설정만 바꾸면 UDP와 ICMP가 전달되지 않으므로 Connect에 선택형 명령을 추가한다. ICMP 범위는 실제 Echo 요청과 응답이다. 임의의 시스템 경로 변경은 하지 않는다.

## 추가 지시 · 2026-12-18

~~~text
작업 진행
~~~

~~~text
작업 이어서 진행
~~~

두 지시 모두 T1–T3와 I1–I2의 범위와 의존성을 유지한다.
