Status: in-progress

# Session continuity and recovery

| Requirement | Acceptance |
|---|---|
| T16 · Login | Offer per-user login on macOS and Windows after interactive pairing. Only a fresh response from the pinned phone may open the configured browser. Support status, stop and removal. Leave the system proxy untouched at login. |
| T17 · Screen lock | Keep sharing after screen lock or dismissal from Recents. Stop releases all resources. Require fresh approvals after a service restart. |
| T18 · Expiry | An idle timeout of zero disables approval expiry. Status polling cannot extend a grant. Track data and session limits separately. |
| T19 · Capacity | Exercise 128 concurrent direct tunnels with a limit of 128. Direct requests share the global budget and have a separate ceiling of 192. Keep local setup reachable at capacity. Bound socket and buffer use independently of approved device count. |
| T20 · Signing | Enforce the pinned certificate for a trusted APK. Missing or mismatched credentials must stop release signing. Exclude private keys from source, tests and artifacts. See [build verification](../docs/BUILD.md). |
| T21 · Evidence | Test the same sources used to assemble the APK. Report host, emulator and [physical-device results](relay/loop.md) separately. |

## T40 · All apps at capacity

- Negotiate 16–32,768 simultaneous streams (default 32,768). Use up to four shared TCP connections per Connect client. On an isolated host, run `ZRELAY_MUX_SCALE=1 bash scripts/test-transport.sh`. Hold 30,000 TCP origins open at once, echo distinct data on every stream, verify byte counts, revoke access and check that all origins close. Confirm a fresh grant works. Report physical Android results separately.
- Use direct tunnels only when the approved phone omits the multiplexing capability. Reject invalid negotiation and never retry a denial through another transport.
- Keep room for DNS and new TCP connections during a burst of ordinary UDP traffic. Reclaim idle UDP mappings under pressure without closing established TCP streams.
- Fill the local connection budget, return HTTP 503 to CONNECT or return BUSY on a stream. No reset or successful handshake should reach the app merely because capacity ran out. Free capacity, retransmit the SYN and verify data transfer on the same tunnel without **Reconnect**.
- Keep the phone’s approval, signed session checks and data limits in force. A denial (HTTP 403) must still reject the connection. See [transport limits](08-transport.md#동시-연결).

## T41 · Network status during interruptions

- Use the existing signed phone check to update [Mac network status](10-network-status.md). Keep the phone response separate from the selected Tailscale device and Internet checks. Status reads never extend a grant.
- Clear measurements across sleep, interface changes and tunnel replacement. Ignore late results from the prior connection. Restore the selected device check on wake. Stopping the check forgets the selection.
- Compare signed phone response time, tunnel rates, peer replies and path before and after phone screen lock. Record interruptions separately from test results on an unlocked phone. Leave system power settings unchanged.

## When a connection disappears

- T35 · Keep live tunnels during a transient address lookup failure. Block new access while checking. Stop for a conflicting owner, changed address, lost permission or disabled Wi-Fi.
- T36 · Recover only a user-started saved session with screen-off sharing enabled, unchanged settings and no data budget or stop timer. A process restart also requires a ready marker from the same boot. Retry at most three times per interruption, after 1, 3 and 8 seconds. Reset the retry budget after a minute of stability. Reuse the Wi-Fi credentials and discard all grants. Explicit Stop cancels pending retries.
- T37 · Show recent interruptions and power state on the phone. Exclude credentials, Wi-Fi names, client addresses and visited sites. Distinguish group loss from an individual tunnel timing out.
- T38 · If the interface is absent or down and there are no clients, verify matching credentials, group ownership and interface twice one second apart before requesting creation. Never remove a cached group to force a retry. Respect Android's BUSY response.
- T39 · Missing group reports alone cannot invalidate a working listener whose interface index, name, address and prefix still match. A closed listener, confirmed interface loss or conflicting owner takes precedence. Verify that the same interface and approvals survive a screen lock when the link stays healthy.
