package pages_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/marromugi/docslice/internal/pages"
	"github.com/marromugi/docslice/internal/pyjson"
)

type kept struct {
	Questions []struct {
		Title  string
		Doubts json.RawMessage
		HTML   string
	}
	Areas []struct {
		Title string
		Pages [][3]json.RawMessage
		HTML  string
	}
	Flows []struct {
		Title string
		Flows [][6]json.RawMessage
		HTML  string
	}
}

// testdata/pages.json was made by make_testdata.py on the python branch.
func load(t *testing.T) kept {
	t.Helper()
	data, err := os.ReadFile("testdata/pages.json")
	if err != nil {
		t.Fatal(err)
	}
	var k kept
	if err := json.Unmarshal(data, &k); err != nil {
		t.Fatal(err)
	}
	return k
}

func into(t *testing.T, raw json.RawMessage, v any) {
	t.Helper()
	if err := json.Unmarshal(raw, v); err != nil {
		t.Fatal(err)
	}
}

// same reports the first line where a page differs from the first implementation's.
func same(t *testing.T, what string, got, want string) {
	t.Helper()
	if got == want {
		return
	}
	g, w := strings.Split(got, "\n"), strings.Split(want, "\n")
	for k := 0; k < len(g) && k < len(w); k++ {
		if g[k] != w[k] {
			t.Errorf("%s line %d:\n  %s\nwant\n  %s", what, k+1, g[k], w[k])
			return
		}
	}
	t.Errorf("%s: %d lines, want %d", what, len(g), len(w))
}

func TestQuestionsIsTheFirstImplementations(t *testing.T) {
	for i, c := range load(t).Questions {
		parsed, err := pyjson.Parse(c.Doubts)
		if err != nil {
			t.Fatal(err)
		}
		var doubts []pyjson.Object
		for _, v := range parsed.([]any) {
			doubts = append(doubts, v.(pyjson.Object))
		}
		same(t, "questions "+string(rune('0'+i%10)), pages.Questions(doubts, c.Title), c.HTML)
	}
}

func TestAreasIsTheFirstImplementations(t *testing.T) {
	for i, c := range load(t).Areas {
		var all []pages.Page
		for _, p := range c.Pages {
			one := pages.Page{}
			into(t, p[0], &one.Number)
			into(t, p[1], &one.Picture)
			var listed [][5]json.RawMessage
			into(t, p[2], &listed)
			for _, a := range listed {
				var area pages.Area
				into(t, a[0], &area.N)
				into(t, a[1], &area.Kind)
				into(t, a[2], &area.Label)
				into(t, a[3], &area.Doubtful)
				into(t, a[4], &area.At)
				one.Areas = append(one.Areas, area)
			}
			all = append(all, one)
		}
		same(t, "areas "+string(rune('0'+i%10)), pages.Areas(all, c.Title), c.HTML)
	}
}

func TestFlowsIsTheFirstImplementations(t *testing.T) {
	for i, c := range load(t).Flows {
		var all []pages.Flow
		for _, f := range c.Flows {
			var one pages.Flow
			var counts struct{ Nodes, Lines, Position, Unsettled int }
			into(t, f[0], &one.Page)
			into(t, f[1], &one.Area)
			into(t, f[2], &one.Label)
			into(t, f[3], &one.Picture)
			into(t, f[4], &one.Drawn)
			into(t, f[5], &counts)
			one.Nodes, one.Lines, one.Position, one.Unsettled = counts.Nodes, counts.Lines, counts.Position, counts.Unsettled
			all = append(all, one)
		}
		same(t, "flows "+string(rune('0'+i%10)), pages.Flows(all, c.Title), c.HTML)
	}
}
