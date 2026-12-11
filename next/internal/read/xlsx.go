package read

import (
	"math"

	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/ooxml"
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

func (x *xlsx) Image(name string) ([]byte, bool, error) { return media(x.z, "xl/media/", name) }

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
	x.over(s.part, pg, func(an *ooxml.Node) (model.Box, bool) { return anchorBox(c, an) })
	stretch(c, pg)
	pg.Width, pg.Height = c.Xs[len(c.Xs)-1], c.Ys[len(c.Ys)-1]
	return pg, nil
}

// stretch adds columns and rows to the cells until they reach past every shape and line over them.
func stretch(c *model.Cells, pg *model.Page) {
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
	for c.Xs[len(c.Xs)-1] < right {
		c.Xs = append(c.Xs, c.Xs[len(c.Xs)-1]+or1(c.WidthOf(len(c.Xs)-1)))
	}
	for c.Ys[len(c.Ys)-1] < bottom {
		c.Ys = append(c.Ys, c.Ys[len(c.Ys)-1]+or1(c.HeightOf(len(c.Ys)-1)))
	}
}

// SheetNumber returns the number of the workbook's sheet called name, or 0 when it has none.
func SheetNumber(file, name string) (n int, err error) {
	defer ooxml.Caught(&err)
	z, err := ooxml.Open(file)
	if err != nil {
		return 0, err
	}
	defer z.Close()
	for i, s := range (&xlsx{z}).sheets() {
		if s.name == name {
			return i + 1, nil
		}
	}
	return 0, nil
}

// RangeBox returns the place of the cells r1..r2, c1..c2, also beyond the cells in use.
func RangeBox(c *model.Cells, r1, c1, r2, c2 int) model.Box {
	x0, y0 := edge(c, c1, r1)
	x1, y1 := edge(c, c2+1, r2+1)
	return model.Box{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}
