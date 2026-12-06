package navigation

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/rierek/okf-cli/go/internal/catalogue"
	"github.com/rierek/okf-cli/go/internal/cli"
	"github.com/rierek/okf-cli/go/internal/envelope"
	"github.com/rierek/okf-cli/go/internal/frontmatter"
	"github.com/rierek/okf-cli/go/internal/linkscan"
	"github.com/rierek/okf-cli/go/internal/okflink"
	"github.com/rierek/okf-cli/go/internal/pyjson"
	"github.com/rierek/okf-cli/go/internal/stdio"
	"github.com/rierek/okf-cli/go/internal/textout"
)

func visualizeArgs() []cli.Arg {
	return []cli.Arg{
		{Dest: "bundle", Help: "bundle to render the graph for"},
		{Flags: []string{"--out"}, Help: "output path (default: <bundle>/assets/viz.html)"},
		cli.JSON(),
	}
}

type vizNode struct{ id, title, typ, body string }

// bundleGraph is Python bundle_graph: the nodes (concepts, by concept id) and edges (in-bundle
// markdown links read through the layout (§6), as often as written) of the bundle b.
func bundleGraph(layout *okflink.Layout, b okflink.Bundle) ([]pyjson.Obj, []pyjson.Obj, error) {
	concepts := map[string]string{} // cid -> abspath
	byPath := map[string]string{}   // abspath -> cid
	var ids []string
	for cid, ap := range catalogue.IterConcepts(b.Root, true) {
		concepts[cid], byPath[ap] = ap, cid
		ids = append(ids, cid)
	}
	sort.Strings(ids)
	nodes, edges := []pyjson.Obj{}, []pyjson.Obj{}
	for _, cid := range ids {
		text, err := catalogue.ReadFile(concepts[cid])
		if err != nil {
			return nil, nil, err
		}
		doc := frontmatter.Read(text)
		title := frontmatter.Text(doc.Data(), "title", "")
		if title == "" {
			title = cid
		}
		nodes = append(nodes, pyjson.O("id", cid, "title", title,
			"type", frontmatter.Text(doc.Data(), "type", ""), "body", doc.Body))
		links, err := linkscan.FileMdLinks(layout, concepts[cid])
		if err != nil {
			return nil, nil, err
		}
		for _, l := range links {
			if dest, ok := byPath[l.Resolved]; ok && l.Kind == okflink.InBundle && dest != cid {
				edges = append(edges, pyjson.O("source", cid, "target", dest))
			}
		}
	}
	return nodes, edges, nil
}

// runVisualize is Python cmd_visualize: writes the graph page, nothing else.
func runVisualize(root string, a *cli.Args) (any, error) {
	layout, err := okflink.Open(root)
	if err != nil {
		return nil, err
	}
	b, err := findBundle(root, layout.Bundles(), a.String("bundle"))
	if err != nil {
		return nil, err
	}
	bundle := b.Name
	nodes, edges, err := bundleGraph(layout, *b)
	if err != nil {
		return nil, err
	}
	out := a.String("out")
	if out == "" {
		out = filepath.Join(b.Root, "assets", "viz.html")
	}
	data, err := pyjson.Marshal(pyjson.O("name", bundle, "nodes", nodes, "edges", edges))
	if err != nil {
		return nil, err
	}
	html := strings.ReplaceAll(vizTemplate, "__DATA__", asciiJSON(string(data)))
	html = strings.ReplaceAll(html, "__NAME__", bundle)
	if err := os.MkdirAll(filepath.Dir(out), 0o777); err != nil {
		return nil, err
	}
	if err := os.WriteFile(out, []byte(html), 0o666); err != nil {
		return nil, err
	}
	if a.JSON {
		envelope.Next("open " + out + " in a browser")
		return pyjson.O("applied", true, "path", out, "nodes", len(nodes), "edges", len(edges)), nil
	}
	stdio.Printf("visualize: wrote %s (%s, %s)\n", out, textout.Plural(len(nodes), "node", "nodes"), textout.Plural(len(edges), "edge", "edges"))
	envelope.Next("open " + out + " in a browser")
	return nil, nil
}
