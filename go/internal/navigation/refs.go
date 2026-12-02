package navigation

import (
	"os"
	"path/filepath"
	"strings"

	"nas/volume1/data/git/okf-tools/go/internal/catalogue"
	"nas/volume1/data/git/okf-tools/go/internal/cli"
	"nas/volume1/data/git/okf-tools/go/internal/linkscan"
	"nas/volume1/data/git/okf-tools/go/internal/okferr"
	"nas/volume1/data/git/okf-tools/go/internal/okflink"
	"nas/volume1/data/git/okf-tools/go/internal/pyjson"
)

func refsSpec() cli.Spec {
	return cli.Spec{
		Args: []cli.Arg{
			{Dest: "path", Help: "target file (abs, or relative to --root)"},
			{Flags: []string{"--scan-root"}, Help: "dir to scan (default: --root); pass repo root for repo-wide"},
			{Dest: "only_in", Flags: []string{"--in"}, Action: cli.StoreTrue, Help: "only inbound links"},
			{Dest: "only_out", Flags: []string{"--out"}, Action: cli.StoreTrue, Help: "only outbound links"},
			cli.JSON(),
		},
		Exclusive: []cli.Exclusive{{Dests: []string{"only_in", "only_out"}}},
		Handler:   runRefs,
	}
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// fieldValue is the JSON value of a link's path field: null for a body link.
func fieldValue(field string) any {
	if field == "" {
		return nil
	}
	return field
}

// fieldLabel is the text-mode mark of a path-field link: `  [superseded_by]`.
func fieldLabel(field string) string {
	if field == "" {
		return ""
	}
	return "  [" + field + "]"
}

// runRefs is Python cmd_refs: the inbound and outbound links of one file: markdown links and, labelled with
// their key path, path fields (§6.4).
func runRefs(root string, a *cli.Args) (any, error) {
	scanRoot := root
	if s := a.String("scan_root"); s != "" {
		var err error
		if scanRoot, err = catalogue.Abspath(s); err != nil {
			return nil, err
		}
	}
	path := a.String("path")
	target := path
	if !filepath.IsAbs(path) {
		// resolve against scan_root (the tree the path lives in) when given, else root; prefer
		// whichever actually exists.
		target = catalogue.Join(scanRoot, path)
		if !exists(target) {
			target = catalogue.Join(root, path)
		}
	}
	if !exists(target) {
		return nil, okferr.Newf(okferr.NotFound, "refs: target not found: %s", path)
	}
	wantIn, wantOut := !a.Bool("only_out"), !a.Bool("only_in")
	layout, err := okflink.Open(scanRoot)
	if err != nil {
		return nil, err
	}
	var hits []linkscan.Ref
	if wantIn {
		if hits, err = linkscan.BuildRefMatrix(layout, target); err != nil {
			return nil, err
		}
	}
	type outbound struct {
		link, target, field string
		exists, external    bool
	}
	var out []outbound
	if info, err := os.Stat(target); wantOut && strings.HasSuffix(target, ".md") && err == nil && info.Mode().IsRegular() {
		links, err := linkscan.OutboundLinks(layout, target)
		if err != nil {
			return nil, err
		}
		for _, l := range links {
			shown, err := linkscan.RefsDisplay(scanRoot, l.Target)
			if err != nil {
				return nil, err
			}
			out = append(out, outbound{l.Raw, shown, l.Field, l.Exists, l.External})
		}
	}
	if a.JSON {
		abs, err := catalogue.Abspath(target)
		if err != nil {
			return nil, err
		}
		rel, err := filepath.Rel(scanRoot, abs)
		if err != nil {
			return nil, err
		}
		d := pyjson.O("target", filepath.ToSlash(rel))
		if wantIn {
			in := make([]pyjson.Obj, len(hits))
			for i, h := range hits {
				in[i] = pyjson.O("source", h.Source, "link", h.Raw, "field", fieldValue(h.Field))
			}
			d.Set("inbound", in)
		}
		if wantOut {
			o := make([]pyjson.Obj, len(out))
			for i, l := range out {
				o[i] = pyjson.O("link", l.link, "target", l.target, "exists", l.exists, "external", l.external, "field", fieldValue(l.field))
			}
			d.Set("outbound", o)
		}
		return d, nil
	}
	w := newOut()
	defer w.Flush()
	if wantIn {
		printf(w, "inbound (%d):\n", len(hits))
		for _, h := range hits {
			printf(w, "  %s  ->  %s%s\n", h.Source, h.Raw, fieldLabel(h.Field))
		}
		if len(hits) == 0 {
			printf(w, "  (none)\n")
		}
	}
	if wantOut {
		printf(w, "outbound (%d):\n", len(out))
		for _, l := range out {
			missing := ""
			switch {
			case l.external:
				missing = "  [external]"
			case !l.exists:
				missing = "  [missing]"
			}
			printf(w, "  %s  ->  %s%s%s\n", l.link, l.target, fieldLabel(l.field), missing)
		}
		if len(out) == 0 {
			printf(w, "  (none)\n")
		}
	}
	return nil, nil
}
