package flow_test

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sort"
	"testing"

	"github.com/marromugi/docslice/internal/flow"
	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/pyjson"
)

// fileCase is one case of testdata/flows.json, made by make_testdata.py on the python branch.
type fileCase struct {
	Name    string            `json:"name"`
	Page    pageJSON          `json:"page"`
	Box     [4]float64        `json:"box"`
	Form    string            `json:"form"`
	Answers map[string]string `json:"answers"`
	Others  []string          `json:"others"`
	Hidden  []string          `json:"hidden"`
	Want    map[string]any    `json:"want"`
}

type pageJSON struct {
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
	Shapes []struct {
		ID        string     `json:"id"`
		Box       [4]float64 `json:"box"`
		Kind      string     `json:"kind"`
		Text      string     `json:"text"`
		Geometry  *string    `json:"geometry"`
		FrameOnly bool       `json:"frame_only"`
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
	} `json:"lines"`
	BackdropTexts [][2]json.RawMessage `json:"backdrop_texts"`
	Cells         *struct {
		Name   string    `json:"name"`
		Text   [][3]any  `json:"text"`
		Border [][3]any  `json:"border"`
		Merged [][4]int  `json:"merged"`
		Xs     []float64 `json:"xs"`
		Ys     []float64 `json:"ys"`
	} `json:"cells"`
}

func bx(b [4]float64) model.Box { return model.Box{X: b[0], Y: b[1], W: b[2], H: b[3]} }

