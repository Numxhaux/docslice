package sheetsvg

import (
	"math"
	"strconv"
	"strings"
	"unicode"

	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/ooxml"
	"github.com/marromugi/docslice/internal/pynum"
)

// borderWidths are the stroke widths of the border styles, as they are written; any other style is "1".
var borderWidths = map[string]string{"thin": "1", "hair": "0.5", "dotted": "1", "dashed": "1", "dashDot": "1", "medium": "2", "mediumDashed": "2",
	"thick": "3", "double": "3"}

// cell is a cell of the sheet as it is drawn.
type cell struct {
	row, col, style int
	value           string
	number          bool
}

// at returns item i of a list the styles hold, or fails saying what is missing.
func at(list []*ooxml.Node, i int, what string) *ooxml.Node {
	if i < 0 || i >= len(list) {
		ooxml.Fail("the workbook's styles have no %s %d", what, i)
	}
	return list[i]
}

// shownNumber writes a number of the file with at most ten digits, as C's %.10g does; what is not a number stays as it is.
func shownNumber(s string) string {
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	switch {
	case err != nil:
		return s
	case math.IsNaN(f):
		return "nan"
	case math.IsInf(f, 1):
		return "inf"
	case math.IsInf(f, -1):
		return "-inf"
	}
	return strconv.FormatFloat(f, 'g', 10, 64)
}

// sheet is what a worksheet's XML gives for its drawing.
type sheet struct {
	cells        []cell
	colWidth     map[int]float64
	rowHeight    map[int]float64
	defaultW     float64
	defaultH     float64
	lastRow      int
	lastCol      int
	xs, ys       []float64
	merged       map[model.Cell]model.Cell
	covered      map[model.Cell]bool
	anchors      []*ooxml.Node
	drawingPart  string
	fonts, fills []*ooxml.Node
	borders, xfs []*ooxml.Node
}

// Render draws sheet number index of a workbook, showing width by height px from its corner. Rows from maxRows and
// columns from maxCols are not drawn. metafile gives the PNG of an EMF image by its part, or nil; it may be nil.
func Render(z *ooxml.Zip, index int, width, height float64, maxRows, maxCols int, metafile func(part string) []byte) (string, error) {
	return render(z, index, "0", "0", width, height, maxRows, maxCols, metafile)
}

// RenderArea draws sheet number index of a workbook as Render does, showing only the area.
func RenderArea(z *ooxml.Zip, index int, area model.Box, maxRows, maxCols int, metafile func(part string) []byte) (string, error) {
	return render(z, index, pynum.Repr(area.X), pynum.Repr(area.Y), area.W, area.H, maxRows, maxCols, metafile)
}

// render draws the sheet showing width by height px from the point x, y, written as the viewBox has them.
func render(z *ooxml.Zip, index int, x, y string, width, height float64, maxRows, maxCols int, metafile func(part string) []byte) (svg string, err error) {
	defer ooxml.Caught(&err)
	wrels := z.RelsOf("xl/workbook.xml")
	sheets := z.Tree("xl/workbook.xml").Find(ooxml.X, "sheets").Kids()
	if index < 1 || index > len(sheets) {
		ooxml.Fail("no sheet %d: the file has %d", index, len(sheets))
	}
	rid, _ := sheets[index-1].AttrNS(ooxml.R, "id")
	rel, ok := wrels.ByID(rid)
	if !ok {
		ooxml.Fail("sheet %d is not among the workbook's parts", index)
	}
	th := theme{}
	if part := wrels.First("theme"); part != "" {
		th = themeColors(z, part)
	}
	out := []string{}
	c := &context{z: z, rels: z.RelsOf(rel.Target), th: th, defaultSize: 11, out: &out, metafile: metafile}
	s := readSheet(z, rel.Target, c.rels.First("drawing"), maxRows, maxCols)
	s.drawCells(c)
	if s.drawingPart != "" {
		dc := c.at(s.drawingPart)
		for _, an := range s.anchors {
			box := s.anchored(an)
			for _, el := range an.Children {
				dc.drawNode(el, pageScaling, box)
			}
		}
	}
	return document(out, x, y, width, height), nil
}

