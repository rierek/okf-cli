# Test fixtures

Shared fixture trees for link, check and migrate tests.

## mini-catalogue

Hand-written catalogue. `.okf.toml` marks it and declares `external = ["ext"]`.

| path | case |
|---|---|
| `alpha/` | declares `0.2` |
| `alpha/links.md` | every link form once: `/alpha/…`, `/beta/…`, `/TYPES.md`, `../beta/…`, `/x.md`, bare relative, umlaut, `%20`, `<…>` with title, code span, leaves the catalogue |
| `alpha/notes/index.md` | subdirectory index with only `okf_version` |
| `alpha/concepts/legacy.md` | `superseded_by: /alpha/…`, bare `resource` that resolves only from the bundle root, scalar `tags: a, b` |
| `beta/` | declares `0.3`, target of the sibling links |
| `ext/` | external bundle, declares `0.3`; `page.md` links `../alpha/…` |
| `_ctx/starter.md` | one ctx file |
| `_archive/gamma/` | archived bundle |
| `TYPES.md`, `README.md` | catalogue files |

The spec example bundles live in `../check/testdata/okf-examples/`.
