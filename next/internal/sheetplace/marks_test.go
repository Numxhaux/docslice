package sheetplace

import (
	"strings"
	"testing"

	"github.com/marromugi/docslice/internal/model"
)

func TestAMergedTableKeepsTheRaiseAndLowerAsTags(t *testing.T) {
	c := &model.Cells{Name: "s", Xs: []float64{0, 60, 120}, Ys: []float64{0, 20, 40}}
	c.Text.Set(model.Cell{Row: 0, Col: 0}, "x<sup>2</sup> < 4")
	c.Text.Set(model.Cell{Row: 1, Col: 0}, "a")
	c.Text.Set(model.Cell{Row: 1, Col: 1}, "b")
	c.Merged.Set(model.Cell{Row: 0, Col: 0}, model.Cell{Row: 0, Col: 1})
	if got := strings.Join(table(c, &c.Text), ""); !strings.Contains(got, `<td colspan="2">x<sup>2</sup> &lt; 4`) {
		t.Errorf("table = %q", got)
	}
	c.Text.Set(model.Cell{Row: 1, Col: 0}, "H<sub>2</sub>O <b>")
	if got := strings.Join(table(c, &c.Text), ""); !strings.Contains(got, "<td>H<sub>2</sub>O &lt;b&gt;") {
		t.Errorf("table = %q", got)
	}
}
