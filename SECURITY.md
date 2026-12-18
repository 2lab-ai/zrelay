# Security

## Report a vulnerability privately

Open **Security → Advisories → Report a vulnerability** in this repository. If the button is unavailable, open an issue asking for a private reporting channel. Keep all technical details private until a maintainer responds.

Include the affected component, version or commit, device and OS, required access, reproduction steps and observed impact. Test only on devices and networks you control. Use a minimal, synthetic example and redact any credentials, pairing details, traffic contents and personal data.

We welcome reports about the Android app, the local setup page, the native relay, zRelay Connect and the build process.

## What the phone trusts

- Approval applies to a local IP address for the session. Android can reassign addresses. Approve only a laptop you recognize, compare both screens and block unused addresses.
- HTTPS passes through the proxy in a tunnel. DNS providers can see destination names. The setup page uses local HTTP. If you enable plain HTTP forwarding, intermediaries may read requests and responses.
- Optional discovery exposes an installation public key to devices on the local network before approval. Check the pairing code on the phone when setting up Connect.
- **All apps** asks for administrator access on a paired laptop to create a temporary network interface, routes and Cloudflare DNS settings. Only approve a verified copy of Connect. The relay adds no encryption. Local and more specific routes, including those of other VPNs, can take precedence. If sharing stops, applications can resume using other available networks.
- Approved laptops can download Connect over local HTTP. Compare the ZIP’s SHA-256 with **Verify Connect download** in the installed phone app or with the matching release through an independent, trusted channel. A checksum from the same page cannot authenticate the download. Keep OS security protections on and use the [PAC URL](docs/PROXY-SETUP.md#use-a-pac-url) if you cannot verify the ZIP.
- Stop sharing when finished and restore the laptop’s proxy settings. If a credential may have leaked, change it before restarting.

For details, see [how traffic flows](docs/HOW-IT-WORKS.md) and [how to check downloads](docs/BUILD.md#signing).
