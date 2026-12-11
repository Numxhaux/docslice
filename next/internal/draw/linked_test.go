package draw

import (
	"archive/zip"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/read"
	"github.com/marromugi/docslice/internal/sheetfacts"
)

const (
	sheetNS = `xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`
	relNS   = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	xdrNS   = `xmlns:xdr="http://schemas.openxmlformats.org/drawingml/2006/spreadsheetDrawing" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" ` +
		`xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006"`
)

var onePixel, _ = base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==")

// linkedBook is a workbook whose sheet 1 has a linked picture of ref over B3:F6, and whose hidden sheet source
// holds a ruled row 5 between rows 4 and 6. saved is the picture's saved image, nil for none; wrapped puts the
// anchor in an mc:AlternateContent. change, when given, changes the parts before they are written.
type linkedBook struct {
	ref, source string
	saved       []byte
	wrapped     bool
	change      func(parts map[string]string)
}

func rels(inner string) string {
	return `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` + inner + `</Relationships>`
}

func anchorCell(tag string, col, row int) string {
	return fmt.Sprintf("<xdr:%s><xdr:col>%d</xdr:col><xdr:colOff>0</xdr:colOff><xdr:row>%d</xdr:row><xdr:rowOff>0</xdr:rowOff></xdr:%s>", tag, col, row, tag)
}

func textRow(r, style int, texts ...string) string {
	out := fmt.Sprintf(`<row r="%d">`, r)
	for i, t := range texts {
		out += fmt.Sprintf(`<c r="%c%d" s="%d" t="inlineStr"><is><t>%s</t></is></c>`, 'A'+i, r, style, t)
	}
	return out + "</row>"
}

func (b linkedBook) write(t *testing.T) string {
	t.Helper()
	source := b.source
	if source == "" {
		source = "素材"
	}
	amp := strings.NewReplacer("&", "&amp;").Replace
	blip, mediaRel := "<a:blip/>", ""
	if b.saved != nil {
		blip, mediaRel = `<a:blip r:embed="rId7"/>`, `<Relationship Id="rId7" Type="`+relNS+`/image" Target="../media/image1.png"/>`
	}
	anchor := `<xdr:twoCellAnchor>` + anchorCell("from", 1, 2) + anchorCell("to", 6, 6) +
		`<xdr:pic><xdr:nvPicPr><xdr:cNvPr id="5" name="p"/><xdr:cNvPicPr><a:extLst><a:ext uri="{84589F7E-364E-4c9e-8A38-B11213B215E9}">` +
		`<a14:cameraTool xmlns:a14="http://schemas.microsoft.com/office/drawing/2010/main" cellRange="` + amp(b.ref) + `" spid="_x0000_s1025"/>` +
		`</a:ext></a:extLst></xdr:cNvPicPr></xdr:nvPicPr><xdr:blipFill>` + blip + `</xdr:blipFill><xdr:spPr/></xdr:pic><xdr:clientData/></xdr:twoCellAnchor>`
	if b.wrapped {
		anchor = `<mc:AlternateContent><mc:Choice xmlns:a14="http://schemas.microsoft.com/office/drawing/2010/main" Requires="a14">` + anchor +
			`</mc:Choice><mc:Fallback/></mc:AlternateContent>`
	}
	parts := map[string]string{
		"xl/workbook.xml": `<workbook ` + sheetNS + `><sheets><sheet name="本文" sheetId="1" r:id="rId1"/><sheet name="` + amp(source) +
			`" sheetId="2" state="hidden" r:id="rId2"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": rels(`<Relationship Id="rId1" Type="` + relNS + `/worksheet" Target="worksheets/sheet1.xml"/>` +
			`<Relationship Id="rId2" Type="` + relNS + `/worksheet" Target="worksheets/sheet2.xml"/>`),
		"xl/worksheets/sheet1.xml":            `<worksheet ` + sheetNS + `><sheetData>` + textRow(1, 0, "本文") + `</sheetData><drawing r:id="rId1"/></worksheet>`,
		"xl/worksheets/_rels/sheet1.xml.rels": rels(`<Relationship Id="rId1" Type="` + relNS + `/drawing" Target="../drawings/drawing1.xml"/>`),
		"xl/drawings/_rels/drawing1.xml.rels": rels(mediaRel),
		"xl/drawings/drawing1.xml":            `<xdr:wsDr ` + xdrNS + `>` + anchor + `</xdr:wsDr>`,
		"xl/worksheets/sheet2.xml": `<worksheet ` + sheetNS + `><sheetData>` + textRow(4, 0, "上の行") + textRow(5, 1, "品目", "数量", "備考") +
			textRow(6, 0, "下の行") + `</sheetData></worksheet>`,
		"xl/styles.xml": `<styleSheet ` + sheetNS + `><fonts><font><name val="ＭＳ Ｐゴシック"/></font></fonts><fills><fill/></fills>` +
			`<borders><border/><border><left style="thick"/><right style="thin"/><top style="thin"/><bottom style="thin"/></border></borders>` +
			`<cellXfs><xf numFmtId="0" borderId="0"/><xf numFmtId="0" borderId="1"/></cellXfs></styleSheet>`,
	}
	if b.saved != nil {
		parts["xl/media/image1.png"] = string(b.saved)
	}
	if b.change != nil {
		b.change(parts)
	}
	path := filepath.Join(t.TempDir(), "linked.xlsx")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	for name, content := range parts {
		part, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()
	return path
}

func pageOf(t *testing.T, path string, number int) *model.Page {
	t.Helper()
	r, err := read.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	page, err := r.Page(number)
	if err != nil {
		t.Fatal(err)
	}
	return page
}

// drawn returns the drawing of sheet 1 of the book, and its page.
func (b linkedBook) drawn(t *testing.T, metafile func(part string) []byte) (string, *model.Page) {
	t.Helper()
	path := b.write(t)
	page := pageOf(t, path, 1)
	drawing, err := SheetSVG(path, page, metafile)
	if err != nil {
		t.Fatal(err)
	}
	return drawing, page
}

func linkedOf(t *testing.T, ref string) (string, *model.Page) {
	t.Helper()
	return linkedBook{ref: ref}.drawn(t, nil)
}

var (
	innerOpening = regexp.MustCompile(`<svg x="([^"]*)" y="([^"]*)" width="([^"]*)" height="([^"]*)" preserveAspectRatio="none" viewBox="([^"]*)"`)
	innerView    = regexp.MustCompile(`preserveAspectRatio="none" viewBox="([^"]*)"`)
)

