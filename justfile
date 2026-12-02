set shell := ["bash", "-uc"]
# Container-Lebenszyklus just wt start|merge|finish -- eine Quelle in den dotfiles.
# mod?: fehlt die Datei (CI, andere Rechner), entfaellt nur das Modul.
mod? wt '~/.config/just/wt.just'

# Verzeichnis der Test- und Quelldateien
cli_dir := "cli"
# Catalogue-Root fuer Smoke-Laeufe gegen einen echten Store
catalogue := env_var("HOME") + "/Obsidian/Knowledge-Catalogue"
# Verzeichnis des Go-Moduls (go.mod liegt dort) und Ausgabe des Builds relativ dazu; der Pfad
# {{go_dir}}/{{go_out}} ist der eine Binary-Pfad
go_dir := "go"
go_out := "bin/okf"
# Fixture-Catalogue: Ziel der Go-Smoke-Laeufe und der Completion-Pruefung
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

# `okf find` mit einem PATH ohne python3 und uv: das Binary braucht keine Laufzeitumgebung (R-01); verlangt Treffer
go-find-smoke: go-build
    #!/usr/bin/env bash
    set -euo pipefail
    hits="$(env -i PATH="$(mktemp -d)" "$PWD/{{go_dir}}/{{go_out}}" --root {{fixture_catalogue}} find recipe)"
    grep -q "^rank: 1" <<<"$hits" || { echo "okf find printed no hits: $hits" >&2; exit 1; }
    printf '%s\n' "$hits" | head -n 3

# zsh-Completion Ende zu Ende im PTY: Go-Binary gegen Python-CLI auf Wegwerf-HOMEs (scripts/completion_check.py)
completion-check: go-build
    python3 scripts/completion_check.py --binary {{go_dir}}/{{go_out}} --fixture {{fixture_catalogue}}

# Homebrew-Formel lokal pruefen: aus den Quellen bauen und `brew test` in einem Wegwerf-Tap (scripts/brew-local-check.sh)
brew-local-check:
    scripts/brew-local-check.sh

# Paritaetsprobe von `okf install`: Python-CLI und Go-Binary Seite an Seite auf Wegwerf-HOMEs (--only NAME, --fast, --list)
install-parity *ARGS: go-build
    python3 scripts/install_parity.py {{ARGS}}
# Die Completion-Skripte des Go-Binarys (go/internal/complete/okf.*) aus cli/_okf und argcomplete 3.7.2
# neu schreiben; --check vergleicht nur und bricht bei Abweichung ab
go-completion-scripts *ARGS:
    uv run --no-project --with argcomplete==3.7.2 python scripts/go_completion_scripts.py {{ARGS}}

# Wheel und sdist nach dist/ bauen (uv build, Backend hatchling laut pyproject.toml)
build:
    uv build

# Paket pruefen: bauen, twine check --strict, Wheel in leerer venv installieren, okf --help
pack-check:
    scripts/pack-check.sh

# Offline Eval-Gate: lexikalische Messung auf Wegwerf-Catalogue gegen die eingefrorene Baseline, nur S1-literal-Guard (OKFT-cuj7)
eval-gate:
    scripts/eval-gate.sh

# Skill-Evals mit headless omp-Agenten (kostet Tokens): just skill-eval --only write- --models small=claude-haiku-4-5
skill-eval *ARGS:
    python3 scripts/skill-eval.py {{ARGS}}

# Changes/Fixes-Block einer Release-Seite aus den Beans eines Meilensteins: just release-notes OKFT-xxxx [--write wiki/releases/<v>.md]; ohne --write auf stdout, mit --write nur der Bereich zwischen den generated-Markern
release-notes MILESTONE *ARGS:
    python3 scripts/release-notes.py {{MILESTONE}} {{ARGS}}

# Gate A (EARS-Form der Acceptance Criteria) gegen rohe .beans/-Dateien, z.B. `just gate-a ../.beans/OKFT-xxxx--slug.md`. Exit 0 = sauber, 1 = Befund, 2 = Fehlaufruf.
gate-a *ARGS:
    @test -n "{{ARGS}}" || { echo "just gate-a <bean-datei>... — kein Bean genannt" >&2; exit 2; }
    @cd "{{invocation_directory()}}" && ahm gate-a {{ARGS}}

# okf bei Agents und Shells einrichten: zeigt den Plan, `just setup --apply` fuehrt ihn aus (--uninstall, --only: siehe `okf install --help`)
setup *ARGS:
    uv run --script {{cli_dir}}/okf-cli.py install {{ARGS}}

# Verpackungs-Smoke: Wheel bauen, in Wegwerf-venv installieren, CLI + MCP-stdio gegen die installierte Kopie pruefen
smoke-pack:
    scripts/pack-smoke.sh

# Konformitaets-Scan des Catalogue (§9 + lokale Invarianten)
check root=catalogue:
    uv run --script {{cli_dir}}/okf-cli.py --root {{root}} check

# Agent-Onboarding gegen den echten Catalogue ausgeben
prime root=catalogue:
    uv run --script {{cli_dir}}/okf-cli.py --root {{root}} prime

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
