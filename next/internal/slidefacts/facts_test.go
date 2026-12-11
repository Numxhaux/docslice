package slidefacts_test

import (
	"encoding/json"
	"errors"
	"os"
	"testing"

	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/pyjson"
	"github.com/marromugi/docslice/internal/slidefacts"
)

type pageJSON struct {
	Number     int     `json:"number"`
	Width      float64 `json:"width"`
	Height     float64 `json:"height"`
	Paragraphs []struct {
		Frame [4]float64 `json:"frame"`
		Text  string     `json:"text"`
		Level int        `json:"level"`
		Owner *string    `json:"owner"`
	} `json:"paragraphs"`
	Tables []struct {
		Box  [4]float64 `json:"box"`
		Rows [][]string `json:"rows"`
		ID   *string    `json:"id"`
	} `json:"tables"`
	Shapes []struct {
		ID        string     `json:"id"`
		Box       [4]float64 `json:"box"`
		Kind      string     `json:"kind"`
		Text      string     `json:"text"`
		Geometry  *string    `json:"geometry"`
		FrameOnly bool       `json:"frame_only"`
		Group     *string    `json:"group"`
	} `json:"shapes"`
	Lines []struct {
		ID       string        `json:"id"`
		Box      [4]float64    `json:"box"`
		Ends     [2][2]float64 `json:"ends"`
		Connects [2]*string    `json:"connects"`
		Dashed   bool          `json:"dashed"`
		Arrow    [2]bool       `json:"arrow"`
		Group    *string       `json:"group"`
	} `json:"lines"`
	PageNumberBoxes [][4]float64 `json:"page_number_boxes"`
}

func bx(b [4]float64) model.Box { return model.Box{X: b[0], Y: b[1], W: b[2], H: b[3]} }

func or(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func (d pageJSON) model() *model.Page {
	pg := &model.Page{Number: d.Number, Width: d.Width, Height: d.Height}
	for _, p := range d.Paragraphs {
		pg.Paragraphs = append(pg.Paragraphs, model.Paragraph{Frame: bx(p.Frame), Text: p.Text, Level: p.Level, Owner: or(p.Owner)})
	}
	for _, t := range d.Tables {
		pg.Tables = append(pg.Tables, model.Table{Box: bx(t.Box), Rows: t.Rows, ID: or(t.ID)})
	}
	for _, s := range d.Shapes {
		pg.Shapes = append(pg.Shapes, model.Shape{ID: s.ID, Box: bx(s.Box), Kind: model.ShapeKind(s.Kind), Text: s.Text, Geometry: or(s.Geometry), FrameOnly: s.FrameOnly, Group: or(s.Group)})
	}
	for _, l := range d.Lines {
		pg.Lines = append(pg.Lines, model.Line{ID: l.ID, Box: bx(l.Box), Ends: [2]model.Point{{X: l.Ends[0][0], Y: l.Ends[0][1]}, {X: l.Ends[1][0], Y: l.Ends[1][1]}},
			Connects: [2]string{or(l.Connects[0]), or(l.Connects[1])}, Dashed: l.Dashed, Arrow: l.Arrow, Group: or(l.Group)})
	}
	for _, b := range d.PageNumberBoxes {
		pg.PageNumberBoxes = append(pg.PageNumberBoxes, bx(b))
	}
	return pg
}

// factsCase is one case of testdata/facts.json, made by make_testdata.py on the python branch. A look with no text is one the first
// implementation refuses.
type factsCase struct {
	Page  pageJSON           `json:"page"`
	Cols  int                `json:"cols"`
	Facts string             `json:"facts"`
	Looks map[string]*string `json:"looks"`
	Finds map[string]string  `json:"finds"`
}

func TestFactsLooksAndFindsAreTheFirstImplementations(t *testing.T) {
	data, err := os.ReadFile("testdata/facts.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []factsCase
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for n, c := range cases {
		pg := c.Page.model()
		if got := pyjson.Dump(slidefacts.Facts(pg, c.Cols)); got != c.Facts {
			t.Errorf("page %d: facts\n  %s\nwant\n  %s", n, got, c.Facts)
		}
		for where, want := range c.Looks {
			got, err := slidefacts.Look(pg, where, c.Cols)
			switch {
			case want == nil && !errors.Is(err, slidefacts.ErrRange):
				t.Errorf("page %d: look %q = %q, %v; want it refused", n, where, got, err)
			case want != nil && (err != nil || got != *want):
				t.Errorf("page %d: look %q = %q, %v\nwant %q", n, where, got, err, *want)
			}
		}
		for word, want := range c.Finds {
			if got := slidefacts.Find(pg, word, c.Cols); got != want {
				t.Errorf("page %d: find %q = %q\nwant %q", n, word, got, want)
			}
		}
	}
}
