package sheetplace_test

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/marromugi/docslice/internal/doubt"
	"github.com/marromugi/docslice/internal/flow"
	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/pyjson"
	"github.com/marromugi/docslice/internal/sheetplace"
)

// fileCase is one case of testdata/placements.json, made by make_testdata.py.
type fileCase struct {
	Name    string          `json:"name"`
	Page    pageJSON        `json:"page"`
	Hint    json.RawMessage `json:"hint"`
	Answers json.RawMessage `json:"answers"`
	Forms   map[string]any  `json:"forms"`
	Charts  int             `json:"charts"`
	Want    any             `json:"want"`
}

// pageJSON is a sheet in the shape cmd/readdump writes it.
type pageJSON struct {
	Number int     `json:"number"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
	Name   string  `json:"name"`
	Shapes []struct {
		ID        string     `json:"id"`
		Box       [4]float64 `json:"box"`
		Kind      string     `json:"kind"`
		Text      string     `json:"text"`
		Geometry  *string    `json:"geometry"`
		FrameOnly bool       `json:"frame_only"`
		Group     *string    `json:"group"`
		Image     *string    `json:"image"`
	} `json:"shapes"`
	Lines []struct {
		ID       string        `json:"id"`
		Box      [4]float64    `json:"box"`
		Ends     [2][2]float64 `json:"ends"`
		Path     [][2]float64  `json:"path"`
		Connects [2]*string    `json:"connects"`
		Dashed   bool          `json:"dashed"`
		Arrow    [2]bool       `json:"arrow"`
		Group    *string       `json:"group"`
	} `json:"lines"`
	Cells struct {
		Name   string            `json:"name"`
		Text   [][3]any          `json:"text"`
		Border []json.RawMessage `json:"border"`
		Merged [][4]int          `json:"merged"`
		Xs     []float64         `json:"xs"`
		Ys     []float64         `json:"ys"`
		Hidden bool              `json:"hidden"`
	} `json:"cells"`
}

func bx(b [4]float64) model.Box { return model.Box{X: b[0], Y: b[1], W: b[2], H: b[3]} }

func or(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func (d pageJSON) model(t *testing.T) *model.Page {
	pg := &model.Page{Number: d.Number, Width: d.Width, Height: d.Height, Name: d.Name}
	for _, s := range d.Shapes {
		pg.Shapes = append(pg.Shapes, model.Shape{ID: s.ID, Box: bx(s.Box), Kind: model.ShapeKind(s.Kind), Text: s.Text, Geometry: or(s.Geometry),
			FrameOnly: s.FrameOnly, Group: or(s.Group), Image: or(s.Image)})
	}
	for _, l := range d.Lines {
		m := model.Line{ID: l.ID, Box: bx(l.Box), Connects: [2]string{or(l.Connects[0]), or(l.Connects[1])}, Dashed: l.Dashed, Arrow: l.Arrow, Group: or(l.Group)}
		for k, e := range l.Ends {
			m.Ends[k] = model.Point{X: e[0], Y: e[1]}
		}
		for _, p := range l.Path {
			m.Path = append(m.Path, model.Point{X: p[0], Y: p[1]})
		}
		pg.Lines = append(pg.Lines, m)
	}
	c := &model.Cells{Name: d.Cells.Name, Xs: d.Cells.Xs, Ys: d.Cells.Ys, Hidden: d.Cells.Hidden}
	for _, x := range d.Cells.Text {
		c.Text.Set(model.Cell{Row: int(x[0].(float64)), Col: int(x[1].(float64))}, x[2].(string))
	}
	for _, raw := range d.Cells.Border {
		var at [3]json.RawMessage
		var r, k int
		var sides map[string]string
		if json.Unmarshal(raw, &at) != nil || json.Unmarshal(at[0], &r) != nil || json.Unmarshal(at[1], &k) != nil || json.Unmarshal(at[2], &sides) != nil {
			t.Fatalf("border %s", raw)
		}
		c.Border.Set(model.Cell{Row: r, Col: k}, model.Sides{Left: sides["left"], Right: sides["right"], Top: sides["top"], Bottom: sides["bottom"]})
	}
	for _, m := range d.Cells.Merged {
		c.Merged.Set(model.Cell{Row: m[0], Col: m[1]}, model.Cell{Row: m[2], Col: m[3]})
	}
	pg.Cells = c
	return pg
}

func formsOf(said map[string]any) map[string][]string {
	forms := map[string][]string{}
	for kind, v := range said {
		switch v := v.(type) {
		case string:
			forms[kind] = strings.Split(v, ",")
		case []any:
			for _, w := range v {
				if s, ok := w.(string); ok {
					forms[kind] = append(forms[kind], s)
				}
			}
		}
	}
	return forms
}

func load(t *testing.T, file string) []*fileCase {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var cases []*fileCase
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	return cases
}

func (c *fileCase) place(t *testing.T) (*model.Page, doubt.Answers, *sheetplace.Placement) {
	t.Helper()
	answers, err := doubt.ParseAnswers(c.Answers)
	if err != nil {
		t.Fatalf("%s: %v", c.Name, err)
	}
	var hint sheetplace.Hint
	if err := json.Unmarshal(c.Hint, &hint); err != nil {
		t.Fatalf("%s: %v", c.Name, err)
	}
	pg := c.Page.model(t)
	return pg, answers, sheetplace.Place(pg, hint, answers, c.Charts, formsOf(c.Forms))
}

// The dump is the shape checks/sheetplace_same.py compares, as cmd/placedump writes it, the cells of an area in order.

func b4(m model.Box) [4]float64 { return [4]float64{m.X, m.Y, m.W, m.H} }

func boxes(ms []model.Box) [][4]float64 {
	out := make([][4]float64, len(ms))
	for i, m := range ms {
		out[i] = b4(m)
	}
	return out
}

func flowOf(f *flow.Flow) any {
	if f == nil {
		return nil
	}
	var structure any
	if err := json.Unmarshal([]byte(pyjson.Dump(f.Structure)), &structure); err != nil {
		panic(err)
	}
	return map[string]any{"lines": f.Lines, "steps": f.Steps, "by_position": f.ByPosition, "unsettled": f.Unsettled, "boxes": boxes(f.Boxes),
		"applied": f.Applied, "refused": f.Refused, "other_unsettled": f.OtherUnsettled, "other_boxes": boxes(f.OtherBoxes), "not_in_file": f.NotInFile,
		"structure": structure}
}

func doubts(all []doubt.Doubt) []map[string]any {
	out := []map[string]any{}
	for _, dd := range all {
		more := map[string]any{}
		for _, m := range dd.More {
			more[m.Key] = m.Value
		}
		if q := dd.Ask; q != nil {
			marks, options := [][2]any{}, []map[string]string{}
			for _, m := range q.Marks {
				if m.Box != nil {
					marks = append(marks, [2]any{m.Name, b4(*m.Box)})
				} else {
					marks = append(marks, [2]any{m.Name, [2]float64{m.Point.X, m.Point.Y}})
				}
			}
			for _, o := range q.Options {
				options = append(options, map[string]string{"says": o.Says, "value": o.Value})
			}
			pairs := func(o pyjson.Object) map[string]any {
				out := map[string]any{}
				for _, m := range o {
					out[m.Key] = m.Value
				}
				return out
			}
			more = map[string]any{"within": dd.Within, "marks": marks, "texts": pairs(q.Texts), "lines": pairs(q.Lines), "options": options, "write": q.Write}
		}
		ns := dd.Areas
		if ns == nil {
			ns = []int{}
		}
		out = append(out, map[string]any{"id": dd.ID, "what": dd.What, "areas": ns, "boxes": boxes(dd.Boxes), "more": more, "choices": dd.Choices()})
	}
	return out
}

func span(s model.Span) [4]int { return [4]int{s.R1, s.C1, s.R2, s.C2} }

func dump(p *sheetplace.Placement) map[string]any {
	areas := []map[string]any{}
	for _, a := range p.Areas {
		cells, parts := [][]any{}, []string{}
		keys := append([]model.Cell(nil), a.Cells.Keys()...)
		sort.Slice(keys, func(i, j int) bool {
			return keys[i].Row < keys[j].Row || keys[i].Row == keys[j].Row && keys[i].Col < keys[j].Col
		})
		for _, k := range keys {
			v, _ := a.Cells.Get(k)
			cells = append(cells, []any{k.Row, k.Col, v})
		}
		for _, q := range a.Parts {
			if q.Shape != nil {
				parts = append(parts, q.Shape.ID)
			} else {
				parts = append(parts, q.Line.ID)
			}
		}
		f := a.Facts()
		var as any
		if a.WrittenAs != "" {
			as = a.WrittenAs
		}
		areas = append(areas, map[string]any{"n": a.N, "kind": a.Kind, "label": a.Label, "said": span(a.Said), "rng": span(a.Range), "box": b4(a.Box), "cells": cells,
			"parts": parts, "omitted": a.Omitted, "pictured": a.Pictured, "written_as": as, "shown_too": a.ShownToo, "ruled": a.Ruled, "flow": flowOf(a.Flow),
			"facts": map[string]any{"range": f.Range, "cells": f.Cells, "written_as": as, "ruled_cells": f.RuledCells, "shapes": f.Shapes, "pictures": f.Pictures, "lines": f.Lines}})
	}
	blocks := [][2]string{}
	for _, bl := range p.Blocks {
		blocks = append(blocks, [2]string{bl.Key, bl.Markdown})
	}
	t := p.Text
	return map[string]any{"areas": areas, "doubts": doubts(p.Doubts), "settled": p.Settled, "answers_not_applied": p.AnswersNotApplied, "refusals": p.Refusals,
		"blocks": blocks, "markdown": p.Markdown,
		"text": map[string]int{"cells": t.Cells, "written": t.Written, "hidden_under_a_merged_cell": t.HiddenUnderMerged, "in_no_area": t.InNoArea, "omitted": t.Omitted,
			"cells_not_found_in_the_document": t.CellsNotFound, "shape_texts": t.ShapeTexts, "shape_texts_only_in_a_picture": t.ShapeTextsOnlyInPicture,
			"shape_texts_not_found_in_the_document": t.ShapeTextsNotFound, "shapes_in_no_area": t.ShapesInNoArea}}
}

// same says where two JSON values differ, or "": numbers may differ in the last places, an empty list is no list.
func same(a, b any, at string) string {
	x, xNum := a.(float64)
	y, yNum := b.(float64)
	if xNum && yNum {
		if math.Abs(x-y) <= math.Max(1e-9, 1e-9*math.Max(math.Abs(x), math.Abs(y))) {
			return ""
		}
		return fmt.Sprintf("%s: %v != %v", at, a, b)
	}
	empty := func(v any) bool { l, ok := v.([]any); return v == nil || ok && len(l) == 0 }
	if empty(a) && empty(b) {
		return ""
	}
	if m, ok := a.(map[string]any); ok {
		n, ok := b.(map[string]any)
		if !ok {
			return fmt.Sprintf("%s: %v != %v", at, a, b)
		}
		keys := []string{}
		for k := range m {
			keys = append(keys, k)
		}
		for k := range n {
			if _, ok := m[k]; !ok {
				keys = append(keys, k)
			}
		}
		sort.Strings(keys)
		for _, k := range keys {
			v, inA := m[k]
			w, inB := n[k]
			if !inA || !inB {
				return at + "." + k + ": only one side has it"
			}
			if d := same(v, w, at+"."+k); d != "" {
				return d
			}
		}
		return ""
	}
	if l, ok := a.([]any); ok {
		r, ok := b.([]any)
		if !ok || len(l) != len(r) {
			return fmt.Sprintf("%s: %.200v != %.200v", at, a, b)
		}
		for i := range l {
			if d := same(l[i], r[i], fmt.Sprintf("%s[%d]", at, i)); d != "" {
				return d
			}
		}
		return ""
	}
	if a != b {
		return fmt.Sprintf("%s: %.200q != %.200q", at, fmt.Sprint(a), fmt.Sprint(b))
	}
	return ""
}

func asJSON(t *testing.T, v any) any {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out any
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestPlacePlacesAsTheFirstImplementationDoes(t *testing.T) {
	for _, c := range load(t, "testdata/placements.json") {
		t.Run(c.Name, func(t *testing.T) {
			_, _, p := c.place(t)
			if d := same(asJSON(t, dump(p)), c.Want, ""); d != "" {
				t.Errorf("%s\n  hint %s\n  answers %s", d, c.Hint, c.Answers)
			}
		})
	}
}
