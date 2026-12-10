package sheetplace

import (
	"fmt"
	"html"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/marromugi/docslice/internal/doubt"
	"github.com/marromugi/docslice/internal/kinds"
	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/pyjson"
	"github.com/marromugi/docslice/internal/pytext"
	"github.com/marromugi/docslice/internal/sheetfacts"
)

func lessCell(a, b model.Cell) bool { return a.Row < b.Row || a.Row == b.Row && a.Col < b.Col }

func sortedCells(keys []model.Cell) []model.Cell {
	out := append([]model.Cell(nil), keys...)
	sort.Slice(out, func(i, j int) bool { return lessCell(out[i], out[j]) })
	return out
}

func size(a *Area) int { return (a.Range.R2 - a.Range.R1 + 1) * (a.Range.C2 - a.Range.C1 + 1) }

// shared counts the cells an area and a block of cells have in common.
func shared(a *Area, e model.Span) int {
	return max(0, min(a.Range.R2, e.R2)-max(a.Range.R1, e.R1)+1) * max(0, min(a.Range.C2, e.C2)-max(a.Range.C1, e.C1)+1)
}

func meet(p, q model.Span) bool { return p.R1 <= q.R2 && q.R1 <= p.R2 && p.C1 <= q.C2 && q.C1 <= p.C2 }

func enclose(a, b model.Span) model.Span {
	return model.Span{R1: min(a.R1, b.R1), C1: min(a.C1, b.C1), R2: max(a.R2, b.R2), C2: max(a.C2, b.C2)}
}

// said reports whether a part is a shape with text: a note over the cells.
func said(p Part) bool { return p.isShape() && pytext.Strip(p.Shape.Text) != "" }

var answerToKind = regexp.MustCompile(`^kind-[0-9]+$`)

// placing is a sheet's placement while it is made.
type placing struct {
	page         *model.Page
	s            *model.Cells
	nc, nr       int // columns and rows of the sheet
	areas        []*Area
	byN          map[int]*Area
	doubts       []doubt.Doubt
	applied      map[string]bool
	refused      map[string]string
	text         map[model.Cell]string // what each cell shows: a merged cell shows its top left cell's text only
	hidden       int                   // texts under a merged cell
	looseCells   []model.Cell
	looseParts   []Part
	looseOmitted bool
}

// Place puts a sheet's cells and parts in the areas of its areas.json, and writes the sheet. chartsNotDrawn is how
// many of the sheet's charts its picture lacks; forms says what the areas of a kind are written as.
func Place(page *model.Page, hint Hint, answers doubt.Answers, chartsNotDrawn int, forms map[string][]string) *Placement {
	s := page.Cells
	p := &placing{page: page, s: s, nc: len(s.Xs) - 1, nr: len(s.Ys) - 1, byN: map[int]*Area{}, applied: map[string]bool{}, refused: map[string]string{}}
	p.areasSaid(hint)
	p.answerKinds(answers)
	p.fitEnds()
	p.putCells()
	p.putParts()
	p.takeLoose(answers)
	p.picture(forms)
	notes := p.notes()
	byPlace := append([]*model.Shape(nil), notes...)
	sort.SliceStable(byPlace, func(i, j int) bool {
		a, b := byPlace[i].Box, byPlace[j].Box
		return a.Y < b.Y || a.Y == b.Y && a.X < b.X
	})
	number := p.footnotes(notes, byPlace)
	for _, a := range p.areas {
		for _, k := range a.Cells.Keys() {
			a.Cells.Set(k, p.text[k])
		}
	}
	var loose model.ByCell[string]
	for _, k := range p.looseCells {
		loose.Set(k, p.text[k])
	}

	out := &Placement{Areas: p.areas, Refusals: p.refused}
	var texts []string
	for _, b := range p.blocks(&loose, byPlace, number, answers, chartsNotDrawn, forms) {
		if joined := strings.Join(b.md, "\n"); pytext.Strip(joined) != "" {
			out.Blocks = append(out.Blocks, Block{b.key, strings.Trim(joined, "\n")})
			texts = append(texts, strings.Trim(joined, "\n"))
		}
	}
	out.Markdown = pytext.Strip("x" + strings.Join(texts, "\n\n"))[1:] + "\n"
	out.Text = p.tally(&loose, out.Markdown)
	var settled map[string]bool
	out.Doubts, out.Settled, settled = doubt.Settle(p.doubts, answers, p.applied)
	for _, k := range answers.Keys {
		if !p.applied[k] && !settled[k] {
			out.AnswersNotApplied = append(out.AnswersNotApplied, k)
		}
	}
	return out
}

