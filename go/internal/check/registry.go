package check

import "slices"

// The severities and scopes of a rule. An info finding never counts toward the exit code.
const (
	SeverityError   = "error"
	SeverityWarning = "warning"
	SeverityInfo    = "info"

	// ScopeFile rules run once per concept file, ScopeBundle rules once per scanned bundle.
	ScopeFile   = "file"
	ScopeBundle = "bundle"
)

// Rule is one entry of the registry: its stable ID (`okf/<area>/<name>` for an OKF spec rule,
// `kc/<area>/<name>` for a local catalogue invariant), its severity and its scope. okf/ rules run on
// every bundle; kc/ rules only in the local profile (see bundleInfo). Spec is the section of the OKF
// spec the rule enforces (okf/ rules), Code the matching validate.py finding code ("" when it has
// none), Summary what the rule checks and Fix how to clear a finding.
type Rule struct {
	ID       string
	Severity string
	Scope    string
	Spec     string
	Code     string
	Summary  string
	Fix      string

	conceptOnly bool // runs only on a concept (§3.2): never on a reserved file or a file without a type
	file        func(*fileCtx) ([]string, error)
	bundle      func(*bundleCtx) ([]pathMessage, error)
}

// pathMessage is one finding of a bundle rule: the path it names and the message.
type pathMessage struct{ path, message string }

func fileRule(id, severity string, f func(*fileCtx) []string) Rule {
	return Rule{ID: id, Severity: severity, Scope: ScopeFile,
		file: func(c *fileCtx) ([]string, error) { return f(c), nil }}
}

func fileRuleErr(id, severity string, f func(*fileCtx) ([]string, error)) Rule {
	return Rule{ID: id, Severity: severity, Scope: ScopeFile, file: f}
}

// conceptRule is a file rule that runs on concepts only: the rules of the §4-§10 concept fields.
func conceptRule(id, severity string, f func(*fileCtx) []string) Rule {
	r := fileRule(id, severity, f)
	r.conceptOnly = true
	return r
}

func conceptRuleErr(id, severity string, f func(*fileCtx) ([]string, error)) Rule {
	r := fileRuleErr(id, severity, f)
	r.conceptOnly = true
	return r
}

func bundleRule(id, severity string, f func(*bundleCtx) ([]pathMessage, error)) Rule {
	return Rule{ID: id, Severity: severity, Scope: ScopeBundle, bundle: f}
}

