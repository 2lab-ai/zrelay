#!/usr/bin/env python3
"""Read GitHub release JSON from stdin and emit Formula/zrelay.rb."""
import json
import re
import sys

PROJECT = "https://github.com/2lab-ai/zrelay"
TARGETS = tuple(f"{os}-{arch}" for os in ("macos", "linux", "windows") for arch in ("arm64", "amd64"))
ARCHIVES = {f"zRelay-Connect-{t}.zip" for t in TARGETS} | {"zRelay.apk"}
NAMES = ARCHIVES | {f"{name}.sha256" for name in ARCHIVES}


def render(release):
    tag = release.get("tag_name")
    if not isinstance(tag, str) or not re.fullmatch(r"v[0-9]+\.[0-9]+\.[0-9]+", tag):
        raise ValueError("expected a stable version tag")
    if release.get("draft") or release.get("prerelease"):
        raise ValueError("release must be published and stable")
    assets = {}
    ids = set()
    for asset in release["assets"]:
        name, asset_id, digest = asset["name"], asset["id"], asset["digest"]
        if (name not in NAMES or name in assets or asset["state"] != "uploaded"
                or type(asset["size"]) is not int or asset["size"] <= 0
                or type(asset_id) is not int or asset_id <= 0 or asset_id in ids
                or not isinstance(digest, str) or not re.fullmatch(r"sha256:[a-f0-9]{64}", digest)):
            raise ValueError("invalid release asset")
        ids.add(asset_id)
        assets[name] = digest[7:]
    if set(assets) != NAMES:
        raise ValueError("incomplete release inventory")
    rows = []
    for target in TARGETS:
        digest = assets[f"zRelay-Connect-{target}.zip"]
        rows.append(f'    "{target}" => "{digest}",')
    return FORMULA.replace("@PROJECT@", PROJECT).replace("@VERSION@", tag[1:]).replace("@CHECKSUMS@", "\n".join(rows))


FORMULA = r'''require "etc"

class Zrelay < Formula
  desc "Connect this computer through a paired zRelay phone"
  homepage "@PROJECT@"
  version "@VERSION@"
  license "MIT"

  WSL = OS.linux? && (OS.respond_to?(:wsl?) ? OS.wsl? : /microsoft/i.match?(Etc.uname[:release]))
  CHECKSUMS = {
@CHECKSUMS@
  }.freeze
  platform = if OS.mac?
    "macos"
  elsif WSL
    "windows"
  else
    "linux"
  end
  arch = Hardware::CPU.arm? ? "arm64" : "amd64"
  target = "#{platform}-#{arch}"
  url "@PROJECT@/releases/download/v@VERSION@/zRelay-Connect-#{target}.zip"
  sha256 CHECKSUMS.fetch(target)

  def install
    if OS.mac?
      libexec.install "zRelay.app"
      bin.install_symlink libexec/"zRelay.app/Contents/Resources/zRelay-Connect" => "zrelay-connect"
      (bin/"zrelay").write <<~SH
        #!/bin/sh
        if [ "$1" = --self-test ]; then
          exec "#{opt_libexec}/zRelay.app/Contents/MacOS/zRelay" --self-test
        fi
        exec /usr/bin/open "#{opt_libexec}/zRelay.app"
      SH
    elsif WSL
      libexec.install "zRelay.exe", "zRelay-Connect.exe", "wintun.dll", "WINTUN-LICENSE.txt"
      %w[zRelay.exe zRelay-Connect.exe].each { |file| chmod 0755, libexec/file }
      { "zrelay" => "zRelay.exe", "zrelay-connect" => "zRelay-Connect.exe" }.each do |cmd, exe|
        (bin/cmd).write <<~SH
          #!/bin/sh
          exec "#{opt_libexec}/#{exe}" "$@"
        SH
      end
    else
      libexec.install "zrelay", "zRelay-Connect", "zrelay.svg"
      bin.install_symlink libexec/"zrelay", libexec/"zRelay-Connect" => "zrelay-connect"
      (share/"applications").install "zrelay.desktop"
      (share/"icons/hicolor/scalable/apps").install_symlink libexec/"zrelay.svg"
    end
    chmod 0755, bin/"zrelay" unless OS.linux? && !WSL
    chmod 0755, bin/"zrelay-connect" if WSL
    doc.install "GO-LICENSE.txt", "CONNECT.md"
  end

  def caveats
    if OS.mac?
      "Run zrelay to open the menu bar app."
    elsif WSL
      "Run zrelay from WSL 2 with Windows executable interoperability enabled."
    else
      "Run zrelay in a desktop session with GTK 3 installed (libgtk-3-0 or libgtk-3-0t64 on Debian/Ubuntu)."
    end
  end

  test do
    assert_predicate bin/"zrelay-connect", :executable?
    assert_predicate bin/"zrelay", :executable?
    if OS.mac?
      # AppKit needs a GUI session. CI runs the menu self-test after brew test.
      assert_predicate libexec/"zRelay.app/Contents/MacOS/zRelay", :executable?
      assert_match "-mac-primary", shell_output("#{bin}/zrelay-connect -h 2>&1")
    elsif !WSL && ENV["DISPLAY"].to_s.empty? && ENV["WAYLAND_DISPLAY"].to_s.empty?
      system bin/"zrelay", "--check-installation"
    else
      system bin/"zrelay", "--self-test"
    end
  end
end
'''


if __name__ == "__main__":
    sys.stdout.write(render(json.load(sys.stdin)))
