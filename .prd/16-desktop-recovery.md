Status: in-progress

# Windows, Linux and terminal recovery without another prompt

## User requests verbatim

> 1. 자꾸 끊겨. 되긴하는데 주기적으로 맥에 있는 툴에서 리컨넥트해야함

> 자동으로 접속 복구 되도록해줘 … 지금은 이거 직접 재접속 버튼 누르고 암호 눌러야 다시 … 연결됨

## Contract

The rules of [14](14-mac-recovery-and-status.md) hold for every All apps tunnel of the Windows app, the Linux app and the terminal client on Windows, Linux and macOS.

- One administrator prompt covers one Connect session with one phone key. The authorized helper outlives a tunnel and accepts what it accepts from the Mac menu, nothing more.
- While a tunnel is up, only the helper judges the phone and the local link. Connect judges the helper: a closed control connection ends the session at once. With a window attached, 30 seconds without link statistics take the tunnel down and start recovery. So do 30 seconds in which an authorized helper does not answer a request. Time asleep does not count.
- A lost tunnel is resumed with the same helper as soon as the same phone key answers discovery and signs an approval for this laptop. Waits between attempts double from 1 to 30 seconds. A tunnel that lasted longer than 30 seconds starts over.
- A reason stays on screen. An automatic attempt with an authorized helper shows nothing until the tunnel is up, the phone asks for approval or the reason changes. `connecting` appears for the first attempt, after `r` and when an administrator prompt opens. Another state always follows it.
- The user removes some reasons on this laptop: routes of another VPN, DNS that cannot be set and an adapter that does not start. They are an `error`, and Connect goes on by itself with the same waits. If the link is gone, that is the reason, whatever else failed with it.
- Connect stops and waits for the user after a refused administrator prompt, a phone that blocked this computer, a cleanup that could not be confirmed, or a helper that ended by itself. A helper that did not confirm its cleanup is ended too. If a browser session is on screen when the helper ends, the reason is shown when All apps is due. Another phone key is never contacted before the user pairs it.
- An ended approval does not stop Connect, for example after sharing restarted on the phone, because the user allows the laptop on the phone and has nothing left to do on the laptop. Only the answer “blocked” stops it.
- `r` tries again at once. It keeps an authorized helper and an open prompt. `pair`, `q` and a signal end the helper and confirm cleanup.
- A window owns the standard input of Connect, and closing that input ends the session like `q`. A paired terminal client goes on without input, because it may run in the background. A signal ends it.
- Browser mode, system proxy mode, the login helpers and the Mac menu do not change.

Two cases use a helper for one tunnel only. It ends with its first failed check, and Connect ends it when the link, the replies of the phone or the sharing session are gone. Connect shows the reason once as `error` and waits for `r`. It never opens another administrator prompt by itself:

- A phone that answers the approval check with its identity only. `/connect-approve` and the signed approval check ship together, so no released phone is in this group.
- `-mac-primary` in the terminal. The option requires the temporary default route. A helper that waits treats that route as a preference.

## State table

| Event | Status line | Administrator prompt | Tried again |
|---|---|---|---|
| Fewer than 4 missed checks in a row | none | no | not needed |
| Phone silent, Wi-Fi gone, approval ended, silent helper | `disconnected` + reason | no | by itself |
| Route or VPN conflict, DNS failure, adapter failure, with the link still there | `error` + reason | no | by itself |
| The link goes away while such a reason is on screen | `disconnected` + reason | no | by itself |
| The same reason again | none | no | by itself |
| First attempt, or the first after `r` | `connecting`, then `tunnel` or a reason | yes, without an authorized helper | – |
| Automatic attempt, helper authorized, reason on screen | none, then `tunnel`, `approval` or another reason | no | – |
| Automatic attempt that opens the prompt, or finds it still open | `connecting` | the first one, or the same one | – |
| The phone does not confirm the approval before the prompt | `disconnected` + reason | no | by itself |
| Phone found again, approval pending | `approval` + code and IP | no | by itself |
| Approval given on the phone | `connecting`, then `tunnel` | no, if the helper is authorized | – |
| Tunnel ready | `tunnel`, then `linkstats` | no | – |
| No answer to an approval request | `disconnected` + reason | no | by itself |
| Data limit, sharing unavailable, old grant on this IP, phone app too old | `error` + reason | no | by itself |
| Phone blocked this computer | `error` + reason | no | after `r`, same helper |
| Administrator prompt refused or unanswered for 2 minutes | `error` + reason | yes, after `r` | after `r` |
| Cleanup not confirmed, or not within 20 seconds | `error` + reason | yes, after `r` | after `r` |
| Helper ended by itself | `error` + reason | yes, after `r` | after `r` |
| Helper ended by itself during a browser session | none, then `error` + reason when All apps is due | yes, after `r` | after `r` |
| Helper for one tunnel ended, or its link, phone or sharing session is gone | `error` + reason | yes, after `r` | after `r` |
| `r` while connected | `disconnected`, `searching`, then as above | no, unless the helper serves one tunnel | at once |
| `r` while waiting | `searching`, then as above | as above | at once |
| `pair` | `disconnected` if connected, `pairing` | yes, for the next phone | after pairing |
| `q`, signal, closed input of a window | `disconnected` if connected | no | no |
| Closed input of a paired terminal client | none | no | not needed |

