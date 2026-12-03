// Package commands wires every command package into a cli.App. It is shared by the okf binary and
// by the docs generator (cmd/okf-docgen), so both see the same command tree.
package commands

import (
	"github.com/rierek/okf-cli/go/internal/adopt"
	"github.com/rierek/okf-cli/go/internal/buildtagvec"
	"github.com/rierek/okf-cli/go/internal/check"
	"github.com/rierek/okf-cli/go/internal/cli"
	"github.com/rierek/okf-cli/go/internal/ctx"
	"github.com/rierek/okf-cli/go/internal/find"
	"github.com/rierek/okf-cli/go/internal/fts"
	"github.com/rierek/okf-cli/go/internal/glossarycmd"
	"github.com/rierek/okf-cli/go/internal/indexwrite"
	"github.com/rierek/okf-cli/go/internal/info"
	"github.com/rierek/okf-cli/go/internal/install"
	"github.com/rierek/okf-cli/go/internal/mcpserver"
	"github.com/rierek/okf-cli/go/internal/move"
	"github.com/rierek/okf-cli/go/internal/navigation"
	"github.com/rierek/okf-cli/go/internal/rewrite"
	"github.com/rierek/okf-cli/go/internal/semantic"
	"github.com/rierek/okf-cli/go/internal/tagwrite"
	"github.com/rierek/okf-cli/go/internal/tui"
	"github.com/rierek/okf-cli/go/internal/wikisync"
)

// commands lists the command packages, each exporting Register(*cli.App). A directory command whose
// package is not listed answers with a "not yet ported" error. A new command package adds ONE entry
// here, the mirror of Python's COMMAND_MODULES; there is no discovery.
var commands = []func(*cli.App){
	adopt.Register,
	check.Register,
	check.RegisterRule,
	ctx.Register,
	buildtagvec.Register,
	find.Register,
	fts.Register,
	glossarycmd.Register,
	indexwrite.Register,
	info.Register,
	install.Register,
	mcpserver.Register,
	move.Register,
	rewrite.Register,
	semantic.Register,
	navigation.Register,
	wikisync.Register,
	tagwrite.Register,
	tui.Register,
}

// Register attaches every command package to app, in the order of the list above.
func Register(app *cli.App) {
	for _, register := range commands {
		register(app)
	}
}
