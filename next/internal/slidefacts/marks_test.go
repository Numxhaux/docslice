package slidefacts_test

import (
	"strings"
	"testing"

	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/slidefacts"
)

func TestFindOnASlideReadsThroughTheMarks(t *testing.T) {
	box := model.Box{X: 100, Y: 100, W: 200, H: 40}
	pg := &model.Page{Number: 1, Width: 960, Height: 540,
		Shapes:     []model.Shape{{ID: "1", Box: box, Kind: model.KindShape, Text: "締切は ~~3月1日~~", Geometry: "rect"}},
		Paragraphs: []model.Paragraph{{Frame: box, Text: "締切は ~~3月1日~~", Owner: "1"}}}
	if got := slidefacts.Find(pg, "は3月", 10); !strings.Contains(got, "締切は ~~3月1日~~") {
		t.Errorf("Find = %q", got)
	}
	if got := slidefacts.Find(pg, "<sup>は3月", 10); !strings.Contains(got, "締切は ~~3月1日~~") {
		t.Errorf("Find(<sup>は3月) = %q", got)
	}
	pg.Paragraphs[0].Text = strings.Repeat("x", 38) + "H<sub>2</sub>O ~~消す~~"
	got, err := slidefacts.Look(pg, "A1:J10", 10)
	if err != nil || !strings.Contains(got, "「"+strings.Repeat("x", 38)+"H<sub>2</sub>」") {
		t.Errorf("Look = %q, %v", got, err)
	}
}
