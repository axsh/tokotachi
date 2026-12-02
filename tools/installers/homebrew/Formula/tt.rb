class Tt < Formula
  desc "Tokotachi CLI - Project scaffolding and management tool"
  homepage "https://github.com/axsh/tokotachi"
  version "0.10.1"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/axsh/tokotachi/releases/download/v0.10.1/tt_darwin_arm64.tar.gz"
      sha256 "4f3bb1a405cd070b308d4cd810c7a2e1f3262a455a6b79c0104860f681d857db"
    else
      url "https://github.com/axsh/tokotachi/releases/download/v0.10.1/tt_darwin_amd64.tar.gz"
      sha256 "7a91df05e82b8f9c210a959167d34676ea93e7deaeb0dfda4d9c310dfc305221"
    end
  end

  on_linux do
    if Hardware::CPU.arm?
      url "https://github.com/axsh/tokotachi/releases/download/v0.10.1/tt_linux_arm64.tar.gz"
      sha256 "a6b5aabd38405649c3111d065c576d726ee283c1bf320292a7a221c44c0f8cba"
    else
      url "https://github.com/axsh/tokotachi/releases/download/v0.10.1/tt_linux_amd64.tar.gz"
      sha256 "b9786a68e707108bc0dd116305daf7286d105d5e698587aebe40e67dc94a3d06"
    end
  end

  def install
    bin.install "tt"
  end

  test do
    system "#{bin}/tt", "version"
  end
end
