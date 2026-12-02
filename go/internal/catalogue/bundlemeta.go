package catalogue

import (
	"cmp"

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
		doc := frontmatter.Read(text)
		h1, intro := bodyH1AndDesc(doc.Body)
		m := BundleMeta{Entry: fn, H1: h1}
		m.Title = cmp.Or(pytext.Strip(frontmatter.Text(doc.Data(), "title", "")), h1, name)
		m.Description = cmp.Or(pytext.Strip(frontmatter.Text(doc.Data(), "description", "")), intro)
		return m, nil
	}
	return BundleMeta{Title: name}, nil
}
