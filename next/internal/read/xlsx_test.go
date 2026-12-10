package read_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/read"
)

// The expected pages are what the first implementation's reader gives for testdata/book.

func openBook(t *testing.T, replace ...map[string]string) read.Reader {
	t.Helper()
	r, err := read.Open(zipDir(t, "book", ".xlsx", replace...))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close() })
	return r
}

func TestXlsxCountTitlesHidden(t *testing.T) {
	r := openBook(t)
	if n, err := r.Count(); err != nil || n != 3 {
		t.Errorf("Count() = %d, %v; want 3", n, err)
	}
	if got, err := r.Titles(); err != nil || !slices.Equal(got, []string{"Data", "Secret（非表示）", "Chart1"}) {
		t.Errorf("Titles() = %q, %v", got, err)
	}
	if got, err := r.Hidden(); err != nil || !slices.Equal(got, []int{2}) {
		t.Errorf("Hidden() = %v, %v; want [2]", got, err)
	}
	_, err := r.Page(4)
	var np read.NoPage
	if !errors.As(err, &np) || np != (read.NoPage{Kind: "sheet", Number: 4, Count: 3}) {
		t.Errorf("Page(4) error = %v", err)
	}
	if data, ok, err := r.Image("image1.png"); err != nil || !ok || string(data) != "pixels" {
		t.Errorf("Image(image1.png) = %q, %v, %v", data, ok, err)
	}
}

type cellText struct {
	Row, Col int
	Text     string
}

func texts(c *model.Cells) []cellText {
	var out []cellText
	for _, k := range c.Text.Keys() {
		v, _ := c.Text.Get(k)
		out = append(out, cellText{k.Row, k.Col, v})
	}
	return out
}

func TestXlsxCells(t *testing.T) {
	pg, err := openBook(t).Page(1)
	if err != nil {
		t.Fatal(err)
	}
	c := pg.Cells
	if c == nil {
		t.Fatal("no cells")
	}
	if c.Name != "Data" || c.Hidden || pg.Name != "Data" {
		t.Errorf("Name, Hidden = %q, %v", c.Name, c.Hidden)
	}
	want := []cellText{
		{0, 0, "見出し"}, {0, 1, "inline"}, {0, 2, "2.28"}, {0, 3, "2023-03-15"}, {0, 4, "令和5年3月15日"}, {0, 5, "昭和62年8月11日"},
		{0, 6, "5"}, {0, 7, "formula text"}, {0, 8, "1"}, {0, 9, "#DIV/0!"},
		{1, 1, "Rich text"}, {1, 2, "padded & spaced"}, {1, 4, "昭和62年8月11日"}, {1, 5, "1927-05-18"}, {1, 6, "平成29年9月22日"},
		{2, 0, "7"}, {3, 1, "-0.1"}, {3, 2, "0.125"},
	}
	if got := texts(c); !slices.Equal(got, want) {
		t.Errorf("text:\n got %v\nwant %v", got, want)
	}
	if !slices.Equal(c.Border.Keys(), []model.Cell{{Row: 1, Col: 0}}) {
		t.Errorf("border cells = %v", c.Border.Keys())
	}
	if s, _ := c.Border.Get(model.Cell{Row: 1, Col: 0}); s != (model.Sides{Left: "thin", Bottom: "double"}) {
		t.Errorf("border of A2 = %+v", s)
	}
	if !slices.Equal(c.Merged.Keys(), []model.Cell{{Row: 4, Col: 0}, {Row: 4, Col: 4}}) {
		t.Errorf("merged = %v", c.Merged.Keys())
	}
	if end, _ := c.Merged.Get(model.Cell{Row: 4, Col: 0}); end != (model.Cell{Row: 5, Col: 2}) {
		t.Errorf("A5 merged to %v", end)
	}
	if end, _ := c.Merged.Get(model.Cell{Row: 4, Col: 4}); end != (model.Cell{Row: 4, Col: 4}) {
		t.Errorf("E5 merged to %v", end)
	}
	// Column D is 12.5 digits of 7 px, 87.5 rounded to even; E is 3.5 digits, 24.5 rounded to even. The page
	// stretches to a line anchored beyond the cells in use.
	if want := []float64{0, 70, 70, 70, 158, 182, 189, 253, 317, 381, 445, 509, 573, 637}; !slices.Equal(c.Xs, want) {
		t.Errorf("Xs = %v, want %v", c.Xs, want)
	}
	if want := []float64{0, 40, 60, 60, 70, 90, 110, 130, 150, 170, 190, 210, 230, 250, 270, 290, 310, 330, 350, 370, 390, 410}; !slices.Equal(c.Ys, want) {
		t.Errorf("Ys = %v, want %v", c.Ys, want)
	}
	if pg.Width != 637 || pg.Height != 410 {
		t.Errorf("size = %v x %v", pg.Width, pg.Height)
	}
}