// viewBox returns the viewBox of the range drawn in the frame.
func viewBox(t *testing.T, drawing string) model.Box {
	t.Helper()
	m := innerView.FindStringSubmatch(drawing)
	if m == nil {
		t.Fatalf("no range is drawn in %.300s", drawing)
	}
	var v [4]float64
	for i, f := range strings.Fields(m[1]) {
		var err error
		if v[i], err = strconv.ParseFloat(f, 64); err != nil {
			t.Fatal(err)
		}
	}
	return model.Box{X: v[0], Y: v[1], W: v[2], H: v[3]}
}

func sourceCells(t *testing.T, ref string) *model.Cells {
	t.Helper()
	return pageOf(t, linkedBook{ref: ref}.write(t), 2).Cells
}

func TestALinkedPictureSaysTheRangeItShows(t *testing.T) {
	_, page := linkedOf(t, "素材!$5:$5")
	if len(page.Shapes) != 1 || page.Shapes[0].Shows != "p2「素材」の $5:$5" {
		t.Errorf("shapes %+v", page.Shapes)
	}
}

func TestTheFactsOfALinkedPictureNameTheRange(t *testing.T) {
	_, page := linkedOf(t, "素材!$5:$5")
	if facts := sheetfacts.Facts(page); !strings.Contains(facts, "- 画像（リンクされた図: p2「素材」の $5:$5 を映した絵。この番地はそのシートのもの） B3:F6") {
		t.Errorf("facts:\n%s", facts)
	}
}

func TestWithoutASavedImageTheRangeOfAHiddenSheetIsDrawnInTheFrame(t *testing.T) {
	drawing, _ := linkedOf(t, "素材!$5:$5")
	if strings.Contains(drawing, "[リンクされた図") {
		t.Error("the frame stays")
	}
	at := innerOpening.FindStringIndex(drawing)
	if at == nil {
		t.Fatal("no range is drawn in the frame")
	}
	for _, text := range []string{"品目", "数量", "備考"} {
		if !strings.Contains(drawing[at[0]:], text) {
			t.Errorf("%s is not drawn", text)
		}
	}
}