The user can fix a data limit, a paused share or an old grant on the phone. Connect names the reason as `error` and goes on without a click after the change.

## Vertical traces

### T70 · The phone goes out of range and returns

0. Windows and Linux windows show the state that `@zrelay` lines name. The terminal prints the reason once.
1. Helper tick (`tunnelHost.serve`) → `timedProof` fails 4 times, or `networks()` no longer has the link → rollback of routes, DNS and adapter → `failure link` → `lost`.
2. `startNetworkHelper` control loop → `helperEvents.lost` → `keptHelper.report` → status channel of the attempt → `monitor.watch` → `@zrelay disconnected <reason>`. `monitor.current` is cleared, so discovery searches every link again. The reason is on screen until another state replaces it.
3. Discovery reply → `q.pin == pin` → backoff over → `interactiveTunnel.connect`: `register` → `requestConnectApproval` with the process key → `requestProof(approval)`.
4. `phone{host, port, session, pin, link}` → `resumeRequest{Phone, Local, Session, Pin, Nonce, Index}` → `networkRequest.resume` checks pin and nonce → `resolve(networks())` checks the link → `serve` proves the approval → adapter → routes → DNS → `ready`.
5. `ready` → status channel → `@zrelay tunnel <host>` → link statistics follow. No state is shown between the reason and `tunnel`.

### T71 · The laptop sleeps

1. The clock jumps by hours. A running tunnel is not judged by that clock.
2. Helper tick after wake → no link → `lost` as in T70. If the phone answers within the limit, nothing happens.

### T72 · The user has to act

1. Phone answers 403 to the approval request → `error`, `halted`. Discovery replies are ignored until `r`. The helper waits.
2. Prompt refused → launcher returns an error → listener closes → `helperEvents.failed` → the watcher closes the helper → `error`, `halted`.
3. Rollback fails → `failure rollback`, `stopped` → the same path with the cleanup reason. A cleanup failure while quitting is the exit error.
4. The control connection closes without `stopped` → the same path. Connect cannot confirm cleanup and says so. A session that ends during a request sends the request first, so that the last lines of the helper arrive.
5. The helper does not answer `pause` within 20 seconds → the cleanup reason as `error`, `halted`, and the control connection is closed. `r`, `pair` and a resumed attempt take the same path. `q` and a signal return it as the exit error.
6. The waiting helper ends during a browser session → the reason is kept → a reply with All apps on → `error`, `halted`.
7. The phone answers with its identity only while a helper waits → the helper is ended → `error`, `halted`, since the next one needs a prompt.

### T73 · Approval cannot be read

1. The approval request gets no HTTP answer → `errNoAnswer` → `disconnected`, tried again.
2. The phone answers 409, 503, 507 or that it does not know the request → the reason as `error`, tried again.

### T74 · A prompt outlives its attempt

1. The link is lost while the prompt is open → `disconnected`. The prompt stays.
2. The answer arrives between attempts → the helper is told to pause and sets nothing up.
3. The phone returns → the attempt takes over the prompt or the waiting helper. No second prompt opens.

### T75 · Something on the laptop is in the way

1. Another VPN owns the routes → `setupRoutes` fails and rolls back → `failure routes`, `lost`. DNS and the adapter have their own reason.
2. `monitor.watch` finds the link in `networks()` → `@zrelay error <reason>`, wait as in T70, the helper stays. The link is gone, now or at a later tick → `@zrelay disconnected <lost phone>`.
3. The next attempts fail the same way → nothing is shown.
4. The user closes the VPN → the next attempt reaches `ready` → `@zrelay tunnel <host>`.