func readSheet(z *ooxml.Zip, part, drawingPart string, maxRows, maxCols int) *sheet {
	st := z.Tree("xl/styles.xml")
	s := &sheet{colWidth: map[int]float64{}, rowHeight: map[int]float64{}, merged: map[model.Cell]model.Cell{}, covered: map[model.Cell]bool{},
		drawingPart: drawingPart, fonts: st.Find(ooxml.X, "fonts").Kids(), fills: st.Find(ooxml.X, "fills").Kids(),
		borders: st.Find(ooxml.X, "borders").Kids(), xfs: st.Find(ooxml.X, "cellXfs").Kids()}
	digit := 8.0
	switch strings.ToLower(at(s.fonts, 0, "font").Child("name").AttrOr("val", "")) {
	case "calibri", "arial", "aptos narrow":
		digit = 7
	}
	var shared []string
	if z.Has("xl/sharedStrings.xml") {
		for _, si := range z.Tree("xl/sharedStrings.xml").Children {
			text := ""
			for _, r := range si.Children {
				switch r.Local {
				case "t":
					text += r.Text
				case "r":
					for _, t := range r.FindAll(ooxml.X, "t") {
						text += t.Text
					}
				}
			}
			shared = append(shared, text)
		}
	}
	ws := z.Tree(part)
	s.defaultH, s.defaultW = 18, 8*digit+8
	if fp := ws.Find(ooxml.X, "sheetFormatPr"); fp != nil {
		s.defaultH = ooxml.Float(fp.AttrOr("defaultRowHeight", "13.5")) * pt
		if has(fp, "defaultColWidth") {
			s.defaultW = math.RoundToEven(ooxml.Float(fp.Must("defaultColWidth")) * digit)
		}
	}
	for _, col := range ws.Find(ooxml.X, "cols").Kids() {
		w := 0.0
		if hidden, _ := col.Attr("hidden"); hidden != "1" {
			w = math.RoundToEven(ooxml.Float(col.AttrOr("width", "8.38")) * digit)
		}
		for i := ooxml.Int(col.Must("min")) - 1; i < min(ooxml.Int(col.Must("max")), maxCols); i++ {
			s.colWidth[i] = w
		}
	}
	data := ws.Find(ooxml.X, "sheetData")
	if data == nil {
		ooxml.Fail("%s has no sheetData", part)
	}
	for _, row := range data.Children {
		r := ooxml.Int(row.Must("r")) - 1
		if r >= maxRows {
			continue
		}
		if hidden, _ := row.Attr("hidden"); hidden == "1" {
			s.rowHeight[r] = 0
		} else if has(row, "ht") {
			s.rowHeight[r] = ooxml.Float(row.Must("ht")) * pt
		}
		for _, k := range row.Children {
			ci := model.ColIndex(k.Must("r"))
			if ci >= maxCols {
				continue
			}
			v := k.Find(ooxml.X, "v")
			t, typed := k.Attr("t")
			number := !typed || t == "n"
			val := ""
			switch {
			case t == "s" && v != nil:
				i := ooxml.Int(v.Text)
				if i < 0 || i >= len(shared) {
					ooxml.Fail("the workbook has no shared string %d", i)
				}
				val = shared[i]
			case t == "inlineStr":
				for _, tt := range k.All(ooxml.X, "t") {
					val += tt.Text
				}
			case v != nil && v.Text != "":
				val = v.Text
				if number {
					val = shownNumber(val)
				}
			}
			s.cells = append(s.cells, cell{r, ci, ooxml.Int(k.AttrOr("s", "0")), val, number})
			if val != "" || has(k, "s") {
				s.lastRow, s.lastCol = max(s.lastRow, r), max(s.lastCol, ci)
			}
		}
	}
	if drawingPart != "" {
		for _, an := range ooxml.Anchors(z.Tree(drawingPart)) {
			s.anchors = append(s.anchors, an)
			for _, tag := range []string{"from", "to"} {
				if e := an.Child(tag); e != nil {
					s.lastCol = max(s.lastCol, min(ooxml.Int(e.MustChild("col").Text), maxCols-1))
					s.lastRow = max(s.lastRow, min(ooxml.Int(e.MustChild("row").Text), maxRows-1))
				}
			}
		}
	}
	s.xs, s.ys = []float64{0}, []float64{0}
	for i := 0; i < s.lastCol+2; i++ {
		w, ok := s.colWidth[i]
		if !ok {
			w = s.defaultW
		}
		s.xs = append(s.xs, s.xs[len(s.xs)-1]+w)
	}
	for i := 0; i < s.lastRow+2; i++ {
		h, ok := s.rowHeight[i]
		if !ok {
			h = s.defaultH
		}
		s.ys = append(s.ys, s.ys[len(s.ys)-1]+h)
	}
	corner := func(ref string) model.Cell {
		digits := strings.Map(func(ch rune) rune {
			if unicode.IsDigit(ch) {
				return ch
			}
			return -1
		}, ref)
		return model.Cell{Row: ooxml.Int(digits) - 1, Col: model.ColIndex(ref)}
	}
	for _, m := range ws.Find(ooxml.X, "mergeCells").Kids() {
		a, b, _ := strings.Cut(m.Must("ref"), ":")
		if b == "" {
			b = a
		}
		first, last := corner(a), corner(b)
		s.merged[first] = last
		for r := first.Row; r <= last.Row; r++ {
			for col := first.Col; col <= last.Col; col++ {
				if k := (model.Cell{Row: r, Col: col}); k != first {
					s.covered[k] = true
				}
			}
		}
	}
	return s
}

