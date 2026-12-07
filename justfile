set shell := ["bash", "-uc"]
# Container-Lebenszyklus just wt start|merge|finish -- eine Quelle in den dotfiles.
# mod?: fehlt die Datei (CI, andere Rechner), entfaellt nur das Modul.
mod? wt '~/.config/just/wt.just'

# Catalogue-Root fuer Smoke-Laeufe gegen einen echten Store
catalogue := env_var("HOME") + "/Obsidian/Knowledge-Catalogue"
# Verzeichnis des Go-Moduls (go.mod liegt dort) und Ausgabe des Builds relativ dazu; der Pfad
# {{go_dir}}/{{go_out}} ist der eine Binary-Pfad
go_dir := "go"
go_out := "bin/okf"
# Fixture-Catalogue: Ziel der Go-Smoke-Laeufe
fixture_catalogue := "tests/catalogue"

# Alle Rezepte auflisten
default:
    @just --list

# Testsuite: die Go-Tests des Moduls
test: go-test

# Go-Tests des Moduls (go/, alle Pakete); die TUI-Frames liegen als Goldens in go/internal/tui/testdata, `go test ./internal/tui -update` schreibt sie neu
go-test:
    go test -C {{go_dir}} ./...

# Go-Binary bauen (statisch, ohne cgo) nach go/bin/okf
go-build:
    CGO_ENABLED=0 go build -C {{go_dir}} -trimpath -buildvcs=false -o {{go_out}} ./cmd/okf

# Release artefacts in dist/: okf-<os>-<arch> for the five platforms (`.exe` suffix for windows/amd64), okf-skill.tar.gz (skills/okf of HEAD, uncommitted skill changes do not ship), SHA256SUMS; go/bin/okf is the host build afterwards
dist:
    #!/usr/bin/env bash
    set -euo pipefail
    rm -rf dist && mkdir dist
    for target in darwin/arm64 darwin/amd64 linux/amd64 linux/arm64 windows/amd64; do
      os="${target%/*}"
      GOOS="$os" GOARCH="${target#*/}" just go-build
      cp {{go_dir}}/{{go_out}} "dist/okf-${os}-${target#*/}$([ "$os" = windows ] && echo .exe)"
    done
    git archive --format=tar.gz --prefix=okf/ -o dist/okf-skill.tar.gz HEAD:skills/okf
    if command -v sha256sum >/dev/null; then sum=sha256sum; else sum="shasum -a 256"; fi
    (cd dist && $sum okf-* > SHA256SUMS)
    just go-build

# Run the dist binary of this host (after `just dist`): --version and a find on the fixture catalogue with an empty PATH
dist-smoke:
    #!/usr/bin/env bash
    set -euo pipefail
    bin="$PWD/dist/okf-$(go env GOOS)-$(go env GOARCH)"
    out="$("$bin" --version)" && grep -q '^okf-cli ' <<<"$out" || { echo "$bin --version printed: $out" >&2; exit 1; }
    just _find-smoke "$bin"

# `okf find` mit einem PATH ohne python3 und uv: das Binary braucht keine Laufzeitumgebung (R-01); verlangt Treffer
go-find-smoke: go-build
    just _find-smoke "$PWD/{{go_dir}}/{{go_out}}"

# find on the fixture catalogue with an empty PATH; prints the first hits, fails with the output when there are none
_find-smoke bin:
    #!/usr/bin/env bash
    set -euo pipefail
    hits="$(env -i PATH="$(mktemp -d)" "{{bin}}" --root {{fixture_catalogue}} find recipe)"
    grep -q "^find: [1-9]" <<<"$hits" || { echo "{{bin}} find printed no hits: $hits" >&2; exit 1; }
    printf '%s\n' "$hits" | head -n 3

# Homebrew-Formel lokal pruefen: Release-Artefakte mit `just dist` bauen, Formel aus dem Template rendern, im Wegwerf-Tap installieren und `brew test` (scripts/brew-local-check.sh)
brew-local-check:
    scripts/brew-local-check.sh

# Find-Recall messen (Entwicklungswerkzeug, kostet bei gesetztem VOYAGE_API_KEY Embedding-Aufrufe): Fixtures S1-S4 in eine Katalog-KOPIE saeen, Indexe bauen, die Zeilen von eval/golden.json ueber `okf --json` messen, Blob nach OUT schreiben; die Wurzel des User-Configs wird abgelehnt
eval root out: go-build
    go build -C {{go_dir}} -o bin/okf-eval ./cmd/okf-eval
    {{go_dir}}/bin/okf-eval --okf {{go_dir}}/{{go_out}} --golden eval/golden.json {{root}} {{out}}

