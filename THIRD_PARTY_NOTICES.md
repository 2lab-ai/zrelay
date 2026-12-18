# Third-party notices

The [MIT license](LICENSE) covers zRelay’s own code. The following components have their own terms.

## zRelay Connect

The desktop executables include the Go runtime and standard library. The [Go module](desktop/go.mod) pins the MetaCubeX fork of gVisor, Google B-tree, Go x/net, x/sys and x/time, the wireguard-go TUN adapter and the Go Wintun bindings. The [packaging script](scripts/desktop.sh) includes the toolchain and module licenses in each archive as `GO-LICENSE.txt`. The Windows driver DLL is obtained separately. The TUN adapter does not establish a WireGuard VPN. Keep this notice with redistributed binaries.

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
