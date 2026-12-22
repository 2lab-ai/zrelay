# Choosing a connection

Use Android’s ordinary hotspot if it suits your needs. zRelay lets you approve laptop IPs individually, monitor traffic and set a shared limit. [Get Connect from the phone](PROXY-SETUP.md) over private Wi-Fi and choose how much to route.

| Goal | zRelay option |
|---|---|
| Connect apps without per-port settings | [All apps](CONNECT.md#all-apps) temporarily routes outbound public TCP, UDP and ICMP Echo through the phone. It needs administrator approval on the laptop. |
| Reconnect a Mac on Wi-Fi | [Register the Mac](CONNECT.md#mac-wi-fi) once and approve the macOS prompt on each connection. |
| Use a browser without changing system routes | Use a dedicated browser window, PAC or manual web proxy settings. |
| Use one SSH or UDP service | [Local port forwarding](CONNECT.md#port-forwarding) maps a loopback port to a public destination. |

## Related projects

| Project | Best fit | How zRelay differs |
|---|---|---|
| [TetherFuseNet](https://github.com/pyamsoft/tetherfusenet) | Rootless Wi-Fi Direct and a client-configured HTTP proxy | The optional Connect helper finds the paired phone and configures a separate browser window when discovery is enabled. |
| [Relay](https://github.com/Mahdi-mortazavi/relay) | A full WireGuard tunnel including UDP for one Windows PC per session | Multiple macOS, Windows and Linux clients can share web access without a tunnel driver. |
| [hxmy proxy](https://github.com/wresource/hxmy-proxy) | SOCKS, PAC, detailed traffic rules and diagnostics | Session-based IP approval, optional registration for Macs and a shared budget. |
| [ISP Picker](https://github.com/danialrp/isp-picker) | Pick Chrome’s network path on a Mac, including Android over ADB | Wireless setup on macOS, Windows and Linux with phone-side approval, no ADB. |

Comparison based on the linked project documentation on 2026-12-17. All apps adds no VPN encryption. zRelay does not forward arbitrary IP packets, traceroute, private destinations or inbound connections. The default web proxy accepts HTTPS CONNECT on port 443. Plain HTTP on port 80 is optional, with no HTTP upgrades or chunked request bodies.

[English](../README.md) · [한국어](../README.ko.md) · [Setup](CONNECT.md)
