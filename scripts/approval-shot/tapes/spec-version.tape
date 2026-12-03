# Version line, prime header and the MCP server answering with its version.
# catalogue: ~/.cache/okft-spec03-post
# env: HOME=~/
Sleep 1s
Type "okft --version"
Enter
Sleep 2s
Type "okft prime | sed -n 1p"
Enter
Sleep 3s
Type "$OKFT_DIR/scripts/approval-shot/mcp-probe.sh"
Enter
Sleep 4s
Screenshot version
