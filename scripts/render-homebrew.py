#!/usr/bin/env python3
"""Read a published zRelay release from gh api on stdin and emit Formula/zrelay.rb."""
import json
import re
import sys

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
        assets[name] = (asset_id, digest[7:])
    if set(assets) != NAMES:
        raise ValueError("incomplete release inventory")
    rows = []
    for target in TARGETS:
        asset_id, digest = assets[f"zRelay-Connect-{target}.zip"]
        rows.append(f'    "{target}" => [{asset_id}, "{digest}"],')
    return FORMULA.replace("@VERSION@", tag[1:]).replace("@ASSETS@", "\n".join(rows))


FORMULA = r'''require "etc"
require "tempfile"
require "timeout"
require "uri"

class Zrelay < Formula
  desc "Connect this computer through a paired zRelay phone"
  homepage "https://github.com/2lab-ai/zrelay"
  version "@VERSION@"
  license "MIT"

  # Keep private release authentication in GitHub CLI, outside URLs and argv.
  class PrivateAsset < AbstractFileDownloadStrategy
    def fetch(timeout: nil)
      return if cached_location.file?

      path = URI(url).path
      unless %r{\A/repos/2lab-ai/zrelay/releases/assets/[0-9]+\z}.match?(path)
        raise "Unexpected zRelay release asset"
      end

      env = { "GH_PROMPT_DISABLED" => "1" }
      token = ENV["HOMEBREW_GITHUB_API_TOKEN"]
      env["GH_TOKEN"] = token unless token.to_s.empty?
      cached_location.dirname.mkpath
      Tempfile.create(["zrelay-", ".incomplete"], cached_location.dirname.to_s) do |file|
        cli = [HOMEBREW_PREFIX/"bin/gh", Pathname("/usr/bin/gh"), Pathname("/usr/local/bin/gh")].find(&:executable?)
        pid = Process.spawn(env, cli&.to_s || "gh", "api", "--hostname", "github.com",
                            "-H", "Accept: application/octet-stream", path,
                            out: file, err: File::NULL)
        begin
          status = Timeout.timeout(timeout || 180) { Process.wait2(pid).last }
        rescue Timeout::Error
          Process.kill("KILL", pid)
          Process.wait(pid)
          raise "Timed out fetching zRelay"
        end
        unless status.success? && file.size.positive?
          raise "Private zRelay download failed. Sign in with gh auth login or set HOMEBREW_GITHUB_API_TOKEN with repository read access."
        end

        File.rename(file.path, cached_location)
      end
    rescue Errno::ENOENT
      raise "Install GitHub CLI with brew install gh, then run gh auth login for an account with zRelay access."
    end
  end

  WSL = OS.linux? && (OS.respond_to?(:wsl?) ? OS.wsl? : /microsoft/i.match?(Etc.uname[:release]))
  ASSETS = {
@ASSETS@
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
  asset, digest = ASSETS.fetch(target)
  url "https://api.github.com/repos/2lab-ai/zrelay/releases/assets/#{asset}?filename=zRelay-Connect-#{target}.zip",
      using: PrivateAsset
  sha256 digest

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
    if OS.linux? && !WSL && ENV["DISPLAY"].to_s.empty? && ENV["WAYLAND_DISPLAY"].to_s.empty?
      system bin/"zrelay", "--check-installation"
    else
      system bin/"zrelay", "--self-test"
    end
  end
end
'''


if __name__ == "__main__":
    sys.stdout.write(render(json.load(sys.stdin)))
