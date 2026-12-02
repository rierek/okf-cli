package catalogue

import (
	"cmp"

	"go.yaml.in/yaml/v3"

	"nas/volume1/data/git/okf-tools/go/internal/frontmatter"
	"nas/volume1/data/git/okf-tools/go/internal/pytext"
)

// BundleMeta is the metadata of a bundle (§8.1) read from its entry file.
type BundleMeta struct {
	Entry string // name of the entry file (INDEX-MAP.md, else index.md); "" when the bundle has none
	H1    string // the first H1 of the entry file, "" when it has none
	// Title is the frontmatter `title`, else the H1, else the directory name.
	Title string
	// Description is the frontmatter `description`, else the intro paragraph after the H1; "" when
	// neither is there.
	Description string
}

// ReadBundleMeta reads the title and description of the bundle at bp, whose directory is named name.
// The frontmatter is that of the bundle-root index.md (§8.1), also when INDEX-MAP.md is the entry
// file that H1 and intro paragraph come from.
func ReadBundleMeta(bp, name string) (BundleMeta, error) {
	for _, fn := range []string{"INDEX-MAP.md", "index.md"} {
		fp := Join(bp, fn)
		if !RealFS.IsFile(fp) {
			continue
		}
		text, err := RealFS.Read(fp)
		if err != nil {
			return BundleMeta{}, err
		}
		rootText := ""
		if fn == "index.md" {
			rootText = text
		} else if rootIndex := Join(bp, "index.md"); RealFS.IsFile(rootIndex) {
			if rootText, err = RealFS.Read(rootIndex); err != nil {
				return BundleMeta{}, err
			}
		}
		m := bundleMeta(frontmatter.Read(rootText).Data(), frontmatter.Read(text).Body, name)
		m.Entry = fn
		return m, nil
	}
	return BundleMeta{Title: name}, nil
}

// ParseBundleMeta is the metadata of the text of an index.md, frontmatter and body from the one
// file; Entry is left empty.
func ParseBundleMeta(text, name string) BundleMeta {
	doc := frontmatter.Read(text)
	return bundleMeta(doc.Data(), doc.Body, name)
}

// bundleMeta combines the frontmatter of the root index.md with the H1 and intro paragraph of the
// entry file body.
func bundleMeta(fm *yaml.Node, body, name string) BundleMeta {
	h1, intro := bodyH1AndDesc(body)
	return BundleMeta{
		H1:          h1,
		Title:       cmp.Or(pytext.Strip(frontmatter.Text(fm, "title", "")), h1, name),
		Description: cmp.Or(pytext.Strip(frontmatter.Text(fm, "description", "")), intro),
	}
}
