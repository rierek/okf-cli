#!/bin/sh
# Speaks MCP to `okf mcp` over stdio (initialize, tools/list) and prints the server and the tool count.
# The server stops at the end of its input, so the input stays open for one second. Uses $OKF, else $OKFT_DIR/go/bin/okft.
okf=${OKF:-$OKFT_DIR/go/bin/okft}
(printf '%s\n' \
  '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"po","version":"0"}}}' \
  '{"jsonrpc":"2.0","method":"notifications/initialized"}' \
  '{"jsonrpc":"2.0","id":2,"method":"tools/list"}'; sleep 1) | "$okf" mcp | jq -c '.result.serverInfo // (.result.tools|length)'
