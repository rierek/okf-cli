package pyjson

import (
	"encoding/json"
	"testing"
)

func TestMarshalIsPythonJSONDumps(t *testing.T) {
	for _, c := range []struct {
		in   any
		want string
	}{
		{json.Number("3"), `3`},
		{json.Number("9007199254740993"), `9007199254740993`},
		{json.Number("-0"), `0`},
		{json.Number("-0.0"), `-0.0`},
		{json.Number("3.0"), `3.0`},
		{json.Number("1e-07"), `1e-07`},
		{json.Number("1E5"), `100000.0`},
		{json.Number("1e999"), `Infinity`},
		{1e-7, `1e-07`},
		{"a\u2028b\"\x01é", "\"a\u2028b\\\"\\u0001é\""},
		{O("b", []string(nil), "a", map[string]any{"z": 1, "y": nil}), `{"b": [], "a": {"y": null, "z": 1}}`},
	} {
		got, err := Marshal(c.in)
		if err != nil || string(got) != c.want {
			t.Errorf("Marshal(%#v) = %s, %v; want %s", c.in, got, err, c.want)
		}
	}
	if _, err := Marshal(json.Number("1.x")); err == nil {
		t.Error("a bad number must fail")
	}
}