func TestTheDrawnPageHoldsTheTextOfTheRangeAndOfNoOtherRow(t *testing.T) {
	if testing.Short() {
		t.Skip("runs a browser")
	}
	own, err := NewOwn()
	if err != nil {
		t.Skip(err)
	}
	t.Setenv("DOCSLICE_CACHE", t.TempDir())
	lines, err := own.TextLines(linkedBook{ref: "素材!$5:$5"}.write(t), 1)
	if err != nil {
		t.Fatal(err)
	}
	var texts []string
	for _, l := range lines {
		texts = append(texts, l.Text)
	}
	text := strings.Join(texts, " ")
	if !strings.Contains(text, "品目") || strings.Contains(text, "上の行") || strings.Contains(text, "下の行") {
		t.Errorf("text %q", text)
	}
}

func TestTheFrameTakesTheRangeWholeWithTheRulesOnItsEdge(t *testing.T) {
	drawing, _ := linkedOf(t, "素材!$A$5:$C$5")
	r := read.RangeBox(sourceCells(t, "素材!$A$5:$C$5"), 4, 0, 4, 2)
	pad := 1.5 // half the thick rule on the left of A5
	if got, want := viewBox(t, drawing), (model.Box{X: r.X - pad, Y: r.Y - pad, W: r.W + 2*pad, H: r.H + 2*pad}); got != want {
		t.Errorf("viewBox %v, want %v", got, want)
	}
}

func TestTheFrameHoldsTheRangeStretchedToItWithTheMarginStretchedAlike(t *testing.T) {
	drawing, page := linkedOf(t, "素材!$A$5:$C$5")
	f := page.Shapes[0].Box
	r := read.RangeBox(sourceCells(t, "素材!$A$5:$C$5"), 4, 0, 4, 2)
	sx, sy, pad := f.W/r.W, f.H/r.H, 1.5
	m := innerOpening.FindStringSubmatch(drawing)
	if m == nil {
		t.Fatal("no range is drawn in the frame")
	}
	want := []string{fmt.Sprintf("%.2f", -pad*sx), fmt.Sprintf("%.2f", -pad*sy), fmt.Sprintf("%.2f", f.W+2*pad*sx), fmt.Sprintf("%.2f", f.H+2*pad*sy)}
	if strings.Join(m[1:5], " ") != strings.Join(want, " ") {
		t.Errorf("placed at %v, want %v", m[1:5], want)
	}
	if g := fmt.Sprintf(`<g transform="translate(%.2f %.2f)">`, f.X, f.Y); !strings.Contains(drawing, g) {
		t.Errorf("no %s", g)
	}
}

func TestAReversedRangeIsTheSameRange(t *testing.T) {
	box := func(ref string) model.Box { d, _ := linkedOf(t, ref); return viewBox(t, d) }
	if box("素材!$C$5:$A$5") != box("素材!$A$5:$C$5") || box("素材!$6:$5") != box("素材!$5:$6") {
		t.Error("a reversed range is drawn otherwise")
	}
}

func TestAWholeColumnRunsOverTheRowsInUseAndNoFurther(t *testing.T) {
	drawing, _ := linkedOf(t, "素材!$A:$A")
	cells := sourceCells(t, "素材!$A:$A")
	if got, want := viewBox(t, drawing).H-3, read.RangeBox(cells, 0, 0, cells.Used.Row-1, 0).H; got != want { // 3: the thick rule on the left of A5, half on each side
		t.Errorf("height %v, want %v", got, want)
	}
}

func TestAWholeRowRunsOverTheColumnsInUseAndNoFurther(t *testing.T) {
	drawing, _ := linkedOf(t, "素材!$5:$5")
	v := viewBox(t, drawing)
	if got, want := v.X+v.W-1.5, read.RangeBox(sourceCells(t, "素材!$5:$5"), 4, 0, 4, 2).W; got != want { // A..C hold text; 1.5 is half the thick rule on the left of A5
		t.Errorf("right edge %v, want %v", got, want)
	}
}

