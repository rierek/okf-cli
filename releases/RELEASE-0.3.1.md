# okf-cli 0.3.1 — bundle in cwd, Windows binary, clearer limits

Release 0.3.1 is a patch release on OKF spec 0.3. Release page: <https://rierek.github.io/okf-cli/releases/v0-3-1/>.

## Why

okf-cli 0.3.0 had limits that a first-time user hits early: inside a foreign bundle okf worked on the configured catalogue instead, there was no Windows build, the binary name `okf` clashes with other OKF tools, and help texts named exit codes the commands do not return. 0.3.1 removes or narrows each of them.

## What changes for you

- **A declared bundle in the working directory wins.** Without `--root`, okf still takes the nearest catalogue marker above the working directory first. Without a marker, the nearest bundle whose root `index.md` declares `okf_version` is the root, before the `root` of `~/.config/okf/config.toml`. So `okf check --strict` inside `bundles/acme_retail` of the spec repository checks that bundle. A bundle without `okf_version` still needs `--root`. `--global` and `--root` are unchanged.
- **Windows binary.** Each release ships `okf-windows-amd64.exe`; CI builds and smoke-tests the Windows binary on Windows. Rename it to `okf.exe`. `okf install` is not tested on Windows yet.
- **`okf-cli` next to `okf`.** Homebrew links `okf-cli` to the same binary, a name no other OKF tool uses. Use it in scripts and MCP configs where `okf` is ambiguous.
- **Check findings name their profile.** Each finding and summary row of `okf check --json` carries `profile` (`OKF` for spec rules, `local` for catalogue rules), and `okf rule` shows a `Profile` column. On a single bundle only the `okf/*` rules run; `--ignore 'kc/*'` drops the catalogue rules in a catalogue.
- **Help texts match the exit codes.** `tags --validate` and the `ctx` verbs name exit 4, `okf --help` says that `--json` is a per-command flag, and a blocked or failed `okf install` names each step. `ctx edit` exits 2 when the editor cannot start.
- **Tag verbs name unparseable files.** `merge-tags`, `remove-tags` and `normalize-tags` list each file whose frontmatter does not parse on an `unparseable` line and count it.

## What is in this release

Run without --root inside a declared bundle, a Windows binary, an okf-cli alias, check findings with their profile, and help texts that match the exit codes, as patch release 0.3.1 on spec 0.3.

## Changes

- [OKFT-anrf] Run without --root inside a bundle whose root index.md declares okf_version, okf works on that bundle; a catalogue marker above still wins, and the configured root applies only when neither is found.
- [OKFT-ok7q] Help texts of tags --validate and ctx name exit class 4, the top help says --json is not global, and okf install names the blocked or failed steps instead of a bare count.
- [OKFT-tqrl] okf check --json and okf rule show the profile (OKF or local) of each rule, so a reader sees that kc/* rules are catalogue rules beyond the spec and can drop them with --ignore 'kc/*'.
- [OKFT-28w3] okf compiles for windows/amd64, the release ships okf-windows-amd64.exe, CI smoke-tests the binary on Windows and the release workflow runs the linux-amd64 binary before upload.
- [OKFT-krfi] The Homebrew formula links okf-cli to the okf binary, giving scripts and MCP configs a name that no other OKF tool uses.
- [OKFT-teir] README Limitations and wiki known-limitations reflect 0.3.1.

## Fixes

- [OKFT-sh4s] merge-tags, remove-tags and normalize-tags name each file whose frontmatter does not parse on an unparseable line and count it, instead of skipping it silently.
- [OKFT-ylht] Read-only protection covers paths inside the real target of a symlinked bundle on Linux too, and the CI find smoke reads the current find output.

## Upgrade notes

1. Run `brew update && brew upgrade okf-cli`, then check `okf --version` prints `okf-cli 0.3.1 (OKF spec 0.3)` and `okf-cli --version` prints the same line.
2. Root choice: if you run okf inside a bundle that declares `okf_version` and relied on it working on the configured catalogue, pass `--global`.
3. A script that compares the exact keys of `okf check --json` rows must allow the new key `profile`.
4. A script that parsed the old `okf install` failure message (`install failed with exit code 1`) must read `install: <n> step(s) blocked or failed: <steps>`; the exit code stays 1.
