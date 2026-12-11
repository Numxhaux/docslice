package draw

import (
	"html"
	"regexp"
	"strconv"
	"strings"

	"github.com/marromugi/docslice/internal/draw/sheetsvg"
	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/ooxml"
	"github.com/marromugi/docslice/internal/pynum"
	"github.com/marromugi/docslice/internal/read"
)

// linkedFrame is the frame sheetsvg leaves for a linked picture whose saved image it does not draw.
var linkedFrame = regexp.MustCompile(`<rect x="0\.0" y="0\.0" width="([0-9.]+)" height="([0-9.]+)" fill="#F3E8FF"[^>]*/><text[^>]*>\[` + model.Linked + `: ([^<]*)\]</text>`)

var (
	rangeEnd   = regexp.MustCompile(`^\$?([A-Z]*)\$?([0-9]*)$`)
	svgOpening = regexp.MustCompile(`^<svg [^>]*?(viewBox="[^"]*")`)
)

// The most rows and columns a sheet has.
const (
	sheetRows    = 1048576
	sheetColumns = 16384
)

// withLinked puts the range each linked picture's frame names in place of the frame. A frame whose range names no
// range of a sheet here stays.
func withLinked(drawing, path string, page *model.Page, metafile func(part string) []byte) (string, error) {
	var failed error
	drawing = linkedFrame.ReplaceAllStringFunc(drawing, func(frame string) string {
		m := linkedFrame.FindStringSubmatch(frame)
		w, werr := strconv.ParseFloat(m[1], 64)
		h, herr := strconv.ParseFloat(m[2], 64)
		if werr != nil || herr != nil {
			return frame
		}
		inner, err := linkedSVG(path, page, html.UnescapeString(m[3]), w, h, metafile)
		if err != nil && failed == nil {
			failed = err
		}
		if inner == "" {
			return frame
		}
		return inner
	})
	return drawing, failed
}

// linkedSVG returns the range ref (素材!$5:$5, 'a b'!$A$1:$C$3, $B$2) drawn over a w by h frame placed at 0, 0;
// "" when it names no range of a sheet here.
func linkedSVG(path string, page *model.Page, ref string, w, h float64, metafile func(part string) []byte) (string, error) {
	name, cells, named := read.SplitRange(ref)
	number := page.Number
	if named {
		var err error
		if number, err = read.SheetNumber(path, name); err != nil || number == 0 {
			return "", err
		}
	}
	var ends [][]string
	for _, e := range strings.Split(cells, ":") {
		ends = append(ends, rangeEnd.FindStringSubmatch(e))
	}
	if len(ends) > 2 {
		return "", nil
	}
	for _, e := range ends {
		if e == nil || (e[1] != "") != (ends[0][1] != "") || (e[2] != "") != (ends[0][2] != "") {
			return "", nil
		}
	}
	src := page
	if number != page.Number {
		var err error
		if src, err = sheet(path, number); err != nil {
			return "", err
		}
	}
	if src.Cells == nil || ends[0][1] == "" && ends[0][2] == "" {
		return "", nil
	}
	rows, cols := []int{0, src.Cells.Used.Row - 1}, []int{0, src.Cells.Used.Col - 1} // a whole row or column runs over those in use
	if ends[0][2] != "" {
		rows = nil
		for _, e := range ends {
			n, err := strconv.Atoi(e[2])
			if err != nil { // too many digits for a row
				return "", nil
			}
			rows = append(rows, n-1)
		}
	}
	if ends[0][1] != "" {
		cols = nil
		for _, e := range ends {
			cols = append(cols, model.ColIndex(e[1]))
		}
	}
	r1, r2 := min(rows[0], rows[len(rows)-1]), max(rows[0], rows[len(rows)-1])
	c1, c2 := min(cols[0], cols[len(cols)-1]), max(cols[0], cols[len(cols)-1])
	if r2 >= sheetRows || c2 >= sheetColumns { // no sheet goes so far: only a broken file says so
		return "", nil
	}
	box := read.RangeBox(src.Cells, max(r1, 0), c1, r2, c2)
	if r1 < 0 { // row 0, which no sheet has: its top is the bottom of the rows in use, as the Python version takes it (#31)
		top := src.Cells.Ys[len(src.Cells.Ys)-1]
		box.Y, box.H = top, box.Bottom()-top
	}
	if box.W <= 0 || box.H <= 0 {
		return "", nil
	}
	pad := edgeRule(src.Cells, r1, c1, r2, c2) / 2 // a rule on the range's edge is drawn across it: half lies outside the range
	z, err := ooxml.Open(path)
	if err != nil {
		return "", err
	}
	defer z.Close()
	area := model.Box{X: box.X - pad, Y: box.Y - pad, W: box.W + 2*pad, H: box.H + 2*pad}
	inner, err := sheetsvg.RenderArea(z, number, area, r2+2, c2+2, metafile) // through the next row and column: a rule of theirs can lie on the range's edge
	if err != nil {
		return "", err
	}
	inner = chartHole.ReplaceAllStringFunc(inner, func(hole string) string { // charts are filled by where they lie on the page, and these lie in the range
		return strings.Replace(hole, "[未対応: chart]", "[未対応: "+model.Linked+"の中のグラフ]", 1)
	})
	sx, sy := w/box.W, h/box.H
	opening := svgOpening.FindStringSubmatchIndex(inner)
	if opening == nil {
		return "", nil
	}
	return `<svg x="` + pynum.Fixed(-pad*sx, 2) + `" y="` + pynum.Fixed(-pad*sy, 2) + `" width="` + pynum.Fixed(w+2*pad*sx, 2) + `" height="` +
		pynum.Fixed(h+2*pad*sy, 2) + `" preserveAspectRatio="none" ` + inner[opening[2]:opening[3]] + inner[opening[1]:], nil
}

// edgeRule returns the width of the widest rule drawn along the outside of the range, 0 when none is.
func edgeRule(cells *model.Cells, r1, c1, r2, c2 int) float64 {
	widest := 0.0
	side := func(cell model.Cell, side string, next model.Cell, its string) {
		own, _ := cells.Border.Get(cell)
		style := own.Of(side)
		if style == "" {
			theirs, _ := cells.Border.Get(next)
			style = theirs.Of(its)
		}
		if style != "" {
			widest = max(widest, sheetsvg.BorderWidth(style))
		}
	}
	for c := c1; c <= c2; c++ {
		side(model.Cell{Row: r1, Col: c}, "top", model.Cell{Row: r1 - 1, Col: c}, "bottom")
		side(model.Cell{Row: r2, Col: c}, "bottom", model.Cell{Row: r2 + 1, Col: c}, "top")
	}
	for r := r1; r <= r2; r++ {
		side(model.Cell{Row: r, Col: c1}, "left", model.Cell{Row: r, Col: c1 - 1}, "right")
		side(model.Cell{Row: r, Col: c2}, "right", model.Cell{Row: r, Col: c2 + 1}, "left")
	}
	return widest
}