// areasSaid makes the areas areas.json names, and a doubt for each range it writes wrongly.
func (p *placing) areasSaid(hint Hint) {
	s, nc, nr := p.s, p.nc, p.nr
	cols, rows := sheetfacts.Named(s.Xs, sheetfacts.ColGap), sheetfacts.Named(s.Ys, sheetfacts.RowGap)
	for k, a := range hint.Areas {
		given, written := "None", ""
		if a.Range != nil {
			given, written = *a.Range, *a.Range
		}
		rng, err := sheetfacts.CellRange(written)
		if err != nil {
			p.doubts = append(p.doubts, doubt.Doubt{ID: fmt.Sprintf("range-%d", k+1), What: "範囲の書き方が違う（A3:N85 の形で書く）", More: pyjson.Object{{Key: "given", Value: given}}})
			continue
		}
		if rng.R1 >= nr || rng.C1 >= nc { // it would hold nothing: the sheet has no such rows or columns
			p.doubts = append(p.doubts, doubt.Doubt{ID: fmt.Sprintf("range-%d", k+1), What: "範囲がシートの外にある（このシートにその行や列はない）",
				More: pyjson.Object{{Key: "given", Value: given}, {Key: "sheet", Value: sheetfacts.RangeName(model.Span{R2: nr - 1, C2: nc - 1})}}})
			continue
		}
		c2, r2 := min(sheetfacts.BandEnd(cols, rng.C2, nc), nc-1), min(sheetfacts.BandEnd(rows, rng.R2, nr), nr-1)
		area := &Area{N: k + 1, Kind: a.Kind, Label: a.Label, Said: rng, Range: model.Span{R1: min(rng.R1, r2), C1: min(rng.C1, c2), R2: r2, C2: c2}, Omitted: a.Omit, SaidAs: a.As}
		p.areas, p.byN[area.N] = append(p.areas, area), area
	}
}

// answerKinds sets the kinds the answers give, and leaves out the areas they say to.
func (p *placing) answerKinds(answers doubt.Answers) {
	for _, key := range answers.Keys {
		if !answerToKind.MatchString(key) {
			continue
		}
		n, _ := strconv.Atoi(key[5:])
		a := p.byN[n]
		if a == nil {
			continue
		}
		switch v, _ := answers.Get(key); {
		case v.Choice == kinds.SetKind && v.Kind != "":
			a.Kind, p.applied[key] = v.Kind, true
		case v.Choice == kinds.Omit:
			a.Omitted, p.applied[key] = true, true
		}
	}
}

// fitEnds widens an end to the end of its band only where no other area was said to be.
func (p *placing) fitEnds() {
	for _, a := range p.areas {
		r := a.Range
		taken := func(q model.Span) bool {
			for _, o := range p.areas {
				if o != a && meet(q, o.Said) {
					return true
				}
			}
			return false
		}
		if r.C2 > a.Said.C2 && taken(model.Span{R1: r.R1, C1: a.Said.C2 + 1, R2: a.Said.R2, C2: r.C2}) {
			r.C2 = a.Said.C2
		}
		if r.R2 > a.Said.R2 && taken(model.Span{R1: a.Said.R2 + 1, C1: r.C1, R2: r.R2, C2: r.C2}) {
			r.R2 = a.Said.R2
		}
		a.Range, a.Box = r, p.s.Box(r)
	}
}

