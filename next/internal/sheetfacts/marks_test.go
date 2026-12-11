package sheetfacts_test

import (
	"strings"
	"testing"

	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/sheetfacts"
)

func TestFindReadsThroughTheMarks(t *testing.T) {
	c := &model.Cells{Name: "s", Xs: []float64{0, 60, 120}, Ys: []float64{0, 20, 40}}
	c.Text.Set(model.Cell{}, "締切は ~~3月1日~~")
	pg := &model.Page{Number: 1, Width: 120, Height: 40, Cells: c,
		Shapes: []model.Shape{{ID: "2", Box: model.Box{X: 0, Y: 20, W: 60, H: 20}, Kind: model.KindShape, Text: "H<sub>2</sub>O"}}}
	if got := sheetfacts.Find(pg, "は3月"); got != "- セル A1 「締切は ~~3月1日~~」\n" {
		t.Errorf("Find(は3月) = %q", got)
	}
	if got := sheetfacts.Find(pg, "は~~3月"); got != "- セル A1 「締切は ~~3月1日~~」\n" {
		t.Errorf("Find(は~~3月) = %q", got)
	}
	if got := sheetfacts.Find(pg, "H2O"); !strings.Contains(got, "H<sub>2</sub>O") {
		t.Errorf("Find(H2O) = %q", got)
	}
	pg.Shapes[0].Text = strings.Repeat("x", 38) + "H<sub>2</sub>O ~~消す~~"
	got, err := sheetfacts.Look(pg, "A1:B2")
	if err != nil || !strings.Contains(got, "「"+strings.Repeat("x", 38)+"H<sub>2</sub>」") {
		t.Errorf("Look = %q, %v", got, err)
	}
}
