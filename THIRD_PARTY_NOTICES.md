# Third-party notices

The [MIT license](LICENSE) covers zRelay’s own code. The following components have their own terms.

## zRelay Connect

Each Connect ZIP includes `GO-LICENSE.txt` with the Go runtime, standard library and [pinned Go dependencies](desktop/go.mod). Keep these notices with redistributed binaries.

| Component | License |
|---|---|
| Go, golang.org/x/net, golang.org/x/sys, golang.org/x/time | BSD 3-Clause |
| gvisor.dev/gvisor, github.com/google/btree | Apache 2.0 |
| golang.zx2c4.com/wireguard, golang.zx2c4.com/wireguard/windows, golang.zx2c4.com/wintun | MIT |

The Windows ZIPs also include the unmodified [Wintun 0.14.1](https://www.wintun.net/) DLL from WireGuard LLC. Its separate Prebuilt Binaries License appears in `WINTUN-LICENSE.txt`. Keep the DLL and license alongside Connect.

## Android app

The app uses Android platform APIs and builds `libzrelay.so` from the [native sources](app/src/main/cpp). The [bundle script](scripts/play-bundle.sh) uses Android SDK and NDK tools and bundletool on the build host. The app icon is drawn with [Android vector paths](app/src/main/res/drawable/icon.xml).

## Repository scanning

`scripts/sanitize-scan.sh` comes from [2lab-ai/soma-work](https://github.com/2lab-ai/soma-work/blob/69e8ac285b6e21f4a90f12f65a4260de0571c597/scripts/sanitize-scan.sh). The [upstream license](https://github.com/2lab-ai/soma-work/blob/69e8ac285b6e21f4a90f12f65a4260de0571c597/LICENSE) follows.

```text
ISC License

Copyright (c) 2026 2lab.ai

Permission to use, copy, modify, and/or distribute this software for any
purpose with or without fee is hereby granted, provided that the above
copyright notice and this permission notice appear in all copies.

THE SOFTWARE IS PROVIDED "AS IS" AND THE AUTHOR DISCLAIMS ALL WARRANTIES WITH
REGARD TO THIS SOFTWARE INCLUDING ALL IMPLIED WARRANTIES OF MERCHANTABILITY AND
FITNESS. IN NO EVENT SHALL THE AUTHOR BE LIABLE FOR ANY SPECIAL, DIRECT,
INDIRECT, OR CONSEQUENTIAL DAMAGES OR ANY DAMAGES WHATSOEVER RESULTING FROM LOSS
OF USE, DATA OR PROFITS, WHETHER IN AN ACTION OF CONTRACT, NEGLIGENCE OR OTHER
TORTIOUS ACTION, ARISING OUT OF OR IN CONNECTION WITH THE USE OR PERFORMANCE OF
THIS SOFTWARE.
```