// drawCells draws the fills, the grid, the borders and the text, in that order.
func (s *sheet) drawCells(c *context) {
	W, H := s.xs[s.lastCol+1], s.ys[s.lastRow+1]
	grid := `<path d="`
	for _, x := range s.xs[:s.lastCol+2] {
		grid += "M" + f1(x) + ",0V" + f1(H)
	}
	for _, y := range s.ys[:s.lastRow+2] {
		grid += "M0," + f1(y) + "H" + f1(W)
	}
	grid += `" stroke="#E2E2E2" stroke-width="0.5" fill="none"/>`
	var fills, borders, texts []string
	for _, k := range s.cells {
		if k.row > s.lastRow || k.col > s.lastCol {
			continue
		}
		style := k.style
		if style >= len(s.xfs) {
			style = 0
		}
		xf := at(s.xfs, style, "cell format")
		x0, y0, x1, y1 := s.xs[k.col], s.ys[k.row], s.xs[k.col+1], s.ys[k.row+1]
		if fill := at(s.fills, ooxml.Int(xf.AttrOr("fillId", "0")), "fill").Find(ooxml.X, "patternFill"); fill != nil {
			if pattern, _ := fill.Attr("patternType"); pattern != "" && pattern != "none" {
				color, ok := "#D9D9D9", true
				if pattern == "solid" {
					color, ok = sheetColor(fill.Find(ooxml.X, "fgColor"), c.th)
				}
				if ok && color != "" {
					fills = append(fills, `<rect x="`+f1(x0)+`" y="`+f1(y0)+`" width="`+f1(x1-x0)+`" height="`+f1(y1-y0)+`" fill="`+color+`"/>`)
				}
			}
		}
		b := at(s.borders, ooxml.Int(xf.AttrOr("borderId", "0")), "border")
		for _, side := range []struct {
			name           string
			ax, ay, bx, by float64
		}{{"left", x0, y0, x0, y1}, {"right", x1, y0, x1, y1}, {"top", x0, y0, x1, y0}, {"bottom", x0, y1, x1, y1}} {
			e := b.Find(ooxml.X, side.name)
			style, _ := e.Attr("style")
			if style == "" {
				continue
			}
			dash := ""
			if style == "hair" || style == "dotted" {
				dash = ` stroke-dasharray="1.5 1.5"`
			} else if strings.Contains(style, "ash") {
				dash = ` stroke-dasharray="4 2"`
			}
			width, ok := borderWidths[style]
			if !ok {
				width = "1"
			}
			borders = append(borders, `<line x1="`+f1(side.ax)+`" y1="`+f1(side.ay)+`" x2="`+f1(side.bx)+`" y2="`+f1(side.by)+`" `+
				`stroke="`+sheetColorOr(e.Find(ooxml.X, "color"), c.th, "#000")+`" stroke-width="`+width+`"`+dash+`/>`)
		}
		at := model.Cell{Row: k.row, Col: k.col}
		if k.value == "" || s.covered[at] {
			continue
		}
		if last, ok := s.merged[at]; ok {
			x1, y1 = s.xs[min(last.Col, s.lastCol)+1], s.ys[min(last.Row, s.lastRow)+1]
		}
		texts = append(texts, s.cellText(c, k, xf, x0, y0, x1, y1)...)
	}
	*c.out = append(*c.out, fills...)
	*c.out = append(*c.out, grid)
	*c.out = append(*c.out, borders...)
	*c.out = append(*c.out, texts...)
}

