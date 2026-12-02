// Package rewrite holds the text-rewriting commands rewrite-path and fix-xml-tags.
package rewrite

import "nas/volume1/data/git/okf-tools/go/internal/cli"

// Register attaches rewrite-path and fix-xml-tags.
func Register(app *cli.App) {
	registerRewritePath(app)
	registerFixXMLTags(app)
}