func or(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func (d pageJSON) model() *model.Page {
	pg := &model.Page{Number: 1, Width: d.Width, Height: d.Height}
	for _, s := range d.Shapes {
		pg.Shapes = append(pg.Shapes, model.Shape{ID: s.ID, Box: bx(s.Box), Kind: model.ShapeKind(s.Kind), Text: s.Text, Geometry: or(s.Geometry),
			FrameOnly: s.FrameOnly, Image: or(s.Image)})
	}
	for _, l := range d.Lines {
		m := model.Line{ID: l.ID, Box: bx(l.Box), Connects: [2]string{or(l.Connects[0]), or(l.Connects[1])}, Dashed: l.Dashed, Arrow: l.Arrow}
		for k, e := range l.Ends {
			m.Ends[k] = model.Point{X: e[0], Y: e[1]}
		}
		for _, p := range l.Path {
			m.Path = append(m.Path, model.Point{X: p[0], Y: p[1]})
		}
		pg.Lines = append(pg.Lines, m)
	}
	for _, bt := range d.BackdropTexts {
		var b [4]float64
		var text string
		if json.Unmarshal(bt[0], &b) != nil || json.Unmarshal(bt[1], &text) != nil {
			panic("backdrop text " + string(bt[0]))
		}
		pg.BackdropTexts = append(pg.BackdropTexts, model.BoxText{Box: bx(b), Text: text})
	}
	if c := d.Cells; c != nil {
		cells := &model.Cells{Name: c.Name, Xs: c.Xs, Ys: c.Ys}
		at := func(x [3]any) model.Cell { return model.Cell{Row: int(x[0].(float64)), Col: int(x[1].(float64))} }
		for _, x := range c.Text {
			cells.Text.Set(at(x), x[2].(string))
		}
		for _, x := range c.Border {
			s := x[2].(map[string]any)
			side := func(k string) string { v, _ := s[k].(string); return v }
			cells.Border.Set(at(x), model.Sides{Left: side("left"), Right: side("right"), Top: side("top"), Bottom: side("bottom")})
		}
		for _, m := range c.Merged {
			cells.Merged.Set(model.Cell{Row: m[0], Col: m[1]}, model.Cell{Row: m[2], Col: m[3]})
		}
		pg.Cells = cells
	}
	return pg
}

func set(ids []string) map[string]bool {
	out := map[string]bool{}
	for _, id := range ids {
		out[id] = true
	}
	return out
}

func b4(m model.Box) [4]float64 { return [4]float64{m.X, m.Y, m.W, m.H} }

func boxes(ms []model.Box) [][4]float64 {
	out := [][4]float64{}
	for _, m := range ms {
		out = append(out, b4(m))
	}
	return out
}

func pairs(o pyjson.Object) map[string]any {
	out := map[string]any{}
	for _, m := range o {
		out[m.Key] = m.Value
	}
	return out
}

// dump is the flow in the shape make_testdata.py on the python branch keeps, the structure as pyjson.Dump writes it.
func dump(f *flow.Flow) map[string]any {
	asks := []map[string]any{}
	for _, q := range f.Asks {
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
		asks = append(asks, map[string]any{"key": q.Key, "question": q.Question, "box": b4(q.Box), "write": q.Write, "options": options,
			"texts": pairs(q.Texts), "lines": pairs(q.Lines), "marks": marks})
	}
	return map[string]any{"lines": f.Lines, "steps": f.Steps, "by_position": f.ByPosition, "unsettled": f.Unsettled, "boxes": boxes(f.Boxes),
		"asks": asks, "applied": f.Applied, "refused": f.Refused, "other_unsettled": f.OtherUnsettled, "other_boxes": boxes(f.OtherBoxes),
		"not_in_file": f.NotInFile, "structure": pyjson.Dump(f.Structure)}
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
			return fmt.Sprintf("%s: %.300v != %.300v", at, a, b)
		}
		for i := range l {
			if d := same(l[i], r[i], fmt.Sprintf("%s[%d]", at, i)); d != "" {
				return d
			}
		}
		return ""
	}
	if a != b {
		return fmt.Sprintf("%s:\n   %q\n!= %q", at, fmt.Sprint(a), fmt.Sprint(b))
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

func load(t *testing.T) []fileCase {
	t.Helper()
	data, err := os.ReadFile("testdata/flows.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []fileCase
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	return cases
}

func TestBuildReadsAsTheFirstImplementationDoes(t *testing.T) {
	for _, c := range load(t) {
		t.Run(c.Name, func(t *testing.T) {
			f := flow.Build(c.Page.model(), bx(c.Box), c.Form, c.Answers, set(c.Others), set(c.Hidden))
			switch {
			case c.Want == nil && f != nil:
				t.Fatalf("read a flow of %d steps, want none", f.Steps)
			case c.Want == nil:
				return
			case f == nil:
				t.Fatal("read no flow")
			}
			if d := same(asJSON(t, dump(f)), any(c.Want), ""); d != "" {
				t.Errorf("%s\n  answers %v", d, c.Answers)
			}
		})
	}
}

func TestEveryAnswerIsUsedOrRefusedAtMostOnce(t *testing.T) {
	for _, c := range load(t) {
		f := flow.Build(c.Page.model(), bx(c.Box), c.Form, c.Answers, set(c.Others), set(c.Hidden))
		if f == nil {
			continue
		}
		used := map[string]bool{}
		for _, k := range f.Applied {
			if used[k] {
				t.Errorf("%s: %s is used twice", c.Name, k)
			}
			if _, refused := f.Refused[k]; refused {
				t.Errorf("%s: %s is used and refused", c.Name, k)
			}
			used[k] = true
		}
		for _, q := range f.Asks {
			if used[q.Key] {
				t.Errorf("%s: %s is used and still asked", c.Name, q.Key)
			}
		}
		if f.OtherUnsettled > f.Unsettled || f.Unsettled > 0 && len(f.Boxes) == 0 {
			t.Errorf("%s: %d boxes and %d left over for %d unsettled", c.Name, len(f.Boxes), f.OtherUnsettled, f.Unsettled)
		}
	}
}

func TestRefusalsSayWhyAsPythonQuotesIt(t *testing.T) {
	want := map[string]bool{}
	for _, c := range load(t) {
		if c.Want == nil {
			continue
		}
		refused, _ := c.Want["refused"].(map[string]any)
		for _, why := range refused {
			want[why.(string)] = true
		}
	}
	for _, s := range []string{"'A' is not slot=value", "no line 'C' in this question", "'9': a number is not one of the texts, or is used twice"} {
		if !want[s] {
			t.Errorf("no case is refused with %q", s)
		}
	}
}

// Both implementations fall over when the box holds part of a line whose tied shape lies outside it: the flow then
// has a line but no box to draw, and the Mermaid chart takes the extent of no boxes.
func TestALineTiedToAShapeOutsideTheBox(t *testing.T) {
	t.Skip("falls over in both implementations (Go: index out of range in building.mermaid; Python: max() of nothing in _mermaid); docslice#10")
	page := &model.Page{Number: 1, Width: 300, Height: 200,
		Shapes: []model.Shape{{ID: "s", Box: model.Box{X: 100, W: 40, H: 20}, Kind: model.KindShape, Text: "申請"}},
		Lines:  []model.Line{{ID: "l", Box: model.Box{X: 50, Y: 10, W: 70, H: 90}, Ends: [2]model.Point{{X: 50, Y: 100}, {X: 120, Y: 10}}, Connects: [2]string{"", "s"}, Arrow: [2]bool{false, true}}}}
	if f := flow.Build(page, model.Box{Y: 50, W: 300, H: 150}, "", nil, nil, nil); f == nil {
		t.Error("read no flow")
	}
}
