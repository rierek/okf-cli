package cli

// topDescription is the text above the option list of okf --help.
const topDescription = "okf — navigation, search and maintenance for an OKF Knowledge Catalogue.\n" +
	"\n" +
	"A *catalogue* is a directory whose immediate subdirectories (not starting with\n" +
	"'.' or '_') are OKF *bundles*. okf is one static binary and needs no runtime.\n" +
	"\n" +
	"Run `okf --help` for the command directory (flat + grouped by purpose),\n" +
	"and `okf <command> --help` for one command's options. Both are generated\n" +
	"from the command table; this text lists no command by hand.\n" +
	"\n" +
	"Catalogue root: --root (a `~` is expanded), else the nearest catalogue above cwd (.okf.toml,\n" +
	"or SPEC.md plus TYPES.md, also in a docs/ child), else `root` in $XDG_CONFIG_HOME/okf/config.toml\n" +
	"(default ~/.config/okf/config.toml). --global takes that configured root and skips the search\n" +
	"above cwd; it excludes --root.\n"
