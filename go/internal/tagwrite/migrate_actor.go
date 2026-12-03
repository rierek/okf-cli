package tagwrite

import (
	"go.yaml.in/yaml/v3"
	"path/filepath"
	"regexp"
	"strings"

	"nas/volume1/data/git/okf-tools/go/internal/catalogue"
	"nas/volume1/data/git/okf-tools/go/internal/frontmatter"
	"nas/volume1/data/git/okf-tools/go/internal/okferr"
	"nas/volume1/data/git/okf-tools/go/internal/pytext"
	"nas/volume1/data/git/okf-tools/go/internal/spec"
	"nas/volume1/data/git/okf-tools/go/internal/yamlpatch"
)

// The selector rule set of migrate (D88): `--actor <selector>[,<selector>…]=<actor>` maps the files a
// selector names to an actor. A selector is `*` (every file) or a type, optionally followed by `@topics`
// (files under a topic root) or `@archive` (files below the bundle-level `_archive/`). The most
// specific selector that matches a file decides, in this order: `<Type>@archive`, `*@archive`,
// `<Type>@topics`, `<Type>`, `*@topics`, `*`.

// selector is one parsed selector: typ is "*" for any type, place is "", "topics" or "archive".
type selector struct{ typ, place string }

// precedence is the selectors a file with type typ and place place matches, most specific first.
func precedence(typ, place string) []selector {
	var out []selector
	add := func(t, p string) {
		if t != "" {
			out = append(out, selector{t, p})
		}
	}
	if place == "archive" {
		add(typ, "archive")
		add("*", "archive")
	}
	if place == "topics" {
		add(typ, "topics")
	}
	add(typ, "")
	if place == "topics" {
		add("*", "topics")
	}
	add("*", "")
	return out
}

var selectorTypeRE = regexp.MustCompile(`^[^\s@,=*]+$`)

func parseSelector(s string) (selector, bool) {
	typ, place, hasPlace := strings.Cut(s, "@")
	if hasPlace && place != "topics" && place != "archive" {
		return selector{}, false
	}
	if typ != "*" && !selectorTypeRE.MatchString(typ) {
		return selector{}, false
	}
	return selector{typ, place}, true
}

// actorRules is the selectors of one flag with their actors.
type actorRules map[selector]string

// parseActorRules reads the values of a repeatable flag (`--actor`): each is `<selectors>=<actor>`.
// A selector that is not in the grammar, an actor that follows no §5 convention and a selector given
// two actors are invalid_input, before any file is planned.
func parseActorRules(flag string, values []string) (actorRules, error) {
	rules := actorRules{}
	for _, v := range values {
		list, actor, ok := strings.Cut(v, "=")
		if !ok || list == "" {
			return nil, okferr.Newf(okferr.InvalidInput, "%s %s is not <selector>[,<selector>…]=<actor>", flag, pytext.ReprStr(v))
		}
		if _, _, ok := spec.ParseActorText(actor); !ok {
			return nil, okferr.Newf(okferr.InvalidInput, "%s %s: %s is not an actor (<scheme>:<id> or <producer>/<version>)",
				flag, pytext.ReprStr(v), pytext.ReprStr(actor))
		}
		for _, s := range strings.Split(list, ",") {
			sel, ok := parseSelector(s)
			if !ok {
				return nil, okferr.Newf(okferr.InvalidInput, "%s %s: %s is not a selector (<Type>, *, and each with @topics or @archive)",
					flag, pytext.ReprStr(v), pytext.ReprStr(s))
			}
			if prev, dup := rules[sel]; dup && prev != actor {
				return nil, okferr.Newf(okferr.InvalidInput, "%s: selector %s has two actors, %s and %s", flag, pytext.ReprStr(s), prev, actor)
			}
			rules[sel] = actor
		}
	}
	return rules, nil
}

// match is the actor of the most specific selector that names a file of type typ at place.
func (r actorRules) match(typ, place string) (string, bool) {
	for _, sel := range precedence(typ, place) {
		if actor, ok := r[sel]; ok {
			return actor, true
		}
	}
	return "", false
}

// filePlace is where a file lies in its bundle: "topics" under a topic root (`topics/` directly under
// the bundle root with a `topics.md` of type TopicAnchor; `topics/_archive/` is inside it), "archive"
// below the bundle-level `_archive/`, "" elsewhere. Both are relative to the bundle root, so a bundle
// reads the same inside a catalogue and on its own.
func (m *migrateRun) filePlace(ap string) string {
	b, ok := m.layout.BundleOf(ap)
	if !ok {
		return ""
	}
	rel, err := filepath.Rel(b.Root, ap)
	if err != nil {
		return ""
	}
	first, _, nested := strings.Cut(filepath.ToSlash(rel), "/")
	switch {
	case !nested:
		return ""
	case first == "_archive":
		return "archive"
	case first == "topics" && m.isTopicRoot(b.Root):
		return "topics"
	}
	return ""
}

// isTopicRoot reports that `<bundleRoot>/topics/` is a topic root, read once per bundle.
func (m *migrateRun) isTopicRoot(bundleRoot string) bool {
	if is, seen := m.topicRoots[bundleRoot]; seen {
		return is
	}
	is := false
	if text, ok, err := catalogue.ReadFileVerbatim(filepath.Join(bundleRoot, "topics", "topics.md")); err == nil && ok {
		is = frontmatter.Text(frontmatter.Read(text).Root, "type", "") == "TopicAnchor"
	}
	m.topicRoots[bundleRoot] = is
	return is
}

// timestampAt is the text of a `timestamp` value as `generated.at`: a date without time gets
// `T00:00:00Z`, every other value is copied verbatim, offsets and fractions included.
func timestampAt(text string) string {
	if dateOnlyRE.MatchString(text) {
		return text + "T00:00:00Z"
	}
	return text
}

var dateOnlyRE = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// timestampStep (D74, D79) replaces `timestamp` by `generated: {by, at}`. `by` comes from the --actor
// rules, never from git or a guess: a file no rule names stays and is a finding `no-actor-rule`. A
// file that has `generated` keeps it, and only `timestamp` goes.
func (m *migrateRun) timestampStep(f *migrateFile) ([]yamlpatch.Edit, error) {
	ts := frontmatter.Deref(frontmatter.Lookup(f.data, "timestamp"))
	switch {
	case !frontmatter.Has(f.data, "timestamp"):
		return nil, nil
	case frontmatter.Has(f.data, "generated"):
		return []yamlpatch.Edit{yamlpatch.DeleteKey("timestamp")}, nil
	case ts == nil || ts.Kind != yaml.ScalarNode || strings.TrimSpace(ts.Value) == "":
		m.finding(f.path, "timestamp", "not-mechanical", "timestamp is empty or no scalar")
		return nil, nil
	}
	actor, ok := m.actors.match(frontmatter.Text(f.data, "type", ""), m.filePlace(f.ap))
	if !ok {
		m.finding(f.path, "timestamp", "no-actor-rule", "no --actor rule names this file")
		return nil, nil
	}
	return []yamlpatch.Edit{yamlpatch.ReplaceKey("timestamp", "generated",
		yamlpatch.Map("by", yamlpatch.Str(actor), "at", yamlpatch.Str(timestampAt(ts.Value))))}, nil
}
