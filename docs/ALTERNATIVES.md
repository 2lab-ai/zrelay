# Choosing a connection

If your phone’s ordinary hotspot works, start there. It handles the laptop’s whole network connection. zRelay is for a narrower job. It can put a work browser on the phone’s connection and show the phone owner which laptop IPs have web access. If you need SSH, a whole-device tunnel or UDP, pick a tool that explicitly supports those protocols.

## Related projects

| Project | Best fit | How zRelay differs |
|---|---|---|
| [TetherFuseNet](https://github.com/pyamsoft/tetherfusenet) | Rootless Wi-Fi Direct and a client-configured HTTP proxy | Connect finds a paired phone and sets up a separate browser window. |
| [Relay](https://github.com/Mahdi-mortazavi/relay) | A full WireGuard tunnel including UDP for one Windows PC per session | Multiple Mac and Windows clients can share web access without a tunnel driver. |
| [hxmy proxy](https://github.com/wresource/hxmy-proxy) | SOCKS, PAC, detailed traffic rules and diagnostics | A shorter workflow for temporary use, session-only approval and a shared budget. |
| [ISP Picker](https://github.com/danialrp/isp-picker) | Pick Chrome’s network path on a Mac, including Android over ADB | Wireless setup on Mac and Windows with phone-side approval, no ADB. |

Comparison based on the linked project documentation on 2026-12-17. Full-device traffic, games, UDP, arbitrary destination ports, HTTP upgrades and chunked request bodies are outside zRelay’s scope. Use a system hotspot or a suitable tunnel when those are essential. The web proxy supports HTTP port 80 and HTTPS CONNECT port 443 and blocks private upstream addresses.


[English](../README.md) · [한국어](../README.ko.md) · [Setup](CONNECT.md)
