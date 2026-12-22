class Gco < Formula
  desc "Clone git repositories into a predictable place and cd back to them"
  homepage "https://github.com/zerovox/gco"
  url "https://github.com/zerovox/gco/archive/refs/tags/@TAG@.tar.gz"
  sha256 "@SHA256@"
  license "MIT"

  depends_on "go" => :build

  def install
    system "go", "build", *std_go_args(ldflags: "-s -w -X main.version=#{version}")
  end

  def caveats
    <<~EOS
      To let gco change directory and complete repository names, add this to the
      end of ~/.zshrc (or use bash in ~/.bashrc):
        eval "$(gco init zsh)"
      It replaces any existing gco alias, such as the common one for git checkout.
    EOS
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/gco --version")
    (testpath/"src/github.com/me/thing/.git").mkpath
    ENV["GCO_ROOT"] = testpath/"src"
    assert_equal "#{testpath}/src/github.com/me/thing", shell_output("#{bin}/gco cd thi").strip
  end
end
