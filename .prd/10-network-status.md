Status: in-progress

# Mac network status

The [menu bar](../docs/CONNECT.md#mac-status) identifies the relay, Internet, local Tailscale and the active round-trip measurement without opening a window. Provide text equivalents in Korean and English for VoiceOver. Show the source and age of each observation. Avoid inferring Internet access from the phone or a peer.

| Source | Measurement | Expiry |
|---|---|---|
| All apps | Measure the signed phone response on the existing three-second check. Read flow counts, negotiated limits, active carriers, routing mode, interface names and byte totals from the same session. | 9 seconds |
| Homebrew Tailscale | Read local status with peers excluded every 15 seconds. Only opening the picker requests names and Tailscale addresses. | 25 seconds |
| Selected device | Use ICMP about every five seconds with no overlapping checks. After a reply, probe the path separately. Show Direct or the observed DERP region only for the latest sample. | 35 seconds |
| Internet | Send HTTPS HEAD requests to Google and Cloudflare on refresh or every 30 seconds if enabled. Start with automatic checks off. | 45 seconds |

## Acceptance checks

1. Use the signed phone response by default. After selection accept only a canonical IPv4 address in `100.64.0.0/10`. Distinguish a pending check of over three seconds from a slow reply. Use the reported ICMP duration, excluding process startup and path discovery.
2. Show ten timestamped attempts in Network details. Compute average and extrema over replies only. Count timeouts as losses, exclude unknown attempts from the denominator and never draw either as a zero-latency reply. Give the chart an accessible value.
3. Require HTTP 204 from both sites for connected status. One 204 means limited access. Show each site's code or lack of response with elapsed time. Reject redirects and omit cookies and response bodies.
4. Validate bounded session counters independently from connection events. Reject malformed input, stale generations and mismatched interfaces. Label tunnel rates separately from active physical interface totals. Check both steady traffic and pressure near the negotiated limit.
5. Cancel and reset samples on sleep or path change. Resume checks for the selected device on wake. Forget selection and history on stop or quit. Keep peer identifiers and raw command output out of logs. Do not sign in, switch profiles, restart services or change power settings.
6. Exercise menu-open updates, both languages, light and dark appearance, timeouts and unavailable tools. Compare phone and peer readings before and after locking the phone. Record physical tests separately from fixture renders and host tests.