# Skill-Evals mit headless omp-Agenten (kostet Tokens): just skill-eval --only write- --models small=claude-haiku-4-5
skill-eval *ARGS: go-build
    python3 scripts/skill-eval.py {{ARGS}}

# Changes/Fixes-Block einer Release-Seite aus den Beans eines Meilensteins: just release-notes OKFT-xxxx [--write wiki/releases/<v>.md]; ohne --write auf stdout, mit --write nur der Bereich zwischen den generated-Markern
release-notes MILESTONE *ARGS:
    python3 scripts/release-notes.py {{MILESTONE}} {{ARGS}}

# Gate A (EARS-Form der Acceptance Criteria) gegen rohe .beans/-Dateien, z.B. `just gate-a ../.beans/OKFT-xxxx--slug.md`. Exit 0 = sauber, 1 = Befund, 2 = Fehlaufruf.
gate-a *ARGS:
    @test -n "{{ARGS}}" || { echo "just gate-a <bean-datei>... — kein Bean genannt" >&2; exit 2; }
    @cd "{{invocation_directory()}}" && ahm gate-a {{ARGS}}

# okf bei Agents und Shells einrichten: zeigt den Plan, `just setup --apply` fuehrt ihn aus (--uninstall, --only: siehe `okf install --help`)
setup *ARGS: go-build
    {{go_dir}}/{{go_out}} install {{ARGS}}

# Konformitaets-Scan des Catalogue (§9 + lokale Invarianten)
check root=catalogue: go-build
    {{go_dir}}/{{go_out}} --root {{root}} check

# Agent-Onboarding gegen den echten Catalogue ausgeben
prime root=catalogue: go-build
    {{go_dir}}/{{go_out}} --root {{root}} prime

# Port der Doku-Site-Vorschau (eine Quelle)
docs_port := "4321"

# Befehlsseiten der Doku aus dem Befehlsbaum erzeugen (go/cmd/okf-docgen; Ausgabe gitignored)
docs-gen:
    go run -C go ./cmd/okf-docgen ../wiki/reference/commands

# Doku-Site bauen (Starlight, site/dist); laeuft in CI und lokal gleich
docs-build: docs-gen
    cd site && npm ci && npm run build

# Doku-Site im Dev-Server (Port: docs_port)
docs-dev: docs-gen
    cd site && npm run dev -- --port {{docs_port}}

# Echte okf-Ausgabe fuer die Startseite neu aufnehmen (site/src/data/demo.json; braucht go/bin/okf)
docs-capture: go-build
    node site/scripts/capture-demo.mjs

# GIFs und Screenshots der TUI-Seite neu aufnehmen (scripts/tui-media: vhs, ffmpeg, ImageMagick; Ausgabe site/public/media/tui).
# ARGS: Tape-Namen und/oder --theme=light|dark. Ohne VOYAGE_API_KEY entfaellt der semantische Index.
docs-tui-media *ARGS: go-build
    node --test scripts/tui-media/timeline.test.mjs
    node scripts/tui-media/build.mjs {{ARGS}}

# Rezept, das `just -g approval capture` je Medium ruft: Terminal-Ablaeufe von okf und okf tui als PNG oder GIF (Tape, Kopf, Takt: scripts/approval-shot/shot.mjs).
# kind: tape. target: scripts/approval-shot/tapes/<name>.tape[#<shot>][?theme=dark]. Nur `after` (der Checkout von head). Braucht vhs, ffmpeg, ImageMagick.
approval-shot kind target at out: go-build
    node --test scripts/tui-media/timeline.test.mjs
    node scripts/approval-shot/shot.mjs {{ quote(kind) }} {{ quote(target) }} {{ quote(at) }} {{ quote(out) }}

# Glossar-Demo (Register demo, veroeffentlichte Register tem und softarch, ein Dokument mit Block) in einen WEGWERF-Katalog schreiben, Standard ~/.cache/okft-catalogue; setzt die Demo bei jedem Lauf zurueck
glossary-demo-seed catalogue="":
    scripts/approval-shot/seed-glossary.sh {{ catalogue }}
