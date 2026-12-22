Status: in-progress

# Every app answers at a glance

## User requests verbatim

> 전체 앱들 각각 리뷰하고 ui 개선해줘 최초 내 지시부터 /zworkflow:using-intentfirst 로 생각해주고 뭘 더 작업해야할지 개선하고 배포까지 진행

> 왜 3단계나 필요함 … 그냥 휴대폰에서 수락만 하면 되게 해줘

> 2. 맥앱으로 연결된 상태에서는 휴대폰 상태에 관계없이 일정한 속도가 나도록 해줘. (휴대폰 앱에서 설정할수 있도록 하든가 (슬립모드로 안가게 하든 뭐든))

> 똑같이 zrelay가 연 wifi를 다른 휴대폰에서도 연결해서 그냥 최소한의 인증으로 디폴트 http랑 https 작동하게 해달라고

> 에러도 나면 명확히 표시하고

## Intent

- I1 Connect once and forget it. Speed does not depend on the state of the phone.
- I2 Accepting on the phone is the only decision a person has to make.
- I3 When something fails, the screen names the place and the next step.
- I4 Another phone uses the web without installing anything, with as few steps as Android and iOS allow.
- I5 Screens look finished: one purpose per screen, one primary action, no walls of text.

## Rules for every surface

1. The first screen answers, in this order: does it work, what do I do next, who is connected.
2. One primary action per state. Actions that cannot apply are not shown.
3. At most three steps on a screen, one short sentence each. Explanations, IP addresses, ports, protocols and legal text sit behind a tap, never above the action.
4. Name every state in words and with a symbol. Color alone never carries a state.
5. An error names the hop (phone, Wi-Fi, mobile data, laptop, approval), what happened and one action that fixes it.
6. The same thing has the same name everywhere. Korean: 휴대폰, 노트북, 다른 휴대폰, 승인, 공유, 연결, 끊김, 다시 시도. English: phone, laptop, other phone, allow, share, connected, disconnected, retry.
7. Native controls of the platform, light and dark, 48 dp or 24 px targets, text that scales to 200 percent, screen reader labels.
8. English and Korean carry the same facts. Consent and privacy facts may move behind a tap only where the platform rules allow it, and never disappear.

## Surfaces

| ID | Surface | Main questions it must answer |
|---|---|---|
| S1 | Android app | Is sharing on? How does a device join? Who asks to connect? Why is it slow or off? |
| S2 | Pages served by the phone | What do I do on this device now? Am I allowed yet? Does the web work? |
| S3 | Mac app | See 14. Wording follows rule 6. |
| S4 | Windows app | Same states and words as the Mac app, in one small window and the tray. |
| S5 | Linux app | Same states and words as the Mac app, in one small window. |

## T60 · Steady speed while the phone rests

- A setting on the phone, **Keep the connection fast**, on by default while a laptop uses All apps. It holds the Wi-Fi lock that the platform offers for low latency.
- A second choice, **Keep the screen on, dimmed**, off by default. While sharing it shows a dark screen at minimum brightness and prevents sleep. A tap returns to the app. State the battery cost in one sentence.
- Both end with sharing. Neither changes system settings.

## Verification

Render or run every state of every surface in both languages, light and dark. A person who has not seen the product reads only the first screen and says what it is, whether it works and what to do next. Physical phones, carriers and OEM behavior are reported separately.
