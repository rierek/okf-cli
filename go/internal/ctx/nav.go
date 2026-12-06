package ctx

import (
	"strings"

	"github.com/rierek/okf-cli/go/internal/catalogue"
	"github.com/rierek/okf-cli/go/internal/cli"
	"github.com/rierek/okf-cli/go/internal/linkscan"
	"github.com/rierek/okf-cli/go/internal/okferr"
	"github.com/rierek/okf-cli/go/internal/okflink"
	"github.com/rierek/okf-cli/go/internal/pyjson"
	"github.com/rierek/okf-cli/go/internal/pytext"
	"github.com/rierek/okf-cli/go/internal/stdio"
	"github.com/rierek/okf-cli/go/internal/textout"
)

func runInbound(root string, a *cli.Args) (any, error)  { return nav(root, a, "inbound") }
func runOutbound(root string, a *cli.Args) (any, error) { return nav(root, a, "outbound") }

// splitextRoot is os.path.splitext(p)[0]: p without its extension, where leading dots never start
// one.
func splitextRoot(p string) string {
	slash, dot := strings.LastIndexByte(p, '/'), strings.LastIndexByte(p, '.')
	if dot <= slash {
		return p
	}
	if strings.Trim(p[slash+1:dot], ".") == "" { // the name before the last dot is dots only
		return p
	}
	return p[:dot]
}

// navLink is one link of a member: the file that links to it (inbound), or the target it links to
// and whether that exists (outbound), with the link as written.
type navLink struct {
	source, target, raw string
	exists, external    bool
}

// obj is the JSON object of a link, in Python's key order.
func (l navLink) obj(inbound bool) pyjson.Obj {
	if inbound {
		return pyjson.O("source", l.source, "link", l.raw)
	}
	return pyjson.O("target", l.target, "link", l.raw, "exists", l.exists, "external", l.external)
}

// cells is the table row of a link of member: its source (inbound), or its target and status.
func (l navLink) cells(member string, inbound bool, paint textout.Painter) []string {
	if inbound {
		return []string{member, l.source, l.raw}
	}
	status := paint("ok")
	switch {
	case l.external:
		status = "external"
	case !l.exists:
		status = paint("missing")
	}
	return []string{member, l.target, l.raw, status}
}

// nav is Python _ctx_nav, the shared body of `inbound` and `outbound`: per member, the files that
// link to it or the targets it links to, without the links between members unless asked.
func nav(root string, a *cli.Args, direction string) (any, error) {
	slug, file, include := a.String("slug"), a.String("file"), a.Bool("include_internal")
	inbound := direction == "inbound"
	_, ms, err := members(root, slug)
	if err != nil {
		return nil, err
	}
	abs := make([]string, len(ms))
	for i, m := range ms {
		if abs[i], err = catalogue.Abspath(m.abspath); err != nil {
			return nil, err
		}
	}
	shown := make([]int, len(ms))
	for i := range ms {
		shown[i] = i
	}
	if file != "" {
		x := pytext.Lower(file)
		shown = shown[:0]
		for i, m := range ms {
			base := m.path[strings.LastIndexByte(m.path, '/')+1:]
			if x == pytext.Lower(m.title) || x == pytext.Lower(m.path) || x == pytext.Lower(splitextRoot(base)) {
				shown = append(shown, i)
			}
		}
		if len(shown) == 0 {
			return nil, die(okferr.NotFound, `no entry in %s matches --file "%s"`, slug, file)
		}
		if len(shown) > 1 {
			paths := make([]string, len(shown))
			for j, i := range shown {
				paths[j] = ms[i].path
			}
			return nil, die(okferr.InvalidInput, `--file "%s" matches several entries: %s`, file, strings.Join(paths, ", "))
		}
	}
	byLower := map[string][]int{}
	for i := range ms {
		key := pytext.Lower(abs[i])
		byLower[key] = append(byLower[key], i)
	}
	// owners are the members that are the file ap (Python owners()).
	owners := func(ap string) ([]int, error) {
		var out []int
		for _, i := range byLower[pytext.Lower(ap)] {
			same, err := catalogue.CtxSameFile(ap, abs[i])
			if err != nil {
				return nil, err
			}
			if same {
				out = append(out, i)
			}
		}
		return out, nil
	}

	layout, err := okflink.Open(root)
	if err != nil {
		return nil, err
	}
	links := make([][]navLink, len(ms))
	if inbound {
		// one catalogue scan per call; the links are bucketed by member afterwards
		for l, err := range linkscan.IterMdLinks(layout) {
			if err != nil {
				return nil, err
			}
			if strings.HasPrefix(l.Source, catalogue.CtxDir+"/") || l.Kind == okflink.External {
				continue // a link out of the catalogue, or out of an external bundle, names no member
			}
			targets, err := owners(l.Resolved)
			if err != nil {
				return nil, err
			}
			for _, i := range targets {
				if !include {
					srcAbs, err := catalogue.Abspath(catalogue.Join(root, l.Source))
					if err != nil {
						return nil, err
					}
					fromMember, err := owners(srcAbs)
					if err != nil {
						return nil, err
					}
					if len(fromMember) > 0 {
						continue
					}
				}
				links[i] = append(links[i], navLink{source: l.Source, raw: l.Raw})
			}
		}
	} else {
		for _, i := range shown {
			if !ms[i].alive || !strings.HasSuffix(ms[i].path, ".md") {
				continue
			}
			outs, err := linkscan.OutboundLinks(layout, abs[i])
			if err != nil {
				return nil, err
			}
			for _, o := range outs {
				if o.External { // never looked up, never a member
					target, err := linkscan.RefsDisplay(root, o.Target)
					if err != nil {
						return nil, err
					}
					links[i] = append(links[i], navLink{target: target, raw: o.Raw, external: true})
					continue
				}
				if !include {
					toMember, err := owners(o.Target)
					if err != nil {
						return nil, err
					}
					if len(toMember) > 0 {
						continue
					}
				}
				target, err := linkscan.RefsDisplay(root, o.Target)
				if err != nil {
					return nil, err
				}
				links[i] = append(links[i], navLink{target: target, raw: o.Raw, exists: o.Exists})
			}
		}
	}

	if a.JSON {
		rows := make([]pyjson.Obj, len(shown))
		for j, i := range shown {
			objs := make([]pyjson.Obj, len(links[i]))
			for k, l := range links[i] {
				objs[k] = l.obj(inbound)
			}
			row := pyjson.O("path", ms[i].path)
			if !inbound {
				row.Set("dead", !ms[i].alive)
			}
			row.Set("links", objs)
			rows[j] = row
		}
		return pyjson.O("slug", slug, "direction", direction, "include_internal", include, "members", rows), nil
	}

	scope := "external targets only"
	if inbound {
		scope = "external sources only"
	}
	if include {
		scope = "including internal links"
	}
	paint := textout.Stdout()
	header := []string{"Member", "Source", "Link"}
	if !inbound {
		header = []string{"Member", "Target", "Link", "Status"}
	}
	var rows [][]string
	nLinks := 0
	for _, i := range shown {
		m := ms[i]
		if !inbound && !m.alive {
			rows = append(rows, []string{m.path, "(entry file missing)", "", paint("missing")})
			continue
		}
		for _, l := range links[i] {
			nLinks++
			rows = append(rows, l.cells(m.path, inbound, paint))
		}
	}
	stdio.Print(textout.Table(header, rows))
	stdio.Printf("ctx %s: %s in %s, %s\n", direction, textout.Plural(nLinks, "link", "links"),
		textout.Plural(len(shown), "member", "members"), scope)
	return nil, nil
}
