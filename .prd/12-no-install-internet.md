Status: in-progress

# Internet for a second phone without installing an app

## Acceptance before release

The second phone is the client. Join it without installing zRelay or a configuration profile. Full-device access requires an Android Internet hotspot, subject to system and carrier policy. Use a separate owner action and disclose the system's control of access, accounting and shutdown. Provide a direct settings path when app control is unavailable. On a private relay, provide explicit per-device web proxy settings and QR joining. A web-only workaround does not pass the full-device scenario. Verify an external site with the receiving phone's mobile data disabled. Report lack of device evidence explicitly. The Mac path below is separate.

## User intent

The user reports that zRelay `0.3.4` connected the Mac to another phone's Wi-Fi and the phone approval succeeded, but Internet access still did not start. The user wants the next release to make Wi-Fi connection plus phone approval enough to use Internet without separately installing or manually launching Connect.

## Current state

- [LIVE] The Android network is Wi-Fi Direct or a local-only hotspot. Association alone does not provide the phone's mobile-data route.
- [LIVE] Internet through all Mac apps currently requires the bundled `zRelay-Connect` helper to create a TUN, apply routes and set temporary DNS. The helper starts only after the user clicks **Connect** in the Mac menu app.
- [LIVE] If the phone is not in **All apps** mode, Connect can fall back to browser proxy mode. That does not make arbitrary Mac applications use the phone's Internet.
- [LIVE] The Mac app already bundles `zRelay-Connect`, so a separate helper installation is unnecessary. The missing behavior is automatic helper startup and a clear All apps requirement.

## Contract for 0.3.7

1. `zRelay.app` starts its bundled Connect helper when the menu app launches. It only applies routes after signed phone discovery, Mac-key approval and the normal macOS administrator prompt.
2. The helper waits quietly when the phone is absent. It never changes routes or DNS before the phone is approved.
3. The phone must advertise **All apps**. If it does not, the Mac menu shows a clear message that Internet sharing requires **All apps** and does not silently present browser-only readiness as full Internet.
4. Once the phone approves the Mac key, the helper applies the TUN, IPv4/IPv6 routes and Cloudflare DNS. The menu shows `Connected · All apps` and a network-health status.
5. Disconnect, quit, phone identity change, Wi-Fi loss, admin denial and route conflicts restore the prior Mac network state and show an actionable error.
6. No additional helper installation is required. The release Mac app contains the helper it starts.

## Observed emulator receipt

Two Android 36 emulators used the sender's protected system hotspot. The receiver had no zRelay package and mobile data disabled. Its `wlan0` route went through the sender, DNS and ping worked, and Chrome loaded `example.org`. Stopping the sender hotspot removed the receiver's route. This does not prove physical-carrier behavior.

## Security and platform boundary

- The Wi-Fi profile remains WPA-protected. The Mac app does not ask for the Wi-Fi password in its own UI, but the operating system still needs a credential for the first network association.
- Phone approval, signed phone identity, Mac-key trust and the administrator prompt remain mandatory.
- A phone-side local-only Wi-Fi group cannot provide Internet by itself. The bundled Mac helper is required for all-app routing.

## Acceptance scenarios

1. Start zRelay.app with a saved phone Wi-Fi connection. Without clicking **Connect**, the menu starts discovery and shows a waiting state.
2. Turn on **All apps**, approve the Mac key on the phone, accept the macOS administrator prompt and observe `Connected · All apps`. `curl`, DNS, TCP and UDP use the phone route.
3. Approve the Mac while **All apps** is off. The menu reports the required setting and does not claim Internet is ready.
4. Deny the administrator prompt or create a route conflict. The menu names the failure and leaves the prior route and DNS unchanged.
5. Quit the app or disconnect. The temporary TUN, routes and DNS are removed.

## Non-goals

- Making Android's local-only Wi-Fi group a system hotspot without supported Android tethering privileges.
- Opening an unencrypted Wi-Fi network to avoid OS credential exchange.
- Changing the phone's **All apps** setting remotely without a phone-side consent action.
