package tagwrite

import (
	"go.yaml.in/yaml/v3"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/rierek/okf-cli/go/internal/catalogue"
	"github.com/rierek/okf-cli/go/internal/cli"
	"github.com/rierek/okf-cli/go/internal/frontmatter"
	"github.com/rierek/okf-cli/go/internal/okferr"
	"github.com/rierek/okf-cli/go/internal/pytext"
	"github.com/rierek/okf-cli/go/internal/spec"
	"github.com/rierek/okf-cli/go/internal/yamlpatch"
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

// parseMigrateRules reads --actor and --verified.
func parseMigrateRules(a *cli.Args) (migrateRules, error) {
	actors, err := parseActorRules("--actor", a.Strings("actors"))
	if err != nil {
		return migrateRules{}, err
	}
	verified, err := parseActorRules("--verified", a.Strings("verified"))
	return migrateRules{actors, verified}, err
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

// migrateRules are the rules of one run: the `--actor` rules, which decide `generated.by`, and the
// `--verified` rules, which decide the actor of an appended `verified` event.
type migrateRules struct{ actors, verified actorRules }

// pick is the winning selector for a file of type typ at place, the most specific one among those of
// both flags (no fallback to a less specific selector), with its actor and its verified actor ("" for
// a selector the flag does not name). found is false when no selector matches.
func (r migrateRules) pick(typ, place string) (actor, verified string, found bool) {
	if typ == "" {
		return "", "", false // D88: a file without type is refused, `*` does not name it
	}
	for _, sel := range precedence(typ, place) {
		a, inActors := r.actors[sel]
		v, inVerified := r.verified[sel]
		if inActors || inVerified {
			return a, v, true
		}
	}
	return "", "", false
}

// filePlace is where a file lies in its bundle: "topics" under a topic root (`topics/` directly under
// the bundle root with a `topics.md` of type TopicIndex, or TopicAnchor, its former name;
// `topics/_archive/` is inside it), "archive" below the bundle-level `_archive/`, "" elsewhere. Both are relative to the bundle root, so a bundle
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
		typ := frontmatter.Text(frontmatter.Read(text).Root, "type", "")
		is = typ == "TopicIndex" || typ == "TopicAnchor"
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

// trustRank orders the tiers of §5.3, lowest first.
var trustRank = map[string]int{"unverified": 0, "machine-confirmed": 1, "human-reviewed": 2}

// timestampStep (D74, D79, D88) replaces `timestamp` by `generated: {by, at}` and, for a file whose
// winning selector has a `--verified` actor, appends `verified: {by, at}`. `by` comes from the rules,
// never from git or a guess: a file no rule names stays and is a finding `no-actor-rule`. A file that
// has `generated` keeps it, and only `timestamp` goes. A file whose trust tier the edits would lower
// stays as it is (`tier-drop`).
func (m *migrateRun) timestampStep(f *migrateFile) ([]yamlpatch.Edit, error) {
	if !frontmatter.Has(f.data, "timestamp") {
		return nil, nil
	}
	ts := frontmatter.Deref(frontmatter.Lookup(f.data, "timestamp"))
	hasGenerated := frontmatter.Has(f.data, "generated")
	usable := ts != nil && ts.Kind == yaml.ScalarNode && strings.TrimSpace(ts.Value) != ""
	actor, verifiedBy, found := m.rules.pick(frontmatter.Text(f.data, "type", ""), m.filePlace(f.ap))
	var edits []yamlpatch.Edit
	switch {
	case hasGenerated:
		edits = []yamlpatch.Edit{yamlpatch.DeleteKey("timestamp")}
	case !usable:
		m.finding(f.path, "timestamp", "not-mechanical", "timestamp is empty or no scalar")
		return nil, nil
	case actor == "":
		detail := "no --actor rule names this file"
		if frontmatter.Text(f.data, "type", "") == "" {
			detail = "the file has no type: no rule, not even *, applies to it"
		} else if found {
			detail = "the most specific selector of this file has no --actor"
		}
		m.finding(f.path, "timestamp", "no-actor-rule", detail)
		return nil, nil
	case isFuture(ts.Value):
		m.finding(f.path, "timestamp", "timestamp-in-future", "timestamp "+quoteValue(ts.Value)+" lies after now: it would be a generated.at that no later verification outdates")
		return nil, nil
	default:
		edits = []yamlpatch.Edit{yamlpatch.ReplaceKey("timestamp", "generated",
			yamlpatch.Map("by", yamlpatch.Str(actor), "at", yamlpatch.Str(timestampAt(ts.Value))))}
	}
	wrote := false
	if verifiedBy != "" {
		var more []yamlpatch.Edit
		if more, wrote = m.verifiedEdits(f, ts, usable, hasGenerated, verifiedBy); wrote {
			edits = append(edits, more...)
		}
	}
	if m.tierDrops(f, edits) {
		m.finding(f.path, "timestamp", "tier-drop", "the trust tier would fall from "+spec.TrustTier(f.data)+
			" because generated.at would be newer than the verified events; the timestamp edits are dropped")
		return nil, nil
	}
	if wrote {
		m.verified = append(m.verified, migrateVerified{f.path, verifiedBy, timestampAt(ts.Value)})
	}
	return edits, nil
}

// isFuture reports that the timestamp text is an instant after now (`--as-of` pins it): such a value
// as `generated.at` or `verified.at` would never be outdated by a later change (§5.3).
func isFuture(text string) bool {
	instant, ok := spec.ParseTimestampText(timestampAt(text))
	return ok && instant.After(spec.Utcnow())
}

// migrateVerified is a `verified` event the run appends: the file, the actor and the instant.
type migrateVerified struct{ path, by, at string }

// verifiedEdits appends `{by, at}` to `verified`, `at` being the converted timestamp. It reports a
// finding and appends nothing when the timestamp is older than the `generated.at` the file already
// has (`timestamp-older-than-generated`), when it is no instant, or when `verified` is no list or
// mapping. An existing `verified` keeps all its entries; a single mapping becomes a list.
func (m *migrateRun) verifiedEdits(f *migrateFile, ts *yaml.Node, usable, hasGenerated bool, by string) ([]yamlpatch.Edit, bool) {
	if !usable {
		m.finding(f.path, "timestamp", "not-mechanical", "timestamp is empty or no scalar: no verified event is written")
		return nil, false
	}
	at := timestampAt(ts.Value)
	instant, ok := spec.ParseTimestampText(at)
	if !ok {
		m.finding(f.path, "timestamp", "timestamp-unparseable", "timestamp "+quoteValue(ts.Value)+" is no instant: no verified event is written")
		return nil, false
	}
	if isFuture(ts.Value) {
		m.finding(f.path, "timestamp", "timestamp-in-future", "timestamp "+quoteValue(ts.Value)+" lies after now: no verified event is written")
		return nil, false
	}
	if generatedAt, has := spec.ParseTimestamp(frontmatter.Lookup(frontmatter.Lookup(f.data, "generated"), "at")); hasGenerated && has && instant.Before(generatedAt) {
		m.finding(f.path, "timestamp", "timestamp-older-than-generated", "timestamp "+quoteValue(ts.Value)+" is older than generated.at: no verified event is written")
		return nil, false
	}
	event := yamlpatch.Map("by", yamlpatch.Str(by), "at", yamlpatch.Str(at))
	current := frontmatter.Lookup(f.data, "verified")
	var edits []yamlpatch.Edit
	switch {
	case current == nil:
	case frontmatter.IsSeq(current) || frontmatter.IsMap(current):
	case frontmatter.IsNull(current):
		edits = append(edits, yamlpatch.DeleteKey("verified"))
	default:
		m.finding(f.path, "timestamp", "not-mechanical", "verified is neither a list nor a mapping: no verified event is written")
		return nil, false
	}
	return append(edits, yamlpatch.AppendItem("verified", event)), true
}

// tierDrops reports that the file's trust tier after the edits is lower than before.
func (m *migrateRun) tierDrops(f *migrateFile, edits []yamlpatch.Edit) bool {
	patched, err := yamlpatch.Apply(f.text, edits...)
	if err != nil {
		return false // file() reports the writer's refusal
	}
	after := frontmatter.Read(patched).Root
	return trustRank[spec.TrustTier(after)] < trustRank[spec.TrustTier(f.data)]
}