func TestARangeOfTheSheetThePictureIsOnIsReadThere(t *testing.T) {
	drawing, page := linkedOf(t, "$A$1")
	if got, want := viewBox(t, drawing), read.RangeBox(page.Cells, 0, 0, 0, 0); got != want {
		t.Errorf("viewBox %v, want %v", got, want)
	}
	if page.Shapes[0].Shows != "このシートの $A$1" {
		t.Errorf("shows %q", page.Shapes[0].Shows)
	}
}

func TestTheRangeIsDrawnThroughTheRowAndColumnAfterIt(t *testing.T) {
	// D5 rules its left side and B6 its top: each lies on the edge of B5:C5 and only that cell writes it
	for _, rows := range []string{`<row r="5"><c r="B5" t="inlineStr"><is><t>品目</t></is></c><c r="D5" s="2"/></row>`,
		`<row r="5"><c r="B5" t="inlineStr"><is><t>品目</t></is></c></row><row r="6"><c r="B6" s="3"/></row>`} {
		drawing, _ := linkedBook{ref: "素材!$B$5:$C$5", change: func(parts map[string]string) {
			parts["xl/worksheets/sheet2.xml"] = `<worksheet ` + sheetNS + `><sheetData>` + rows + `</sheetData></worksheet>`
			styles := strings.Replace(parts["xl/styles.xml"], "</borders>", `<border><left style="medium"/></border><border><top style="medium"/></border></borders>`, 1)
			parts["xl/styles.xml"] = strings.Replace(styles, "</cellXfs>", `<xf numFmtId="0" borderId="2"/><xf numFmtId="0" borderId="3"/></cellXfs>`, 1)
		}}.drawn(t, nil)
		at := innerOpening.FindStringIndex(drawing)
		if at == nil {
			t.Fatalf("%s: no range is drawn", rows)
		}
		if !strings.Contains(drawing[at[0]:], `stroke-width="2"`) {
			t.Errorf("%s: the rule of the cell after the range is not drawn", rows)
		}
	}
}

func TestARangeOfNoSizeIsLeftAsAFrame(t *testing.T) {
	drawing, _ := linkedBook{ref: "素材!$A$5", change: func(parts map[string]string) {
		parts["xl/worksheets/sheet2.xml"] = strings.Replace(parts["xl/worksheets/sheet2.xml"], "<sheetData>", `<cols><col min="1" max="1" hidden="1"/></cols><sheetData>`, 1)
	}}.drawn(t, nil)
	if !strings.Contains(drawing, "[リンクされた図: 素材!$A$5]") {
		t.Error("a range of no width is drawn")
	}
}

func TestEachSideTakesTheRuleOfTheCellNextToIt(t *testing.T) {
	cellsWith := func(xs, ys []float64, border map[model.Cell]model.Sides) *model.Cells {
		c := &model.Cells{Xs: xs, Ys: ys}
		for cell, sides := range border {
			c.Border.Set(cell, sides)
		}
		return c
	}
	xs, ys := []float64{0, 10, 20, 30}, []float64{0, 10, 20, 30}
	for _, border := range []map[model.Cell]model.Sides{
		{{Row: 0, Col: 1}: {Bottom: "medium"}}, {{Row: 1, Col: 0}: {Right: "medium"}}, {{Row: 1, Col: 2}: {Left: "medium"}}, {{Row: 2, Col: 1}: {Top: "medium"}},
		{{Row: 1, Col: 1}: {Top: "medium"}}, {{Row: 1, Col: 1}: {Right: "medium"}}, {{Row: 1, Col: 1}: {Bottom: "medium"}}, {{Row: 1, Col: 1}: {Left: "medium"}},
	} {
		if got := edgeRule(cellsWith(xs, ys, border), 1, 1, 1, 1); got != 2 {
			t.Errorf("%v: %v", border, got)
		}
	}
	if got := edgeRule(cellsWith(xs, ys, map[model.Cell]model.Sides{{Row: 0, Col: 2}: {Bottom: "medium"}}), 1, 1, 1, 2); got != 2 { // the last column of the top row
		t.Errorf("last column of the top row: %v", got)
	}
	if got := edgeRule(cellsWith(xs, ys, map[model.Cell]model.Sides{{Row: 1, Col: 1}: {Top: "slantDashDot"}}), 1, 1, 1, 1); got != 1 { // a style of no width of its own
		t.Errorf("slantDashDot: %v", got)
	}
	if got := edgeRule(cellsWith([]float64{0, 10, 20}, []float64{0, 10, 20}, nil), 0, 0, 1, 1); got != 0 { // no rule on the edge takes nothing around the range
		t.Errorf("no rule: %v", got)
	}
	if got := edgeRule(cellsWith([]float64{0, 10, 20}, []float64{0, 10, 20, 30}, map[model.Cell]model.Sides{{Row: 2, Col: 0}: {Top: "medium"}}), 0, 0, 1, 0); got != 2 {
		t.Errorf("the rule of the cell below: %v", got)
	}
}

