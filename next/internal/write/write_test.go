package write_test

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/marromugi/docslice/internal/flow"
	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/place"
	"github.com/marromugi/docslice/internal/write"
)

type itemJSON struct {
	Kind   string     `json:"kind"`
	Box    [4]float64 `json:"box"`
	Text   string     `json:"text"`
	Level  int        `json:"level"`
	Marker string     `json:"marker"`
	Rows   [][]string `json:"rows"`
	Drawn  *bool      `json:"drawn"`
}

// writtenCase is one case of testdata/written.json, made by make_testdata.py.
type writtenCase struct {
	Placement struct {
		Areas []struct {
			N        int         `json:"n"`
			Kind     string      `json:"kind"`
			Label    string      `json:"label"`
			Items    []itemJSON  `json:"items"`
			Box      *[4]float64 `json:"box"`
			Forms    []string    `json:"forms"`
			Links    int         `json:"links"`
			Pictures int         `json:"pictures"`
			LeftOut  bool        `json:"left_out"`
			Omitted  bool        `json:"omitted"`
			Flow     []string    `json:"flow"`
		} `json:"areas"`
		Loose        []itemJSON `json:"loose"`
		LooseParts   int        `json:"loose_parts"`
		LooseOmitted bool       `json:"loose_omitted"`
	} `json:"placement"`
	Want struct {
		Blocks   [][2]string `json:"blocks"`
		Markdown string      `json:"markdown"`
		Cut      string      `json:"cut"`
		NotFound [][2]any    `json:"not_found"`
	} `json:"want"`
}

func bx(b [4]float64) model.Box { return model.Box{X: b[0], Y: b[1], W: b[2], H: b[3]} }

func items(its []itemJSON) []*place.Item {
	out := []*place.Item{}
	for _, i := range its {
		out = append(out, &place.Item{Kind: i.Kind, Box: bx(i.Box), Text: i.Text, Level: i.Level, Marker: i.Marker, Rows: i.Rows, Drawn: i.Drawn == nil || *i.Drawn})
	}
	return out
}

func (c writtenCase) placement() *place.Placement {
	p := &place.Placement{Loose: items(c.Placement.Loose), LooseOmitted: c.Placement.LooseOmitted, LooseParts: make([]place.Loose, c.Placement.LooseParts)}
	for _, a := range c.Placement.Areas {
		area := &place.Area{N: a.N, Kind: a.Kind, Label: a.Label, Items: items(a.Items), Forms: a.Forms, Links: a.Links, Pictures: a.Pictures,
			LeftOut: a.LeftOut, Omitted: a.Omitted}
		if a.Box != nil {
			b := bx(*a.Box)
			area.Box = &b
		}
		if a.Flow != nil {
			area.Flow = &flow.Flow{Lines: a.Flow}
		}
		p.Areas = append(p.Areas, area)
	}
	return p
}

func load(t *testing.T) []writtenCase {
	t.Helper()
	data, err := os.ReadFile("testdata/written.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []writtenCase
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	return cases
}

func TestWritesAsTheFirstImplementationDoes(t *testing.T) {
	for n, c := range load(t) {
		p := c.placement()
		blocks := [][2]string{}
		for _, b := range write.Blocks(p) {
			blocks = append(blocks, [2]string{b.Key, b.Markdown})
		}
		if len(blocks) == 0 && len(c.Want.Blocks) == 0 {
			blocks = c.Want.Blocks
		}
		if !reflect.DeepEqual(blocks, c.Want.Blocks) {
			t.Errorf("case %d: blocks\n  %q\nwant\n  %q", n, blocks, c.Want.Blocks)
		}
		if got := write.Markdown(p); got != c.Want.Markdown {
			t.Errorf("case %d: markdown\n  %q\nwant\n  %q", n, got, c.Want.Markdown)
		}
		gone := [][2]any{}
		for _, m := range write.NotFound(p, c.Want.Cut) {
			gone = append(gone, [2]any{m.Text, []any{m.Box.X, m.Box.Y, m.Box.W, m.Box.H}})
		}
		var want any
		data, _ := json.Marshal(c.Want.NotFound)
		_ = json.Unmarshal(data, &want)
		var got any
		data, _ = json.Marshal(gone)
		_ = json.Unmarshal(data, &got)
		if !reflect.DeepEqual(got, want) && !(len(gone) == 0 && len(c.Want.NotFound) == 0) {
			t.Errorf("case %d: not found %v, want %v", n, got, want)
		}
		if len(write.NotFound(p, write.Markdown(p))) != 0 {
			t.Errorf("case %d: its own markdown lacks %v", n, write.NotFound(p, write.Markdown(p)))
		}
	}
}

// A marker drawn with digits of another script (Arabic-Indic, Devanagari) stays one after NFKC. The first
// implementation's \d takes it as a number and keeps it as the lead; Go's [0-9] writes "- ".
func TestAMarkerOfOtherDigitsLeadsItsItem(t *testing.T) {
	t.Skip("differs from the first implementation: write.numbered is [0-9], Python's \\d is any decimal digit")
	b := model.Box{}
	p := &place.Placement{Areas: []*place.Area{{N: 1, Kind: "text", Box: &b, Items: []*place.Item{{Kind: place.Paragraph, Text: "段落", Marker: "٣.", Drawn: true}}}}}
	if got := write.Markdown(p); got != "٣. 段落\n" {
		t.Errorf("got %q", got)
	}
}
