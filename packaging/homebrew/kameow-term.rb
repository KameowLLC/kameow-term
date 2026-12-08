# Draft Homebrew formula; no tap is published yet.
# After tagging a release, update the version in `url` and `sha256`:
#   curl -L https://github.com/KameowLLC/kameow-term/archive/refs/tags/v0.1.0.tar.gz | shasum -a 256
# A tap would hold this file as Formula/kameow-term.rb of KameowLLC/homebrew-tap.
class KameowTerm < Formula
  desc "Mobile-friendly web terminal with customizable key buttons"
  homepage "https://github.com/KameowLLC/kameow-term"
  url "https://github.com/KameowLLC/kameow-term/archive/refs/tags/v0.1.0.tar.gz"
  sha256 "f34141bdaf3d88d1e766667d880cb098788a86c43095230e1efbac68acee2b94"
  license "MIT"
  head "https://github.com/KameowLLC/kameow-term.git", branch: "main"

  depends_on "go" => :build

  def install
    system "go", "build", *std_go_args(ldflags: "-s -w -X main.version=#{version}"), "./cmd/kameow-term"
  end

  service do
    run [opt_bin/"kameow-term"]
    keep_alive true
    environment_variables PATH: std_service_path_env
    log_path var/"log/kameow-term.log"
    error_log_path var/"log/kameow-term.log"
  end

  def caveats
    <<~EOS
      kameow-term listens on 127.0.0.1:7681. Browsers sign in once with a link
      from:
        kameow-term -login-url
      Put it behind an authenticating proxy (for example Cloudflare Access)
      before exposing it to a network, and pass -access-team / -access-aud
      so that kameow-term verifies the Access token itself.

      brew services starts kameow-term without arguments. Put flags in
        ~/Library/Application Support/kameow-term/flags   (macOS)
        ~/.config/kameow-term/flags                       (Linux)
      one per line, for example:
        -access-team myteam
        -access-aud <AUD tag>
    EOS
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/kameow-term -version")

    port = free_port
    pid = spawn bin/"kameow-term", "-addr", "127.0.0.1:#{port}", "-macros", testpath/"macros.json"
    begin
      sleep 2
      # Without the login token, only the sign-in page is served.
      assert_match "sign in", shell_output("curl -s -L http://127.0.0.1:#{port}/")
      assert_match "unauthorized", shell_output("curl -s http://127.0.0.1:#{port}/api/macros")
      # The login URL signs curl in; the cookie then opens the page and the API.
      url = shell_output("#{bin}/kameow-term -addr 127.0.0.1:#{port} -login-url").lines.first.strip
      jar = testpath/"cookies"
      assert_match "<title>kameow-term</title>", shell_output("curl -s -L -c #{jar} -b #{jar} '#{url}'")
      assert_match "\"label\"", shell_output("curl -s -b #{jar} http://127.0.0.1:#{port}/api/macros")
    ensure
      Process.kill("TERM", pid)
      Process.wait(pid)
    end
  end
end
