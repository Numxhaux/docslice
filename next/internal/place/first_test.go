package place_test

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/marromugi/docslice/internal/doubt"
	"github.com/marromugi/docslice/internal/draw"
	"github.com/marromugi/docslice/internal/flow"
	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/place"
	"github.com/marromugi/docslice/internal/pyjson"
	"github.com/marromugi/docslice/internal/write"
)

// fileCase is one case of testdata/placements.json, made by make_testdata.py.
type fileCase struct {
	Name    string              `json:"name"`
	Page    pageJSON            `json:"page"`
	Drawn   [][5]any            `json:"drawn"`
	Hint    json.RawMessage     `json:"hint"`
	Answers json.RawMessage     `json:"answers"`
	Forms   map[string]any      `json:"forms"`
	Want    any                 `json:"want"`
	page    *model.Page         `json:"-"`
	lines   []draw.TextLine     `json:"-"`
	answers doubt.Answers       `json:"-"`
	hint    place.Hint          `json:"-"`
	forms   map[string][]string `json:"-"`
}

// pageJSON is a page in the shape cmd/readdump writes it.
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
		ID        string      `json:"id"`
		Box       [4]float64  `json:"box"`
		Kind      string      `json:"kind"`
		Text      string      `json:"text"`
		Geometry  *string     `json:"geometry"`
		FrameOnly bool        `json:"frame_only"`
		Group     *string     `json:"group"`
		Image     *string     `json:"image"`
		Turned    *[4]float64 `json:"turned"`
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
	PageNumberBoxes [][4]float64 `json:"page_number_boxes"`
	Backdrop        [][4]float64 `json:"backdrop"`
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
		m := model.Shape{ID: s.ID, Box: bx(s.Box), Kind: model.ShapeKind(s.Kind), Text: s.Text, Geometry: or(s.Geometry), FrameOnly: s.FrameOnly,
			Group: or(s.Group), Image: or(s.Image)}
		if s.Turned != nil {
			t := bx(*s.Turned)
			m.Turned = &t
		}
		pg.Shapes = append(pg.Shapes, m)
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
	for _, b := range d.PageNumberBoxes {
		pg.PageNumberBoxes = append(pg.PageNumberBoxes, bx(b))
	}
	for _, b := range d.Backdrop {
		pg.Backdrop = append(pg.Backdrop, bx(b))
	}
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

func loadCases(t *testing.T) []*fileCase {
	t.Helper()
	data, err := os.ReadFile("testdata/placements.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []*fileCase
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		c.page = c.Page.model()
		for _, l := range c.Drawn {
			c.lines = append(c.lines, draw.TextLine{Box: model.Box{X: l[0].(float64), Y: l[1].(float64), W: l[2].(float64), H: l[3].(float64)}, Text: l[4].(string)})
		}
		if c.answers, err = doubt.ParseAnswers(c.Answers); err != nil {
			t.Fatalf("%s: %v", c.Name, err)
		}
		if err := json.Unmarshal(c.Hint, &c.hint); err != nil {
			t.Fatalf("%s: %v", c.Name, err)
		}
		c.forms = formsOf(c.Forms)
	}
	return cases
}

// put places a case as the program does: the written page is read back for what it lacks before the placement ends.
func (c *fileCase) put() *place.Placement {
	p := place.Put(c.page, c.lines, c.hint, c.answers, c.forms)
	p.Close(write.NotFound(p, write.Markdown(p)))
	return p
}

// The dump is the shape checks/place_same.py compares, as cmd/placedump writes it.

func b4(m model.Box) [4]float64 { return [4]float64{m.X, m.Y, m.W, m.H} }

func boxes(ms []model.Box) [][4]float64 {
	out := make([][4]float64, len(ms))
	for i, m := range ms {
		out[i] = b4(m)
	}
	return out
}

func items(its []*place.Item) []map[string]any {
	out := []map[string]any{}
	for _, it := range its {
		d := map[string]any{"kind": it.Kind, "box": b4(it.Box), "text": it.Text, "level": it.Level, "marker": it.Marker, "rows": it.Rows, "drawn": it.Drawn, "source": nil, "seq": nil}
		if it.Source != nil {
			d["source"] = []any{it.Source.Owner, it.Source.At}
		}
		if it.Seq != nil {
			d["seq"] = it.Seq
		}
		out = append(out, d)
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

func dump(p *place.Placement) map[string]any {
	areas := []map[string]any{}
	for _, a := range p.Areas {
		members := []string{}
		for _, s := range a.Members {
			members = append(members, s.ID)
		}
		blanked := [][][4]float64{}
		for _, bs := range a.Blanked {
			blanked = append(blanked, boxes(bs))
		}
		d := map[string]any{"n": a.N, "hint": b4(a.Hint), "kind": a.Kind, "label": a.Label, "items": items(a.Items), "boxes": boxes(a.Boxes),
			"shapes": a.Shapes, "pictures": a.Pictures, "links": a.Links, "box": nil, "form": a.Form, "forms": a.Forms, "left_out": a.LeftOut,
			"omitted": a.Omitted, "cut": boxes(a.Cut), "members": members, "blanked": blanked, "parts": a.Parts(), "flow": flowOf(a.Flow)}
		if a.Box != nil {
			d["box"] = b4(*a.Box)
		}
		areas = append(areas, d)
	}
	loose := [][4]float64{}
	for _, l := range p.LooseParts {
		loose = append(loose, b4(l.Box))
	}
	blocks := [][2]string{}
	for _, bl := range write.Blocks(p) {
		blocks = append(blocks, [2]string{bl.Key, bl.Markdown})
	}
	t := p.Text
	return map[string]any{"areas": areas, "doubts": doubts(p.Doubts), "loose": items(p.Loose), "loose_parts": loose, "settled": p.Settled, "loose_omitted": p.LooseOmitted,
		"answers_not_applied": p.AnswersNotApplied, "refusals": p.Refusals, "blocks": blocks, "markdown": write.Markdown(p),
		"text": map[string]int{"paragraphs": t.Paragraphs, "written": t.Written, "in_figures": t.InFigures, "in_no_area": t.InNoArea, "omitted": t.Omitted,
			"not_found_in_the_document": t.NotFound, "not_matched_to_the_picture": t.NotMatched, "drawn_lines_not_in_the_file": t.DrawnNotInFile,
			"written_by_answers_not_in_the_file": t.WrittenByAnswers}}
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
		keys := map[string]bool{}
		for k := range m {
			keys[k] = true
		}
		for k := range n {
			keys[k] = true
		}
		sorted := make([]string, 0, len(keys))
		for k := range keys {
			sorted = append(sorted, k)
		}
		sort.Strings(sorted)
		for _, k := range sorted {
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

func TestPutPlacesAsTheFirstImplementationDoes(t *testing.T) {
	for _, c := range loadCases(t) {
		t.Run(c.Name, func(t *testing.T) {
			if d := same(asJSON(t, dump(c.put())), c.Want, ""); d != "" {
				t.Errorf("%s\n  hint %s\n  answers %s", d, c.Hint, c.Answers)
			}
		})
	}
}