// rules is the registry, in the order the engine runs it: Python RULES plus the bundle version rule.
var rules = []Rule{
	fileRule("okf/frontmatter/parseable", SeverityError, checkFrontmatterParseable),
	fileRule("okf/frontmatter/duplicate-key", SeverityError, checkDuplicateKey),
	fileRule("okf/concept/not-concept", SeverityWarning, checkNotConcept),
	fileRule("okf/frontmatter/string-value", SeverityWarning, checkStringValue),
	conceptRule("okf/frontmatter/tags-list", SeverityWarning, checkTagsList),
	conceptRule("okf/frontmatter/extension-prefix", SeverityInfo, checkExtensionPrefix),
	fileRule("okf/reserved/index-frontmatter", SeverityError, checkIndexFrontmatter),
	fileRule("okf/reserved/log-frontmatter", SeverityError, checkLogFrontmatter),
	fileRule("okf/reserved/log-heading", SeverityError, checkLogHeading),
	fileRule("okf/reserved/log-order", SeverityWarning, checkLogOrder),
	fileRule("kc/name/filename-chars", SeverityError, checkFilenameChars),
	fileRule("kc/type/registered", SeverityWarning, checkTypeRegistered),
	fileRule("kc/tag/registered", SeverityWarning, checkTagRegistered),
	fileRule("kc/frontmatter/english-keys", SeverityWarning, checkEnglishKeys),
	conceptRule("kc/link/resolves", SeverityWarning, checkCatalogueLinkResolves),
	conceptRule("kc/link/legacy-link", SeverityInfo, checkLegacyLink),
	fileRule("kc/frontmatter/tags-block-form", SeverityWarning, checkTagsBlockForm),
	fileRule("kc/markup/xml-like-tags", SeverityWarning, checkXMLLikeTags),
	fileRuleErr("kc/link/wikilink-resolvable", SeverityWarning, checkWikilinkResolvableRule),
	fileRuleErr("kc/sync/block", SeverityError, checkSyncIntegrity),
	fileRuleErr("kc/sync/stale", SeverityWarning, checkSyncStale),
	fileRule("kc/sync/canon-block", SeverityError, checkCanonBlocks),
	ctxRule("kc/ctx/type", SeverityError),
	ctxRule("kc/ctx/slug", SeverityError),
	ctxRule("kc/ctx/row-format", SeverityError),
	ctxRule("kc/ctx/mode", SeverityError),
	ctxRule("kc/ctx/required-positions", SeverityError),
	ctxRule("kc/ctx/reference-position", SeverityError),
	ctxRule("kc/ctx/duplicate-entry", SeverityError),
	ctxRule("kc/ctx/dead-entry", SeverityError),
	ctxRule("kc/ctx/empty-description", SeverityWarning),
	ctxRule("kc/ctx/archived-entry", SeverityWarning),
	ctxRule("kc/ctx/stale-entry", SeverityWarning),
	bundleRule("kc/asset/placement", SeverityError, checkAssetPlacementRule),
	bundleRule("kc/asset/entry-file-description", SeverityWarning, checkEntryFileDescriptionRule),
	bundleRule("okf/bundle/version", SeverityInfo, checkBundleVersion),
	bundleRule("okf/bundle/root-index", SeverityWarning, checkRootIndex),
	conceptRule("okf/link/resolves", SeverityWarning, checkLinkResolves),
	fileRule("okf/link/path-field", SeverityWarning, checkPathField),
	fileRule("okf/link/path-field-fallback", SeverityWarning, checkPathFieldFallback),
	conceptRule("okf/provenance/source-resource", SeverityWarning, checkSourceResource),
	conceptRule("okf/provenance/source-id", SeverityWarning, checkSourceID),
	conceptRule("okf/provenance/footnote", SeverityWarning, checkFootnote),
	conceptRule("okf/provenance/usage-count", SeverityWarning, checkUsageCount),
	conceptRule("okf/provenance/usage-window", SeverityWarning, checkUsageWindow),
	conceptRule("okf/trust/generated", SeverityWarning, checkGenerated),
	conceptRule("okf/trust/verified", SeverityWarning, checkVerified),
	conceptRule("okf/trust/current", SeverityInfo, checkTrustCurrent),
	conceptRule("okf/lifecycle/status", SeverityWarning, checkStatus),
	conceptRule("okf/lifecycle/superseded-by", SeverityWarning, checkSupersededBy),
	conceptRule("okf/lifecycle/stale-after", SeverityInfo, checkStaleAfter),
	conceptRule("okf/format/actor", SeverityWarning, checkActor),
	conceptRule("okf/format/timestamp", SeverityWarning, checkTimestamp),
	conceptRule("okf/format/date-only", SeverityWarning, checkDateOnly),
	conceptRule("okf/computation/runtime", SeverityWarning, checkRuntime),
	conceptRule("okf/computation/block", SeverityWarning, checkComputationBlock),
	conceptRule("okf/computation/single-block", SeverityWarning, checkSingleBlock),
	conceptRule("okf/computation/parameters", SeverityWarning, checkParameters),
	conceptRule("okf/computation/contract", SeverityWarning, checkContract),
	conceptRule("okf/computation/attester", SeverityInfo, checkAttester),
	conceptRuleErr("kc/trust/drift", SeverityWarning, checkDrift),
}

// ruleByID is the registry entry of an ID, nil for an ID no rule registers.
func ruleByID(id string) *Rule {
	for i := range rules {
		if rules[i].ID == id {
			return &rules[i]
		}
	}
	return nil
}

// Rules is the registry in engine order: every rule of the check with its ID, severity, scope and
// texts. The slice is a copy.
func Rules() []Rule { return slices.Clone(rules) }
