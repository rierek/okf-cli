# validate.py parity fixtures

`parity_test.go` checks every directory here as one bundle at the instant `2026-12-01T00:00:00Z`
and compares the okf findings with the findings that `validate.py` recorded for it.

## Layout

- `<case>/` is one bundle: its root holds `index.md` and the concept files.
- `<case>.json` is the recorded `validate.py` output of `<case>/`.

`validate.py` is the reference validator of the spec (spec commit 527e81a). The tests never run
Python; the recorded JSON is the reference. The comparison keys are `(code, level, path)` with a
bundle-relative `path`; `line` and `message` are not compared. Findings of okf rules without a
validate.py code (`kc/` rules, `okf/bundle/version`) are ignored.

## Capture

From `go/internal/check/testdata`, with PyYAML installed:

```sh
python3 okf-examples/validate.py parity/<case> --json --now 2026-12-01T00:00:00Z \
  | python3 -c 'import json,sys; d=json.load(sys.stdin); d["bundle"]="<case>"; json.dump(d,sys.stdout,indent=2); print()' \
  > parity/<case>.json
```

The `bundle` key holds the case name instead of the absolute path of the capturing machine.

## Adding a case

A rule task adds one mutated copy of `clean/` per validate.py code it maps (`<code>-<what>/`,
for example `w105-bad-status/`) and its `.json`, captured as above. The runner picks it up.
