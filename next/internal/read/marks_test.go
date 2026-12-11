package read_test

import (
	"reflect"
	"strings"
	"testing"
)

const sheetNS = `xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`

func TestXlsxCellSaysTheStrikeOfItsFontAndOfItsRuns(t *testing.T) {
	r := openBook(t, map[string]string{
		"xl/workbook.xml":            `<workbook ` + sheetNS + `><sheets><sheet name="s" sheetId="1" r:id="rId1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/></Relationships>`,
		"xl/styles.xml": `<styleSheet ` + sheetNS + `><fonts><font><name val="Calibri"/></font><font><strike/></font><font><strike val="0"/></font><font><strike val="false"/><vertAlign val="subscript"/></font></fonts><borders><border/></borders>` +
			`<cellXfs><xf fontId="0"/><xf fontId="1"/><xf fontId="2"/><xf fontId="3"/><xf/></cellXfs></styleSheet>`,
		"xl/sharedStrings.xml": `<sst ` + sheetNS + `><si><t>全体</t></si>` +
			`<si><r><t xml:space="preserve">一部: </t></r><r><rPr><strike/></rPr><t>消した語</t></r><r><rPr><sz val="11"/></rPr><t xml:space="preserve"> 残る</t></r></si></sst>`,
		"xl/worksheets/sheet1.xml": `<worksheet ` + sheetNS + `><sheetData><row r="1"><c r="A1" t="s" s="1"><v>0</v></c><c r="B1" t="s"><v>1</v></c><c r="C1" t="s" s="1"><v>1</v></c></row>` +
			`<row r="2"><c r="A2" s="1"><v>12</v></c><c r="B2" s="2"><v>13</v></c>` +
			`<c r="C2" t="inlineStr"><is><r><t>m</t></r><r><rPr><vertAlign val="superscript"/></rPr><t>2</t></r></is></c>` +
			`<c r="D2" t="inlineStr" s="1"><is><t>行内</t></is></c><c r="E2" s="3"><v>2</v></c>` +
			`<c r="F2" t="str" s="1"><v>式</v></c><c r="G2" s="4"><v>無</v></c><c r="H2" t="s" s="1"/></row></sheetData></worksheet>`,
	})
	pg, err := r.Page(1)
	if err != nil {
		t.Fatal(err)
	}
	want := []cellText{
		{0, 0, "~~全体~~"},
		{0, 1, "一部: ~~消した語~~ 残る"},
		{0, 2, "~~一部: 消した語~~ 残る"}, // a run without properties takes the cell's font; one with them, its own
		{1, 0, "~~12~~"}, {1, 1, "13"},
		{1, 2, "m<sup>2</sup>"}, {1, 3, "~~行内~~"}, {1, 4, "<sub>2</sub>"},
		{1, 5, "~~式~~"}, {1, 6, "無"}, // a value that is not a string takes the cell's font; an xf without fontId, font 0
	}
	if got := texts(pg.Cells); !reflect.DeepEqual(got, want) {
		t.Errorf("cells = %v\nwant %v", got, want)
	}
}

func TestXlsxCellOfAFontTheStylesLackIsAnError(t *testing.T) {
	r := openBook(t, map[string]string{
		"xl/workbook.xml":            `<workbook ` + sheetNS + `><sheets><sheet name="s" sheetId="1" r:id="rId1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/></Relationships>`,
		"xl/styles.xml":              `<styleSheet ` + sheetNS + `><fonts><font><name val="Calibri"/></font></fonts><borders><border/></borders><cellXfs><xf fontId="1"/></cellXfs></styleSheet>`,
		"xl/worksheets/sheet1.xml":   `<worksheet ` + sheetNS + `><sheetData><row r="1"><c r="A1"><v>1</v></c></row></sheetData></worksheet>`,
	})
	if _, err := r.Page(1); err == nil || !strings.Contains(err.Error(), "font 1") {
		t.Errorf("Page(1) error = %v, want one naming font 1", err)
	}
}
