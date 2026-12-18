# Choosing a connection

If your phone’s ordinary hotspot works, start there. It handles the laptop’s whole network connection. zRelay is for a narrower job. An approved laptop can [download Connect from the phone](PROXY-SETUP.md) over private Wi-Fi and open a browser with the proxy configured. A PAC URL or manual settings also work without installing a helper. You can approve each laptop IP on the phone and monitor its traffic. For SSH or a UDP application with a configurable address, use [local port forwarding](CONNECT.md#port-forwarding). The same optional mode lets the phone send an ICMP Echo request.

## Related projects

| Project | Best fit | How zRelay differs |
|---|---|---|
| [TetherFuseNet](https://github.com/pyamsoft/tetherfusenet) | Rootless Wi-Fi Direct and a client-configured HTTP proxy | The optional Connect helper finds the paired phone and configures a separate browser window when discovery is enabled. |
| [Relay](https://github.com/Mahdi-mortazavi/relay) | A full WireGuard tunnel including UDP for one Windows PC per session | Multiple macOS, Windows and Linux clients can share web access without a tunnel driver. |
| [hxmy proxy](https://github.com/wresource/hxmy-proxy) | SOCKS, PAC, detailed traffic rules and diagnostics | A shorter workflow for temporary use, session-only approval and a shared budget. |
| [ISP Picker](https://github.com/danialrp/isp-picker) | Pick Chrome’s network path on a Mac, including Android over ADB | Wireless setup on macOS, Windows and Linux with phone-side approval, no ADB. |

Comparison based on the linked project documentation on 2026-12-17. Full-device traffic, transparent routing for games, HTTP upgrades and chunked request bodies are outside zRelay’s scope. Use a system hotspot or a suitable tunnel when those are essential. The web proxy accepts HTTPS CONNECT on port 443 by default. HTTP on port 80 is optional. It blocks private upstream addresses.


[English](../README.md) · [한국어](../README.ko.md) · [Setup](CONNECT.md)
