# Embedding endpoint, model and key from the user config: a local fake endpoint answers, its log shows what okf sent.
# catalogue: ~/.cache/okft-spec03-post
# env: HOME=~/
Sleep 1s
Type "python3 $OKFT_DIR/scripts/approval-shot/fake-embed.py 18741 2> /tmp/okft-embed.log &"
Enter
Sleep 2s
Type "mkdir -p $XDG_CONFIG_HOME/okf"
Enter
Sleep 2s
Type "cat >> $XDG_CONFIG_HOME/okf/config.toml <<'EOF'"
Enter
Sleep 1500ms
Type "[embedding]"
Enter
Sleep 1500ms
Type "endpoint = 'http://127.0.0.1:18741/v1/embeddings'"
Enter
Sleep 1500ms
Type "model = 'fake-hash-64'"
Enter
Sleep 1500ms
Type "key_env = 'FAKE_EMBED_KEY'"
Enter
Sleep 1500ms
Type "EOF"
Enter
Sleep 2s
Type "okft build-index"
Enter
Sleep 6s
Type "okft build-semantic-index"
Enter
Sleep 4s
Type "export FAKE_EMBED_KEY=secret"
Enter
Sleep 2s
Type "okft build-semantic-index"
Enter
Sleep 8s
Type "awk '{print $3, $5}' /tmp/okft-embed.log | sort | uniq -c"
Enter
Sleep 3s
Sleep 1500ms
Type "kill %1"
Enter
Sleep 2s
Screenshot embedding