func TestXlsxOverTheCells(t *testing.T) {
	pg, err := openBook(t).Page(1)
	if err != nil {
		t.Fatal(err)
	}
	want := &model.Page{
		Number: 1, Width: 637, Height: 410, Name: "Data", Cells: pg.Cells,
		Paragraphs: []model.Paragraph{
			{Frame: box(10, 40, 60, 40), Text: "Step 1", Owner: "2"},
			{Frame: box(10, 40, 60, 40), Text: "detail", Level: 2, Owner: "2"},
			{Frame: box(5, 165, 60, 70), Text: "Side", Owner: "5"},
			{Frame: box(189, 0, 64, 30), Text: "Yes", Owner: "7"},
		},
		Shapes: []model.Shape{
			{ID: "2", Box: box(10, 40, 60, 40), Kind: model.KindShape, Text: "Step 1\ndetail", Geometry: "flowChartProcess"},
			{ID: "3", Box: box(158, 0, 100, 50), Kind: model.KindPicture, Image: "image1.png"},
			{ID: "4", Box: box(70, 70, 88, 80), Kind: model.KindPicture, Geometry: "chart"},
			{ID: "5", Box: box(5, 165, 60, 70), Kind: model.KindShape, Text: "Side", Geometry: "rect", FrameOnly: true}, // turned onto its side within its anchor
			{ID: "7", Box: box(189, 0, 64, 30), Kind: model.KindShape, Text: "Yes", Geometry: "ellipse", Group: "6"},
			{ID: "None", Box: box(189, 30, 32, 30), Kind: model.KindShape, Geometry: "rect", Group: "6"},
		},
		Lines: []model.Line{
			{ID: "8", Box: box(253, 0, 64, 60), Ends: [2]model.Point{pt(253, 60), pt(317, 0)}, Path: []model.Point{pt(253, 60), pt(317, 60), pt(317, 0)},
				Connects: [2]string{"7", ""}, Arrow: [2]bool{false, true}, Group: "6"},
			{ID: "10", Box: box(574, 390, 10, 10), Ends: [2]model.Point{pt(574, 390), pt(584, 400)}, Path: []model.Point{pt(574, 390), pt(584, 400)}},
		},
	}
	comparePages(t, pg, want)
}

func TestXlsxHiddenSheet(t *testing.T) {
	pg, err := openBook(t).Page(2)
	if err != nil {
		t.Fatal(err)
	}
	c := pg.Cells
	if !c.Hidden || c.Text.Len() != 0 || !slices.Equal(c.Xs, []float64{0, 63, 126}) || !slices.Equal(c.Ys, []float64{0, 18, 36}) {
		t.Errorf("hidden sheet: hidden %v, %d texts, Xs %v, Ys %v", c.Hidden, c.Text.Len(), c.Xs, c.Ys)
	}
}

func TestXlsxChartSheet(t *testing.T) {
	pg, err := openBook(t).Page(3)
	if err != nil {
		t.Fatal(err)
	}
	comparePages(t, pg, &model.Page{Number: 3, Width: 960, Height: 600, Name: "Chart1",
		Shapes: []model.Shape{{ID: "2", Box: box(0, 0, 960, 600), Kind: model.KindPicture, Geometry: "chart"}}})
}

func TestXlsxDate1904(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "book", "xl", "workbook.xml"))
	if err != nil {
		t.Fatal(err)
	}
	wb := strings.Replace(string(data), "<workbookPr/>", `<workbookPr date1904="1"/>`, 1)
	pg, err := openBook(t, map[string]string{"xl/workbook.xml": wb}).Page(1)
	if err != nil {
		t.Fatal(err)
	}
	for cell, want := range map[model.Cell]string{{Row: 0, Col: 3}: "2027-03-16", {Row: 0, Col: 4}: "令和9年3月16日", {Row: 0, Col: 5}: "平成3年8月12日",
		{Row: 1, Col: 5}: "1931-05-19", {Row: 1, Col: 6}: "令和3年9月23日"} {
		if got, _ := pg.Cells.Text.Get(cell); got != want {
			t.Errorf("%v = %q, want %q", cell, got, want)
		}
	}
}

func TestXlsxWithoutSharedStrings(t *testing.T) {
	sheet := `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData><row r="2"><c r="C2"><v>1</v></c></row></sheetData></worksheet>`
	pg, err := openBook(t, map[string]string{"xl/sharedStrings.xml": "", "xl/worksheets/sheet1.xml": sheet, "xl/worksheets/_rels/sheet1.xml.rels": ""}).Page(1)
	if err != nil {
		t.Fatal(err)
	}
	if got := texts(pg.Cells); !reflect.DeepEqual(got, []cellText{{1, 2, "1"}}) {
		t.Errorf("text = %v", got)
	}
	if !slices.Equal(pg.Cells.Xs, []float64{0, 64, 128, 192, 256}) || !slices.Equal(pg.Cells.Ys, []float64{0, 18, 36, 54}) {
		t.Errorf("Xs %v, Ys %v", pg.Cells.Xs, pg.Cells.Ys)
	}
}

func TestXlsxMalformedIsAnError(t *testing.T) {
	sheet := func(cells string) string {
		return `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData><row r="1">` + cells + `</row></sheetData></worksheet>`
	}
	for name, replace := range map[string]map[string]string{
		"no shared string":   {"xl/worksheets/sheet1.xml": sheet(`<c r="A1" t="s"><v>9</v></c>`)},
		"no cell format":     {"xl/worksheets/sheet1.xml": sheet(`<c r="A1" s="99"><v>1</v></c>`)},
		"a number that isnt": {"xl/worksheets/sheet1.xml": sheet(`<c r="A1" s="x"><v>1</v></c>`)},
		"no sheetData":       {"xl/worksheets/sheet1.xml": `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"/>`},
		"no styles":          {"xl/styles.xml": ""},
		"not XML":            {"xl/worksheets/sheet1.xml": "<worksheet"},
	} {
		if _, err := openBook(t, replace).Page(1); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestOpenNamesTheFormatsItReads(t *testing.T) {
	for _, path := range []string{"notes.docx", "README"} {
		_, err := read.Open(path)
		if err == nil || !strings.Contains(err.Error(), ".pptx, .xlsx, .xlsm") {
			t.Errorf("Open(%q) error = %v", path, err)
		}
	}
	if _, err := read.Open(filepath.Join(t.TempDir(), "missing.xlsx")); err == nil {
		t.Error("Open of a missing file gave no error")
	}
}
