# Security

## Report a vulnerability privately

Open **Security → Advisories → Report a vulnerability** in this repository. If the button is unavailable, open an issue asking for a private reporting channel. Keep all technical details private until a maintainer responds.

Include the affected component, version or commit, device and OS, required access, reproduction steps and observed impact. Test only on devices and networks you control. Use a minimal, synthetic example and redact any credentials, pairing details, traffic contents and personal data.

We welcome reports about the Android app, the local setup page, the native relay, zRelay Connect and the build process.

## What the phone trusts

- Approval applies to a local IP address for the session. Android can reassign addresses. Approve only a laptop you recognize, compare both screens and block unused addresses.
- HTTPS passes through the proxy in a tunnel. DNS providers can see destination names. The setup page uses local HTTP. If you enable plain HTTP forwarding, intermediaries may read requests and responses.
- Optional discovery exposes an installation public key to devices on the local network before approval. Check the pairing code on the phone when setting up Connect.
- Approved laptops can download Connect over local HTTP. Compare the ZIP’s SHA-256 with **Verify Connect download** in the installed phone app or with the matching release through an independent, trusted channel. A checksum from the same page cannot authenticate the download. Keep OS security protections on and use the [PAC URL](docs/PROXY-SETUP.md#use-a-pac-url) if you cannot verify the ZIP.
- Stop sharing when finished and restore the laptop’s proxy settings. If a credential may have leaked, change it before restarting.

## Full tunnel

- Full tunnel is optional and applies to **every approved laptop**. It keeps discovery and HTTPS enabled. Only run [Connect with `-full`](docs/CONNECT.md#full-tunnel) on a laptop you administer. Verify the ZIP against the trusted phone app before extracting it. Windows also requires the official signed [Wintun](https://www.wintun.net/) DLL matching the executable in the same folder.
- The phone checks the approved source IP. Connect verifies the paired phone’s signed discovery replies. A token obtained over local HTTP authorizes datagrams. These controls provide no additional encryption on private Wi-Fi. Keep tokens, pairing codes and passwords out of logs and screenshots.
- Full tunnel allows public TCP and UDP ports, including plain HTTP even when the web proxy’s HTTP switch is off. Use end-to-end protocols such as HTTPS and SSH. Check the DNS resolver before confirming. The default is Cloudflare at `1.1.1.1`. The resolver can see DNS queries and the network’s public address.
- The relay blocks private destinations and offers no incoming port forwarding. It cannot prevent a laptop from using other network paths. Press `q` then Enter or Ctrl+C to end the session normally. Check routes and DNS after an interruption. On macOS, a forced exit can leave Wi-Fi DNS changed. Restore the original servers or automatic setting if needed. A separate administrator account can hold its own phone fingerprint.

For details, see [how traffic flows](docs/HOW-IT-WORKS.md) and [how to check downloads](docs/BUILD.md#signing).