func TestARangeOfCellsAndAWholeColumnAreDrawn(t *testing.T) {
	for _, ref := range []string{"素材!$B$5:$C$5", "素材!B5", "素材!$B:$B"} {
		drawing, _ := linkedOf(t, ref)
		if strings.Contains(drawing, "[リンクされた図") || !strings.Contains(drawing, "数量") {
			t.Errorf("%s is not drawn", ref)
		}
	}
}

func TestALinkedPictureInAnAlternateContentIsReadAndDrawn(t *testing.T) {
	drawing, page := linkedBook{ref: "素材!$5:$5", wrapped: true}.drawn(t, nil)
	if len(page.Shapes) != 1 || page.Shapes[0].Shows != "p2「素材」の $5:$5" {
		t.Errorf("shapes %+v", page.Shapes)
	}
	if !strings.Contains(drawing, "品目") {
		t.Error("the range is not drawn")
	}
}

// withPicture puts a thing of the source sheet over B5:C5, with what its drawing's relationships hold.
func withPicture(thing, rel string, media map[string]string) func(map[string]string) {
	return func(parts map[string]string) {
		parts["xl/worksheets/sheet2.xml"] = strings.Replace(parts["xl/worksheets/sheet2.xml"], "</sheetData>", `</sheetData><drawing r:id="rId1"/>`, 1)
		parts["xl/worksheets/_rels/sheet2.xml.rels"] = rels(`<Relationship Id="rId1" Type="` + relNS + `/drawing" Target="../drawings/drawing2.xml"/>`)
		parts["xl/drawings/_rels/drawing2.xml.rels"] = rels(rel)
		parts["xl/drawings/drawing2.xml"] = `<xdr:wsDr ` + xdrNS + `><xdr:twoCellAnchor>` + anchorCell("from", 1, 4) + anchorCell("to", 3, 5) + thing +
			`<xdr:clientData/></xdr:twoCellAnchor></xdr:wsDr>`
		for name, data := range media {
			parts[name] = data
		}
	}
}

func TestTheRangeIsDrawnWithTheEMFPicturesOfItsWorkbook(t *testing.T) {
	var asked []string
	drawing, _ := linkedBook{ref: "素材!$5:$5", change: withPicture(
		`<xdr:pic><xdr:nvPicPr><xdr:cNvPr id="2" name="e"/><xdr:cNvPicPr/></xdr:nvPicPr><xdr:blipFill><a:blip r:embed="rId1"/></xdr:blipFill><xdr:spPr/></xdr:pic>`,
		`<Relationship Id="rId1" Type="`+relNS+`/image" Target="../media/image2.emf"/>`, map[string]string{"xl/media/image2.emf": string(emf(0, 0, 100, 100))},
	)}.drawn(t, func(part string) []byte { asked = append(asked, part); return onePixel })
	if len(asked) != 1 || asked[0] != "xl/media/image2.emf" || !strings.Contains(drawing, base64.StdEncoding.EncodeToString(onePixel)) {
		t.Errorf("asked for %v", asked)
	}
}

func TestAChartInTheRangeIsNotTakenForAChartOfTheSheet(t *testing.T) {
	drawing, _ := linkedBook{ref: "素材!$5:$5", change: withPicture(
		`<xdr:graphicFrame><xdr:nvGraphicFramePr><xdr:cNvPr id="2" name="c"/><xdr:cNvGraphicFramePr/></xdr:nvGraphicFramePr><xdr:xfrm/>`+
			`<a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/chart"><c:chart xmlns:c="http://schemas.openxmlformats.org/drawingml/2006/chart" r:id="rId1"/></a:graphicData></a:graphic></xdr:graphicFrame>`,
		"", nil,
	)}.drawn(t, nil)
	if chartHole.MatchString(drawing) || !strings.Contains(drawing, "[未対応: リンクされた図の中のグラフ]") {
		t.Errorf("drawing %s", drawing[innerOpening.FindStringIndex(drawing)[0]:])
	}
}

