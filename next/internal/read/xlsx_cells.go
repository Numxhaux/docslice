package read

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/ooxml"
	"github.com/marromugi/docslice/internal/pytext"
)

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

// book is what the cells of every sheet are read with.
type book struct {
	borders, xfs []*ooxml.Node
	formats      map[int]string // the number formats the workbook defines, by id
	digit        float64        // width of a digit in the default font
	base         time.Time      // the day a date's serial number counts from
	shared       []string
}

func (x *xlsx) book() *book {
	st := x.z.Tree("xl/styles.xml")
	fonts := st.Find(ooxml.X, "fonts").Kids()
	b := &book{borders: st.Find(ooxml.X, "borders").Kids(), xfs: st.Find(ooxml.X, "cellXfs").Kids(), formats: map[int]string{}, digit: 8}
	for _, n := range st.All(ooxml.X, "numFmt") {
		b.formats[ooxml.Int(n.Must("numFmtId"))] = n.AttrOr("formatCode", "")
	}
	if len(fonts) == 0 {
		ooxml.Fail("the workbook's styles list no font")
	}
	switch strings.ToLower(fonts[0].Child("name").AttrOr("val", "")) {
	case "calibri", "arial", "aptos narrow":
		b.digit = 7
	}
	b.base = time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
	if v, _ := x.z.Tree("xl/workbook.xml").Find(ooxml.X, "workbookPr").Attr("date1904"); v == "1" {
		b.base = time.Date(1904, 1, 1, 0, 0, 0, 0, time.UTC)
	}
	b.shared = sharedStrings(x.z)
	return b
}

func sharedStrings(z *ooxml.Zip) []string {
	if !z.Has("xl/sharedStrings.xml") {
		return nil
	}
	var out []string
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
		out = append(out, b.String())
	}
	return out
}

func (x *xlsx) cells(s sheet) *model.Cells {
	b := x.book()
	ws := x.z.Tree(s.part)
	c := &model.Cells{Name: s.name, Hidden: s.hidden, RowHeights: map[int]float64{}, RowHeight: 18, ColWidth: 8*b.digit + 8}
	sizes(c, ws, b.digit)
	data := ws.Find(ooxml.X, "sheetData")
	if data == nil {
		ooxml.Fail("%s has no sheetData", s.part)
	}
	lastR, lastC := 0, 0
	for _, row := range data.Children {
		r := ooxml.Int(row.Must("r")) - 1
		if v, _ := row.Attr("hidden"); v == "1" {
			c.RowHeights[r] = 0
		} else if ht := row.AttrOr("ht", ""); ht != "" {
			c.RowHeights[r] = ooxml.Float(ht) * pt
		}
		for _, el := range row.Children {
			if col, used := b.cell(c, el, r); used {
				lastR, lastC = max(lastR, r), max(lastC, col)
			}
		}
	}
	c.Xs, c.Ys = runningEdges(c.WidthOf, lastC+2), runningEdges(c.HeightOf, lastR+2)
	for _, m := range ws.Find(ooxml.X, "mergeCells").Kids() {
		first, last, _ := strings.Cut(m.Must("ref"), ":")
		if last == "" {
			last = first
		}
		c.Merged.Set(cellAt(first), cellAt(last))
	}
	return c
}

// sizes sets the default row height and column width, and the widths of the columns, that the sheet gives.
func sizes(c *model.Cells, ws *ooxml.Node, digit float64) {
	if fp := ws.Find(ooxml.X, "sheetFormatPr"); fp != nil {
		c.RowHeight = ooxml.Float(fp.AttrOr("defaultRowHeight", "13.5")) * pt
		if w := fp.AttrOr("defaultColWidth", ""); w != "" {
			c.ColWidth = math.RoundToEven(ooxml.Float(w) * digit)
		}
	}
	for _, col := range ws.Find(ooxml.X, "cols").Kids() {
		w := 0.0
		if v, _ := col.Attr("hidden"); v != "1" {
			w = math.RoundToEven(ooxml.Float(col.AttrOr("width", "8.38")) * digit)
		}
		c.ColWidths = append(c.ColWidths, model.ColWidth{First: ooxml.Int(col.Must("min")) - 1, Last: ooxml.Int(col.Must("max")) - 1, Width: w})
	}
}

// style returns entry i of one of the workbook's lists of styles.
func style(list []*ooxml.Node, i int, what string) *ooxml.Node {
	if i < 0 || i >= len(list) {
		ooxml.Fail("the workbook's styles have no %s %d", what, i)
	}
	return list[i]
}

// cell reads a cell's text and borders into c, and returns its column and whether it has a value or a border.
func (b *book) cell(c *model.Cells, el *ooxml.Node, row int) (col int, used bool) {
	col = model.ColIndex(el.Must("r"))
	xf := style(b.xfs, ooxml.Int(el.AttrOr("s", "0")), "cell format")
	val := b.value(el, xf)
	sides := borderSides(style(b.borders, ooxml.Int(xf.AttrOr("borderId", "0")), "border"))
	key := model.Cell{Row: row, Col: col}
	if sides != (model.Sides{}) {
		c.Border.Set(key, sides)
	}
	if text := pytext.Strip(val); text != "" {
		c.Text.Set(key, text)
	}
	return col, val != "" || sides != (model.Sides{})
}

// value returns a cell's value as the sheet shows it.
func (b *book) value(el, xf *ooxml.Node) string {
	v := el.Find(ooxml.X, "v")
	t, typed := el.Attr("t")
	switch {
	case t == "s" && v != nil:
		i := ooxml.Int(v.Text)
		if i < 0 || i >= len(b.shared) {
			ooxml.Fail("the workbook has no shared string %d", i)
		}
		return b.shared[i]
	case t == "inlineStr":
		val := ""
		for _, tt := range el.All(ooxml.X, "t") {
			val += tt.Text
		}
		return val
	case v != nil && v.Text != "":
		if typed && t != "n" {
			return v.Text
		}
		return b.number(v.Text, xf)
	}
	return ""
}

// number returns a number as the sheet shows it: a date as a date, a long fraction to 15 digits.
func (b *book) number(val string, xf *ooxml.Node) string {
	format := ooxml.Int(xf.AttrOr("numFmtId", "0"))
	code, coded := b.formats[format]
	if shown, ok := date(val, format, code, coded, b.base); ok && shown != "" {
		return shown
	}
	if longFraction.MatchString(val) { // 2.2799999999999998 in the file is 2.28 in the sheet
		return strconv.FormatFloat(ooxml.Float(val), 'g', 15, 64)
	}
	return val
}

// borderSides returns the style of each side a border rules.
func borderSides(border *ooxml.Node) model.Sides {
	side := func(name string) string { v, _ := border.Find(ooxml.X, name).Attr("style"); return v }
	return model.Sides{Left: side("left"), Right: side("right"), Top: side("top"), Bottom: side("bottom")}
}

// runningEdges returns n+1 edges from 0, each the one before plus the size of the column or row between them.
func runningEdges(size func(int) float64, n int) []float64 {
	out := []float64{0}
	for i := 0; i < n; i++ {
		out = append(out, out[i]+size(i))
	}
	return out
}

// cellAt returns the cell a reference such as "AB12" names.
func cellAt(ref string) model.Cell {
	digits := strings.Map(func(ch rune) rune {
		if unicode.IsDigit(ch) {
			return ch
		}
		return -1
	}, ref)
	return model.Cell{Row: ooxml.Int(digits) - 1, Col: model.ColIndex(ref)}
}
