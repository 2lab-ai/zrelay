Status: in-progress

# Less on every screen

## User requests verbatim

> 그리고 안드로이드앱 화면에 너무 아무것도 안보임 현재 공유가 어ㄸ허게 되고 있는지 누가 데이터를 쓰고 있는지는 최대한 모던하고 미니멀하게 보여줘야함 지금은 네트워크가 잘 작동하는지 데이터를 쓰는지도 확인 불가능함

> 절전예외앱에 zrelay가 안나옴 … 이거 처음 설치할때만 나오고 추가 한다음에 이게 자동으로 꺼지고 다시는 안나오는듯함

> 다음 deslop-ui로 스킬만들고 이 내용대로 개선해줘

> 맥앱에 자세한 네트워크 상태 확인하는 내용 추가해줘 디폴트 아이콘으로도 클릭하지 않고 한번에 알수 있고 그리고 메뉴에서 누르면 아주 시발 자세하게 네트워크가 어ㄸ허게 작동되고 얼마나 정상적인지 확인할수 있도록 해줘

> 3. 맥앱에서는 핑을 어떻게든 이 상태를 표시해줬으면 좋겠음

The rules of the deslop-ui skill apply to every surface of [15](15-app-screens.md). Where this file and 15 differ, this file wins. The states, the recovery and the words for each problem in [14](14-mac-recovery-and-status.md) and [16](16-desktop-recovery.md) stay.

## Decisions for every surface

1. **Title.** The state in a few words. No second fact in the title: **Connected** / **연결됨**. The exception gets its own title: **Only the browser is connected** / **브라우저만 연결됨**.
2. **One sentence below it, only if the person has to act or would do something wrong without it.** A state that is fine has no sentence.
3. **Each fact once.** A problem replaces the normal state line. It does not stand above it.
4. **No joined words.** No ` · `, ` | ` or ` / ` between facts, no eyebrow line above a title, no all caps. Two facts are two elements.
5. **The path (laptop, phone, internet) is shown while connected, and while reconnecting if the place is known.** Not in any other state: a problem has its place in the title. A place that is fine has its symbol and no word. A broken place has a word only if the title does not say it. Screen readers always get the word. An exception has one mark: on the path if the view has one, otherwise before the title. A place that zRelay reconnects by itself is orange, a silent one is red.
6. **Deleted everywhere**, except where a surface below asks for it: steppers, time since connect or loss, “n seconds ago”, number of connections, number of devices, dashes for missing values, zero rates, decorative icons, captions of charts.
7. **Explanations sit behind an info control** next to the thing that they explain: a tooltip on Mac, Windows and Linux, a tap on the phone, a closed disclosure on a page.
8. **One filled button per view.** Cancel, Disconnect and Stop sharing are never filled. Two equal choices are both unfilled.
9. **Values to compare** are the device code and the IP, with the same two labels on both screens: **Device code** / **기기 코드** and **IP**. One sentence: allow only if both match.
10. **Kept because law, consent or safety needs it:** every fact of the sharing notice and the privacy text, that the permission also covers reconnecting until Disconnect, that the phone stays unlocked with the dimmed screen, that remembering a Mac stores its key.

## S1 · Phone

- **Off:** title and **Start sharing**. No slogan, no icon, no explanation.
- **Sharing** answers three questions without a tap: does it work, how fast is it, and who uses it.
  - Download and upload now, as the two large numbers, with the last minute of both on one scale. Only while a device is connected.
  - **Internet**: **Good** / **정상**, **Slow** / **느림**, **No reply** / **응답 없음** with the usual time of a first answer, or **Connected** / **연결됨** if nothing moves. If nothing moves and Android itself could not reach the internet, **Not confirmed** / **확인 안 됨**. One site that is slow or gone does not count: it takes three answers for a time, and questions to three places without anything that arrives for 5 seconds for **No reply**. Every DNS question is a place of its own, because one server gets them all. A connection that does not open is such a question. One that opens answers only that question: its data can still wait. A connection of a laptop that is refused is answered too.
  - What this session used, or the limit with **Add 1 GB**. It includes what was used before the Wi-Fi reopened, which a device row does not.
  - Then the devices, the two ways to add one and **Stop sharing**.
