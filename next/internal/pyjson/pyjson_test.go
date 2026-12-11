package pyjson_test

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/marromugi/docslice/internal/pyjson"
)

// value reads JSON as Python holds it: a number with a point or an exponent is a float, others are ints, and an
// object keeps its keys in order.
func value(t *testing.T, dec *json.Decoder) any {
	t.Helper()
	tok, err := dec.Token()
	if err != nil {
		t.Fatal(err)
	}
	switch x := tok.(type) {
	case json.Delim:
		if x == '[' {
			out := []any{}
			for dec.More() {
				out = append(out, value(t, dec))
			}
			_, _ = dec.Token()
			return out
		}
		out := pyjson.Object{}
		for dec.More() {
			k, _ := dec.Token()
			out = append(out, pyjson.Member{Key: k.(string), Value: value(t, dec)})
		}
		_, _ = dec.Token()
		return out
	case json.Number:
		if strings.ContainsAny(string(x), ".eE") {
			f, err := x.Float64()
			if err != nil {
				t.Fatal(err)
			}
			return f
		}
		n, err := x.Int64()
		if err != nil {
			t.Fatal(err)
		}
		return int(n)
	}
	return tok
}

func TestDumpWritesAsPythonDoes(t *testing.T) {
	data, err := os.ReadFile("testdata/dumped.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct{ Line, Indent1, Indent2 string }
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		dec := json.NewDecoder(bytes.NewReader([]byte(c.Line)))
		dec.UseNumber()
		v := value(t, dec)
		if got := pyjson.Dump(v); got != c.Line {
			t.Errorf("Dump\n  %q\nwant\n  %q", got, c.Line)
		}
		if got := pyjson.Indent(v, 1); got != c.Indent1 {
			t.Errorf("Indent 1\n  %q\nwant\n  %q", got, c.Indent1)
		}
		if got := pyjson.Indent(v, 2); got != c.Indent2 {
			t.Errorf("Indent 2\n  %q\nwant\n  %q", got, c.Indent2)
		}
	}
}

func TestDumpWritesWhatJSONCannotHoldAsPythonDoes(t *testing.T) {
	got := pyjson.Dump([]any{math.NaN(), math.Inf(1), math.Inf(-1), []int{1, 2}, [2]string{"a", "b"}, pyjson.Object{{Key: "k", Value: nil}}})
	if want := `[NaN, Infinity, -Infinity, [1, 2], ["a", "b"], {"k": null}]`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	defer func() {
		if recover() == nil {
			t.Error("a map is written, with its keys in no order")
		}
	}()
	pyjson.Dump(map[string]int{"a": 1})
}