### T76 · A helper for one tunnel ends

1. A check of the helper fails → the reason as text for the terminal → `failure <code>` → `stopped` → `helperEvents.failed` → `@zrelay error <reason>`, `halted`.
2. Connect notices first that the link is gone, that the phone is silent for 12 seconds or that it started a new sharing session → `@zrelay error <reason>`, `halted` → control connection closed → rollback → `stopped`.
3. `r` → `searching` → approval check → `connecting` → a new administrator prompt.

## Error paths

| Condition | Helper line | State | Text |
|---|---|---|---|
| Route or VPN conflict | `failure routes` | `error` | Check the phone’s Wi-Fi link and other VPN routes. |
| Local DNS stub missing on Linux | `failure dns` | `error` | Names systemd-resolved |
| Adapter cannot start | `failure adapter` | `error` | Names the network adapter and the files of the ZIP |
| Approval ended | `failure approval` | `disconnected` | Asks to allow this laptop on the phone |
| Phone or link gone | `failure link` | `disconnected` | Lost contact with the phone, trying again |
| Phone or link gone, helper for one tunnel | `failure link` | `error` | Lost contact with the phone, check Wi-Fi and retry |
| Temporary default route gone, `-mac-primary` | `failure routes` | `error` | Check the phone’s Wi-Fi link and other VPN routes. |
| New sharing session, helper for one tunnel | – | `error` | The phone started a new sharing session |
| Cleanup not confirmed | `failure rollback`, or none | `error` | Asks to check routes and DNS |

No text in this path names a Mac, macOS or an item of the Mac menu.

## Contract tests

| ID | RED on the previous source | Checks |
|---|---|---|
| D1 | one missed proof ends the tunnel | a missed reply shows nothing and keeps routes |
| D2 | a lost tunnel shows `error` and stays | lost → `disconnected` → resume, `launches == 1`, link statistics return after `tunnel` |
| D3 | fixed 5 second retry | waits of 1, 2, 4, 8, 16, 30, 30 seconds |
| D4 | another session of the phone is tried after a denial | denial stops, `r` reuses the helper |
| D5 | the helper’s end leaves a stale connection | helper exit while up or waiting stops, `r` opens a new prompt |
| D6 | cleanup failure ends Connect without a chance to retry | cleanup failure stops and names it, also while quitting |
| D7 | `r` opens a prompt | `r` while up, waiting or at an open prompt keeps `launches == 1` |
| D8 | – | `q`, a signal and the closed input of a window leave no helper and no route. A paired terminal client goes on after its input closed, recovers, and ends with a signal |
| D9 | – | `pair` ends the helper, another pin needs its own prompt |
| D10 | a clock jump ends the tunnel | sleep keeps the tunnel, a lost link after wake recovers |
| D11 | the next reply opens another prompt, with the browser text | a helper for one tunnel that ends by itself, with its link, its phone or its session shows one `error` and waits for `r` |
| D12 | a timeout of the approval request stops for good | no answer is tried again, an answer names its reason |
| D13 | a new sharing session opens a prompt | approval on the phone resumes the same helper |
| D14 | – | a silent helper is taken down and resumed |
| D15 | a refused prompt opens again for another session | refused prompt stops |
| D16 | a resumed attempt can name macOS | texts in both languages name no Mac |
| D17 | every failure is `failure routes` | DNS and adapter failures have their own reason |
| D18 | a signal can reset the control connection | a control line and the end of the session do not cost the last lines of the helper |
| D19 | `disconnected` for a local fault | route, DNS and adapter failures are an `error`, shown once and lifted without a click. A lost link wins |
| D20 | `connecting` for each attempt, and it can stay | the reason stays until the tunnel is up, and a reason follows each `connecting` |
| D21 | Connect quits | a helper that does not confirm cleanup in time is an `error` after a loss, `r`, `pair` and a resumed attempt |
| D22 | the reason is dropped and a prompt opens | a helper that ends during a browser session is named when All apps is due |
| D23 | the window stays at `connecting` | an authorized helper that does not answer a request is taken down |

## Verification boundary

Unit tests replace the phone, the adapter and the prompt. A Linux container can exercise the real helper with real routes. UAC, Wintun, pkexec dialogs, sleep on real hardware and a physical phone are reported separately.
