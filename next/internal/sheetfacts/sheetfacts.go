// Package sheetfacts is what an agent decides a sheet's areas from: the sheet under its column letters and row
// numbers, the file's facts in words, and two ways to check a fact (look at a range, find a text). Facts only:
// whether a block of cells is a table is not decided here.
package sheetfacts

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/marromugi/docslice/internal/canvas"
	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/pytext"
)

// A column's or a row's name is written only this far from the one before it.
const (
	ColGap = 30
	RowGap = 15
)

const (
	left, top       = 44, 22 // room for the row numbers and the column letters
	band            = 1500   // a taller sheet is also shown in pieces of about this height
	around          = 20     // px shown around a range that is looked at closely
	blocksListed    = 60
	outsideListed   = 80
	overListed      = 60
	cellsLookedAt   = 200
	textInFacts     = 14 // characters of a text that the facts show
	textLookedAt    = 40
	hitsListed      = 80
	nameFromEdge    = 8 // a name is not written this close to the picture's far edge
	chart, pictured = "グラフ", "画像"
	shape, line     = "図形", "線"
)

var (
	blue = canvas.Color{37, 99, 235}
	pale = canvas.Color{176, 200, 250}
	room = canvas.Color{239, 244, 255}
)

// Named returns the indexes that carry a name: the first, then each one at least gap after the last named one.
// One of no size never does.
func Named(edges []float64, gap float64) []int {
	var out []int
	last, any := 0.0, false
	for i := 0; i+1 < len(edges); i++ {
		if edges[i+1]-edges[i] <= 0 {
			continue
		}
		if !any || edges[i]-last >= gap {
			out, last, any = append(out, i), edges[i], true
		}
	}
	return out
}

// BandEnd returns the last index of the band that the named index i (or the band holding i) stands for.
func BandEnd(names []int, i, count int) int {
	for _, n := range names {
		if n > i {
			return n - 1
		}
	}
	return count - 1
}

var cellRange = regexp.MustCompile(`^([A-Z]+)([0-9]+)(?::([A-Z]+)([0-9]+))?$`)

// ErrRange says a range of cells was not written as one.
var ErrRange = errors.New("a range is written A3 or A3:N85")

// CellRange returns the cells "A3" or "A3:N85" names.
func CellRange(text string) (model.Span, error) {
	m := cellRange.FindStringSubmatch(strings.ToUpper(pytext.Strip(strings.ReplaceAll(text, "$", ""))))
	if m == nil {
		return model.Span{}, ErrRange
	}
	row := func(s string) (int, error) {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 { // the first implementation reads row 0 as a row (docslice#9)
			return 0, ErrRange
		}
		return n - 1, nil
	}
	r1, err := row(m[2])
	if err != nil {
		return model.Span{}, err
	}
	c1, r2, c2 := model.ColIndex(m[1]), r1, model.ColIndex(m[1])
	if m[3] != "" {
		if r2, err = row(m[4]); err != nil {
			return model.Span{}, err
		}
		c2 = model.ColIndex(m[3])
	}
	return model.Span{R1: min(r1, r2), C1: min(c1, c2), R2: max(r1, r2), C2: max(c1, c2)}, nil
}

// RangeName writes a block of cells as "A3" or "A3:N85".
func RangeName(s model.Span) string {
	name := model.ColName(s.C1) + strconv.Itoa(s.R1+1)
	if s.Single() {
		return name
	}
	return name + ":" + model.ColName(s.C2) + strconv.Itoa(s.R2+1)
}

// Picture is a picture to keep, and the name of its file.
type Picture struct {
	Name   string
	Canvas *canvas.Canvas
}

// sheetPicture is the sheet's picture with the edges of its named columns and rows drawn, ready to be cut and framed.
type sheetPicture struct {
	g          *canvas.Canvas
	cells      *model.Cells
	cols, rows []int
	dot        float64
}

func lined(pic *canvas.Canvas, cells *model.Cells) sheetPicture {
	w, h := cells.Xs[len(cells.Xs)-1], cells.Ys[len(cells.Ys)-1]
	p := sheetPicture{pic.Copy(), cells, Named(cells.Xs, ColGap), Named(cells.Ys, RowGap), 0}
	for _, i := range p.cols {
		p.g.Fill(model.Box{X: cells.Xs[i], Y: 0, W: 1, H: h}, pale)
	}
	for _, i := range p.rows {
		p.g.Fill(model.Box{X: 0, Y: cells.Ys[i], W: w, H: 1}, pale)
	}
	p.dot = math.Max(1.5, 2/p.g.Scale)
	return p
}

