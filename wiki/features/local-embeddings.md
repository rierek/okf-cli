---
title: "Local embeddings for okf: Ollama, LM Studio and Voyage"
description: "Set the embedding endpoint of okf in one config table: a local Ollama or LM Studio server, or Voyage. Rebuild commands, real output and what leaves your machine."
---

## Local embeddings for `okf`

**Point okf at an embedding server in one config table. With a server on your own machine, no text leaves it.**

The semantic arm of [`okf find`](/okf-cli/features/search/) ranks concepts by the cosine of embedding vectors. okf sends one request format to one endpoint: an OpenAI-compatible `/v1/embeddings` URL. You choose the endpoint, the model and the environment variable that holds the key.

The outputs below come from okf-cli 0.3.0, run against a throwaway copy of the test catalogue and a local Ollama 0.40 with the model `bge-m3`.

## Settings

Put the table in the user config, `~/.config/okf/config.toml` (see [Configuration](/okf-cli/reference/configuration/)).

**Ollama** (local, no key):

```toml title="~/.config/okf/config.toml"
[embedding]
endpoint = "http://localhost:11434/v1/embeddings"
model = "bge-m3"
```

Pull the model once with `ollama pull bge-m3`.

**LM Studio** (local, no key). Start the local server in LM Studio, load an embedding model, and use the model name that LM Studio shows:

```toml title="~/.config/okf/config.toml"
[embedding]
endpoint = "http://localhost:1234/v1/embeddings"
model = "<the model name shown in LM Studio>"
```

The LM Studio setting was not run for this page. It uses the same request as Ollama.

**Voyage** (remote, the default). Without an `[embedding]` table okf uses these values, so an existing setup keeps working:

```toml title="~/.config/okf/config.toml"
[embedding]
endpoint = "https://api.voyageai.com/v1/embeddings"
model = "voyage-3-large"
key_env = "VOYAGE_API_KEY"
```

`key_env` names the variable that holds the key. okf sends it as `Authorization: Bearer <value>`. Without `key_env` okf sends no header. A key value in the file is refused.

## Build the index

Build the lexical index and the semantic index once. The second command embeds every concept that has no vector of the configured model yet:

```text
$ okf --root /tmp/emb-demo build-index
build-index: indexed 25 concepts -> /tmp/emb-demo/.fts/fts.sqlite
Next: okf find <query>
$ okf --root /tmp/emb-demo build-semantic-index
build-semantic-index: embedded 24 concepts -> /tmp/emb-demo/.tagvec/tag_vectors.sqlite
Next: okf find <query>
```

Run `okf build-semantic-index` again after you change concepts; it embeds only the new and changed ones. `--if-stale` skips the run when every concept is embedded.

Now ask a question that shares no word with the page you want. Without the semantic index the lexical arm finds nothing useful and says so:

```text
$ okf --root /tmp/emb-demo find "release software to production servers" --limit 5
rank:          1
path:          handbook/ops/retired-tool
provenance:    lexical

rank:          2
path:          recipes/seasonal/gazpacho
provenance:    lexical
…
find: 5 hits
note: semantic arm skipped (.tagvec cache/concept embeddings absent) — lexical results only
```

With the index, the semantic arm answers (only the `rank`, `path`, `provenance` and `score` lines are shown):

```text
$ okf --root /tmp/emb-demo find "release software to production servers" --limit 5 --breakdown
rank:          1
path:          handbook/ops/setup
provenance:    semantic
score:         cosine 0.44

rank:          2
path:          handbook/ops/deploy
provenance:    semantic
score:         cosine 0.44
…
find: 5 hits
note: semantic arm owns this ranking (lexical top-1 lacked a clear margin)
```

The test catalogue is small and its pages are short, so the cosines are close. The runbook `handbook/ops/deploy` is among the first two hits; the lexical arm did not list it.

## Tags use the same endpoint

`okf tags --register` embeds the new tags with the configured model and says so. `okf build-tagvec` embeds the tags that are still missing:

```text
$ okf --root /tmp/emb-demo tags --register release-notes "Notes that describe a release"
tags: registered 1 new tag in TAGS.md: release-notes
auto-embedded 1 new tag (bge-m3)
$ okf --root /tmp/emb-demo build-tagvec --produce --target tags
bge-m3: 13 tag(s) need embedding, 0 already cached
bge-m3: wrote 13/13 tag row(s)
$ okf --root /tmp/emb-demo build-tagvec --target tags
bge-m3: 0 tag(s) need embedding, 13 already cached
```

Without `--produce` the command plans and prints; it sends nothing. If the endpoint does not answer, `tags --register` still registers the tag and prints one warning that names the cause and says to run `okf build-tagvec --produce`.

## What leaves your machine

Only an endpoint that is not on your machine receives text:

| Command | Text sent to the endpoint |
|---|---|
| `okf build-semantic-index` | the title and body of every concept that needs a vector |
| `okf find` (when a semantic index exists) | the query text |
| `okf tags --register`, `okf build-tagvec --produce` | the tag slugs, and with `--target concepts` or `both` the concept texts |
| `okf build-tagvec` without `--produce` | nothing |

With Ollama or LM Studio on `localhost` the requests stay on your machine. With a remote endpoint such as Voyage, each text above goes to that service. To stop okf from sending, unset the variable named in `key_env` for that command, for the default `VOYAGE_API_KEY= okf …`: `build-semantic-index` then writes nothing, `find` falls back to the lexical arm, and each says which variable is missing.

## Wrong settings

An invalid setting is exit 2 and the message names the key:

```text
$ okf --root /tmp/emb-demo build-semantic-index      # key_env = "MY_EMBEDDING_KEY", variable not set
note: semantic index build skipped (MY_EMBEDDING_KEY not set) -- run again once it is set, or set it before the next SessionStart hook run
build-semantic-index: embedded 0 concepts -> /tmp/emb-demo/.tagvec/tag_vectors.sqlite
Next: set MY_EMBEDDING_KEY, then run okf build-semantic-index
$ okf --root /tmp/emb-demo build-tagvec --produce --target tags
MY_EMBEDDING_KEY is not set: the configured embedding endpoint needs its key (key_env); nothing was embedded
[exit 2]
$ okf --root /tmp/emb-demo build-semantic-index      # api_key = "…" in the table
ERROR: …/okf/config.toml: [embedding] key "api_key" is not allowed; keys are endpoint, model and key_env. Never put a key value in a file: name an environment variable in key_env
[exit 2]
```

Plain `http` is allowed with a `key_env` only for `localhost`, `127.0.0.0/8` and `::1`; any other host needs `https`, so a key never travels in clear text. A URL with a user name or password is refused, and okf follows no redirect.

## Change the model

Stored vectors keep the model that made them. When you change `model`, `okf build-semantic-index` embeds every concept again with the new model, and the semantic arm reads only vectors of the configured model. Vectors of the old model stay in `.tagvec/tag_vectors.sqlite` and do no harm.

## Reference

- [Configuration](/okf-cli/reference/configuration/)
- [Search with `okf find`](/okf-cli/features/search/)
- [`okf build-semantic-index`](/okf-cli/reference/commands/okf-build-semantic-index/)
- [Tags and registry](/okf-cli/features/tags-and-registry/)