// putCells puts each cell with text where most of it lies; an area reaches to the ends of the merged cells it got.
func (p *placing) putCells() {
	s := p.s
	p.text = map[model.Cell]string{}
	for _, k := range s.Text.Keys() {
		if s.Extent(k).First() == k {
			p.text[k], _ = s.Text.Get(k)
		} else {
			p.hidden++
		}
	}
	var shown []model.Cell
	for k := range p.text {
		shown = append(shown, k)
	}
	grown := map[int]model.Span{}
	for _, k := range sortedCells(shown) {
		e := s.Extent(k)
		var a *Area
		for _, o := range p.areas {
			if n := shared(o, e); n > 0 && (a == nil || n > shared(a, e) || n == shared(a, e) && size(o) < size(a)) {
				a = o
			}
		}
		if a == nil {
			p.looseCells = append(p.looseCells, k)
			continue
		}
		a.Cells.Set(k, p.text[k])
		if shared(a, e) < (e.R2-e.R1+1)*(e.C2-e.C1+1) {
			g, ok := grown[a.N]
			if !ok {
				g = a.Range
			}
			grown[a.N] = enclose(g, e)
		}
	}
	for _, a := range p.areas {
		if g, ok := grown[a.N]; ok {
			a.Range, a.Box = g, s.Box(g)
		}
	}
}

// putParts puts each shape and line in the smallest area that holds its centre.
func (p *placing) putParts() {
	var all []Part
	for i := range p.page.Shapes {
		all = append(all, Part{Shape: &p.page.Shapes[i]})
	}
	for i := range p.page.Lines {
		all = append(all, Part{Line: &p.page.Lines[i]})
	}
	for _, q := range all {
		var a *Area
		for _, o := range p.areas {
			if o.Box.Holds(q.Box().Centre()) && (a == nil || size(o) < size(a)) {
				a = o
			}
		}
		if a == nil {
			p.looseParts = append(p.looseParts, q)
		} else {
			a.Parts = append(a.Parts, q)
		}
	}
}

// takeLoose puts what lies in no area where the answer "loose" says, or leaves it out.
func (p *placing) takeLoose(answers doubt.Answers) {
	v, _ := answers.Get("loose")
	if len(p.looseCells) == 0 && len(p.looseParts) == 0 {
		return
	}
	if a := p.byN[v.Area]; v.Choice == kinds.Into && a != nil {
		for _, k := range p.looseCells {
			a.Cells.Set(k, p.text[k])
			a.Range = enclose(a.Range, p.s.Extent(k))
		}
		a.Parts, a.Box = append(a.Parts, p.looseParts...), p.s.Box(a.Range)
		p.looseCells, p.looseParts, p.applied["loose"] = nil, nil, true
	} else if v.Choice == kinds.Omit {
		p.looseOmitted, p.applied["loose"] = true, true
	}
}

// picture says which areas are shown as a picture: a picture's kind, or one a picture lies in. A title is its text.
func (p *placing) picture(forms map[string][]string) {
	for _, a := range p.areas {
		picture := false
		for _, q := range a.Parts {
			picture = picture || q.isPicture()
		}
		a.Pictured = kinds.IsPicture(a.Kind) || a.Kind != kinds.Title && picture
		for _, part := range forms[a.Kind] {
			if part == kinds.Picture && !a.Pictured { // said for the kind: the picture is added beside the cells
				a.Pictured, a.ShownToo = true, true
			}
		}
	}
}

