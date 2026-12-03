package tagwrite

import (
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"

	"nas/volume1/data/git/okf-tools/go/internal/frontmatter"
	"nas/volume1/data/git/okf-tools/go/internal/pytext"
	"nas/volume1/data/git/okf-tools/go/internal/yamlpatch"
)

// reservedStep is the step of the reserved files (D79): the `index.md` of a subdirectory and any
// `log.md` carry no frontmatter in spec 0.3. Frontmatter that is empty or holds only `okf_version`
// is removed (file() cuts it, the body stays byte for byte, the line break of the closing delimiter
// goes with it); frontmatter with other keys stays and is a finding that lists the keys. The `index.md`
// of the bundle root is never touched: it is where `okf_version` lives.
func (m *migrateRun) reservedStep(f *migrateFile) ([]yamlpatch.Edit, error) {
	name := filepath.Base(f.ap)
	if name != "log.md" {
		bundle, ok := m.layout.BundleOf(f.ap)
		if name != "index.md" || (ok && filepath.Dir(f.ap) == bundle.Root) {
			return nil, nil
		}
	}
	var keys []string
	for _, p := range frontmatter.Items(f.data) {
		if p.Key.Value != "okf_version" {
			keys = append(keys, p.Key.Value)
		}
	}
	if len(keys) == 0 {
		f.strip = true
		return nil, nil
	}
	m.finding(f.path, "reserved", "reserved-frontmatter", "frontmatter of a reserved file holds "+strings.Join(keys, ", "))
	return nil, nil
}

// dropFrontmatter is text without its frontmatter block and the line break behind the closing
// delimiter.
func dropFrontmatter(text string) string {
	body := frontmatter.Read(text).Body
	if rest, ok := strings.CutPrefix(body, "\r\n"); ok {
		return rest
	}
	return strings.TrimPrefix(body, "\n")
}

// tagsStep writes a scalar `tags` value that holds commas as a flow list of the comma-separated
// tags (`tags: a, b` becomes `tags: [a, b]`); yamlpatch quotes a tag that a flow list cannot carry plain.
// A scalar without a comma is one tag and stays.
func (m *migrateRun) tagsStep(f *migrateFile) ([]yamlpatch.Edit, error) {
	n := frontmatter.Deref(frontmatter.Lookup(f.data, "tags"))
	if n == nil || n.Kind != yaml.ScalarNode || !frontmatter.IsString(n) || !strings.Contains(n.Value, ",") {
		return nil, nil
	}
	var tags []string
	for _, t := range strings.Split(n.Value, ",") {
		if t = pytext.Strip(t); t != "" {
			tags = append(tags, t)
		}
	}
	if len(tags) == 0 {
		return nil, nil
	}
	if n.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0 {
		m.finding(f.path, "tags", "not-mechanical", "tags is a block scalar that holds commas")
		return nil, nil
	}
	return []yamlpatch.Edit{yamlpatch.ScalarToFlowList("tags", tags...)}, nil
}
