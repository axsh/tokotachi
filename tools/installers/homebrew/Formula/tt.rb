class Tt < Formula
  desc "Tokotachi CLI - Project scaffolding and management tool"
  homepage "https://github.com/axsh/tokotachi"
  version "0.12.0"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/axsh/tokotachi/releases/download/v0.12.0/tt_darwin_arm64.tar.gz"
      sha256 "ab8b7783f14c5bfbea666be2ffaa26e7c7e657dc1f6c4ddd81b1400774e8ea4c"
    else
      url "https://github.com/axsh/tokotachi/releases/download/v0.12.0/tt_darwin_amd64.tar.gz"
      sha256 "a6f46ee85425d1c46d9b6ec188e03365dfe5cd4316e84bddb83b6271f7494366"
    end
  end

  on_linux do
    if Hardware::CPU.arm?
      url "https://github.com/axsh/tokotachi/releases/download/v0.12.0/tt_linux_arm64.tar.gz"
      sha256 "3e08ed3fe81134a6406dde1cc498c7c7bea4d96d00dcd82e985018bdb58c8565"
    else
      url "https://github.com/axsh/tokotachi/releases/download/v0.12.0/tt_linux_amd64.tar.gz"
      sha256 "904438537fa72556060cd21538906e588f66ba9fde3cdde9eabeae16c2198189"
    end
  end

  def install
    bin.install "tt"
  end

  test do
    system "#{bin}/tt", "version"
  end
end