func TestAHiddenShapeIsNotInTheFacts(t *testing.T) {
	path := linkedBook{ref: "素材!$5:$5", change: func(parts map[string]string) {
		parts["xl/drawings/drawing1.xml"] = strings.Replace(parts["xl/drawings/drawing1.xml"], `name="p"/>`, `name="p" hidden="1"/>`, 1)
	}}.write(t)
	if shapes := pageOf(t, path, 1).Shapes; len(shapes) != 0 {
		t.Errorf("shapes %+v", shapes)
	}
}

func TestTheShapesOfAHiddenGroupAreNotInTheFacts(t *testing.T) {
	grouped := func(hidden string) func(map[string]string) {
		return func(parts map[string]string) {
			group := `<xdr:grpSp><xdr:nvGrpSpPr><xdr:cNvPr id="4" name="g"` + hidden + `/><xdr:cNvGrpSpPr/></xdr:nvGrpSpPr>` +
				`<xdr:grpSpPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="1" cy="1"/><a:chOff x="0" y="0"/><a:chExt cx="1" cy="1"/></a:xfrm></xdr:grpSpPr>`
			d := strings.Replace(parts["xl/drawings/drawing1.xml"], "<xdr:pic>", group+"<xdr:pic>", 1)
			parts["xl/drawings/drawing1.xml"] = strings.Replace(d, "<xdr:spPr/></xdr:pic>", `<xdr:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="1" cy="1"/></a:xfrm></xdr:spPr></xdr:pic></xdr:grpSp>`, 1)
		}
	}
	if shapes := pageOf(t, linkedBook{ref: "素材!$5:$5", change: grouped(` hidden="1"`)}.write(t), 1).Shapes; len(shapes) != 0 {
		t.Errorf("shapes %+v", shapes)
	}
	if shapes := pageOf(t, linkedBook{ref: "素材!$5:$5", change: grouped("")}.write(t), 1).Shapes; len(shapes) != 1 { // the same group, shown
		t.Errorf("shapes %+v", shapes)
	}
}

func TestARangeOnNoSheetOfTheWorkbookIsNamedAsTheFileWritesIt(t *testing.T) {
	_, page := linkedOf(t, "ない!$5:$5")
	if page.Shapes[0].Shows != "ない!$5:$5" {
		t.Errorf("shows %q", page.Shapes[0].Shows)
	}
}

func TestASheetNameInQuotesIsRead(t *testing.T) {
	for _, c := range []struct{ ref, name string }{{"'素 材''s'!$5:$5", "素 材's"}, {"'素!材'!$5:$5", "素!材"}, {"'A&B'!$5:$5", "A&B"}} {
		drawing, page := linkedBook{ref: c.ref, source: c.name}.drawn(t, nil)
		if strings.Contains(drawing, "[リンクされた図") || !strings.Contains(drawing, "品目") {
			t.Errorf("%s is not drawn", c.ref)
		}
		if want := "p2「" + c.name + "」の $5:$5"; page.Shapes[0].Shows != want {
			t.Errorf("shows %q, want %q", page.Shapes[0].Shows, want)
		}
	}
}

func TestASavedImageThatIsDrawnIsUsedAndTheRangeIsNot(t *testing.T) {
	drawing, _ := linkedBook{ref: "素材!$5:$5", saved: onePixel}.drawn(t, nil)
	if !strings.Contains(drawing, `href="data:image/png;base64,`+base64.StdEncoding.EncodeToString(onePixel)+`"`) || strings.Contains(drawing, "品目") {
		t.Error("the saved image is not what is drawn")
	}
}