// notes returns the shapes with text that are written apart from the cells. One that lies in an area shown as a
// picture stays in the picture; one in no area needs no area of its own.
func (p *placing) notes() []*model.Shape {
	var notes []*model.Shape
	for _, a := range p.areas {
		if a.Pictured && !a.ShownToo || a.Omitted {
			continue
		}
		for _, q := range append([]Part(nil), a.Parts...) {
			if !said(q) {
				continue
			}
			var host *Area
			for _, o := range p.areas {
				if o.Cells.Len() > 0 && o.Box.Holds(q.Box().Centre()) && (host == nil || size(o) < size(host)) {
					host = o
				}
			}
			if host != nil && host.Pictured && !host.ShownToo && host != a { // it shows in that area's picture
				for i, r := range a.Parts {
					if r == q {
						a.Parts = append(a.Parts[:i:i], a.Parts[i+1:]...)
						break
					}
				}
				host.Parts = append(host.Parts, q)
			} else {
				notes = append(notes, q.Shape)
			}
		}
	}
	var left []Part
	for _, q := range p.looseParts {
		if said(q) {
			notes = append(notes, q.Shape)
		} else {
			left = append(left, q)
		}
	}
	p.looseParts = left
	return notes
}

// cellAt returns the cell with text under a point: where that cell is empty, the cell to its left whose text runs
// over it.
func (p *placing) cellAt(pt model.Point) (model.Cell, bool) {
	s := p.s
	c := sort.Search(len(s.Xs), func(i int) bool { return s.Xs[i] > pt.X }) - 1
	r := sort.Search(len(s.Ys), func(i int) bool { return s.Ys[i] > pt.Y }) - 1
	if !(0 <= r && r < p.nr && 0 <= c && c < p.nc) {
		return model.Cell{}, false
	}
	k := s.Extent(model.Cell{Row: r, Col: c}).First()
	for {
		if _, ok := p.text[k]; ok {
			return k, true
		}
		if _, merged := s.Anchor(model.Cell{Row: k.Row, Col: k.Col - 1}); k.Col == 0 || merged {
			return model.Cell{}, false
		}
		k.Col--
	}
}

// footnotes marks each cell a line from a note runs to, the cell under the line's free end, with the note's
// footnote, and returns the notes' footnote numbers, given in the order of byPlace.
func (p *placing) footnotes(notes, byPlace []*model.Shape) map[*model.Shape]string {
	points := map[*model.Shape][]model.Cell{}
	var pointing []*model.Shape
	for i := range p.page.Lines {
		ln := &p.page.Lines[i]
		var who [2]*model.Shape
		for k := 0; k < 2; k++ {
			for _, q := range notes {
				if q.ID == ln.Connects[k] || q.Box.HoldsNear(ln.Ends[k], 6) {
					who[k] = q
					break
				}
			}
		}
		if (who[0] == nil) == (who[1] == nil) {
			continue // not a line from one note to something else
		}
		k := 1
		if who[0] == nil {
			k = 0
		}
		note := who[1-k]
		target, ok := p.cellAt(ln.Ends[k])
		if !ok {
			p.doubts = append(p.doubts, doubt.Doubt{ID: "pointer-" + ln.ID, What: "注記の線の先に文字のあるセルがない", Boxes: []model.Box{ln.Box, note.Box},
				More: pyjson.Object{{Key: "note", Value: pytext.Flat(note.Text, 30)}}})
			continue
		}
		if _, known := points[note]; !known {
			pointing, points[note] = append(pointing, note), nil
		}
		if !slices.Contains(points[note], target) {
			points[note] = append(points[note], target)
		}
	}
	number := map[*model.Shape]string{}
	for _, q := range byPlace {
		if _, ok := points[q]; ok {
			if _, done := number[q]; !done {
				number[q] = fmt.Sprintf("%d-%d", p.page.Number, len(number)+1)
			}
		}
	}
	for _, q := range pointing {
		for _, k := range points[q] {
			p.text[k] += "[^" + number[q] + "]"
		}
	}
	return number
}

// block is the document in a piece it may be arranged by.
type block struct {
	key string
	md  []string
}

