package sheetfacts_test

import (
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"testing"

	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/sheetfacts"
)

type pageJSON struct {
	Number int     `json:"number"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
	Name   string  `json:"name"`
	Shapes []struct {
		ID       string     `json:"id"`
		Box      [4]float64 `json:"box"`
		Kind     string     `json:"kind"`
		Text     string     `json:"text"`
		Geometry *string    `json:"geometry"`
	} `json:"shapes"`
	Lines []struct {
		ID  string     `json:"id"`
		Box [4]float64 `json:"box"`
	} `json:"lines"`
	Cells struct {
		Name   string    `json:"name"`
		Text   [][3]any  `json:"text"`
		Border [][3]any  `json:"border"`
		Merged [][4]int  `json:"merged"`
		Xs     []float64 `json:"xs"`
		Ys     []float64 `json:"ys"`
	} `json:"cells"`
}

func bx(b [4]float64) model.Box { return model.Box{X: b[0], Y: b[1], W: b[2], H: b[3]} }

func (d pageJSON) model() *model.Page {
	pg := &model.Page{Number: d.Number, Width: d.Width, Height: d.Height, Name: d.Name}
	for _, s := range d.Shapes {
		g := ""
		if s.Geometry != nil {
			g = *s.Geometry
		}
		pg.Shapes = append(pg.Shapes, model.Shape{ID: s.ID, Box: bx(s.Box), Kind: model.ShapeKind(s.Kind), Text: s.Text, Geometry: g})
	}
	for _, l := range d.Lines {
		pg.Lines = append(pg.Lines, model.Line{ID: l.ID, Box: bx(l.Box)})
	}
	c := &model.Cells{Name: d.Cells.Name, Xs: d.Cells.Xs, Ys: d.Cells.Ys}
	at := func(x [3]any) model.Cell { return model.Cell{Row: int(x[0].(float64)), Col: int(x[1].(float64))} }
	for _, x := range d.Cells.Text {
		c.Text.Set(at(x), x[2].(string))
	}
	for _, x := range d.Cells.Border {
		s := x[2].(map[string]any)
		side := func(k string) string { v, _ := s[k].(string); return v }
		c.Border.Set(at(x), model.Sides{Left: side("left"), Right: side("right"), Top: side("top"), Bottom: side("bottom")})
	}
	for _, m := range d.Cells.Merged {
		c.Merged.Set(model.Cell{Row: m[0], Col: m[1]}, model.Cell{Row: m[2], Col: m[3]})
	}
	pg.Cells = c
	return pg
}

// file is testdata/facts.json, made by make_testdata.py on the python branch. A look with no text is one the first implementation refuses.
type file struct {
	Sheets []struct {
		Page  pageJSON           `json:"page"`
		Facts string             `json:"facts"`
		Looks map[string]*string `json:"looks"`
		Finds map[string]string  `json:"finds"`
	} `json:"sheets"`
	Bands []struct {
		Edges []float64 `json:"edges"`
		Gap   float64   `json:"gap"`
		Named []int     `json:"named"`
		Ends  []int     `json:"ends"`
	} `json:"bands"`
	Ranges map[string]*[4]int `json:"ranges"`
	Names  [][5]any           `json:"names"`
}

func load(t *testing.T) file {
	t.Helper()
	data, err := os.ReadFile("testdata/facts.json")
	if err != nil {
		t.Fatal(err)
	}
	var f file
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestFactsLooksAndFindsAreTheFirstImplementations(t *testing.T) {
	for n, c := range load(t).Sheets {
		pg := c.Page.model()
		if got := sheetfacts.Facts(pg); got != c.Facts {
			t.Errorf("sheet %d: facts\n  %q\nwant\n  %q", n, got, c.Facts)
		}
		for where, want := range c.Looks {
			got, err := sheetfacts.Look(pg, where)
			switch {
			case want == nil && !errors.Is(err, sheetfacts.ErrRange):
				t.Errorf("sheet %d: look %q = %q, %v; want it refused", n, where, got, err)
			case want != nil && (err != nil || got != *want):
				t.Errorf("sheet %d: look %q = %q, %v\nwant %q", n, where, got, err, *want)
			}
		}
		for word, want := range c.Finds {
			if got := sheetfacts.Find(pg, word); got != want {
				t.Errorf("sheet %d: find %q = %q\nwant %q", n, word, got, want)
			}
		}
	}
}

func TestNamesRangesAndBandsAreTheFirstImplementations(t *testing.T) {
	f := load(t)
	for _, b := range f.Bands {
		named := sheetfacts.Named(b.Edges, b.Gap)
		if len(named) == 0 && len(b.Named) == 0 {
			named = b.Named
		}
		if !reflect.DeepEqual(named, b.Named) {
			t.Errorf("Named(%v, %v) = %v, want %v", b.Edges, b.Gap, named, b.Named)
		}
		for i, want := range b.Ends {
			if got := sheetfacts.BandEnd(named, i, len(b.Edges)-1); got != want {
				t.Errorf("BandEnd(%v, %d) = %d, want %d", named, i, got, want)
			}
		}
	}
	for text, want := range f.Ranges {
		got, err := sheetfacts.CellRange(text)
		switch {
		case want == nil && !errors.Is(err, sheetfacts.ErrRange):
			t.Errorf("CellRange(%q) = %v, %v; want it refused", text, got, err)
		case want != nil && (err != nil || got != model.Span{R1: want[0], C1: want[1], R2: want[2], C2: want[3]}):
			t.Errorf("CellRange(%q) = %v, %v; want %v", text, got, err, *want)
		}
	}
	for _, n := range f.Names {
		s := model.Span{R1: int(n[0].(float64)), C1: int(n[1].(float64)), R2: int(n[2].(float64)), C2: int(n[3].(float64))}
		if got := sheetfacts.RangeName(s); got != n[4] {
			t.Errorf("RangeName(%v) = %q, want %q", s, got, n[4])
		}
	}
}

// docslice#9: the first implementation reads row 0 as the row before the first. Here it names no row.
func TestRowZeroIsNoRow(t *testing.T) {
	for _, text := range []string{"A0", "A0:B2", "B2:A0", "$A$0"} {
		if got, err := sheetfacts.CellRange(text); !errors.Is(err, sheetfacts.ErrRange) {
			t.Errorf("CellRange(%q) = %v, %v; want it refused", text, got, err)
		}
	}
	pg := &model.Page{Number: 1, Cells: &model.Cells{Xs: []float64{0, 10}, Ys: []float64{0, 10}}}
	if _, err := sheetfacts.Look(pg, "A0:A1"); !errors.Is(err, sheetfacts.ErrRange) {
		t.Errorf("Look of row 0: %v", err)
	}
}