// framed cuts the part from (x0, y0) to (x1, y1) and writes the column letters above it and the row numbers at its left.
func (p sheetPicture) framed(x0, y0, x1, y1 float64) *canvas.Canvas {
	c := p.g.Crop(model.Box{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}).Margin(left, top, room)
	for _, i := range p.cols {
		if x := p.cells.Xs[i]; x0 <= x && x < x1-nameFromEdge {
			c.Text(left+x-x0+2, 5, model.ColName(i), blue, p.dot, nil)
		}
	}
	for _, i := range p.rows {
		if y := p.cells.Ys[i]; y0 <= y && y < y1-nameFromEdge {
			c.Text(2, top+y-y0+2, strconv.Itoa(i+1), blue, p.dot, nil)
		}
	}
	return c
}

// Pictures returns the sheet with its column letters above and row numbers at the left; a tall sheet also in pieces.
func Pictures(pic *canvas.Canvas, cells *model.Cells) []Picture {
	p := lined(pic, cells)
	w, h := cells.Xs[len(cells.Xs)-1], cells.Ys[len(cells.Ys)-1]
	out := []Picture{{"grid.png", p.framed(0, 0, w, h)}}
	cuts := []float64{0}
	for _, i := range p.rows { // pieces are cut at named rows
		if y := cells.Ys[i]; y-cuts[len(cuts)-1] >= band && h-y > band/3.0 {
			cuts = append(cuts, y)
		}
	}
	cuts = append(cuts, h)
	if len(cuts) > 2 {
		for k := 0; k+1 < len(cuts); k++ {
			out = append(out, Picture{fmt.Sprintf("grid_%d.png", k+1), p.framed(0, cuts[k], w, cuts[k+1])})
		}
	}
	return out
}

// Piece returns the picture of one range of cells, with the names of the columns and rows around it.
func Piece(pic *canvas.Canvas, cells *model.Cells, s model.Span) (*canvas.Canvas, error) {
	p := lined(pic, cells)
	if len(p.cols) == 0 || len(p.rows) == 0 {
		return nil, errors.New("the sheet has no column or row to show")
	}
	// the named column or row at or before the range's first, so its name is in the picture
	before := func(named []int, first int) (int, error) {
		first, at, found := min(first, named[len(named)-1]), 0, false
		for _, n := range named {
			if n <= first {
				at, found = n, true
			}
		}
		if !found {
			return 0, errors.New("the range begins before the sheet's first column or row")
		}
		return at, nil
	}
	col, err := before(p.cols, s.C1)
	if err != nil {
		return nil, err
	}
	row, err := before(p.rows, s.R1)
	if err != nil {
		return nil, err
	}
	w, h := cells.Xs[len(cells.Xs)-1], cells.Ys[len(cells.Ys)-1]
	x0, x1 := cells.Xs[col], cells.Xs[min(s.C2+1, len(cells.Xs)-1)]
	y0, y1 := cells.Ys[row], cells.Ys[min(s.R2+1, len(cells.Ys)-1)]
	return p.framed(math.Max(0, x0-around), math.Max(0, y0-around), math.Min(w, x1+around), math.Min(h, y1+around)), nil
}

// thing is something lying over the cells: what it is, the cells it covers, and its text.
type thing struct {
	what string
	span model.Span
	text string
}

func over(page *model.Page) []thing {
	cells := page.Cells
	at := func(v float64, edges []float64) int { // the cell an edge-to-edge position falls in
		i := sort.Search(len(edges), func(i int) bool { return edges[i] > v }) - 1
		return max(0, min(len(edges)-2, i))
	}
	span := func(b model.Box) model.Span {
		return model.Span{R1: at(b.Y+1, cells.Ys), C1: at(b.X+1, cells.Xs), R2: at(b.Y+b.H-1, cells.Ys), C2: at(b.X+b.W-1, cells.Xs)}
	}
	var out []thing
	for _, s := range page.Shapes {
		what := shape
		if s.Geometry == "chart" {
			what = chart
		} else if s.Kind == model.KindPicture {
			what = pictured
		}
		if s.Shows != "" {
			what += "（" + model.Linked + ": " + s.Shows + " を映した絵。この番地はそのシートのもの）"
		}
		out = append(out, thing{what, span(s.Box), s.Text})
	}
	for _, ln := range page.Lines {
		out = append(out, thing{line, span(ln.Box), ""})
	}
	return out
}

func quoted(text string, n int) string {
	if pytext.Strip(text) == "" {
		return ""
	}
	return " 「" + pytext.Flat(text, n) + "」"
}

func lessCell(a, b model.Cell) bool { return a.Row < b.Row || a.Row == b.Row && a.Col < b.Col }

// block is ruled cells that touch: the cells it spans, how many cells it is, and how many of them have text.
type block struct {
	span         model.Span
	cells, texts int
}

