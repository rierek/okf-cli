# Repo copy of the tap formula (xRiErOS/homebrew-tap, Formula/okf-cli.rb) for the Go binary (OKFT-jyvt).
# It builds `okf` from source with `just go-build`, the one build command of the Go module (go/).
# At each release: set url, version and sha256 of the new rel-* tag, then copy to the tap.
# `version` is explicit because Homebrew misreads the rel-0-2-x tag name.
# Local check without the tap: scripts/brew-local-check.sh.
class OkfCli < Formula
  desc "CLI and MCP server for Open Knowledge Format (OKF) catalogues"
  homepage "https://github.com/xRiErOS/okf-cli"
  url "https://github.com/xRiErOS/okf-cli/archive/refs/tags/rel-0-2-6.tar.gz"
  version "0.2.6"
  sha256 "9fe0a99b0781de1672ffc341f8ba3b422f85e3659dc6ea8be8326c8abbe4f658"
  head "https://github.com/xRiErOS/okf-cli.git", branch: "main"
  license "Apache-2.0"

  depends_on "go" => :build
  depends_on "just" => :build

  def install
    system "just", "go-build"
    # `okf install` finds its package root as the nearest ancestor of the binary that holds
    # skills/okf/SKILL.md; here that is the keg prefix, next to bin/okf. The MCP server is
    # `okf mcp`: it needs no file besides the binary.
    bin.install "go/bin/okf"
    (prefix/"skills").install "skills/okf"
  end

  def caveats
    <<~EOS
      Wire okf into your coding agents and shells (previews first, changes nothing):
        okf install
      Then perform it:
        okf install --apply
    EOS
  end

  test do
    assert_match "usage:", shell_output("#{bin}/okf --help")
    # the package root of the binary is the keg: skills/okf sits next to bin/
    assert_path_exists prefix/"skills/okf/SKILL.md"
    # a stub `claude` makes the plan name the MCP command: the keg's own binary, with `mcp`
    (testpath/"stub").mkpath
    (testpath/"stub/claude").write "#!/bin/sh\nexit 0\n"
    chmod 0755, testpath/"stub/claude"
    plan = with_env(PATH: "#{testpath}/stub:#{ENV["PATH"]}") do
      shell_output("#{bin}/okf install --json --only claude")
    end
    assert_match "\"source\": \"#{opt_prefix}\"", plan
    assert_match "okf -- #{opt_bin}/okf mcp", plan
  end
end
