package doubt_test

import (
	"encoding/json"
	"math"
	"os"
	"reflect"
	"sort"
	"testing"

	"github.com/marromugi/docslice/internal/doubt"
	"github.com/marromugi/docslice/internal/model"
)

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
	return pg
}

// flowCase is one case of testdata/flows.json, made by make_testdata.py on the python branch: a flow read as area 3.
type flowCase struct {
	Page    pageJSON        `json:"page"`
	Box     [4]float64      `json:"box"`
	Answers json.RawMessage `json:"answers"`
	Form    string          `json:"form"`
	Want    *struct {
		Doubts []struct {
			ID     string       `json:"id"`
			What   string       `json:"what"`
			Areas  []int        `json:"areas"`
			Within int          `json:"within"`
			Boxes  [][4]float64 `json:"boxes"`
			Count  *int         `json:"count"`
		} `json:"doubts"`
		Used    []string          `json:"used"`
		Refused map[string]string `json:"refused"`
		Steps   int               `json:"steps"`
	} `json:"want"`
}

func near(a, b [4]float64) bool {
	for i := range a {
		if math.Abs(a[i]-b[i]) > 1e-9 {
			return false
		}
	}
	return true
}

func TestReadFlowAsksAndUsesAsTheFirstImplementationDoes(t *testing.T) {
	data, err := os.ReadFile("testdata/flows.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []flowCase
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for n, c := range cases {
		answers, err := doubt.ParseAnswers(c.Answers)
		if err != nil {
			t.Fatal(err)
		}
		applied, refused := map[string]bool{}, map[string]string{}
		f, doubts := doubt.ReadFlow(c.Page.model(), 3, bx(c.Box), c.Form, answers, map[string]bool{}, map[string]bool{}, applied, refused)
		if c.Want == nil {
			if f != nil {
				t.Errorf("case %d: read a flow, want none", n)
			}
			continue
		}
		if f == nil || f.Steps != c.Want.Steps {
			t.Fatalf("case %d: flow %v, want %d steps", n, f, c.Want.Steps)
		}
		if len(doubts) != len(c.Want.Doubts) {
			t.Errorf("case %d: %d doubts, want %d", n, len(doubts), len(c.Want.Doubts))
			continue
		}
		for k, d := range doubts {
			w := c.Want.Doubts[k]
			areas := d.Areas
			if areas == nil {
				areas = []int{}
			}
			if d.ID != w.ID || d.What != w.What || !reflect.DeepEqual(areas, w.Areas) || d.Within != w.Within || len(d.Boxes) != len(w.Boxes) {
				t.Errorf("case %d: doubt %+v, want %+v", n, d, w)
				continue
			}
			for i, b := range d.Boxes {
				if !near([4]float64{b.X, b.Y, b.W, b.H}, w.Boxes[i]) {
					t.Errorf("case %d: %s box %v, want %v", n, d.ID, b, w.Boxes[i])
				}
			}
			if w.Count != nil && (len(d.More) != 1 || d.More[0].Key != "count" || d.More[0].Value != *w.Count) {
				t.Errorf("case %d: %s more %v, want count %d", n, d.ID, d.More, *w.Count)
			}
		}
		used := []string{}
		for k := range applied {
			used = append(used, k)
		}
		sort.Strings(used)
		if !reflect.DeepEqual(used, c.Want.Used) && len(used)+len(c.Want.Used) > 0 {
			t.Errorf("case %d: used %v, want %v", n, used, c.Want.Used)
		}
		if !reflect.DeepEqual(refused, c.Want.Refused) && len(refused)+len(c.Want.Refused) > 0 {
			t.Errorf("case %d: refused %v, want %v", n, refused, c.Want.Refused)
		}
	}
}

func TestParseAnswersKeepsTheOrderAndTheLastAnswerToADoubt(t *testing.T) {
	a, err := doubt.ParseAnswers([]byte(`{"b": {"choice": "accept", "area": 2.0}, "a": {"choice": "into", "area": 1.5, "kind": 3}, "b": {"choice": "drop", "value": "v"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a.Keys, []string{"b", "a"}) {
		t.Errorf("keys %v", a.Keys)
	}
	if v, _ := a.Get("b"); v != (doubt.Answer{Choice: "drop", Value: "v"}) || a.Accepted("b") {
		t.Errorf("b = %+v", v)
	}
	if v, _ := a.Get("a"); v != (doubt.Answer{Choice: "into"}) {
		t.Errorf("a = %+v: an area that is not a whole number, and a kind that is not text, are not said", v)
	}
	for _, bad := range []string{`[]`, `{"a": 1}`, `{"a": {"choice": "accept"}`, ``} {
		if _, err := doubt.ParseAnswers([]byte(bad)); err == nil {
			t.Errorf("%q is read", bad)
		}
	}
}

func TestADoubtsKindIsWhatItsIDBeginsWith(t *testing.T) {
	for id, want := range map[string]string{"overlap-1-2": "overlap", "loose": "loose", "flow-3-n4": "flow", "": ""} {
		d := doubt.Doubt{ID: id}
		if d.Kind() != want {
			t.Errorf("%q: kind %q", id, d.Kind())
		}
	}
	if c := (doubt.Doubt{ID: "kind-2"}).Choices(); !reflect.DeepEqual(c, []string{"accept", "kind", "omit"}) {
		t.Errorf("choices %v", c)
	}
	if c := (doubt.Doubt{ID: "x-1"}).Choices(); c != nil {
		t.Errorf("choices of no kind %v", c)
	}
}
