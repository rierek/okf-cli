package main

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
)

// Row is one line of the golden file: a query, the concept it must (or must not) find and the
// class that decides which metric the row feeds.
type Row struct {
	ID           string          `json:"id"`
	Verb         string          `json:"verb"` // find, list or index
	Class        string          `json:"class"`
	Expect       string          `json:"expect"` // hit or miss
	Query        json.RawMessage `json:"query"`  // find: a string; list: {"where"}; index: {"bundle"}
	ExpectedPath string          `json:"expected_path"`
}

// Rank is the 1-based place of the expected concept; +Inf is a zero hit, written as null (the
// frozen results in eval/results hold the non-JSON token Infinity there).
type Rank float64

var zeroHit = Rank(math.Inf(1))

func (r Rank) MarshalJSON() ([]byte, error) {
	if math.IsInf(float64(r), 1) {
		return []byte("null"), nil
	}
	return []byte(strconv.FormatFloat(float64(r), 'f', -1, 64)), nil
}

// outcome is what one row measured. ScoreRatio is set for find rows only.
type outcome struct {
	Rank       Rank
	ScoreRatio *float64
}

// RowResult is one entry of per_row.
type RowResult struct {
	ID         string   `json:"id"`
	Verb       string   `json:"verb"`
	Class      string   `json:"class"`
	Expect     string   `json:"expect"`
	Rank       Rank     `json:"rank"`
	ScoreRatio *float64 `json:"score_ratio"`
	Correct    bool     `json:"correct"`
}

// Metrics are the eight numbers of a run. Index-walk rows are measured per row only.
type Metrics struct {
	RecallAt1             float64 `json:"recall_at_1"`
	RecallAt5             float64 `json:"recall_at_5"`
	MRR                   float64 `json:"mrr"`
	ZeroHitRateLiteral    float64 `json:"zero_hit_rate_literal"`
	ZeroHitRateParaphrase float64 `json:"zero_hit_rate_paraphrase"`
	MeanScoreRatio        float64 `json:"mean_score_ratio"`
	LocationCorrectRate   float64 `json:"location_correct_rate"`
	MetadataHitRate       float64 `json:"metadata_hit_rate"`
}

// envelope is the part of the --json envelope the scorers read.
type envelope struct {
	OK   bool            `json:"ok"`
	Data json.RawMessage `json:"data"`
}

func decode(out []byte, data any) error {
	var env envelope
	if err := json.Unmarshal(out, &env); err != nil {
		return fmt.Errorf("not a JSON envelope: %w", err)
	}
	if !env.OK {
		return fmt.Errorf("envelope is not ok: %s", out)
	}
	return json.Unmarshal(env.Data, data)
}

// scoreFind ranks expected in the hits of `okf find --breakdown --json`. The ratio is the cosine
// of a semantic hit, else score/max_score of a lexical one.
func scoreFind(out []byte, expected string) (outcome, error) {
	var data struct {
		Hits []struct {
			Path      string `json:"path"`
			Breakdown struct {
				Score    float64  `json:"score"`
				MaxScore float64  `json:"max_score"`
				Cosine   *float64 `json:"cosine"`
			} `json:"breakdown"`
		} `json:"hits"`
	}
	if err := decode(out, &data); err != nil {
		return outcome{}, err
	}
	zero := 0.0
	for i, h := range data.Hits {
		if h.Path != expected {
			continue
		}
		ratio := zero
		switch b := h.Breakdown; {
		case b.Cosine != nil:
			ratio = *b.Cosine
		case b.MaxScore != 0:
			ratio = b.Score / b.MaxScore
		}
		return outcome{Rank(i + 1), &ratio}, nil
	}
	return outcome{zeroHit, &zero}, nil
}

func hitOrMiss(found bool) outcome {
	if found {
		return outcome{Rank: 1}
	}
	return outcome{Rank: zeroHit}
}

// scoreList looks for expected among the entries of `okf list --json`.
func scoreList(out []byte, expected string) (outcome, error) {
	var data []struct {
		Path string `json:"path"`
	}
	if err := decode(out, &data); err != nil {
		return outcome{}, err
	}
	for _, e := range data {
		if e.Path == expected {
			return hitOrMiss(true), nil
		}
	}
	return hitOrMiss(false), nil
}

// scoreIndex looks for expected among the concepts of `okf index <bundle> --json`.
func scoreIndex(out []byte, bundle, expected string) (outcome, error) {
	var data struct {
		Concepts []struct {
			ID string `json:"id"`
		} `json:"concepts"`
	}
	if err := decode(out, &data); err != nil {
		return outcome{}, err
	}
	for _, c := range data.Concepts {
		if bundle+"/"+c.ID == expected {
			return hitOrMiss(true), nil
		}
	}
	return hitOrMiss(false), nil
}

func result(r Row, o outcome) RowResult {
	return RowResult{r.ID, r.Verb, r.Class, r.Expect, o.Rank, o.ScoreRatio, (o.Rank != zeroHit) == (r.Expect == "hit")}
}

func mean[T any](rows []T, f func(T) float64) float64 {
	if len(rows) == 0 {
		return 0
	}
	sum := 0.0
	for _, r := range rows {
		sum += f(r)
	}
	return sum / float64(len(rows))
}

func rate(rows []RowResult, f func(RowResult) bool) float64 {
	return mean(rows, func(r RowResult) float64 {
		if f(r) {
			return 1
		}
		return 0
	})
}

// aggregate computes the eight metrics from the rows: find/literal feed the recalls, mrr, zero-hit
// and score ratio, find/paraphrase the paraphrase zero-hit rate, list/location and list/metadata
// their correct rates.
func aggregate(rows []RowResult) Metrics {
	by := func(verb, class string) (out []RowResult) {
		for _, r := range rows {
			if r.Verb == verb && r.Class == class {
				out = append(out, r)
			}
		}
		return
	}
	literal, paraphrase := by("find", "literal"), by("find", "paraphrase")
	zero := func(r RowResult) bool { return r.Rank == zeroHit }
	correct := func(r RowResult) bool { return r.Correct }
	return Metrics{
		RecallAt1:             rate(literal, func(r RowResult) bool { return r.Rank == 1 }),
		RecallAt5:             rate(literal, func(r RowResult) bool { return r.Rank <= 5 }),
		MRR:                   mean(literal, func(r RowResult) float64 { return rankReciprocal(r.Rank) }),
		ZeroHitRateLiteral:    rate(literal, zero),
		ZeroHitRateParaphrase: rate(paraphrase, zero),
		MeanScoreRatio:        mean(literal, func(r RowResult) float64 { return *r.ScoreRatio }),
		LocationCorrectRate:   rate(by("list", "location"), correct),
		MetadataHitRate:       rate(by("list", "metadata"), correct),
	}
}

func rankReciprocal(r Rank) float64 {
	if r == zeroHit {
		return 0
	}
	return 1 / float64(r)
}
