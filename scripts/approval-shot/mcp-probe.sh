#!/bin/sh
# Speaks MCP to `okf mcp` over stdio (initialize, tools/list) and prints the server and the tool count.
# Uses $OKF, else $OKFT_DIR/go/bin/okft.
okf=${OKF:-$OKFT_DIR/go/bin/okft}
(printf '%s\n' \
  '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"po","version":"0"}}}' \
  '{"jsonrpc":"2.0","method":"notifications/initialized"}' \
  '{"jsonrpc":"2.0","id":2,"method":"tools/list"}') | "$okf" mcp | jq -c '.result.serverInfo // (.result.tools|length)'
