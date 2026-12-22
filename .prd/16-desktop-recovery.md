Status: in-progress

# Windows, Linux and terminal recovery without another prompt

## User requests verbatim

> 1. 자꾸 끊겨. 되긴하는데 주기적으로 맥에 있는 툴에서 리컨넥트해야함

> 자동으로 접속 복구 되도록해줘 … 지금은 이거 직접 재접속 버튼 누르고 암호 눌러야 다시 … 연결됨

## Contract

The rules of [14](14-mac-recovery-and-status.md) hold for every All apps tunnel of the Windows app, the Linux app and the terminal client on Windows, Linux and macOS.

- One administrator prompt covers one Connect session with one phone key. The authorized helper outlives a tunnel and accepts what it accepts from the Mac menu, nothing more.
- While a tunnel is up, only the helper judges the phone and the local link. Connect judges the helper: a closed control connection ends the session at once. With a window attached, 30 seconds without link statistics take the tunnel down and start recovery. Time asleep does not count.
- A lost tunnel is resumed with the same helper as soon as the same phone key answers discovery and signs an approval for this laptop. Waits between attempts double from 1 to 30 seconds. A tunnel that lasted longer than 30 seconds starts over.
- Connect stops and waits for the user after a refused administrator prompt, a phone that blocked this computer, a cleanup that could not be confirmed, or a helper that ended by itself. Another phone key is never contacted before the user pairs it.
- `r` tries again at once. It keeps an authorized helper and an open prompt. `pair`, `q`, a closed standard input and a signal end the helper and confirm cleanup.
- Browser mode, system proxy mode, the login helpers and the Mac menu do not change.

Two cases use a helper for one tunnel only. It ends with its first failed check, and the user reconnects:

- A phone that answers the approval check with its identity only. `/connect-approve` and the signed approval check ship together, so no released phone is in this group.
- `-mac-primary` in the terminal. The option requires the temporary default route. A helper that waits treats that route as a preference.

## State table

| Event | Status line | Administrator prompt | Tried again |
|---|---|---|---|
| Fewer than 4 missed checks in a row | none | no | not needed |
| Phone silent, Wi-Fi gone, approval ended, route or DNS conflict, silent helper | `disconnected` + reason | no | by itself |
| Phone found again, approval pending | `approval` + code and IP | no | by itself |
| Phone found again and approved | `connecting`, then `tunnel`, then `linkstats` | no | – |
| No answer to an approval request | `disconnected` + reason | no | by itself |
| Data limit, sharing unavailable, old grant on this IP, phone app too old | `error` + reason | no | by itself |
| Phone blocked this computer | `error` + reason | no | after `r`, same helper |
| Administrator prompt refused or unanswered for 2 minutes | `error` + reason | yes, after `r` | after `r` |
| Cleanup not confirmed | `error` + reason | yes, after `r` | after `r` |
| Helper ended by itself | `error` + reason | yes, after `r` | after `r` |
| `r` while connected | `disconnected`, `searching`, then as above | no | at once |
| `r` while waiting | `searching`, then as above | no | at once |
| `pair` | `disconnected` if connected, `pairing` | yes, for the next phone | after pairing |
| `q`, closed input, signal | `disconnected` if connected | no | no |

The user can fix a data limit, a paused share or an old grant on the phone. Connect names the reason as `error` and goes on without a click after the change.

## Vertical traces

### T70 · The phone goes out of range and returns

0. Windows and Linux windows show the state that `@zrelay` lines name. The terminal prints the reason once.
1. Helper tick (`tunnelHost.serve`) → `timedProof` fails 4 times, or `networks()` no longer has the link → rollback of routes, DNS and adapter → `failure link` → `lost`.
2. `startNetworkHelper` control loop → `helperEvents.lost` → `keptHelper.report` → status channel of the attempt → `monitor.watch` → `@zrelay disconnected <reason>`. `monitor.current` is cleared, so discovery searches every link again.
3. Discovery reply → `q.pin == pin` → backoff over → `interactiveTunnel.connect`: `register` → `requestConnectApproval` with the process key → `requestProof(approval)`.
4. `phone{host, port, session, pin, link}` → `resumeRequest{Phone, Local, Session, Pin, Nonce, Index}` → `networkRequest.resume` checks pin and nonce → `resolve(networks())` checks the link → `serve` proves the approval → adapter → routes → DNS → `ready`.
5. `ready` → status channel → `@zrelay tunnel <host>` → link statistics follow.

### T71 · The laptop sleeps

1. The clock jumps by hours. A running tunnel is not judged by that clock.
2. Helper tick after wake → no link → `lost` as in T70. If the phone answers within the limit, nothing happens.

### T72 · The user has to act

1. Phone answers 403 to the approval request → `error`, `paused`. Discovery replies are ignored until `r`. The helper waits.
2. Prompt refused → launcher returns an error → listener closes → `helperEvents.failed` → the watcher closes the helper → `error`, `paused`.
3. Rollback fails → `failure rollback`, `stopped` → the same path with the cleanup reason. A cleanup failure while quitting is the exit error.
4. The control connection closes without `stopped` → the same path. Connect cannot confirm cleanup and says so. A session that ends during a request sends the request first, so that the last lines of the helper arrive.

### T73 · Approval cannot be read

1. The approval request gets no HTTP answer → `errNoAnswer` → `disconnected`, tried again.
2. The phone answers 409, 503, 507 or that it does not know the request → the reason as `error`, tried again.

### T74 · A prompt outlives its attempt

1. The link is lost while the prompt is open → `disconnected`. The prompt stays.
2. The answer arrives between attempts → the helper is told to pause and sets nothing up.
3. The phone returns → the attempt takes over the prompt or the waiting helper. No second prompt opens.

## Error paths

| Condition | Helper line | Text |
|---|---|---|
| Route or VPN conflict | `failure routes` | Check the phone’s Wi-Fi link and other VPN routes. |
| Local DNS stub missing on Linux | `failure dns` | Names systemd-resolved |
| Adapter cannot start | `failure adapter` | Names the network adapter and the files of the ZIP |
| Approval ended | `failure approval` | Asks to allow this laptop on the phone |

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
| D8 | – | `q`, closed input and a signal leave no helper and no route |
| D9 | – | `pair` ends the helper, another pin needs its own prompt |
| D10 | a clock jump ends the tunnel | sleep keeps the tunnel, a lost link after wake recovers |
| D11 | – | identity-only phone keeps a helper for one tunnel |
| D12 | a timeout of the approval request stops for good | no answer is tried again, an answer names its reason |
| D13 | a new sharing session opens a prompt | approval on the phone resumes the same helper |
| D14 | – | a silent helper is taken down and resumed |
| D15 | a refused prompt opens again for another session | refused prompt stops |
| D16 | – | texts in both languages name no Mac |
| D17 | every failure is `failure routes` | DNS and adapter failures have their own reason |
| D18 | a signal can reset the control connection | the last request goes out before the end of the session |

## Verification boundary

Unit tests replace the phone, the adapter and the prompt. A Linux container can exercise the real helper with real routes. UAC, Wintun, pkexec dialogs, sleep on real hardware and a physical phone are reported separately.
