class Tt < Formula
  desc "Tokotachi CLI - Project scaffolding and management tool"
  homepage "https://github.com/axsh/tokotachi"
  version "0.11.0"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/axsh/tokotachi/releases/download/v0.11.0/tt_darwin_arm64.tar.gz"
      sha256 "cb1731fedc84e25d34a7fe2d2a169765d01190f4d926bf22d15950c25593e722"
    else
      url "https://github.com/axsh/tokotachi/releases/download/v0.11.0/tt_darwin_amd64.tar.gz"
      sha256 "be3c1535a27357398a269bf0751a4873fe8ee6382a8cbbb720624a58791c06a9"
    end
  end

  on_linux do
    if Hardware::CPU.arm?
      url "https://github.com/axsh/tokotachi/releases/download/v0.11.0/tt_linux_arm64.tar.gz"
      sha256 "6caf107f06356afd61e2859124e344df447af1e938aafb578ad15eb2b9544719"
    else
      url "https://github.com/axsh/tokotachi/releases/download/v0.11.0/tt_linux_amd64.tar.gz"
      sha256 "a9efdb6cbd941ec1af97282ff5ca46a3c13bf9f9f192e993dba6de452a1eecd5"
    end
  end

  def install
    bin.install "tt"
  end

  test do
    system "#{bin}/tt", "version"
  end
end
