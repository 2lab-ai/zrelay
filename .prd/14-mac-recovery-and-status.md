Status: in-progress

# Mac recovery without a password, and status at a glance

## User requests verbatim

> 1. 자꾸 끊겨. 되긴하는데 주기적으로 맥에 있는 툴에서 리컨넥트해야함

> 맥앱에 자세한 네트워크 상태 확인하는 내용 추가해줘 디폴트 아이콘으로도 클릭하지 않고 한번에 알수 있고 그리고 메뉴에서 누르면 아주 시발 자세하게 네트워크가 어ㄸ허게 작동되고 얼마나 정상적인지 확인할수 있도록 해줘

> 3. 맥앱에서는 핑을 어떻게든 이 상태를 표시해줬으면 좋겠음 핑이 너무 심각함

> 맥 앱이 너무 흉직해 ui 연구해서 개선해줘 … 그리고 맥북 노치에 가려져서 안보일수 있으니까 대책 마련해줘

> 이거 끊기고 인터넷은ㅌ 되는데 테일스케일쪽만 끊기는 경우가 생기는데 이거 자동으로 접속 복구 되도록해줘 … 지금은 이거 직접 재접속 버튼 누르고 암호 눌러야 다시 테일스케일 iq-64에 연결됨

## Contract

[20](20-mac-one-password.md) replaces the administrator prompt of a session by one for the Mac. The rest holds for each helper.

One administrator prompt covers one Connect session with one phone identity. Interruptions inside that session recover without a prompt and without a click.

- The authorized helper outlives a tunnel. When the tunnel ends it removes routes, DNS and the TUN device, reports `lost`, and waits on the same control connection. Closing that connection ends the helper.
- The app may ask the waiting helper to resume. The request names a phone endpoint, session and local link. The helper accepts it only for the public key pin authorized at launch, resolves the link itself, and requires a fresh signed approval from the phone before it touches routes. It accepts no shell text, path or route instruction.
- A different pin needs a new helper and a new administrator prompt. A denied approval, a cancelled administrator prompt, a wrong QR phone, a bad code or a failed rollback stops automatic retry and shows the reason.
- A lost link, a slow phone or a missing reply never stops automatic retry.

## Vertical traces

### T50 · The phone goes out of range and returns

0. Menu shows **Connected** → **Reconnecting** → **Connected**. No dialog.
1. Helper tick (`tunnelHost.serve`) → `timedProof` fails → consecutive misses reach the limit → tunnel ends → rollback → `lost`. While a tunnel is up, only the helper judges the phone and the local link. The menu judges the helper: a closed connection ends the session at once, and 30 seconds without link statistics, not counting sleep, take the tunnel down.
2. `startNetworkHelper` control loop → `helperEvents` → `macMenu.connect` → `watchMac` marks the attempt recoverable, clears `current`, keeps the helper handle and searches.
3. Discovery reply with the same pin → register → signed approval → `resume` request {endpoint, session, local, index} → helper pin check → `networks()` link check → `approvalProof` → TUN → routes → DNS → `ready` → UI `tunnel`.
4. Errors: a request with another pin, launch nonce or link → `refused`, and a running tunnel stays as it is. Other pin → new helper path. No approval → **Allow on your phone**. Route conflict → `failure routes`, helper keeps waiting, retry with backoff.

### T51 · Internet works and Tailscale does not

- Tailscale binds to the interface that owns the IPv4 default route. The Mac app therefore always asks for the temporary IPv4 default. If the Wi-Fi gateway is not the phone (for example Ethernet is active) the helper continues with split routes and reports `primary=false`. The menu then says that Tailscale may not use the phone.
- If the temporary default disappears while the tunnel is up, install it again in place. Do not end the tunnel for it.
- The app never runs `tailscale up`, `down`, `set`, `login` or `switch`. It reads status only.

### T52 · The tunnel is up and its path is stalled

- Passive measurement only. The helper records the time from OPEN to READY for TCP and from first query to first reply for DNS on multiplexed streams. It contacts no extra destination.
- An open that the phone does not answer within the laptop's own 20 second limit counts as a sample of 20 seconds. A refusal, a reset, a local capacity error and a cancelled open do not count. The phone resets an unreachable destination after 10 seconds, so a dead destination alone is never a slow sample.
- The path is stalled when the fastest of at least four samples in the last 20 seconds is slower than 2 seconds in three consecutive checks, while the signed phone proof is under 500 ms.
- A busy path is not a stalled one. A check does not count while the tunnel carries 0.5 Mbit/s or more, up and down together, averaged over the same 20 seconds. A tunnel younger than that is judged by its rate so far. A busy period neither starts nor resets the wait below.
- The helper then rebuilds its own tunnel once, without a prompt. Wait 5 minutes before another rebuild and double the wait up to 30 minutes. Reset after 10 healthy minutes. A rebuild must not run when the phone proof is also slow.

### T53 · Status without a click

- The menu bar item shows the relay glyph and the round-trip time in milliseconds. A problem replaces the number with a short mark and keeps the glyph. Monochrome template drawing, readable in light, dark and tinted menu bars.
- Selected Tailscale device ping has priority over the phone response. Text equivalents exist for VoiceOver.

### T54 · The camera housing hides the item

- Detect whether the status item is actually visible. Show nothing extra while it is visible or on a display without a camera housing.
- If it is hidden, first drop the number and use the glyph alone. If it is still hidden, show one small pill directly under the housing, no wider than the housing. The pill can be turned off in the menu and the choice is kept.
- Opening zRelay again from Finder or Spotlight always opens the details window.

### T55 · A panel that answers “where is it broken?”

- While connected, and while zRelay reconnects because the phone is gone, three named hops in order: **Phone**, **Internet**, **Tailscale**. A hop that is fine shows its symbol. Any other hop shows a mark, and a word if the title or the large number does not say it. VoiceOver reads a state word for every hop. Without Tailscale on the Mac there are two hops.
- First screen: the state in a few words, the active round trip as the largest number with a small chart, the hops, and one sentence if the person has to do something. The sentence has its own place, so that a problem moves nothing.
- Rates, byte counts, interface names, flow counts and transport lanes belong in the details window below the summary. Explanations are tooltips.

## Contract tests

| ID | RED on the previous source | Checks |
|---|---|---|
| C1 | one missed proof ends the tunnel | a single miss keeps routes; the limit ends it; rollback runs |
| C2 | `lost` latches `failed` | same pin and session resumes with `launches == 1` |
| C3 | restart of sharing prompts again | same pin, new session resumes with `launches == 1` after a fresh approval |
| C4 | — | another pin never reaches a waiting helper; forged pin, link or session is refused by the helper itself |
| C5 | — | control connection closed while waiting ends the helper with no routes left |
| C6 | lost primary ends the tunnel | primary is reinstalled in place; unavailable primary falls back and reports false |
| C7 | no stall handling | stalled samples rebuild once, back off, and never rebuild on a slow phone proof |
| C8 | `tailscale up` in the app source | no mutating Tailscale command remains |
| C9 | unnamed tiles, icon-only item, permanent pill | renders in both languages and appearances, self-test of the visibility rule, of the words for each line of Connect and against joined text |

## Verification boundary

Host tests and offline renders do not prove recovery on a phone, a carrier or a notched display. Report those separately.
