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
6. The same thing has the same name everywhere. Korean: 휴대폰, 노트북, 다른 휴대폰, 승인, 공유, 연결, 끊김, 다시 시도. English: phone, laptop, other phone, allow, share, connected, disconnected, retry. Text for people says what happens, for example “휴대폰이 대신 보내고 받아요”. It does not say 휴대전화, 게스트, 중계 or guest.
7. Native controls of the platform, light and dark, 48 dp or 24 px targets, text that scales to 200 percent, screen reader labels.
8. English and Korean carry the same facts. Consent and privacy facts may move behind a tap only where the platform rules allow it, and never disappear.

## Surfaces

| ID | Surface | Main questions it must answer |
|---|---|---|
| S1 | Android app | Is sharing on? How does a device join? Who asks to connect? Why is it slow or off? |
| S2 | Pages served by the phone | What do I do on this device now? Am I allowed yet? Does the web work? |
| S3 | Mac app | See 14. Wording follows rule 6. |
| S4 | Windows app | Same states and words as the Mac app, in one small window and the tray. Closing or minimizing the window keeps the connection. **Quit zRelay** ends it. |
| S5 | Linux app | Same states and words as the Mac app, in one small window. |

## Names

Guides, release notes and messages use these names. The app is the source.

| Place | English | Korean |
|---|---|---|
| Start and stop | Start sharing, Stop sharing | 공유 시작, 공유 종료 |
| Consent | Before you share, Agree and start | 공유하기 전에, 동의하고 시작 |
| Home screen | Sharing is off, Starting, Sharing, Paused, Checking, No internet | 공유 꺼짐, 시작하는 중, 공유 중, 일시정지, 확인 중, 인터넷 없음 |
| Add a device | Laptop, Other phone | 노트북, 다른 휴대폰 |
| A request | Approval needed, Allow once, Allow web, Remember and allow, Block | 승인이 필요해요, 한 번 승인, 웹 승인, 기억하고 승인, 차단 |
| For setups without the code | Wi-Fi password and addresses, Phone code | Wi-Fi 암호와 주소, 휴대폰 코드 |
| Settings | Speed and battery, Who may connect, Data limit, Wi-Fi name and password, Language, Advanced | 속도와 배터리, 연결할 수 있는 기기, 데이터 한도, Wi-Fi 이름과 암호, 언어, 고급 |
| Every app on a laptop | All apps on laptops | 노트북의 모든 앱 |
| Served pages | Ask again, Retry, Connection record | 다시 요청, 다시 시도, 연결 기록 |
| Windows | Connect, Retry, Retry now, Pair another phone, Disconnect | 연결, 다시 시도, 지금 다시 시도, 다른 휴대폰 등록, 연결 해제 |

## T60 · Steady speed while the phone rests

- One setting, **Keep the screen on, dimmed**, off by default. It is in Settings and, while a laptop is connected, on the home screen. It prevents the slowdown that comes with a screen that is off.
- After 20 seconds without a touch the screen is almost black at the lowest brightness. A tap returns to the app. The setting says that it uses more battery and that the phone stays unlocked.
- It applies at once, ends with sharing and changes no system setting.
- There is no setting for a Wi-Fi lock, because Android gives a Wi-Fi lock no effect while the phone is not connected to a Wi-Fi network (`WifiLockManager.getStrongestLockMode`), and sharing starts by leaving that network.
- The gain is not measured on a phone yet. Do not state one.

## T61 · From sharing to a connected device

1. **Start sharing** → the notice, once → the permission of Android → the private Wi-Fi. If the phone is on another Wi-Fi, Android’s settings open and sharing continues by itself after **Disconnect**.
2. **Add a device** → **Laptop** or **Other phone** → one code. The screen follows the device: waiting, joined, asking, connected.
3. The request shows the code and the IP to compare, or the IP alone for the web. A notification opens the request and never answers it.
4. A phone without the app sets the Wi-Fi proxy once by hand. The screen and the `/guest` page show the two values. An expired request offers **Ask again**.

The notice returns when the choice of what to share changes, when the permission is missing, or when the notice gains a fact. `SharingNotice.version` carries this. New words for the same facts do not ask again.

## Verification

| Surface | Checked by a test | Checked by eye |
|---|---|---|
| S1 | `HomeStateTest`: phases, order of requests, every problem with its place, words and action in both languages. `SharingNoticeTest` and `play-consent-test.sh`: every fact of the notice, and who is asked again. | Every screen on an emulator or phone, both languages, light and dark, text at 200 percent. The repository renders no Android screen. |
| S2 | `PlayPortalTest`: every view of both pages has one headline, one sentence of help and at most one main action, in both languages. `GuestScopeTest`: error pages. | The pages in a phone and a laptop browser |
| S3 | `--self-test` of the app | Renders of every state from `ui/macos/build.sh` with `ZRELAY_UI_FIXTURES` |
| S4 | `desktop/cmd/zrelay-ui`: every state in both languages, one main action, contrast, room for the text, and the same words in the guide | Renders of the Windows job, artifact `windows-ui-renders` |
| S5 | `--self-test` of the app in both languages | The window in a desktop session |

A person who has not seen the product reads only the first screen and says what it is, whether it works and what to do next. Physical phones, carriers and OEM behavior are reported separately.
