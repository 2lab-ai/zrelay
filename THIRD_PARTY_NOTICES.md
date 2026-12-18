# Third-party notices

The [MIT license](LICENSE) covers zRelay’s own code. The following components have their own terms.

## zRelay Connect

The desktop executables include the Go runtime and standard library. The [Go module](desktop/go.mod) declares no external modules. The [packaging script](scripts/desktop.sh) copies the license from the Go toolchain used for each build into the archive as `GO-LICENSE.txt`. Keep this notice with redistributed binaries.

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