func blocks(s *model.Cells) (found []block, ruled map[model.Cell]bool) {
	ruled = map[model.Cell]bool{}
	consider := func(k model.Cell) {
		if a := s.Extent(k).First(); s.Boxed(a) {
			ruled[a] = true
		}
	}
	for _, k := range s.Text.Keys() {
		consider(k)
	}
	for _, k := range s.Border.Keys() {
		consider(k)
	}
	for _, k := range s.InMerges() {
		consider(k)
	}
	owner := map[model.Cell]model.Cell{}
	var firsts []model.Cell
	for a := range ruled {
		firsts = append(firsts, a)
		e := s.Extent(a)
		for r := e.R1; r <= e.R2; r++ {
			for c := e.C1; c <= e.C2; c++ {
				owner[model.Cell{Row: r, Col: c}] = a
			}
		}
	}
	sort.Slice(firsts, func(i, j int) bool { return lessCell(firsts[i], firsts[j]) })
	seen := map[model.Cell]bool{}
	for _, a := range firsts {
		if seen[a] {
			continue
		}
		seen[a] = true
		todo, b := []model.Cell{a}, block{span: s.Extent(a)}
		for len(todo) > 0 {
			cur := todo[len(todo)-1]
			todo = todo[:len(todo)-1]
			e := s.Extent(cur)
			b.cells++
			if s.Text.Has(cur) {
				b.texts++
			}
			b.span = model.Span{R1: min(b.span.R1, e.R1), C1: min(b.span.C1, e.C1), R2: max(b.span.R2, e.R2), C2: max(b.span.C2, e.C2)}
			next := func(k model.Cell) {
				if n, ok := owner[k]; ok && !seen[n] {
					seen[n] = true
					todo = append(todo, n)
				}
			}
			for r := e.R1; r <= e.R2; r++ {
				next(model.Cell{Row: r, Col: e.C1 - 1})
				next(model.Cell{Row: r, Col: e.C2 + 1})
			}
			for c := e.C1; c <= e.C2; c++ {
				next(model.Cell{Row: e.R1 - 1, Col: c})
				next(model.Cell{Row: e.R2 + 1, Col: c})
			}
		}
		found = append(found, b)
	}
	sort.Slice(found, func(i, j int) bool {
		a, b := found[i], found[j]
		ka, kb := [6]int{a.span.R1, a.span.C1, a.span.R2, a.span.C2, a.cells, a.texts}, [6]int{b.span.R1, b.span.C1, b.span.R2, b.span.C2, b.cells, b.texts}
		for i := range ka {
			if ka[i] != kb[i] {
				return ka[i] < kb[i]
			}
		}
		return false
	})
	return found, ruled
}

// Facts writes the sheet in words: blocks of ruled cells, text outside them, things lying over the cells.
func Facts(page *model.Page) string {
	s := page.Cells
	found, ruled := blocks(s)
	md := []string{fmt.Sprintf("# シート %d「%s」の中身（ファイルから読んだ事実）", page.Number, page.Name), "",
		"セルがあるのは " + RangeName(model.Span{R2: len(s.Ys) - 2, C2: len(s.Xs) - 2}) + " まで。", "", "## 罫線で四方を囲まれたセルのかたまり", ""}
	listed := 0
	for _, b := range found {
		if b.cells >= 2 && listed < blocksListed {
			md = append(md, fmt.Sprintf("- %s（セル %d 個、うち文字あり %d 個）", RangeName(b.span), b.cells, b.texts))
			listed++
		}
	}
	if listed == 0 {
		md = append(md, "- なし")
	}
	var outside []model.Cell
	for _, k := range s.Text.Keys() {
		if !ruled[k] {
			outside = append(outside, k)
		}
	}
	sort.Slice(outside, func(i, j int) bool { return lessCell(outside[i], outside[j]) })
	md = append(md, "", fmt.Sprintf("## かたまりの外にある、文字のあるセル（%d 個）", len(outside)), "")
	for _, k := range outside[:min(outsideListed, len(outside))] {
		text, _ := s.Text.Get(k)
		md = append(md, "- "+RangeName(s.Extent(k))+" 「"+pytext.Flat(text, textInFacts)+"」")
	}
	if len(outside) > outsideListed {
		md = append(md, fmt.Sprintf("- ほか %d 個", len(outside)-outsideListed))
	}
	if len(outside) == 0 {
		md = append(md, "- なし")
	}
	things := over(page)
	md = append(md, "", "## セルの上に置かれたもの（セルの並びには入っていない）", "")
	listed, lines := 0, 0
	for _, t := range things {
		if t.what == line {
			lines++
		} else if listed < overListed {
			md = append(md, "- "+t.what+" "+RangeName(t.span)+quoted(t.text, textInFacts))
			listed++
		}
	}
	if lines > 0 {
		md = append(md, fmt.Sprintf("- 線 %d 本", lines))
	} else if len(things) == 0 {
		md = append(md, "- なし")
	}
	return strings.Join(md, "\n") + "\n"
}