// blocks writes each area, then each note, then what lies in no area, and finds the doubts on the way.
func (p *placing) blocks(loose *model.ByCell[string], notes []*model.Shape, number map[*model.Shape]string, answers doubt.Answers, chartsNotDrawn int, forms map[string][]string) []block {
	var out []block
	var charts []model.Box
	for _, sh := range p.page.Shapes {
		if sh.Geometry == "chart" {
			charts = append(charts, sh.Box)
		}
	}
	if len(charts) > 0 && chartsNotDrawn > 0 {
		p.doubts = append(p.doubts, doubt.Doubt{ID: "charts", What: "グラフを絵にできなかった", Boxes: charts, More: pyjson.Object{{Key: "count", Value: chartsNotDrawn}}})
	}
	for _, a := range p.areas {
		// a blank part of a form is not a doubt; text left out of every area is reported as loose
		if a.Omitted || a.Cells.Len() == 0 && len(a.Parts) == 0 {
			continue
		}
		out = append(out, block{strconv.Itoa(a.N), p.area(a, answers, forms)})
	}
	for k, q := range notes {
		md := quote(q.Text)
		if n, ok := number[q]; ok {
			md = "[^" + n + "]: " + strings.ReplaceAll(plain(q.Text), "\n", "\n    ")
		}
		out = append(out, block{fmt.Sprintf("note%d", k+1), []string{md}})
	}
	if (loose.Len() > 0 || len(p.looseParts) > 0) && !p.looseOmitted {
		var boxes []model.Box
		names := []string{}
		for _, k := range loose.Keys() {
			boxes = append(boxes, p.s.Box(p.s.Extent(k)))
			if len(names) < 40 {
				names = append(names, sheetfacts.RangeName(model.Span{R1: k.Row, C1: k.Col, R2: k.Row, C2: k.Col}))
			}
		}
		for _, q := range p.looseParts {
			boxes = append(boxes, q.Box())
		}
		p.doubts = append(p.doubts, doubt.Doubt{ID: "loose", What: "橙の枠のものは、緑の枠のどの領域にも入っていません。どうしますか", Boxes: boxes,
			More: pyjson.Object{{Key: "cells", Value: names}, {Key: "count", Value: loose.Len() + len(p.looseParts)}}})
		var md []string
		if loose.Len() > 0 { // no heading: the doubt says they are there, and shapes without text have nothing to write
			md = append(append([]string{"<!-- どの領域にも入らなかったもの -->"}, table(p.s, loose)...), "")
		}
		out = append(out, block{"loose", md})
	}
	return out
}

func (p *placing) mismatch(a *Area, shows string) {
	p.doubts = append(p.doubts, doubt.Doubt{ID: fmt.Sprintf("kind-%d", a.N), What: "種類と中身が合わない", Areas: []int{a.N},
		More: pyjson.Object{{Key: "kind", Value: a.Kind}, {Key: "shows", Value: shows}}})
}

// area writes an area, reading its flow, and finds where its kind and what it holds do not agree.
func (p *placing) area(a *Area, answers doubt.Answers, forms map[string][]string) []string {
	var md []string
	cells := sortedCells(a.Cells.Keys())
	inRows := map[int]bool{}
	for _, k := range cells {
		inRows[k.Row] = true
		if p.s.Boxed(k) {
			a.Ruled++
		}
	}
	oneARow := len(inRows) == len(cells)
	var asSaid []string
	switch {
	case kinds.IsPicture(a.Kind) && len(a.Parts) == 0:
		p.mismatch(a, "セルの上に描かれた図形も画像もありません")
	case a.Kind == kinds.Flow:
		asSaid = append(kinds.PartsSaid(a.SaidAs), kinds.PartsSaid(forms[kinds.Flow])...) // the area's own word comes first
		p.readFlow(a, asSaid, answers)
	}
	if a.Kind == "table" && len(cells) > 0 && a.Ruled == 0 && !oneARow {
		p.mismatch(a, fmt.Sprintf("四方を罫線で囲まれたセルがありません（%d 個中 0）", len(cells)))
	}
	if len(cells) > 0 {
		// one cell in every row and none of them ruled: there are no columns to keep, so the rows are written as
		// lines whatever the kind
		a.WrittenAs = AsTable
		if kinds.IsText(a.Kind) || a.Ruled == 0 && oneARow {
			a.WrittenAs = AsLines
		}
		if a.WrittenAs == AsLines {
			md = append(md, asLines(a, cells)...)
		} else {
			md = append(md, table(p.s, &a.Cells)...)
		}
		md = append(md, "")
	}
	if a.Pictured {
		md = append(md, fmt.Sprintf("![%s](area_%d.png)\n", named(a), a.N))
	}
	if a.Flow != nil {
		md = append(append(md, a.Flow.Lines...), "")
		if slices.Contains(asSaid, kinds.Redraw) {
			md = append(md, fmt.Sprintf("![%s（読み取った構造から描いた図）](flow_%d.svg)\n", named(a), a.N))
		}
	}
	return md
}

