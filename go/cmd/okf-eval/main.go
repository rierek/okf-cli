// Command okf-eval measures find recall of the okf binary: it seeds the eval fixtures S1-S4 into a
// catalogue copy, builds the semantic index, scores every row of the golden file through
// `okf --json` and writes the result blob. It is a development tool, not part of a release.
// Usage: okf-eval [--okf BINARY] [--golden FILE] <catalogue-root> <out.json>
//
// The root must be a throwaway copy: the fixtures are removed afterwards, but the indexes the run
// builds stay in it. The root of the user config is refused.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"nas/volume1/data/git/okf-tools/go/internal/catalogue"
	"nas/volume1/data/git/okf-tools/go/internal/evalfixture"
	"nas/volume1/data/git/okf-tools/go/internal/tagvec"
)

// findLimit keeps a true rank from being cut off by the default limit of find.
const findLimit = "50"

// Blob is the result file.
type Blob struct {
	CatalogueRev      *string     `json:"catalogue_rev"`
	EmbeddingModel    string      `json:"embedding_model"`
	EmbeddingEndpoint string      `json:"embedding_endpoint"`
	PerRow            []RowResult `json:"per_row"`
	Metrics           Metrics     `json:"metrics"`
}

type usageError string

func (e usageError) Error() string { return string(e) }

func main() {
	okf := flag.String("okf", "go/bin/okf", "okf binary to measure")
	golden := flag.String("golden", "eval/golden.json", "golden file")
	flag.Parse()
	if flag.NArg() != 2 {
		fmt.Fprintln(os.Stderr, "usage: okf-eval [--okf BINARY] [--golden FILE] <catalogue-root> <out.json>")
		os.Exit(2)
	}
	if err := run(*okf, *golden, flag.Arg(0), flag.Arg(1)); err != nil {
		fmt.Fprintln(os.Stderr, "okf-eval:", err)
		if errors.As(err, new(usageError)) {
			os.Exit(2)
		}
		os.Exit(1)
	}
}

func run(okf, goldenPath, root, out string) (err error) {
	root, err = filepath.Abs(root)
	if err != nil {
		return err
	}
	if err := refuseConfiguredRoot(root); err != nil {
		return err
	}
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		return usageError(root + " is not an existing directory")
	}
	ep, err := tagvec.LoadEndpoint()
	if err != nil {
		return err
	}
	rows, err := loadGolden(goldenPath)
	if err != nil {
		return err
	}
	// ponytail: a signal skips the teardown; rerun Seed/Teardown or discard the copy.
	// Registered before Seed: a Seed that fails halfway leaves files, and Teardown is idempotent.
	defer func() {
		if _, terr := evalfixture.Teardown(root); terr != nil {
			err = errors.Join(err, terr)
		}
	}()
	if _, err := evalfixture.Seed(root); err != nil {
		return err
	}
	// The lexical arm is index-backed; the semantic build is a note without the key of the endpoint.
	for _, cmd := range []string{"build-index", "build-semantic-index"} {
		if _, err := runOkf(okf, root, cmd); err != nil {
			return err
		}
	}
	blob := Blob{CatalogueRev: catalogueRev(root), EmbeddingModel: ep.Model, EmbeddingEndpoint: ep.URL}
	for _, row := range rows {
		o, err := score(okf, root, row)
		if err != nil {
			return fmt.Errorf("row %s: %w", row.ID, err)
		}
		blob.PerRow = append(blob.PerRow, result(row, o))
	}
	blob.Metrics = aggregate(blob.PerRow)
	return write(out, blob)
}

// refuseConfiguredRoot keeps the live catalogue from being seeded.
func refuseConfiguredRoot(root string) error {
	configured, err := catalogue.ConfiguredRoot()
	if err != nil {
		return usageError("cannot read the user config: " + err.Error())
	}
	if configured == "" {
		return nil
	}
	a, errA := filepath.EvalSymlinks(root)
	b, errB := filepath.EvalSymlinks(configured)
	if errA == nil && errB == nil && a == b {
		return usageError(root + " is the root of the user config; run on a copy")
	}
	return nil
}

func loadGolden(path string) ([]Row, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var rows []Row
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return rows, nil
}

func runOkf(okf, root string, args ...string) ([]byte, error) {
	cmd := exec.Command(okf, append([]string{"--root", root}, args...)...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("okf %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return stdout.Bytes(), nil
}

func score(okf, root string, row Row) (outcome, error) {
	switch row.Verb {
	case "find":
		var query string
		if err := json.Unmarshal(row.Query, &query); err != nil {
			return outcome{}, err
		}
		out, err := runOkf(okf, root, "find", query, "--limit", findLimit, "--breakdown", "--json")
		if err != nil {
			return outcome{}, err
		}
		return scoreFind(out, row.ExpectedPath)
	case "list":
		var q struct{ Where string }
		if err := json.Unmarshal(row.Query, &q); err != nil {
			return outcome{}, err
		}
		out, err := runOkf(okf, root, "list", "--json", "--where", q.Where)
		if err != nil {
			return outcome{}, err
		}
		return scoreList(out, row.ExpectedPath)
	case "index":
		var q struct{ Bundle string }
		if err := json.Unmarshal(row.Query, &q); err != nil {
			return outcome{}, err
		}
		out, err := runOkf(okf, root, "index", q.Bundle, "--json")
		if err != nil {
			return outcome{}, err
		}
		return scoreIndex(out, q.Bundle, row.ExpectedPath)
	}
	return outcome{}, fmt.Errorf("unknown verb %q", row.Verb)
}

func catalogueRev(root string) *string {
	out, err := exec.Command("git", "-C", root, "rev-parse", "--short", "HEAD").Output()
	if err != nil {
		return nil
	}
	rev := strings.TrimSpace(string(out))
	return &rev
}

func write(path string, blob Blob) error {
	data, err := json.MarshalIndent(blob, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
		return err
	}
	fmt.Printf("%-26s %s\n%s\n", "metric", "value", strings.Repeat("-", 34))
	m := blob.Metrics
	for _, kv := range []struct {
		k string
		v float64
	}{{"recall_at_1", m.RecallAt1}, {"recall_at_5", m.RecallAt5}, {"mrr", m.MRR},
		{"zero_hit_rate_literal", m.ZeroHitRateLiteral}, {"zero_hit_rate_paraphrase", m.ZeroHitRateParaphrase},
		{"mean_score_ratio", m.MeanScoreRatio}, {"location_correct_rate", m.LocationCorrectRate},
		{"metadata_hit_rate", m.MetadataHitRate}} {
		fmt.Printf("%-26s %.3f\n", kv.k, kv.v)
	}
	fmt.Printf("%s\nmodel: %s\nendpoint: %s\nwrote %s\n", strings.Repeat("-", 34), blob.EmbeddingModel, blob.EmbeddingEndpoint, path)
	return nil
}