// Look writes what the file holds in a range of cells: each cell with text or a border (its merge, the ruled
// sides, its text), and the things over them.
func Look(page *model.Page, where string) (string, error) {
	s := page.Cells
	rng, err := CellRange(where)
	if err != nil {
		return "", err
	}
	out := []string{"# " + where + " の中身"}
	seen := map[model.Span]bool{}
	// run: empty cells side by side with the same ruled sides, written as one line
	var run struct {
		on               bool
		row, first, last int
		sides            string
	}
	for r := rng.R1; r <= min(rng.R2, len(s.Ys)-2); r++ {
		for c := rng.C1; c <= min(rng.C2, len(s.Xs)-2); c++ {
			e := s.Extent(model.Cell{Row: r, Col: c})
			if seen[e] {
				continue
			}
			seen[e] = true
			sides := ""
			all := func(side string, cells func(k int) model.Cell, from, to int) bool {
				for k := from; k <= to; k++ {
					if !s.Ruled(cells(k), side) {
						return false
					}
				}
				return true
			}
			if all("top", func(k int) model.Cell { return model.Cell{Row: e.R1, Col: k} }, e.C1, e.C2) {
				sides += "上"
			}
			if all("bottom", func(k int) model.Cell { return model.Cell{Row: e.R2, Col: k} }, e.C1, e.C2) {
				sides += "下"
			}
			if all("left", func(k int) model.Cell { return model.Cell{Row: k, Col: e.C1} }, e.R1, e.R2) {
				sides += "左"
			}
			if all("right", func(k int) model.Cell { return model.Cell{Row: k, Col: e.C2} }, e.R1, e.R2) {
				sides += "右"
			}
			text, _ := s.Text.Get(e.First())
			v := pytext.Flat(text, textLookedAt)
			lone := v == "" && sides != "" && e.Single()
			if lone && run.on && run.row == r && run.last == c-1 && run.sides == sides {
				run.last = c
				out[len(out)-1] = fmt.Sprintf("- %s%d:%s%d 罫線[%s] 空のセル %d 個", model.ColName(run.first), r+1, model.ColName(c), r+1, sides, c-run.first+1)
				continue
			}
			run.on, run.row, run.first, run.last, run.sides = lone, r, c, c, sides
			if v == "" && sides == "" {
				continue
			}
			l := "- " + RangeName(e)
			if !e.Single() {
				l += "（結合）"
			}
			if sides == "" {
				l += " 罫線[なし]"
			} else {
				l += " 罫線[" + sides + "]"
			}
			if v != "" {
				l += " 「" + v + "」"
			} else {
				l += " 空"
			}
			out = append(out, l)
		}
	}
	if len(out) > cellsLookedAt+1 {
		out = append(out[:cellsLookedAt+1:cellsLookedAt+1], fmt.Sprintf("- ほか %d 個（範囲を狭めて見る）", len(out)-cellsLookedAt-1))
	}
	if len(out) == 1 {
		out = append(out, "- 文字も罫線もない")
	}
	out = append(out, "", "## この範囲に重なる、セルの上に置かれたもの")
	listed := 0
	for _, t := range over(page) {
		if t.span.R1 <= rng.R2 && t.span.R2 >= rng.R1 && t.span.C1 <= rng.C2 && t.span.C2 >= rng.C1 && listed < overListed {
			out = append(out, "- "+t.what+" "+RangeName(t.span)+quoted(t.text, textLookedAt))
			listed++
		}
	}
	if listed == 0 {
		out = append(out, "- なし")
	}
	return strings.Join(out, "\n") + "\n", nil
}

// Find writes where a text is: the cells and the things over the cells that hold it.
func Find(page *model.Page, word string) string {
	s := page.Cells
	word = pytext.Bare(pytext.Unmarked(word))
	keys := append([]model.Cell(nil), s.Text.Keys()...)
	sort.Slice(keys, func(i, j int) bool { return lessCell(keys[i], keys[j]) })
	var hits []string
	for _, k := range keys {
		if v, _ := s.Text.Get(k); strings.Contains(pytext.Bare(pytext.Unmarked(v)), word) {
			hits = append(hits, "- セル "+RangeName(s.Extent(k))+" 「"+pytext.Flat(v, textLookedAt)+"」")
		}
	}
	for _, t := range over(page) {
		if pytext.Strip(t.text) != "" && strings.Contains(pytext.Bare(pytext.Unmarked(t.text)), word) {
			hits = append(hits, "- "+t.what+" "+RangeName(t.span)+" 「"+pytext.Flat(t.text, textLookedAt)+"」")
		}
	}
	if len(hits) == 0 {
		hits = []string{"- 見つからない"}
	}
	return strings.Join(hits[:min(hitsListed, len(hits))], "\n") + "\n"
}
