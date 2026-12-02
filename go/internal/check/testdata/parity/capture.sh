#!/bin/sh
# Record the validate.py findings of parity cases: capture.sh <case>...
# Needs python3 with PyYAML. Run it from anywhere; the fixtures are next to this script.
set -e
cd "$(dirname "$0")/.."
for c in "$@"; do
	python3 okf-examples/validate.py "parity/$c" --json --now 2026-12-01T00:00:00Z |
		python3 -c 'import json,sys; d=json.load(sys.stdin); d["bundle"]=sys.argv[1]; json.dump(d,sys.stdout,indent=2); print()' "$c" >"parity/$c.json"
done