// cellText draws a cell's value into the place from (x0, y0) to (x1, y1).
func (s *sheet) cellText(c *context, k cell, xf *ooxml.Node, x0, y0, x1, y1 float64) []string {
	font := at(s.fonts, ooxml.Int(xf.AttrOr("fontId", "0")), "font")
	size := 11 * pt
	if fs := font.Child("sz"); fs != nil {
		size = ooxml.Float(fs.Must("val")) * pt
	}
	al := xf.Find(ooxml.X, "alignment")
	ha, _ := al.Attr("horizontal")
	va, rot := al.AttrOr("vertical", "bottom"), al.AttrOr("textRotation", "")
	align := "l"
	if k.number {
		align = "r"
	}
	switch ha {
	case "center", "centerContinuous", "distributed":
		align = "ctr"
	case "right":
		align = "r"
	case "left":
		align = "l"
	}
	vertical := rot == "255"
	wrap, _ := al.Attr("wrapText")
	color := sheetColorOr(font.Child("color"), c.th, "#000000")
	if color == "" {
		color = "#000000"
	}
	var lines []textLine
	for _, seg := range strings.Split(k.value, "\n") {
		pieces := []string{seg}
		if vertical {
			pieces = wrapped(seg, size, y1-y0-4)
		} else if wrap == "1" {
			pieces = wrapped(seg, size, x1-x0-6)
		}
		for _, piece := range pieces {
			lines = append(lines, textLine{text: piece, size: size, bold: font.Child("b") != nil, color: color, align: align})
		}
	}
	valign, ok := map[string]string{"top": "t", "center": "ctr", "bottom": "b"}[va]
	if !ok {
		valign = "ctr"
	}
	var out []string
	emitLines(&out, lines, rect{x0 + 3, y0 + 1, x1 - x0 - 6, y1 - y0 - 2}, valign, vertical)
	if rot != "" && rot != "0" && rot != "255" {
		deg := ooxml.Int(rot)
		if deg <= 90 {
			deg = -deg
		} else {
			deg -= 90
		}
		out = append(append([]string{`<g transform="rotate(` + strconv.Itoa(deg) + " " + f1((x0+x1)/2) + " " + f1((y0+y1)/2) + `)">`}, out...), "</g>")
	}
	return out
}

// anchored returns where an anchor of the drawing puts what it holds; nil for an anchor that names no cell.
func (s *sheet) anchored(an *ooxml.Node) *rect {
	corner := func(e *ooxml.Node) (x, y float64) {
		n := func(name string) int { return ooxml.Int(e.MustChild(name).Text) }
		col, row := n("col"), n("row")
		if col < 0 || row < 0 {
			ooxml.Fail("an anchor names column %d, row %d", col, row)
		}
		x, y = s.xs[min(col, len(s.xs)-1)], s.ys[min(row, len(s.ys)-1)]
		if col >= len(s.xs) {
			x = s.xs[len(s.xs)-1] + float64(float64(col-len(s.xs)+1)*s.defaultW)
		}
		if row >= len(s.ys) {
			y = s.ys[len(s.ys)-1] + float64(float64(row-len(s.ys)+1)*s.defaultH)
		}
		return x + float64(n("colOff"))/ooxml.EMU, y + float64(n("rowOff"))/ooxml.EMU
	}
	switch an.Local {
	case "twoCellAnchor":
		ax, ay := corner(an.MustChild("from"))
		bx, by := corner(an.MustChild("to"))
		return &rect{ax, ay, bx - ax, by - ay}
	case "oneCellAnchor":
		ax, ay := corner(an.MustChild("from"))
		ext := an.MustChild("ext")
		return &rect{ax, ay, float64(ooxml.Int(ext.Must("cx"))) / ooxml.EMU, float64(ooxml.Int(ext.Must("cy"))) / ooxml.EMU}
	}
	return nil
}

// BorderWidth returns the stroke width a border style is drawn with.
func BorderWidth(style string) float64 {
	if w, ok := borderWidths[style]; ok {
		return ooxml.Float(w)
	}
	return 1
}