func TestARangeThatNamesNoSheetHereLeavesTheFrame(t *testing.T) {
	for _, ref := range []string{"ない!$5:$5", "[1]素材!$5:$5", "名前つき範囲", "素材!$A5:$5", "素材!A1:B2:C3", "素材!$A:$B5", "素材!",
		"素材!$A$1:$A$99999999999", "素材!$XFE$1", "素材!$A$1048577", "素材!$A$0", "'!$A$1", "素材!$0:$0",
		"素材!x$A$5", "素材!$A$5x", "素材!$5:$A$5"} {
		drawing, _ := linkedOf(t, ref)
		if want := "[リンクされた図: " + strings.ReplaceAll(ref, "&", "&amp;") + "]"; !strings.Contains(drawing, want) {
			t.Errorf("%s: no %s", ref, want)
		}
	}
}

func TestARangeFromRowZeroRunsFromTheBottomOfTheRowsInUse(t *testing.T) { // as the Python version draws it (#31)
	drawing, _ := linkedOf(t, "素材!$A$0:$A$8")
	cells := sourceCells(t, "素材!$A$0:$A$8")
	top, bottom := cells.Ys[len(cells.Ys)-1], read.RangeBox(cells, 0, 0, 7, 0).Bottom()
	if got, want := viewBox(t, drawing), (model.Box{X: -1.5, Y: top - 1.5, W: read.RangeBox(cells, 0, 0, 0, 0).W + 3, H: bottom - top + 3}); got != want {
		t.Errorf("viewBox %v, want %v", got, want)
	}
}

func TestARangeAtTheLastRowOrColumnIsDrawn(t *testing.T) {
	for _, ref := range []string{"素材!$A$1048576", "素材!$XFD$1"} {
		if drawing, _ := linkedOf(t, ref); strings.Contains(drawing, "[リンクされた図") {
			t.Errorf("%s is left as a frame", ref)
		}
	}
}

func TestARangeWithNoSheetBeforeTheMarkIsOfThisSheet(t *testing.T) {
	drawing, page := linkedOf(t, "!$A$1")
	if page.Shapes[0].Shows != "このシートの $A$1" || viewBox(t, drawing) != read.RangeBox(page.Cells, 0, 0, 0, 0) {
		t.Errorf("shows %q", page.Shapes[0].Shows)
	}
}

func TestARangeOfASheetOfAChartAloneIsLeftAsAFrame(t *testing.T) {
	drawing, _ := linkedBook{ref: "素材!$5:$5", change: func(parts map[string]string) {
		parts["xl/_rels/workbook.xml.rels"] = strings.Replace(parts["xl/_rels/workbook.xml.rels"], `/worksheet" Target="worksheets/sheet2.xml"`, `/chartsheet" Target="chartsheets/sheet2.xml"`, 1)
		parts["xl/chartsheets/sheet2.xml"] = `<chartsheet ` + sheetNS + `/>`
	}}.drawn(t, nil)
	if !strings.Contains(drawing, "[リンクされた図: 素材!$5:$5]") {
		t.Error("a sheet with no cells is drawn")
	}
}

// brokenTable is a table with no grid: the drawing fails on it, and the reading does not read tables over cells.
const brokenTable = `<xdr:graphicFrame><xdr:nvGraphicFramePr><xdr:cNvPr id="3" name="t"/><xdr:cNvGraphicFramePr/></xdr:nvGraphicFramePr><xdr:xfrm/>` +
	`<a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/table"><a:tbl/></a:graphicData></a:graphic></xdr:graphicFrame>`

func TestASheetThatCannotBeDrawnIsAnError(t *testing.T) {
	inRange := linkedBook{ref: "素材!$5:$5", change: withPicture(brokenTable, "", nil)}.write(t)
	onPage := linkedBook{ref: "素材!$5:$5", change: func(parts map[string]string) {
		parts["xl/drawings/drawing1.xml"] = strings.Replace(parts["xl/drawings/drawing1.xml"], "<xdr:twoCellAnchor>",
			`<xdr:twoCellAnchor>`+anchorCell("from", 0, 0)+anchorCell("to", 1, 1)+brokenTable+`<xdr:clientData/></xdr:twoCellAnchor><xdr:twoCellAnchor>`, 1)
	}}.write(t)
	unread := linkedBook{ref: "素材!$5:$5", change: func(parts map[string]string) {
		parts["xl/worksheets/sheet2.xml"] = `<worksheet ` + sheetNS + `/>`
	}}.write(t)
	for name, path := range map[string]string{"in the range": inRange, "on the page": onPage, "a source sheet not read": unread} {
		if _, err := SheetSVG(path, pageOf(t, path, 1), nil); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
