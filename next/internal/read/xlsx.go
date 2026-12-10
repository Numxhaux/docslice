package read

import (
	"math"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/ooxml"
	"github.com/marromugi/docslice/internal/pytext"
)

// xlsx reads a sheet's materials from its XML: the cells, and the shapes, lines, pictures and charts that lie over them.
type xlsx struct{ z *ooxml.Zip }

func openXlsx(file string) (Reader, error) {
	z, err := ooxml.Open(file)
	if err != nil {
		return nil, err
	}
	return &xlsx{z}, nil
}

func (x *xlsx) Close() error { return x.z.Close() }

const pt = 96.0 / 72

// eraFormats are the built-in formats of the Japanese locale that write the era.
var eraFormats = map[int]bool{27: true, 28: true, 29: true, 36: true, 50: true, 51: true, 54: true, 57: true, 58: true}

var eras = []struct {
	since time.Time
	name  string
}{
	{time.Date(2019, 5, 1, 0, 0, 0, 0, time.UTC), "令和"},
	{time.Date(1989, 1, 8, 0, 0, 0, 0, time.UTC), "平成"},
	{time.Date(1926, 12, 25, 0, 0, 0, 0, time.UTC), "昭和"},
}

type sheet struct {
	name, part        string
	hidden, chartOnly bool
}

// sheets returns the workbook's sheets in its order.
func (x *xlsx) sheets() []sheet {
	rels := x.z.RelsOf("xl/workbook.xml")
	var out []sheet
	for _, s := range x.z.Tree("xl/workbook.xml").Find(ooxml.X, "sheets").Kids() {
		rid, _ := s.AttrNS(ooxml.R, "id")
		rel, ok := rels.ByID(rid)
		if !ok {
			ooxml.Fail("sheet %q is not among the workbook's parts", s.AttrOr("name", ""))
		}
		out = append(out, sheet{name: s.Must("name"), part: rel.Target, hidden: s.AttrOr("state", "visible") != "visible", chartOnly: rel.Kind == "chartsheet"})
	}
	return out
}

func (x *xlsx) Count() (n int, err error) {
	defer ooxml.Caught(&err)
	return len(x.sheets()), nil
}

func (x *xlsx) Titles() (out []string, err error) {
	defer ooxml.Caught(&err)
	out = []string{}
	for _, s := range x.sheets() {
		if s.hidden {
			s.name += "（非表示）"
		}
		out = append(out, s.name)
	}
	return out, nil
}

func (x *xlsx) Hidden() (out []int, err error) {
	defer ooxml.Caught(&err)
	for i, s := range x.sheets() {
		if s.hidden {
			out = append(out, i+1)
		}
	}
	return out, nil
}

func (x *xlsx) Image(name string) (data []byte, ok bool, err error) {
	defer ooxml.Caught(&err)
	full := "xl/media/" + path.Base(name)
	if !x.z.Has(full) {
		return nil, false, nil
	}
	return x.z.Read(full), true, nil
}

var (
	quotedInFormat = regexp.MustCompile(`"[^"]*"|\[[^\]]*\]|\\.`)
	dateLetter     = regexp.MustCompile(`(?i)[ymdge]`)
	longFraction   = regexp.MustCompile(`^-?\d+\.\d{12,}$`)
)

