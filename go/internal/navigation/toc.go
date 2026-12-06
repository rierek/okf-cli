package navigation

import (
	"fmt"
	"strings"

	"github.com/rierek/okf-cli/go/internal/catalogue"
	"github.com/rierek/okf-cli/go/internal/cli"
	"github.com/rierek/okf-cli/go/internal/envelope"
	"github.com/rierek/okf-cli/go/internal/frontmatter"
	"github.com/rierek/okf-cli/go/internal/pyjson"
	"github.com/rierek/okf-cli/go/internal/stdio"
	"github.com/rierek/okf-cli/go/internal/textout"
)

func tocArgs() []cli.Arg {
	return []cli.Arg{
		{Dest: "path", Help: "<bundle>/<concept-id> to list headings for"},
		{Flags: []string{"--level"}, Type: cli.Int, Default: 2,
			Help: "heading level to list (default 2 = h2); 0 = full indented tree"},
		cli.JSON(),
	}
}

// runToc is Python cmd_toc: the headings of one concept at one level, or all as an indented tree.
func runToc(root string, a *cli.Args) (any, error) {
	ap, err := catalogue.ResolveConcept(root, a.String("path"))
	if err != nil {
		return nil, err
	}
	text, err := catalogue.ReadFile(ap)
	if err != nil {
		return nil, err
	}
	doc := frontmatter.Read(text)
	typ, title, _ := frontmatter.Meta(doc.Data(), stem(ap))
	level := a.Int("level")
	var heads []catalogue.Heading
	for _, h := range catalogue.IterHeadings(doc.Body) {
		if level == 0 || h.Level == level {
			heads = append(heads, h)
		}
	}
	if a.JSON {
		items := make([]pyjson.Obj, len(heads))
		for i, h := range heads {
			items[i] = pyjson.O("level", h.Level, "text", h.Text)
		}
		nextToc(a, len(heads))
		return pyjson.O("path", conceptPath(root, ap), "title", title, "type", typ, "headings", items), nil
	}
	stdio.Printf("# %s  [%s]\n", title, typ)
	for _, h := range heads {
		if level == 0 {
			stdio.Printf("%s- %s\n", strings.Repeat("  ", h.Level-1), h.Text)
		} else {
			stdio.Printf("- %s\n", h.Text)
		}
	}
	noun, nouns := "heading", "headings"
	if level != 0 {
		noun, nouns = fmt.Sprintf("h%d heading", level), fmt.Sprintf("h%d headings", level)
	}
	stdio.Println("toc: " + textout.Plural(len(heads), noun, nouns))
	nextToc(a, len(heads))
	return nil, nil
}

// nextToc is the step after `toc`: read one section by its heading. No headings, no step.
func nextToc(a *cli.Args, n int) {
	if n > 0 {
		envelope.Next("okf read " + cli.Quote(a.String("path")) + ` --section "<heading>"`)
	}
}
