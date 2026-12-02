package main

import (
	"encoding/json"
	"math"
	"testing"
)

func envelopeOf(data string) []byte { return []byte(`{"command":"x","ok":true,"data":` + data + `}`) }

func TestScoreFindRanksByPositionAndReadsTheRatio(t *testing.T) {
	out := envelopeOf(`{"hits":[
		{"path":"a/x","breakdown":{"score":100,"max_score":100,"contrib":null}},
		{"path":"a/y","breakdown":{"score":5,"max_score":12,"contrib":null}},
		{"path":"a/z","breakdown":{"cosine":0.62}}]}`)
	for path, want := range map[string]struct {
		rank  Rank
		ratio float64
	}{"a/y": {2, 5.0 / 12}, "a/z": {3, 0.62}, "a/none": {zeroHit, 0}} {
		o, err := scoreFind(out, path)
		if err != nil || o.Rank != want.rank || math.Abs(*o.ScoreRatio-want.ratio) > 1e-12 {
			t.Errorf("%s: outcome %+v, err %v; want rank %v ratio %v", path, o, err, want.rank, want.ratio)
		}
	}
}

func TestScoreListAndIndex(t *testing.T) {
	list := envelopeOf(`[{"path":"b/one"},{"path":"b/two"}]`)
	if o, _ := scoreList(list, "b/two"); o.Rank != 1 {
		t.Errorf("list hit rank = %v, want 1", o.Rank)
	}
	if o, _ := scoreList(list, "b/three"); o.Rank != zeroHit {
		t.Errorf("list miss rank = %v, want zero hit", o.Rank)
	}
	index := envelopeOf(`{"bundle":"b","concepts":[{"id":"sub/one"}]}`)
	if o, _ := scoreIndex(index, "b", "b/sub/one"); o.Rank != 1 {
		t.Errorf("index hit rank = %v, want 1", o.Rank)
	}
	if o, _ := scoreIndex(index, "b", "b/one"); o.Rank != zeroHit {
		t.Errorf("index miss rank = %v, want zero hit", o.Rank)
	}
}

func TestScoreRejectsAFailedEnvelope(t *testing.T) {
	if _, err := scoreList([]byte(`{"ok":false,"data":null}`), "b/one"); err == nil {
		t.Fatal("a not-ok envelope scored")
	}
}

func TestAggregateFormulas(t *testing.T) {
	ratio := func(v float64) *float64 { return &v }
	rows := []RowResult{
		{Verb: "find", Class: "literal", Rank: 1, ScoreRatio: ratio(0.5), Correct: true},
		{Verb: "find", Class: "literal", Rank: 4, ScoreRatio: ratio(0.25), Correct: true},
		{Verb: "find", Class: "literal", Rank: 8, ScoreRatio: ratio(0.0), Correct: true},
		{Verb: "find", Class: "literal", Rank: zeroHit, ScoreRatio: ratio(0.0)},
		{Verb: "find", Class: "paraphrase", Rank: zeroHit, ScoreRatio: ratio(0), Correct: true},
		{Verb: "find", Class: "paraphrase", Rank: 2, ScoreRatio: ratio(0.4)},
		{Verb: "list", Class: "location", Rank: zeroHit, Correct: true},
		{Verb: "list", Class: "metadata", Rank: 1, Correct: true},
		{Verb: "list", Class: "metadata", Rank: 1},
		{Verb: "index", Class: "index-walk", Rank: 1, Correct: true},
	}
	want := Metrics{
		RecallAt1: 0.25, RecallAt5: 0.5, MRR: (1 + 0.25 + 0.125) / 4,
		ZeroHitRateLiteral: 0.25, ZeroHitRateParaphrase: 0.5, MeanScoreRatio: 0.1875,
		LocationCorrectRate: 1, MetadataHitRate: 0.5,
	}
	if got := aggregate(rows); got != want {
		t.Errorf("metrics = %+v\nwant     %+v", got, want)
	}
}

func TestResultMarksUnexpectedOutcomesIncorrect(t *testing.T) {
	miss := Row{ID: "p", Verb: "find", Class: "paraphrase", Expect: "miss"}
	if r := result(miss, outcome{Rank: 2}); r.Correct {
		t.Error("a found concept the row expects to miss was marked correct")
	}
	if r := result(miss, outcome{Rank: zeroHit}); !r.Correct {
		t.Error("a missed concept the row expects to miss was marked incorrect")
	}
}

func TestRankMarshalsAZeroHitAsNull(t *testing.T) {
	data, err := json.Marshal([]Rank{1, 4, zeroHit})
	if err != nil || string(data) != "[1,4,null]" {
		t.Fatalf("marshal = %s, %v", data, err)
	}
}