// date returns a date cell as the sheet shows it, and whether the format is a date's. The file keeps a number and a format.
func date(serial string, format int, code string, coded bool, base time.Time) (string, bool) {
	bare := quotedInFormat.ReplaceAllString(code, "")
	builtIn := 14 <= format && format <= 17 || 27 <= format && format <= 31 || format == 36 || 50 <= format && format <= 58
	if !builtIn && !(coded && dateLetter.MatchString(bare)) {
		return "", false
	}
	f, err := strconv.ParseFloat(strings.TrimSpace(serial), 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || math.Abs(f) >= 1e9 {
		return "", false
	}
	d := base.AddDate(0, 0, int(f))
	if d.Year() < 1 || d.Year() > 9999 {
		return "", false
	}
	if strings.Contains(strings.ToLower(bare), "g") || eraFormats[format] {
		for _, era := range eras {
			if !d.Before(era.since) {
				return era.name + strconv.Itoa(d.Year()-era.since.Year()+1) + "年" + strconv.Itoa(int(d.Month())) + "月" + strconv.Itoa(d.Day()) + "日", true
			}
		}
	}
	return d.Format("2006-01-02"), true
}

// round rounds to the nearest whole number, a half to the even one.
func round(f float64) float64 { return math.RoundToEven(f) }

func (x *xlsx) cells(s sheet) *model.Cells {
	z := x.z
	st := z.Tree("xl/styles.xml")
	fonts, borders, xfs := st.Find(ooxml.X, "fonts").Kids(), st.Find(ooxml.X, "borders").Kids(), st.Find(ooxml.X, "cellXfs").Kids()
	custom := map[int]string{}
	for _, n := range st.All(ooxml.X, "numFmt") {
		custom[ooxml.Int(n.Must("numFmtId"))] = n.AttrOr("formatCode", "")
	}
	if len(fonts) == 0 {
		ooxml.Fail("the workbook's styles list no font")
	}
	digit := 8.0 // width of a digit in the default font
	switch strings.ToLower(fonts[0].Child("name").AttrOr("val", "")) {
	case "calibri", "arial", "aptos narrow":
		digit = 7
	}
	base := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
	if v, _ := z.Tree("xl/workbook.xml").Find(ooxml.X, "workbookPr").Attr("date1904"); v == "1" {
		base = time.Date(1904, 1, 1, 0, 0, 0, 0, time.UTC)
	}
	var shared []string
	if z.Has("xl/sharedStrings.xml") {
		for _, si := range z.Tree("xl/sharedStrings.xml").Children {
			var b strings.Builder
			for _, r := range si.Children {
				switch r.Local {
				case "t":
					b.WriteString(r.Text)
				case "r":
					for _, t := range r.FindAll(ooxml.X, "t") {
						b.WriteString(t.Text)
					}
				}
			}
			shared = append(shared, b.String())
		}
	}
	ws := z.Tree(s.part)
	c := &model.Cells{Name: s.name, Hidden: s.hidden, RowHeights: map[int]float64{}, RowHeight: 18, ColWidth: 8*digit + 8}
	if fp := ws.Find(ooxml.X, "sheetFormatPr"); fp != nil {
		c.RowHeight = ooxml.Float(fp.AttrOr("defaultRowHeight", "13.5")) * pt
		if w := fp.AttrOr("defaultColWidth", ""); w != "" {
			c.ColWidth = round(ooxml.Float(w) * digit)
		}
	}
	for _, col := range ws.Find(ooxml.X, "cols").Kids() {
		w := 0.0
		if v, _ := col.Attr("hidden"); v != "1" {
			w = round(ooxml.Float(col.AttrOr("width", "8.38")) * digit)
		}
		c.ColWidths = append(c.ColWidths, model.ColWidth{First: ooxml.Int(col.Must("min")) - 1, Last: ooxml.Int(col.Must("max")) - 1, Width: w})
	}
	at := func(xfs []*ooxml.Node, i int, what string) *ooxml.Node {
		if i < 0 || i >= len(xfs) {
			ooxml.Fail("the workbook's styles have no %s %d", what, i)
		}
		return xfs[i]
	}
	lastR, lastC := 0, 0
	data := ws.Find(ooxml.X, "sheetData")
	if data == nil {
		ooxml.Fail("%s has no sheetData", s.part)
	}
	for _, row := range data.Children {
		r := ooxml.Int(row.Must("r")) - 1
		if v, _ := row.Attr("hidden"); v == "1" {
			c.RowHeights[r] = 0
		} else if ht := row.AttrOr("ht", ""); ht != "" {
			c.RowHeights[r] = ooxml.Float(ht) * pt
		}
		for _, cell := range row.Children {
			ci := model.ColIndex(cell.Must("r"))
			v := cell.Find(ooxml.X, "v")
			t, typed := cell.Attr("t")
			xf := at(xfs, ooxml.Int(cell.AttrOr("s", "0")), "cell format")
			val := ""
			switch {
			case t == "s" && v != nil:
				i := ooxml.Int(v.Text)
				if i < 0 || i >= len(shared) {
					ooxml.Fail("the workbook has no shared string %d", i)
				}
				val = shared[i]
			case t == "inlineStr":
				for _, tt := range cell.All(ooxml.X, "t") {
					val += tt.Text
				}
			case v != nil && v.Text != "":
				val = v.Text
				if !typed || t == "n" {
					format := ooxml.Int(xf.AttrOr("numFmtId", "0"))
					code, coded := custom[format]
					if shown, ok := date(val, format, code, coded, base); ok && shown != "" {
						val = shown
					} else if longFraction.MatchString(val) { // 2.2799999999999998 in the file is 2.28 in the sheet
						val = strconv.FormatFloat(ooxml.Float(val), 'g', 15, 64)
					}
				}
			}
			b := at(borders, ooxml.Int(xf.AttrOr("borderId", "0")), "border")
			side := func(name string) string { v, _ := b.Find(ooxml.X, name).Attr("style"); return v }
			sides := model.Sides{Left: side("left"), Right: side("right"), Top: side("top"), Bottom: side("bottom")}
			key := model.Cell{Row: r, Col: ci}
			if sides != (model.Sides{}) {
				c.Border.Set(key, sides)
			}
			if text := pytext.Strip(val); text != "" {
				c.Text.Set(key, text)
			}
			if val != "" || sides != (model.Sides{}) {
				lastR, lastC = max(lastR, r), max(lastC, ci)
			}
		}
	}
	c.Xs, c.Ys = []float64{0}, []float64{0}
	for i := 0; i < lastC+2; i++ {
		c.Xs = append(c.Xs, c.Xs[len(c.Xs)-1]+c.WidthOf(i))
	}
	for i := 0; i < lastR+2; i++ {
		c.Ys = append(c.Ys, c.Ys[len(c.Ys)-1]+c.HeightOf(i))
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
		c.Merged.Set(corner(a), corner(b))
	}
	return c
}

// edge returns the left of column col and the top of row row, also beyond the cells in use.
func edge(c *model.Cells, col, row int) (x, y float64) {
	if col < len(c.Xs) {
		x = c.Xs[col]
	} else {
		sum := 0.0
		for i := len(c.Xs) - 1; i < col; i++ {
			sum += c.WidthOf(i)
		}
		x = c.Xs[len(c.Xs)-1] + sum
	}
	if row < len(c.Ys) {
		y = c.Ys[row]
	} else {
		sum := 0.0
		for i := len(c.Ys) - 1; i < row; i++ {
			sum += c.HeightOf(i)
		}
		y = c.Ys[len(c.Ys)-1] + sum
	}
	return x, y
}

// quarterTurned reports whether an xfrm turns its shape onto its side: the anchor then holds the turned outline.
func quarterTurned(xfrm *ooxml.Node) bool {
	turns := int(round(float64(ooxml.Int(xfrm.AttrOr("rot", "0"))) / 60000))
	return ((turns%180)+180)%180 == 90
}

func upright(box model.Box) model.Box {
	return model.Box{X: box.X + box.W/2 - box.H/2, Y: box.Y + box.H/2 - box.W/2, W: box.H, H: box.W}
}

// over reads the drawing of a sheet: each anchored thing, with the box its anchor gives.
func (x *xlsx) over(part string, pg *model.Page, place func(anchor *ooxml.Node) (model.Box, bool)) {
	z := x.z
	dr := z.RelsOf(part).First("drawing")
	if dr == "" {
		return
	}
	images := map[string]string{}
	for _, r := range z.RelsOf(dr) {
		if r.Kind == "image" {
			images[r.ID] = path.Base(r.Target)
		}
	}
	// box is the anchor's for what the anchor holds itself, and absent for what lies in a group.
	var walk func(el *ooxml.Node, m ooxml.Map, top string, box model.Box, anchored bool)
	walk = func(el *ooxml.Node, m ooxml.Map, top string, box model.Box, anchored bool) {
		rawID, hasID := ooxml.Ident(el)
		if el.Local == "grpSp" {
			xf := el.Child("grpSpPr").Child("xfrm")
			ok := anchored
			if !anchored {
				if xf != nil {
					box, ok = m.Box(xf)
				}
			} else if xf != nil && quarterTurned(xf) {
				box = upright(box)
			}
			if xf == nil || !ok {
				return
			}
			if top == "" {
				top = rawID
			}
			inner := m.Inside(xf, box)
			for _, c := range el.Children {
				walk(c, inner, top, model.Box{}, false)
			}
			return
		}
		switch el.Local {
		case "sp", "cxnSp", "pic", "graphicFrame":
		default:
			return
		}
		id := rawID
		if !hasID {
			id = "None"
		}
		sp := el.Child("spPr")
		xf := sp.Child("xfrm")
		if sp == nil {
			xf = el.Child("xfrm")
		}
		ok := anchored
		if !anchored {
			if xf != nil {
				box, ok = m.Box(xf)
			}
		} else if xf != nil && quarterTurned(xf) {
			box = upright(box)
		}
		if !ok {
			return
		}
		switch el.Local {
		case "graphicFrame":
			geometry := ""
			if el.Within(ooxml.C, "chart") != nil {
				geometry = "chart"
			}
			pg.Shapes = append(pg.Shapes, model.Shape{ID: id, Box: box, Kind: model.KindPicture, Group: top, Geometry: geometry})
			return
		case "pic":
			embed, _ := el.Within(ooxml.A, "blip").AttrNS(ooxml.R, "embed")
			pg.Shapes = append(pg.Shapes, model.Shape{ID: id, Box: box, Kind: model.KindPicture, Group: top, Image: images[embed]})
			return
		}
		geometry, geom := ooxml.Geometry(sp)
		if el.Local == "cxnSp" || ooxml.IsLineGeometry(geometry) {
			pg.Lines = append(pg.Lines, ooxml.LineOf(el, sp, xf, geom, id, box, geometry, top))
			return
		}
		var paras []ooxml.Para
		if tx := el.Child("txBody"); tx != nil {
			paras = ooxml.Paragraphs(tx)
		}
		text := strings.Join(ooxml.Texts(paras), "\n")
		filled, outlined := ooxml.Drawn(el, sp)
		pg.Shapes = append(pg.Shapes, model.Shape{ID: id, Box: box, Kind: model.KindShape, Text: text, Geometry: geometry, Group: top,
			FrameOnly: text != "" && !filled && !outlined})
		for _, para := range paras {
			pg.Paragraphs = append(pg.Paragraphs, model.Paragraph{Frame: box, Text: para.Text, Level: para.Level, Owner: id})
		}
	}
	for _, an := range z.Tree(dr).Children {
		if box, ok := place(an); ok {
			for _, el := range an.Children {
				walk(el, ooxml.Page(), "", box, true)
			}
		}
	}
}

func (x *xlsx) Page(number int) (pg *model.Page, err error) {
	defer ooxml.Caught(&err)
	sheets := x.sheets()
	if number < 1 || number > len(sheets) {
		return nil, NoPage{"sheet", number, len(sheets)}
	}
	s := sheets[number-1]
	if s.chartOnly { // no cells: the chart fills the sheet
		pg = &model.Page{Number: number, Width: 960, Height: 600, Name: s.name}
		x.over(s.part, pg, func(*ooxml.Node) (model.Box, bool) { return model.Box{W: 960, H: 600}, true })
		return pg, nil
	}
	c := x.cells(s)
	pg = &model.Page{Number: number, Name: s.name, Cells: c}
	corner := func(e *ooxml.Node) (float64, float64) {
		num := func(name string) int { return ooxml.Int(mustChild(e, name).Text) }
		ex, ey := edge(c, num("col"), num("row"))
		return ex + float64(num("colOff"))/ooxml.EMU, ey + float64(num("rowOff"))/ooxml.EMU
	}
	x.over(s.part, pg, func(an *ooxml.Node) (model.Box, bool) {
		switch an.Local {
		case "twoCellAnchor":
			ax, ay := corner(mustChild(an, "from"))
			bx, by := corner(mustChild(an, "to"))
			return model.Box{X: ax, Y: ay, W: bx - ax, H: by - ay}, true
		case "oneCellAnchor":
			ax, ay := corner(mustChild(an, "from"))
			ext := mustChild(an, "ext")
			return model.Box{X: ax, Y: ay, W: float64(ooxml.Int(ext.Must("cx"))) / ooxml.EMU, H: float64(ooxml.Int(ext.Must("cy"))) / ooxml.EMU}, true
		}
		return model.Box{}, false
	})
	right, bottom := c.Xs[len(c.Xs)-1], c.Ys[len(c.Ys)-1]
	for _, sh := range pg.Shapes {
		right, bottom = math.Max(right, sh.Box.Right()), math.Max(bottom, sh.Box.Bottom())
	}
	for _, ln := range pg.Lines {
		right, bottom = math.Max(right, ln.Box.Right()), math.Max(bottom, ln.Box.Bottom())
	}
	or1 := func(f float64) float64 {
		if f == 0 {
			return 1
		}
		return f
	}
	for c.Xs[len(c.Xs)-1] < right { // things may lie beyond the cells in use
		c.Xs = append(c.Xs, c.Xs[len(c.Xs)-1]+or1(c.WidthOf(len(c.Xs)-1)))
	}
	for c.Ys[len(c.Ys)-1] < bottom {
		c.Ys = append(c.Ys, c.Ys[len(c.Ys)-1]+or1(c.HeightOf(len(c.Ys)-1)))
	}
	pg.Width, pg.Height = c.Xs[len(c.Xs)-1], c.Ys[len(c.Ys)-1]
	return pg, nil
}

func mustChild(n *ooxml.Node, local string) *ooxml.Node {
	c := n.Child(local)
	if c == nil {
		ooxml.Fail("<%s> has no <%s>", n.Local, local)
	}
	return c
}
