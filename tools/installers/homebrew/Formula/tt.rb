class Tt < Formula
  desc "Tokotachi CLI - Project scaffolding and management tool"
  homepage "https://github.com/axsh/tokotachi"
  version "0.10.0"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/axsh/tokotachi/releases/download/v0.10.0/tt_darwin_arm64.tar.gz"
      sha256 "dcdae8f6165c32d94de7eafd01976a3db57d72bd67e55f8a97a60103c3517345"
    else
      url "https://github.com/axsh/tokotachi/releases/download/v0.10.0/tt_darwin_amd64.tar.gz"
      sha256 "fde3fe7815e397f9dc9cf5903f2155cbc27534c408ef95a4372a51081bfc09b0"
    end
  end

  on_linux do
    if Hardware::CPU.arm?
      url "https://github.com/axsh/tokotachi/releases/download/v0.10.0/tt_linux_arm64.tar.gz"
      sha256 "6831ec925c887ca75e9ad2bc671e2512489c60b6b93e7ffb8a3da8ed2701b1f7"
    else
      url "https://github.com/axsh/tokotachi/releases/download/v0.10.0/tt_linux_amd64.tar.gz"
      sha256 "debc82b40b5baca4c022f23fbb7b08b7633e621ed0912253eca3048323350ae7"
    end
  end

  def install
    bin.install "tt"
  end

  test do
    system "#{bin}/tt", "version"
  end
end
