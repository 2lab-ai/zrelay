Status: in-progress

# Internet for a second phone without installing an app

## Other phone

The sharing phone runs zRelay. The receiving phone needs only its Wi-Fi settings, a QR reader and a browser that honors the Wi-Fi proxy. Use zRelay’s own WPA-protected network. Android system tethering is outside this flow. The code contains the name and password. It has no desktop identity field and grants no access.

1. Open **Add a device → Other phone**. Scan with the receiving phone and confirm the Wi-Fi join. Check the SSID and that the receiver obtained a local IP. The OS may display “No internet.”
2. On first use, set the proxy host and port on that network, or paste the PAC URL. The optional `/guest` page can copy these values. A standard Wi-Fi QR cannot set a system proxy on another phone.
3. Open a website, compare the requesting IP with the receiving phone and choose **Allow web**. Short approval waits can resume the first request. A request that expired offers **Ask again** on the `/guest` page. The website itself has to be opened again. HTTP and HTTPS follow the owner’s web settings.
4. Verify a public HTTP result and an HTTPS response with the receiver’s mobile data off. Do not count association, approval or a CONNECT response alone as web access. Block the other phone or end sharing and verify access stops. A subsequent sharing session needs a new approval.

## Mac with the bundled Connect helper

1. `zRelay.app` starts its bundled Connect helper when the menu app launches. It only applies routes after signed phone discovery, Mac-key approval and the normal macOS administrator prompt.
2. The helper waits quietly when the phone is absent. It never changes routes or DNS before the phone is approved.
3. The phone must advertise **All apps**. If it does not, the Mac menu shows a clear message that Internet sharing requires **All apps** and does not silently present browser-only readiness as full Internet.
4. Once the phone approves the Mac key, the helper applies the TUN, IPv4/IPv6 routes and Cloudflare DNS. The menu shows `Connected · All apps` and a network-health status.
5. Disconnect, quit, phone identity change, Wi-Fi loss, admin denial and route conflicts restore the prior Mac network state and show an actionable error.
6. No additional helper installation is required. The release Mac app contains the helper it starts.

## Verification boundary

The first dual-emulator test used system tethering. It does not establish zRelay access. Test the private Wi-Fi, QR, proxy, signed grants and shutdown independently. See the [release contract](13-release-1-0.md) for the Android and desktop paths. Physical radio, carrier, OEM camera and power behavior require separate evidence.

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
