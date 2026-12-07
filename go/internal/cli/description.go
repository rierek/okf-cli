package cli

import "github.com/rierek/okf-cli/go/internal/spec"

// Version is the okf-cli build version; the release task sets the release number.
const Version = "0.3.1"

// VersionLine is what `okf --version` prints and `okf prime` opens with.
const VersionLine = "okf-cli " + Version + " (OKF spec " + spec.CurrentVersion + ")"

// topDescription is the text above the option list of okf --help.
const topDescription = "okf — navigation, search and maintenance for an OKF Knowledge Catalogue.\n" +
	"This is " + VersionLine + ".\n" +
	"\n" +
	"A *catalogue* is a directory whose immediate subdirectories (not starting with\n" +
	"'.' or '_') are OKF *bundles*. okf is one static binary and needs no runtime.\n" +
	"\n" +
	"--json is not global: each command takes it after the command (okf find x --json).\n" +
	"\n" +
	"Run `okf --help` for the command directory (flat + grouped by purpose),\n" +
	"and `okf <command> --help` for one command's options. Both are generated\n" +
	"from the command table; this text lists no command by hand.\n" +
	"\n" +
	"Catalogue root: --root (a `~` is expanded), else the nearest catalogue above cwd (.okf.toml,\n" +
	"or SPEC.md plus TYPES.md, also in a docs/ child), else the nearest bundle above cwd whose root\n" +
	"index.md declares okf_version, else `root` in $XDG_CONFIG_HOME/okf/config.toml (default\n" +
	"~/.config/okf/config.toml). --global takes that configured root and skips the search\n" +
	"above cwd; it excludes --root.\n" +
	"\n" +
	"Root detection (OKF spec " + spec.CurrentVersion + "), in this order: a catalogue marker makes the root a catalogue;\n" +
	"else frontmatter in the root index.md makes it one bundle; else it is taken as a single\n" +
	"bundle, with a note.\n"
