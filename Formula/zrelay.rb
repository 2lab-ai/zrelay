require "etc"
require "tempfile"
require "timeout"
require "uri"

class Zrelay < Formula
  desc "Connect this computer through a paired zRelay phone"
  homepage "https://github.com/2lab-ai/zrelay"
  version "0.2.1"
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
    "macos-arm64" => [901300678, "84abd139e95c2a1568bacb954ea525471381134d56e15b9f1b97f1572ce7b435"],
    "macos-amd64" => [901300677, "05d6a984329d422e34e149b85c368440326c18b7a74fc8748461c771f701cb3a"],
    "linux-arm64" => [901300683, "58ad3d6550716d96775b23a2d3ebc7b8ee148d3c24f3b4ec65e27bc09e857302"],
    "linux-amd64" => [901300676, "8654ae0e1bf6e2ccf4792f7f9da14138e31593060d1d061bb0cfefa482730fce"],
    "windows-arm64" => [901300748, "305d029b7f8ca2b4e4ac6aa2580159bf5f0fadee802c3c88faee5c9009a4332d"],
    "windows-amd64" => [901300737, "8ff914708529fdbe5b5956afeeb4334dd63d9741dacb6b3662de50d35f2705b6"],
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
