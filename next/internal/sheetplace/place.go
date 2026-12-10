package sheetplace

import (
	"fmt"
	"html"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/marromugi/docslice/internal/doubt"
	"github.com/marromugi/docslice/internal/kinds"
	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/place"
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

func escape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

// table writes cells with the rows and columns they have in the file. With merged cells it is an HTML table, so
// that the spans are exact.
func table(s *model.Cells, cells *model.ByCell[string]) []string {
	rowSet, colSet := map[int]bool{}, map[int]bool{}
	for _, k := range cells.Keys() {
		rowSet[k.Row], colSet[k.Col] = true, true
	}
	var rs, cs []int
	for r := range rowSet {
		rs = append(rs, r)
	}
	for c := range colSet {
		cs = append(cs, c)
	}
	sort.Ints(rs)
	sort.Ints(cs)
	covered := func(k model.Cell) bool {
		a, merged := s.Anchor(k)
		return !cells.Has(k) && merged && cells.Has(a)
	}
	merged := false
	for _, r := range rs {
		for _, c := range cs {
			merged = merged || covered(model.Cell{Row: r, Col: c})
		}
	}
	if !merged {
		var lines []string
		for _, r := range rs {
			texts := make([]string, len(cs))
			for i, c := range cs {
				t, _ := cells.Get(model.Cell{Row: r, Col: c})
				texts[i] = strings.ReplaceAll(pytext.JoinLines(pytext.Strip(t), "<br>"), "|", `\|`) // a table cell cannot hold a line break
			}
			lines = append(lines, "| "+strings.Join(texts, " | ")+" |")
		}
		// Markdown wants a heading row: the table's first row stands there
		return append([]string{lines[0], "|" + strings.Repeat("---|", len(cs))}, lines[1:]...)
	}
	out := []string{"<table>"}
	for _, r := range rs {
		row := "<tr>"
		for _, c := range cs {
			k := model.Cell{Row: r, Col: c}
			if covered(k) {
				continue
			}
			e := model.Span{R1: r, C1: c, R2: r, C2: c}
			if cells.Has(k) {
				e = s.Extent(k)
			}
			down, across := 0, 0
			for _, x := range rs {
				if e.R1 <= x && x <= e.R2 {
					down++
				}
			}
			for _, x := range cs {
				if e.C1 <= x && x <= e.C2 {
					across++
				}
			}
			row += "<td"
			if down > 1 {
				row += fmt.Sprintf(` rowspan="%d"`, down)
			}
			if across > 1 {
				row += fmt.Sprintf(` colspan="%d"`, across)
			}
			t, _ := cells.Get(k)
			row += ">" + pytext.JoinLines(escape(pytext.Strip(t)), "<br>")
		}
		out = append(out, row)
	}
	return append(out, "</table>")
}

func size(a *Area) int { return (a.Range.R2 - a.Range.R1 + 1) * (a.Range.C2 - a.Range.C1 + 1) }

// shared counts the cells an area and a block of cells have in common.
func shared(a *Area, e model.Span) int {
	return max(0, min(a.Range.R2, e.R2)-max(a.Range.R1, e.R1)+1) * max(0, min(a.Range.C2, e.C2)-max(a.Range.C1, e.C1)+1)
}

func meet(p, q model.Span) bool { return p.R1 <= q.R2 && q.R1 <= p.R2 && p.C1 <= q.C2 && q.C1 <= p.C2 }

func centre(b model.Box) model.Point { return model.Point{X: b.X + b.W/2, Y: b.Y + b.H/2} }

func within(pt model.Point, b model.Box, pad float64) bool {
	return b.X-pad <= pt.X && pt.X <= b.X+b.W+pad && b.Y-pad <= pt.Y && pt.Y <= b.Y+b.H+pad
}

func enclose(a, b model.Span) model.Span {
	return model.Span{R1: min(a.R1, b.R1), C1: min(a.C1, b.C1), R2: max(a.R2, b.R2), C2: max(a.C2, b.C2)}
}

// plain keeps a text's line breaks: outside a table, a line break stays a line break.
func plain(t string) string { return pytext.BreakLines(pytext.Strip(t)) }

func quote(t string) string {
	lines := strings.Split(plain(t), "\n")
	for i, ln := range lines {
		lines[i] = "> " + ln
	}
	return strings.Join(lines, "\n")
}

// said reports whether a part is a shape with text: a note over the cells.
func said(p Part) bool { return p.isShape() && pytext.Strip(p.Shape.Text) != "" }

func named(a *Area) string {
	if a.Label != "" {
		return a.Label
	}
	return "領域 " + strconv.Itoa(a.N)
}

var marks = regexp.MustCompile(`<br>|\\|\[\^[0-9-]+\]:?`)

// bare is a text as it is looked for in the document: no white space, line breaks, escapes or footnote marks.
func bare(t string) string { return pytext.Bare(marks.ReplaceAllString(t, "")) }

var answerToKind = regexp.MustCompile(`^kind-[0-9]+$`)

// Place puts a sheet's cells and parts in the areas of its areas.json, and writes the sheet. chartsNotDrawn is how
// many of the sheet's charts its picture lacks; forms says what the areas of a kind are written as.
func Place(page *model.Page, hint Hint, answers doubt.Answers, chartsNotDrawn int, forms map[string][]string) *Placement {
	s := page.Cells
	cols, rows := sheetfacts.Named(s.Xs, sheetfacts.ColGap), sheetfacts.Named(s.Ys, sheetfacts.RowGap)
	nc, nr := len(s.Xs)-1, len(s.Ys)-1
	var doubts []doubt.Doubt
	var areas []*Area
	applied, refusals := map[string]bool{}, map[string]string{}
	byN := map[int]*Area{}
	for k, a := range hint.Areas {
		given, written := "None", ""
		if a.Range != nil {
			given, written = *a.Range, *a.Range
		}
		rng, err := sheetfacts.CellRange(written)
		if err != nil {
			doubts = append(doubts, doubt.Doubt{ID: fmt.Sprintf("range-%d", k+1), What: "範囲の書き方が違う（A3:N85 の形で書く）", More: pyjson.Object{{Key: "given", Value: given}}})
			continue
		}
		if rng.R1 >= nr || rng.C1 >= nc { // it would hold nothing: the sheet has no such rows or columns
			doubts = append(doubts, doubt.Doubt{ID: fmt.Sprintf("range-%d", k+1), What: "範囲がシートの外にある（このシートにその行や列はない）",
				More: pyjson.Object{{Key: "given", Value: given}, {Key: "sheet", Value: sheetfacts.RangeName(model.Span{R2: nr - 1, C2: nc - 1})}}})
			continue
		}
		c2, r2 := min(sheetfacts.BandEnd(cols, rng.C2, nc), nc-1), min(sheetfacts.BandEnd(rows, rng.R2, nr), nr-1)
		area := &Area{N: k + 1, Kind: a.Kind, Label: a.Label, Said: rng, Range: model.Span{R1: min(rng.R1, r2), C1: min(rng.C1, c2), R2: r2, C2: c2}, Omitted: a.Omit, SaidAs: a.As}
		areas, byN[area.N] = append(areas, area), area
	}
	for _, key := range answers.Keys {
		if !answerToKind.MatchString(key) {
			continue
		}
		n, _ := strconv.Atoi(key[5:])
		a, v := byN[n], doubt.Answer{}
		if a == nil {
			continue
		}
		switch v, _ = answers.Get(key); {
		case v.Choice == kinds.SetKind && v.Kind != "":
			a.Kind, applied[key] = v.Kind, true
		case v.Choice == kinds.Omit:
			a.Omitted, applied[key] = true, true
		}
	}
	for _, a := range areas { // an end is widened to the end of its band only where no other area was said to be
		r := a.Range
		taken := func(p model.Span) bool {
			for _, o := range areas {
				if o != a && meet(p, o.Said) {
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
		a.Range, a.Box = r, s.Box(r)
	}

	text := map[model.Cell]string{} // a merged cell shows its top left cell's text only
	hidden := 0
	for _, k := range s.Text.Keys() {
		if s.Extent(k).First() == k {
			text[k], _ = s.Text.Get(k)
		} else {
			hidden++
		}
	}
	var shown []model.Cell
	for k := range text {
		shown = append(shown, k)
	}
	shown = sortedCells(shown)
	var looseCells []model.Cell
	var looseParts []Part
	grown := map[int]model.Span{}
	for _, k := range shown {
		e := s.Extent(k) // a merged cell is one thing: it goes where most of it lies
		var a *Area
		for _, o := range areas {
			if n := shared(o, e); n > 0 && (a == nil || n > shared(a, e) || n == shared(a, e) && size(o) < size(a)) {
				a = o
			}
		}
		if a == nil {
			looseCells = append(looseCells, k)
			continue
		}
		a.Cells.Set(k, text[k])
		if shared(a, e) < (e.R2-e.R1+1)*(e.C2-e.C1+1) {
			g, ok := grown[a.N]
			if !ok {
				g = a.Range
			}
			grown[a.N] = enclose(g, e)
		}
	}
	for _, a := range areas { // an area reaches to the ends of the merged cells it got
		if g, ok := grown[a.N]; ok {
			a.Range, a.Box = g, s.Box(g)
		}
	}
	var all []Part
	for i := range page.Shapes {
		all = append(all, Part{Shape: &page.Shapes[i]})
	}
	for i := range page.Lines {
		all = append(all, Part{Line: &page.Lines[i]})
	}
	for _, p := range all {
		var a *Area
		for _, o := range areas {
			if within(centre(p.Box()), o.Box, 0) && (a == nil || size(o) < size(a)) {
				a = o
			}
		}
		if a == nil {
			looseParts = append(looseParts, p)
		} else {
			a.Parts = append(a.Parts, p)
		}
	}
	looseOmitted := false
	if v, _ := answers.Get("loose"); len(looseCells) > 0 || len(looseParts) > 0 {
		if a := byN[v.Area]; v.Choice == kinds.Into && a != nil {
			for _, k := range looseCells {
				a.Cells.Set(k, text[k])
				a.Range = enclose(a.Range, s.Extent(k))
			}
			a.Parts, a.Box = append(a.Parts, looseParts...), s.Box(a.Range)
			looseCells, looseParts, applied["loose"] = nil, nil, true
		} else if v.Choice == kinds.Omit {
			looseOmitted, applied["loose"] = true, true
		}
	}

	for _, a := range areas {
		picture := false
		for _, p := range a.Parts {
			picture = picture || p.isPicture()
		}
		a.Pictured = kinds.IsPicture(a.Kind) || a.Kind != kinds.Title && picture // a title is its text
		for _, part := range forms[a.Kind] {
			if part == kinds.Picture && !a.Pictured { // said for the kind: the picture is added beside the cells
				a.Pictured, a.ShownToo = true, true
			}
		}
	}
	// A shape with text floats over the cells, and is written apart from them. One that lies in an area shown as a
	// picture stays in the picture.
	var tail []*model.Shape
	for _, a := range areas {
		if a.Pictured && !a.ShownToo || a.Omitted {
			continue
		}
		for _, p := range append([]Part(nil), a.Parts...) {
			if !said(p) {
				continue
			}
			var host *Area
			for _, o := range areas {
				if o.Cells.Len() > 0 && within(centre(p.Box()), o.Box, 0) && (host == nil || size(o) < size(host)) {
					host = o
				}
			}
			if host != nil && host.Pictured && !host.ShownToo && host != a { // it shows in that area's picture
				for i, q := range a.Parts {
					if q == p {
						a.Parts = append(a.Parts[:i:i], a.Parts[i+1:]...)
						break
					}
				}
				host.Parts = append(host.Parts, p)
			} else {
				tail = append(tail, p.Shape)
			}
		}
	}
	var left []Part
	for _, p := range looseParts { // a note needs no area of its own
		if said(p) {
			tail = append(tail, p.Shape)
		} else {
			left = append(left, p)
		}
	}
	looseParts = left
	byPlace := append([]*model.Shape(nil), tail...)
	sort.SliceStable(byPlace, func(i, j int) bool {
		a, b := byPlace[i].Box, byPlace[j].Box
		return a.Y < b.Y || a.Y == b.Y && a.X < b.X
	})

	// A line from a note to a cell says what the note is about. The cell is the one under the line's free end; where
	// that cell is empty, the cell to its left whose text runs over it.
	cellAt := func(pt model.Point) (model.Cell, bool) {
		c := sort.Search(len(s.Xs), func(i int) bool { return s.Xs[i] > pt.X }) - 1
		r := sort.Search(len(s.Ys), func(i int) bool { return s.Ys[i] > pt.Y }) - 1
		if !(0 <= r && r < nr && 0 <= c && c < nc) {
			return model.Cell{}, false
		}
		k := s.Extent(model.Cell{Row: r, Col: c}).First()
		for {
			if _, ok := text[k]; ok {
				return k, true
			}
			if _, merged := s.Anchor(model.Cell{Row: k.Row, Col: k.Col - 1}); k.Col == 0 || merged {
				return model.Cell{}, false
			}
			k.Col--
		}
	}
	points := map[*model.Shape][]model.Cell{}
	var pointing []*model.Shape
	for i := range page.Lines {
		ln := &page.Lines[i]
		var who [2]*model.Shape
		for k := 0; k < 2; k++ {
			for _, q := range tail {
				if q.ID == ln.Connects[k] || within(ln.Ends[k], q.Box, 6) {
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
		target, ok := cellAt(ln.Ends[k])
		if !ok {
			doubts = append(doubts, doubt.Doubt{ID: "pointer-" + ln.ID, What: "注記の線の先に文字のあるセルがない", Boxes: []model.Box{ln.Box, note.Box},
				More: pyjson.Object{{Key: "note", Value: pytext.Flat(note.Text, 30)}}})
			continue
		}
		if _, known := points[note]; !known {
			pointing, points[note] = append(pointing, note), nil
		}
		again := false
		for _, t := range points[note] {
			again = again || t == target
		}
		if !again {
			points[note] = append(points[note], target)
		}
	}
	number := map[*model.Shape]string{}
	for _, q := range byPlace {
		if _, ok := points[q]; ok {
			if _, done := number[q]; !done {
				number[q] = fmt.Sprintf("%d-%d", page.Number, len(number)+1)
			}
		}
	}
	for _, q := range pointing {
		for _, k := range points[q] {
			text[k] += "[^" + number[q] + "]"
		}
	}
	for _, a := range areas {
		for _, k := range a.Cells.Keys() {
			a.Cells.Set(k, text[k])
		}
	}
	var loose model.ByCell[string]
	for _, k := range looseCells {
		loose.Set(k, text[k])
	}
	note := func(p *model.Shape) string {
		if n, ok := number[p]; ok {
			return "[^" + n + "]: " + strings.ReplaceAll(plain(p.Text), "\n", "\n    ")
		}
		return quote(p.Text)
	}

	type part struct { // the document in the pieces it may be arranged by
		key string
		md  []string
	}
	var parts []part
	var charts []model.Box
	for _, sh := range page.Shapes {
		if sh.Geometry == "chart" {
			charts = append(charts, sh.Box)
		}
	}
	if len(charts) > 0 && chartsNotDrawn > 0 {
		doubts = append(doubts, doubt.Doubt{ID: "charts", What: "グラフを絵にできなかった", Boxes: charts, More: pyjson.Object{{Key: "count", Value: chartsNotDrawn}}})
	}
	mismatch := func(a *Area, shows string) {
		doubts = append(doubts, doubt.Doubt{ID: fmt.Sprintf("kind-%d", a.N), What: "種類と中身が合わない", Areas: []int{a.N},
			More: pyjson.Object{{Key: "kind", Value: a.Kind}, {Key: "shows", Value: shows}}})
	}
	for _, a := range areas {
		// a blank part of a form is not a doubt; text left out of every area is reported as loose
		if a.Omitted || a.Cells.Len() == 0 && len(a.Parts) == 0 {
			continue
		}
		var md []string
		cells := sortedCells(a.Cells.Keys())
		inRows := map[int]bool{}
		for _, k := range cells {
			inRows[k.Row] = true
			if s.Boxed(k) {
				a.Ruled++
			}
		}
		oneARow := len(inRows) == len(cells)
		var asSaid []string
		switch {
		case kinds.IsPicture(a.Kind) && len(a.Parts) == 0:
			mismatch(a, "セルの上に描かれた図形も画像もありません")
		case a.Kind == kinds.Flow:
			asSaid = append(kinds.PartsSaid(a.SaidAs), kinds.PartsSaid(forms[kinds.Flow])...) // the area's own word comes first
			form := ""
			for _, p := range asSaid {
				if p == kinds.Steps || p == kinds.Mermaid {
					form = p
					break
				}
			}
			others := map[string]bool{}
			for _, o := range areas {
				for _, p := range o.Parts {
					if o != a {
						if p.Shape != nil {
							others[p.Shape.ID] = true
						} else {
							others[p.Line.ID] = true
						}
					}
				}
			}
			f, asked, used, refused := place.ReadFlow(page, a.N, a.Box, form, answers, others, nil)
			a.Flow = f
			for _, k := range used {
				applied[k] = true
			}
			for k, why := range refused {
				refusals[k] = why
			}
			if doubts = append(doubts, asked...); f == nil {
				mismatch(a, "図形に結ばれた線がありません")
			}
		}
		if a.Kind == "table" && len(cells) > 0 && a.Ruled == 0 && !oneARow {
			mismatch(a, fmt.Sprintf("四方を罫線で囲まれたセルがありません（%d 個中 0）", len(cells)))
		}
		if len(cells) > 0 {
			// one cell in every row and none of them ruled: there are no columns to keep, so the rows are written as
			// lines whatever the kind
			a.WrittenAs = AsTable
			if kinds.IsText(a.Kind) || a.Ruled == 0 && oneARow {
				a.WrittenAs = AsLines
			}
			if a.WrittenAs == AsLines {
				for i := 0; i < len(cells); {
					j := i
					var vs, shownAs []string
					broken := false
					for ; j < len(cells) && cells[j].Row == cells[i].Row; j++ {
						v, _ := a.Cells.Get(cells[j])
						vs, shownAs = append(vs, v), append(shownAs, plain(v))
						broken = broken || strings.Contains(pytext.Strip(v), "\n")
					}
					switch {
					case a.Kind == kinds.Title && i == 0: // a title's first row is a heading
						for k := range shownAs {
							shownAs[k] = strings.ReplaceAll(shownAs[k], "  \n", " ")
						}
						md = append(md, "# "+strings.Join(shownAs, " | "), "")
					case broken:
						md = append(md, strings.Join(shownAs, "  \n")+"  ")
					default:
						md = append(md, strings.Join(shownAs, " | ")+"  ")
					}
					i = j
				}
			} else {
				md = append(md, table(s, &a.Cells)...)
			}
			md = append(md, "")
		}
		if a.Pictured {
			md = append(md, fmt.Sprintf("![%s](area_%d.png)\n", named(a), a.N))
		}
		if a.Flow != nil {
			md = append(append(md, a.Flow.Lines...), "")
			for _, p := range asSaid {
				if p == kinds.Redraw {
					md = append(md, fmt.Sprintf("![%s（読み取った構造から描いた図）](flow_%d.svg)\n", named(a), a.N))
					break
				}
			}
		}
		parts = append(parts, part{strconv.Itoa(a.N), md})
	}
	for k, p := range byPlace {
		parts = append(parts, part{fmt.Sprintf("note%d", k+1), []string{note(p)}})
	}
	if (loose.Len() > 0 || len(looseParts) > 0) && !looseOmitted {
		var boxes []model.Box
		names := []string{}
		for _, k := range loose.Keys() {
			boxes = append(boxes, s.Box(s.Extent(k)))
			if len(names) < 40 {
				names = append(names, sheetfacts.RangeName(model.Span{R1: k.Row, C1: k.Col, R2: k.Row, C2: k.Col}))
			}
		}
		for _, p := range looseParts {
			boxes = append(boxes, p.Box())
		}
		doubts = append(doubts, doubt.Doubt{ID: "loose", What: "橙の枠のものは、緑の枠のどの領域にも入っていません。どうしますか", Boxes: boxes,
			More: pyjson.Object{{Key: "cells", Value: names}, {Key: "count", Value: loose.Len() + len(looseParts)}}})
		var md []string
		if loose.Len() > 0 { // no heading: the doubt says they are there, and shapes without text have nothing to write
			md = append(append([]string{"<!-- どの領域にも入らなかったもの -->"}, table(s, &loose)...), "")
		}
		parts = append(parts, part{"loose", md})
	}
	out := &Placement{Areas: areas, Refusals: refusals}
	var texts []string
	for _, p := range parts {
		if joined := strings.Join(p.md, "\n"); pytext.Strip(joined) != "" {
			out.Blocks = append(out.Blocks, Block{p.key, strings.Trim(joined, "\n")})
			texts = append(texts, strings.Trim(joined, "\n"))
		}
	}
	doc := strings.Join(texts, "\n\n")
	out.Markdown = pytext.Strip("x" + doc)[1:] + "\n"

	// nothing of the file may go missing: every cell and shape text is in the document, in a picture, or counted as left out
	lines := strings.Split(out.Markdown, "\n")
	for i, ln := range lines {
		lines[i] = strings.TrimPrefix(ln, "> ")
	}
	flat := bare(html.UnescapeString(strings.Join(lines, "\n")))
	found := func(t string) bool { return strings.Contains(flat, bare(t)) }
	type lostText struct {
		text string
		box  model.Box
	}
	var lost []lostText
	t := Tally{Cells: len(text) + hidden, HiddenUnderMerged: hidden, ShapesInNoArea: len(looseParts)}
	inPictures, inOmitted := map[*model.Shape]bool{}, map[*model.Shape]bool{}
	for _, a := range areas {
		for _, p := range a.Parts {
			if p.Shape != nil && a.Omitted {
				inOmitted[p.Shape] = true
			}
			if a.Pictured && !a.ShownToo && !a.Omitted && said(p) {
				inPictures[p.Shape] = true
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
				lost = append(lost, lostText{v, s.Box(s.Extent(k))})
			default:
				t.Written++
			}
		}
	}
	for _, k := range loose.Keys() {
		v, _ := loose.Get(k)
		switch {
		case looseOmitted:
			t.Omitted++
		case !found(v):
			t.InNoArea++
			t.CellsNotFound++
			lost = append(lost, lostText{v, s.Box(s.Extent(k))})
		default:
			t.InNoArea++
		}
	}
	for i := range page.Shapes {
		sh := &page.Shapes[i]
		if !said(Part{Shape: sh}) {
			continue
		}
		t.ShapeTexts++
		if !inPictures[sh] && !found(sh.Text) && !inOmitted[sh] {
			t.ShapeTextsNotFound++
			lost = append(lost, lostText{sh.Text, sh.Box})
		}
	}
	if len(lost) > 0 {
		var boxes []model.Box
		sample := []string{}
		for i, l := range lost {
			boxes = append(boxes, l.box)
			if i < 5 {
				sample = append(sample, pytext.First(l.text, 30))
			}
		}
		doubts = append(doubts, doubt.Doubt{ID: "missing", What: "書いたはずの文字が、文書に見つからない", Boxes: boxes,
			More: pyjson.Object{{Key: "count", Value: len(lost)}, {Key: "sample", Value: sample}}})
	}
	settled := map[string]bool{}
	for _, d := range doubts {
		if answers.Accepted(d.ID) {
			out.Settled, settled[d.ID] = append(out.Settled, d.ID), true
		} else {
			out.Doubts = append(out.Doubts, d)
		}
	}
	var flows []string
	for k := range applied {
		if strings.HasPrefix(k, "flow-") && !settled[k] {
			flows = append(flows, k)
		}
	}
	sort.Strings(flows)
	for _, k := range flows {
		out.Settled, settled[k] = append(out.Settled, k), true
	}
	for _, k := range answers.Keys {
		if !applied[k] && !settled[k] {
			out.AnswersNotApplied = append(out.AnswersNotApplied, k)
		}
	}
	out.Text = t
	return out
}