// readFlow reads the flow of an area, in the wording said first for it.
func (p *placing) readFlow(a *Area, asSaid []string, answers doubt.Answers) {
	form := ""
	for _, part := range asSaid {
		if part == kinds.Steps || part == kinds.Mermaid {
			form = part
			break
		}
	}
	others := map[string]bool{}
	for _, o := range p.areas {
		for _, q := range o.Parts {
			if o != a {
				if q.Shape != nil {
					others[q.Shape.ID] = true
				} else {
					others[q.Line.ID] = true
				}
			}
		}
	}
	f, asked := doubt.ReadFlow(p.page, a.N, a.Box, form, answers, others, nil, p.applied, p.refused)
	a.Flow = f
	if p.doubts = append(p.doubts, asked...); f == nil {
		p.mismatch(a, "図形に結ばれた線がありません")
	}
}

// tally counts where the cells and shape texts went, and adds a doubt for each that should be in the document and
// is not: every one is in the document, in a picture, or counted as left out.
func (p *placing) tally(loose *model.ByCell[string], markdown string) Tally {
	s := p.s
	lines := strings.Split(markdown, "\n")
	for i, ln := range lines {
		lines[i] = strings.TrimPrefix(ln, "> ")
	}
	flat := bare(html.UnescapeString(strings.Join(lines, "\n")))
	found := func(t string) bool { return strings.Contains(flat, bare(t)) }
	var lost []string
	var where []model.Box
	t := Tally{Cells: len(p.text) + p.hidden, HiddenUnderMerged: p.hidden, ShapesInNoArea: len(p.looseParts)}
	inPictures, inOmitted := map[*model.Shape]bool{}, map[*model.Shape]bool{}
	for _, a := range p.areas {
		for _, q := range a.Parts {
			if q.Shape != nil && a.Omitted {
				inOmitted[q.Shape] = true
			}
			if a.Pictured && !a.ShownToo && !a.Omitted && said(q) {
				inPictures[q.Shape] = true
				t.ShapeTextsOnlyInPicture++
			}
		}
		for _, k := range a.Cells.Keys() {
			v, _ := a.Cells.Get(k)
			switch {
			case a.Omitted:
				t.Omitted++
			case !found(v):
				t.Written++
				t.CellsNotFound++
				lost, where = append(lost, v), append(where, s.Box(s.Extent(k)))
			default:
				t.Written++
			}
		}
	}
	for _, k := range loose.Keys() {
		v, _ := loose.Get(k)
		switch {
		case p.looseOmitted:
			t.Omitted++
		case !found(v):
			t.InNoArea++
			t.CellsNotFound++
			lost, where = append(lost, v), append(where, s.Box(s.Extent(k)))
		default:
			t.InNoArea++
		}
	}
	for i := range p.page.Shapes {
		sh := &p.page.Shapes[i]
		if !said(Part{Shape: sh}) {
			continue
		}
		t.ShapeTexts++
		if !inPictures[sh] && !found(sh.Text) && !inOmitted[sh] {
			t.ShapeTextsNotFound++
			lost, where = append(lost, sh.Text), append(where, sh.Box)
		}
	}
	if len(lost) > 0 {
		p.doubts = append(p.doubts, doubt.Missing(lost, where))
	}
	return t
}
