package steps

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/marromugi/docslice/internal/canvas"
	"github.com/marromugi/docslice/internal/draw"
	"github.com/marromugi/docslice/internal/marks"
	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/pyjson"
	"github.com/marromugi/docslice/internal/pynum"
	"github.com/marromugi/docslice/internal/pytext"
	"github.com/marromugi/docslice/internal/read"
	"github.com/marromugi/docslice/internal/sheetfacts"
	"github.com/marromugi/docslice/internal/slidefacts"
	"github.com/marromugi/docslice/internal/work"
)

// A box a person drew over a page's areas says how the page should be cut. It is a hint for the agent to check,
// never an area by itself.

// What a box can be to another box or area.
const (
	relOn    = "on"    // a note on it
	relRefer = "refer" // written apart, referred to from it
)

// builtArea is an area as a page's doubts.json keeps it.
type builtArea struct {
	n        int
	kind     string
	box      *model.Box
	doubtful bool
}

// Box is a box a person drew, with what it covers.
type Box struct {
	Letter  string
	Kind    string
	Said    string
	Box     model.Box
	Range   string // the range areas.json would name it by
	Parts   []int  // of a slide: the numbered parts whose centre is in it
	Over    []int  // the areas built now that it overlaps
	As      string // what it is to another box or area; "" when it says nothing of another
	ToBox   string // the other box's letter
	ToArea  int    // or the area's number
	ToRange *string
}

// Drawn is what a person drew over a page and wrote of it.
type Drawn struct {
	Page    int
	Said    string
	Ordered bool // the page is to be read in the order of its boxes
	Boxes   []Box
	Picture string
}

// covered returns the range areas.json would name a box by, and for a slide the numbered parts whose centre is in it.
func covered(page *model.Page, box model.Box, cols int) (string, []int) {
	if c := page.Cells; c != nil {
		at := func(v float64, edges []float64) int {
			return max(0, min(len(edges)-2, sort.Search(len(edges), func(i int) bool { return edges[i] > v })-1))
		}
		return sheetfacts.RangeName(model.Span{R1: at(box.Y, c.Ys), C1: at(box.X, c.Xs), R2: at(box.Y+box.H-0.01, c.Ys), C2: at(box.X+box.W-0.01, c.Xs)}), nil
	}
	cell := page.Width / float64(cols)
	lastRow := int(pynum.CeilDiv(page.Height, cell)) - 1
	square := func(x, y float64) string {
		return fmt.Sprintf("%s%d", slidefacts.ColName(min(cols-1, int(pynum.FloorDiv(max(0, x), cell)))), min(lastRow, int(pynum.FloorDiv(max(0, y), cell)))+1)
	}
	from, to := square(box.X, box.Y), square(box.X+box.W-0.01, box.Y+box.H-0.01)
	if from != to {
		from += ":" + to
	}
	var named []int
	for _, p := range model.Parts(page) {
		if c := p.Box.Centre(); box.X <= c.X && c.X <= box.X+box.W && box.Y <= c.Y && c.Y <= box.Y+box.H {
			named = append(named, p.N)
		}
	}
	return from, named
}

func overlapped(box model.Box, areas []builtArea) []int {
	var over []int
	for _, a := range areas {
		if b := a.box; b != nil && b.X < box.X+box.W && box.X < b.X+b.W && b.Y < box.Y+box.H && box.Y < b.Y+b.H {
			over = append(over, a.n)
		}
	}
	return over
}

// notFound says a file is not there, in the words the first implementation's refusals use.
func notFound(path string) error {
	return refuse("[Errno 2] No such file or directory: %s", pytext.Repr(path))
}

func readFile(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, notFound(path)
	}
	return data, err
}

func floatOf(v any) (float64, bool) { return number(v) }