- **A device row:** its name and a word for the exception: web only, blocked. With several devices also what each used, and its rates while it moves something. With one device the lines above say that already. IP and code are in its sheet.
- **The dimmed screen** has the same two rates.
- These values come from traffic that the phone carries anyway. The phone contacts nobody for them. An answer counts from the first data of a connection to the first reply, because phones send a TCP handshake and a ping ahead of waiting data.
- **Battery saving:** one switch, **Exempt from battery saving** / **절전 예외**, that shows what Android says. If it is off while sharing should go on with the screen locked, Android asks once until sharing ends, also if the Wi-Fi reopens, and the home screen keeps the button. Taking the exemption back is possible only in Android’s settings, so the switch opens them.
- **A request fills the view.** The rest of the home screen returns after the answer.
- **A problem:** what is wrong, one sentence, one button.
- **Settings:** a row is a name and its control. The explanation is behind info. No technical names: the switch for kernel transfer is **Faster file transfers** / **빠른 파일 전송**. The built-in speed comparison goes away.
- **Add a device:** the code first, then at most three short steps.

## S2 · Pages

- Headline, one sentence, then the value or the button. No stepper, no page label, no footnote that repeats.
- Steps for the device that opened the page. Other devices and the PAC address are in one closed disclosure.
- The connection record is offered only when something is wrong.

## S3–S5 · Laptop apps

| State | Title | Sentence | Buttons |
|---|---|---|---|
| Idle | Not connected / 연결 안 됨 | Join this laptop to the phone’s Wi-Fi first. / 먼저 이 노트북을 휴대폰 Wi-Fi에 연결하세요. None on the Mac, which can join by scanning the QR code. | Connect |
| Searching | Looking for your phone / 휴대폰 찾는 중 | none | Cancel |
| Not found | Phone not found / 휴대폰을 찾지 못함 | what to turn on or join | Retry, Cancel, Pair another phone |
| Waiting for the answer | Allow on your phone / 휴대폰에서 승인하세요 | allow only if both match | Cancel |
| Permission prompt | Allow zRelay-Connect / zRelay-Connect를 허용하세요 | The permission lasts until you disconnect. / 허용한 권한은 연결을 해제할 때까지 유지됩니다. | Cancel |
| Setting up | Connecting / 연결 중 | none, or the sentence above while the system can still ask | Cancel |
| Connected | Connected / 연결됨 | none | Disconnect |
| Slow | Slow / 느림 | the phone setting that helps, or a better mobile signal if the Internet is the slow place | Disconnect |
| Crowded | Too many connections / 연결이 너무 많음 | pause apps that use a lot of traffic | Disconnect |
| Silent phone | Phone is not replying / 휴대폰 응답 없음 | none | Disconnect |
| Reconnecting | Reconnecting / 다시 연결 중 | the reason, if the person can remove it | Cancel, later Retry |
| Problem | what is wrong | what to do | the one action |

- One label for every retry button: **Retry** / **다시 시도**.
- The Windows app is complete. It gets no further updates. Changes to the engine still have to build and pass its tests.
- Windows can open its prompt minimized. After ten seconds the title is **Click the shield on the taskbar** / **작업 표시줄의 방패를 누르세요**.
- The dominant element while connected is the response time in ms. The Mac menu also keeps its small chart. Rates are in the Mac details window.
- The Mac details window keeps the measurements that the user asked for. It loses explanations, repeated values and captions.

## Checks

- A test on each surface fails for a joined, visible text, for more than one filled button, and for a sentence in a state that has none.
- Renders of every state before and after, side by side, in both languages, light and dark, with text at 200 percent.
- The words of the surfaces, their guides and the engine still agree.
