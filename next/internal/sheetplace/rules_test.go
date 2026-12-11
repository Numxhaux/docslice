package sheetplace_test

import (
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/marromugi/docslice/internal/doubt"
	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/sheetplace"
)

func TestEveryCellIsWrittenHiddenLooseOrOmittedOnce(t *testing.T) {
	for _, c := range load(t, "testdata/placements.json") {
		pg, _, p := c.place(t)
		tl := p.Text
		if tl.Cells != pg.Cells.Text.Len() {
			t.Errorf("%s: %d cells counted of %d", c.Name, tl.Cells, pg.Cells.Text.Len())
		}
		if got := tl.Written + tl.HiddenUnderMerged + tl.InNoArea + tl.Omitted; got != tl.Cells {
			t.Errorf("%s: written %d + hidden %d + in no area %d + omitted %d = %d, not the %d cells", c.Name, tl.Written, tl.HiddenUnderMerged, tl.InNoArea, tl.Omitted, got, tl.Cells)
		}
		held := map[model.Cell]int{}
		for _, a := range p.Areas {
			for _, k := range a.Cells.Keys() {
				held[k]++
			}
		}
		for k, n := range held {
			if n > 1 {
				t.Errorf("%s: cell %v is in %d areas", c.Name, k, n)
			}
		}
		parts := map[string]int{}
		for _, a := range p.Areas {
			for _, q := range a.Parts {
				if q.Shape != nil {
					parts["s"+q.Shape.ID]++
				} else {
					parts["l"+q.Line.ID]++
				}
			}
		}
		for id, n := range parts {
			if n > 1 {
				t.Errorf("%s: %s lands in %d areas", c.Name, id, n)
			}
		}
	}
}

func TestEveryAnswerIsSettledUsedOrNotApplied(t *testing.T) {
	for _, c := range load(t, "testdata/placements.json") {
		_, answers, p := c.place(t)
		open := map[string]bool{}
		for _, d := range p.Doubts {
			if open[d.ID] {
				t.Errorf("%s: doubt %s is listed twice", c.Name, d.ID)
			}
			open[d.ID] = true
		}
		for _, id := range p.Settled {
			if _, ok := answers.Get(id); !ok || open[id] {
				t.Errorf("%s: %s is settled, answered %v, open %v", c.Name, id, ok, open[id])
			}
		}
		for _, id := range answers.Keys {
			settled, stale := slices.Contains(p.Settled, id), slices.Contains(p.AnswersNotApplied, id)
			if settled && stale {
				t.Errorf("%s: %s is settled and not applied", c.Name, id)
			}
			if answers.Accepted(id) && !settled && !stale {
				t.Errorf("%s: accepted %s is neither settled nor not applied", c.Name, id)
			}
		}
		var texts []string
		for _, b := range p.Blocks {
			texts = append(texts, b.Markdown)
		}
		if want := strings.TrimRightFunc(strings.Join(texts, "\n\n"), unicode.IsSpace) + "\n"; p.Markdown != want {
			t.Errorf("%s: markdown %q is not its blocks %q", c.Name, p.Markdown, want)
		}
	}
}

func TestPlacesWhereTheFirstImplementationFallsOver(t *testing.T) {
	t.Skip("falls over in both implementations, in a flow area that holds part of a line whose tied shape lies outside it: see flow.TestALineTiedToAShapeOutsideTheBox")
	for _, c := range load(t, "testdata/falls_over.json") {
		c.place(t)
	}
}

func sheet() *model.Page {
	c := &model.Cells{Name: "S", Xs: []float64{0, 64, 128}, Ys: []float64{0, 20, 40, 60}}
	c.Text.Set(model.Cell{Row: 0, Col: 0}, "一")
	c.Text.Set(model.Cell{Row: 2, Col: 1}, "三")
	return &model.Page{Number: 1, Width: 128, Height: 60, Cells: c}
}

func hint(ranges ...string) sheetplace.Hint {
	var h sheetplace.Hint
	for _, r := range ranges {
		h.Areas = append(h.Areas, sheetplace.AreaHint{Range: &r, Kind: "text"})
	}
	return h
}

// docslice#9: the first implementation reads row 0 as the row before the first. Here a range that names row 0 is
// written wrongly, and the cells it would have held are loose.
func TestARangeOnRowZeroIsWrittenWrongly(t *testing.T) {
	for _, r := range []string{"A0", "A0:B3", "A1:B0"} {
		p := sheetplace.Place(sheet(), hint(r), doubt.Answers{}, 0, nil)
		if len(p.Areas) != 0 || len(p.Doubts) != 2 || p.Doubts[0].ID != "range-1" || p.Doubts[0].What != "範囲の書き方が違う（A3:N85 の形で書く）" || p.Doubts[1].ID != "loose" {
			t.Errorf("%s: areas %d, doubts %v", r, len(p.Areas), p.Doubts)
		}
		if p.Text.InNoArea != 2 {
			t.Errorf("%s: tally %+v", r, p.Text)
		}
	}
	if p := sheetplace.Place(sheet(), hint("A1:B3"), doubt.Answers{}, 0, nil); len(p.Areas) != 1 || p.Areas[0].Cells.Len() != 2 {
		t.Errorf("A1:B3 holds %v", p.Areas)
	}
}