// keepBoxes keeps what a person drew over a page in WORK/area_feedback.json, with the range each box would be named
// by, and draws it on WORK/pN/drawn.png: the agent checks the areas against it.
func keepBoxes(file string, folder work.Folder, drawer string, page int, drawn []any, said string, ordered bool) (*Drawn, error) {
	out := folder.Page(page)
	hint, err := readFile(filepath.Join(out, work.AreasFile))
	if err != nil {
		return nil, err
	}
	cols := 12
	if parsed, err := pyjson.Parse(hint); err == nil {
		obj, _ := parsed.(pyjson.Object)
		if v, ok := number(obj.Lookup("cols")); ok && v != 0 {
			cols = int(v)
		}
	}
	if _, err := os.Stat(filepath.Join(out, work.ReportFile)); err != nil {
		return nil, notFound(filepath.Join(out, work.ReportFile))
	}
	rep, err := report(out)
	if err != nil {
		return nil, err
	}
	built, ok := rep.Get("areas")
	if !ok {
		return nil, refuse("'areas'")
	}
	open := doubtful(rep)
	var areas []builtArea
	list, _ := built.([]any)
	for _, v := range list {
		a, _ := v.(pyjson.Object)
		n, _ := a.Int("n")
		one := builtArea{n: n, kind: a.Text("kind"), doubtful: open[n]}
		if b := a.List("box"); len(b) == 4 {
			var f [4]float64
			for i := range f {
				f[i], _ = number(b[i])
			}
			one.box = &model.Box{X: f[0], Y: f[1], W: f[2], H: f[3]}
		}
		areas = append(areas, one)
	}
	if len(drawn) == 0 && said == "" {
		return nil, refuse("nothing was drawn or written")
	}
	r, err := read.Open(file)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	pg, err := r.Page(page)
	if err != nil {
		return nil, err
	}
	d, err := draw.New(drawer, file)
	if err != nil {
		return nil, err
	}
	pic, err := d.Picture(file, page)
	if err != nil {
		return nil, err
	}
	w, h := pic.Size() // the size areas.png was drawn at, in page units
	one := &Drawn{Page: page, Said: said, Ordered: ordered, Picture: fmt.Sprintf("p%d/drawn.png", page)}
	for i, v := range drawn {
		b, _ := v.(pyjson.Object)
		at := b.List("at")
		if _, has := b.Get("at"); !has {
			return nil, refuse("'at'")
		}
		var f [4]float64
		for k := range f {
			if k >= len(at) {
				return nil, refuse("not enough values to unpack (expected 4, got %d)", len(at))
			}
			var isNumber bool
			if f[k], isNumber = floatOf(at[k]); !isNumber {
				return nil, refuse("a box's place is four numbers")
			}
		}
		if len(at) > 4 {
			return nil, refuse("too many values to unpack (expected 4)")
		}
		box := model.Box{X: round1(f[0] * w), Y: round1(f[1] * h), W: round1(f[2] * w), H: round1(f[3] * h)}
		kind := b.Text("kind")
		if _, known := marks.Colors[kind]; !known {
			kind = marks.Unsure
		}
		words, isText := b.Lookup("said").(string)
		if _, has := b.Get("said"); has && !isText {
			words = shown(b.Lookup("said"))
		}
		k := Box{Letter: slidefacts.ColName(i), Kind: kind, Said: pytext.Strip(words), Box: box, Over: overlapped(box, areas)}
		k.Range, k.Parts = covered(pg, box, cols)
		one.Boxes = append(one.Boxes, k)
	}
	for i, v := range drawn {
		b, _ := v.(pyjson.Object)
		if err := relate(pg, cols, areas, one.Boxes, i, b.Lookup("as"), b.Lookup("to")); err != nil {
			return nil, err
		}
	}
	if err := drawnOver(pic, areas, one.Boxes).Save(filepath.Join(out, "drawn.png")); err != nil {
		return nil, err
	}
	path := filepath.Join(string(folder), "area_feedback.json")
	kept, err := keptWithout(path, func(k pyjson.Object) bool { n, _ := k.Int("page"); return n == page })
	if err != nil {
		return nil, err
	}
	kept = append(kept, one.written())
	sort.SliceStable(kept, func(i, j int) bool {
		a, _ := kept[i].(pyjson.Object).Int("page")
		b, _ := kept[j].(pyjson.Object).Int("page")
		return a < b
	})
	return one, work.WriteJSON(path, kept)
}

// keptWithout reads a list a file keeps, without the entries that are to be written anew.
func keptWithout(path string, anew func(pyjson.Object) bool) ([]any, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	parsed, err := pyjson.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	var kept []any
	list, _ := parsed.([]any)
	for _, v := range list {
		if k, ok := v.(pyjson.Object); ok && !anew(k) {
			kept = append(kept, k)
		}
	}
	return kept, nil
}

func shown(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case nil:
		return "None"
	}
	return pyjson.Dump(v)
}

// relate reads what box i says it is to another box or area.
func relate(page *model.Page, cols int, areas []builtArea, boxes []Box, i int, rel, to any) error {
	b := &boxes[i]
	as, _ := rel.(string)
	if (rel == nil || rel == "" || rel == false || rel == 0) && to == nil {
		return nil
	}
	if as != relOn && as != relRefer {
		return refuse("box %s: as is %s, not one of %s, %s", b.Letter, shownValue(rel), relOn, relRefer)
	}
	if letter, ok := to.(string); ok {
		for k := range boxes {
			if boxes[k].Letter == letter && k != i {
				rng := boxes[k].Range
				b.As, b.ToBox, b.ToRange = as, letter, &rng
				return nil
			}
		}
		return refuse("box %s: no other box %s on this page", b.Letter, shownValue(to))
	}
	n, isInt := to.(int)
	for _, a := range areas {
		if isInt && a.n == n {
			b.As, b.ToArea = as, n
			if a.box != nil {
				rng, _ := covered(page, *a.box, cols)
				b.ToRange = &rng
			}
			return nil
		}
	}
	return refuse("box %s: no area %s on this page", b.Letter, shownValue(to))
}

// drawnOver draws the page with the areas built now and the person's boxes over them, and an arrow from each box
// that says what it is to another box or area.
func drawnOver(pic *canvas.Canvas, areas []builtArea, boxes []Box) *canvas.Canvas {
	c := pic.Copy()
	for _, a := range areas {
		if a.box != nil {
			marks.Area(c, model.Box{X: a.box.X - 3, Y: a.box.Y - 3, W: a.box.W + 6, H: a.box.H + 6}, a.n, a.kind, a.doubtful)
		}
	}
	for _, b := range boxes {
		marks.Person(c, b.Box, b.Letter, b.Kind)
	}
	for _, b := range boxes {
		if b.As == "" {
			continue
		}
		var there *model.Box
		for k := range boxes {
			if b.ToBox != "" && boxes[k].Letter == b.ToBox {
				there = &boxes[k].Box
				break
			}
		}
		for _, a := range areas {
			if b.ToBox == "" && a.n == b.ToArea {
				there = a.box
				break
			}
		}
		if there != nil {
			marks.Link(c, b.Box.Centre(), there.Centre(), b.Kind, b.As == relRefer)
		}
	}
	return c
}

func ints(ns []int) []int {
	if ns == nil {
		return []int{}
	}
	return ns
}

// written is what area_feedback.json keeps of a page.
func (d *Drawn) written() pyjson.Object {
	boxes := []any{}
	for _, b := range d.Boxes {
		one := pyjson.Object{{Key: "letter", Value: b.Letter}, {Key: "kind", Value: b.Kind}, {Key: "said", Value: b.Said},
			{Key: "box", Value: []any{b.Box.X, b.Box.Y, b.Box.W, b.Box.H}}, {Key: "range", Value: b.Range}, {Key: "parts", Value: ints(b.Parts)}, {Key: "over", Value: ints(b.Over)}}
		if b.As != "" {
			var to, rng any = b.ToArea, nil
			if b.ToBox != "" {
				to = b.ToBox
			}
			if b.ToRange != nil {
				rng = *b.ToRange
			}
			one = append(one, pyjson.Member{Key: "as", Value: b.As}, pyjson.Member{Key: "to", Value: to}, pyjson.Member{Key: "to_range", Value: rng})
		}
		boxes = append(boxes, one)
	}
	return pyjson.Object{{Key: "page", Value: d.Page}, {Key: "said", Value: d.Said}, {Key: "ordered", Value: d.Ordered}, {Key: "boxes", Value: boxes}, {Key: "picture", Value: d.Picture}}
}
