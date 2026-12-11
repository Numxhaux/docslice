import argparse
import contextlib
import io
import os
import sys
import tempfile
import unittest
import zipfile

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "src"))

from docslice import cli, sheet, sheetfacts
from docslice.draw import own
from docslice.formats import xlsx
from docslice.materials import Cells, Line, Page, Shape

NS = 'xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"'
REL = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"


def cells(text, ruled=(), merged=None, cols=6, rows=8):
    all_sides = dict(left="thin", right="thin", top="thin", bottom="thin")
    return Cells(name="s", text=dict(text), border={k: all_sides for k in ruled}, merged=dict(merged or {}),
                 xs=[60.0 * i for i in range(cols + 1)], ys=[20.0 * i for i in range(rows + 1)])


def page(c, shapes=(), lines=()):
    return Page(number=3, width=c.xs[-1], height=c.ys[-1], cells=c, shapes=list(shapes), lines=list(lines))


def elbow(turn, x=210, y=50, w=100, h=200):
    """An elbow line at (x,y) w by h px, its xfrm carrying the attributes in turn."""
    return ('<xdr:cxnSp macro=""><xdr:nvCxnSpPr><xdr:cNvPr id="4" name="c"/><xdr:cNvCxnSpPr/></xdr:nvCxnSpPr>'
            f'<xdr:spPr><a:xfrm {turn}><a:off x="{x * 9525}" y="{y * 9525}"/><a:ext cx="{w * 9525}" cy="{h * 9525}"/></a:xfrm>'
            '<a:prstGeom prst="bentConnector3"><a:avLst/></a:prstGeom></xdr:spPr></xdr:cxnSp>')


def anchored_drawing(shape):
    """The picture own draws of a one-sheet book whose twoCellAnchor (160,100)-(360,200) px holds shape."""
    rels = lambda body: f'<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">{body}</Relationships>'
    xdr, a = "http://schemas.openxmlformats.org/drawingml/2006/spreadsheetDrawing", "http://schemas.openxmlformats.org/drawingml/2006/main"
    at = lambda col, off, row: f'<xdr:col>{col}</xdr:col><xdr:colOff>{off * 9525}</xdr:colOff><xdr:row>{row}</xdr:row><xdr:rowOff>0</xdr:rowOff>'
    parts = {
        "xl/workbook.xml": f'<workbook {NS}><sheets><sheet name="図" sheetId="1" r:id="rId1"/></sheets></workbook>',
        "xl/_rels/workbook.xml.rels": rels(f'<Relationship Id="rId1" Type="{REL}/worksheet" Target="worksheets/sheet1.xml"/>'),
        "xl/worksheets/sheet1.xml": f'<worksheet {NS}><sheetFormatPr defaultRowHeight="15"/><sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>図</t></is></c></row></sheetData><drawing r:id="rId1"/></worksheet>',
        "xl/worksheets/_rels/sheet1.xml.rels": rels(f'<Relationship Id="rId1" Type="{REL}/drawing" Target="../drawings/drawing1.xml"/>'),
        "xl/drawings/drawing1.xml": f'<xdr:wsDr xmlns:xdr="{xdr}" xmlns:a="{a}"><xdr:twoCellAnchor><xdr:from>{at(2, 32, 5)}</xdr:from><xdr:to>{at(5, 40, 10)}</xdr:to>'
                                    f'{shape}<xdr:clientData/></xdr:twoCellAnchor></xdr:wsDr>',
        "xl/styles.xml": f'<styleSheet {NS}><fonts><font><name val="Calibri"/></font></fonts><fills><fill/></fills><borders><border/></borders><cellXfs><xf numFmtId="0" borderId="0"/></cellXfs></styleSheet>',
    }
    with tempfile.TemporaryDirectory() as d:
        path = os.path.join(d, "t.xlsx")
        with zipfile.ZipFile(path, "w") as z:
            for name, body in parts.items():
                z.writestr(name, body)
        return own.sheet_svg(path, xlsx.page(path, 1))


class Reading(unittest.TestCase):
    def test_cells_merges_borders_and_dates(self):
        parts = {
            "xl/workbook.xml": f'<workbook {NS}><sheets><sheet name="表" sheetId="1" r:id="rId1"/><sheet name="隠し" sheetId="2" state="hidden" r:id="rId1"/></sheets></workbook>',
            "xl/_rels/workbook.xml.rels": f'<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="{REL}/worksheet" Target="worksheets/sheet1.xml"/></Relationships>',
            "xl/styles.xml": f'<styleSheet {NS}><fonts><font><name val="ＭＳ Ｐゴシック"/></font></fonts><borders><border/><border><left style="thin"/><right style="thin"/><top style="thin"/><bottom style="thin"/></border></borders>'
                             '<cellXfs><xf numFmtId="0" borderId="0"/><xf numFmtId="0" borderId="1"/><xf numFmtId="14" borderId="0"/></cellXfs></styleSheet>',
            "xl/sharedStrings.xml": f'<sst {NS}><si><t>氏名</t></si><si><r><t>住</t></r><r><t>所</t></r><rPh><t>ジュウショ</t></rPh></si></sst>',
            "xl/worksheets/sheet1.xml": f'<worksheet {NS}><sheetData><row r="1"><c r="A1" t="s" s="1"><v>0</v></c><c r="B1" t="s"><v>1</v></c></row>'
                                        '<row r="2" ht="30"><c r="A2" s="2"><v>45413</v></c><c r="B2"><v>2.2799999999999998</v></c></row></sheetData><mergeCells><mergeCell ref="B1:C1"/></mergeCells></worksheet>',
        }
        with tempfile.TemporaryDirectory() as d:
            path = os.path.join(d, "t.xlsx")
            with zipfile.ZipFile(path, "w") as z:
                for name, body in parts.items():
                    z.writestr(name, body)
            self.assertEqual((xlsx.count(path), xlsx.titles(path), xlsx.hidden(path)), (2, ["表", "隠し（非表示）"], [2]))
            work = os.path.join(d, "work")
            self.assertEqual((cli.wanted(path, work), cli.left_out(path, work)), ([1, 2], []))
            cli._say_hidden(argparse.Namespace(work=work, hidden="skip"))
            self.assertEqual((cli.wanted(path, work), cli.left_out(path, work)), ([1], [2]))
            cli._say_hidden(argparse.Namespace(work=work, hidden=None))  # nothing said: the last choice holds
            self.assertEqual(cli.wanted(path, work), [1])
            with contextlib.redirect_stdout(io.StringIO()):
                self.assertEqual(cli._pages(argparse.Namespace(file=path, work=work, pages="1-2")), [1])
            c = xlsx.page(path, 1).cells
        self.assertEqual(c.text, {(0, 0): "氏名", (0, 1): "住所", (1, 0): "2024-05-01", (1, 1): "2.28"})
        self.assertEqual((c.extent(0, 2), c.boxed(0, 0), c.boxed(0, 1)), ((0, 1, 0, 2), True, False))
        self.assertEqual(c.ys[2] - c.ys[1], 40.0)


    def test_a_sheet_is_drawn_in_the_size_of_its_page(self):
        # F1 holds a style and nothing else: the page ends at B, and the drawing must end there too
        parts = {
            "xl/workbook.xml": f'<workbook {NS}><sheets><sheet name="表" sheetId="1" r:id="rId1"/></sheets></workbook>',
            "xl/_rels/workbook.xml.rels": f'<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="{REL}/worksheet" Target="worksheets/sheet1.xml"/></Relationships>',
            "xl/styles.xml": f'<styleSheet {NS}><fonts><font><name val="ＭＳ Ｐゴシック"/></font></fonts><fills><fill/></fills><borders><border/></borders>'
                             '<cellXfs><xf numFmtId="0" borderId="0"/><xf numFmtId="0" borderId="0"/></cellXfs></styleSheet>',
            "xl/worksheets/sheet1.xml": f'<worksheet {NS}><sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>氏名</t></is></c><c r="F1" s="1"/></row>'
                                        '<row r="2"><c r="B2"><v>1</v></c></row></sheetData></worksheet>',
        }
        with tempfile.TemporaryDirectory() as d:
            path = os.path.join(d, "t.xlsx")
            with zipfile.ZipFile(path, "w") as z:
                for name, body in parts.items():
                    z.writestr(name, body)
            pg = xlsx.page(path, 1)
            drawing = own.sheet_svg(path, pg)
        self.assertIn(f'width="{pg.width:.0f}" height="{pg.height:.0f}" viewBox="0 0 {pg.width} {pg.height}"', drawing)

    def test_a_picture_over_the_cells_names_its_image_file(self):
        rels = lambda body: f'<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">{body}</Relationships>'
        xdr, a = "http://schemas.openxmlformats.org/drawingml/2006/spreadsheetDrawing", "http://schemas.openxmlformats.org/drawingml/2006/main"
        parts = {
            "xl/workbook.xml": f'<workbook {NS}><sheets><sheet name="図" sheetId="1" r:id="rId1"/></sheets></workbook>',
            "xl/_rels/workbook.xml.rels": rels(f'<Relationship Id="rId1" Type="{REL}/worksheet" Target="worksheets/sheet1.xml"/>'),
            "xl/worksheets/sheet1.xml": f'<worksheet {NS}><sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>図</t></is></c></row></sheetData></worksheet>',
            "xl/worksheets/_rels/sheet1.xml.rels": rels(f'<Relationship Id="rId1" Type="{REL}/drawing" Target="../drawings/drawing1.xml"/>'),
            "xl/drawings/_rels/drawing1.xml.rels": rels(f'<Relationship Id="rId7" Type="{REL}/image" Target="../media/image3.png"/>'),
            "xl/drawings/drawing1.xml": f'<xdr:wsDr xmlns:xdr="{xdr}" xmlns:a="{a}" xmlns:r="{REL}"><xdr:oneCellAnchor><xdr:from><xdr:col>0</xdr:col><xdr:colOff>0</xdr:colOff><xdr:row>0</xdr:row><xdr:rowOff>0</xdr:rowOff></xdr:from>'
                                        '<xdr:ext cx="95250" cy="95250"/><xdr:pic><xdr:nvPicPr><xdr:cNvPr id="5" name="p"/></xdr:nvPicPr><xdr:blipFill><a:blip r:embed="rId7"/></xdr:blipFill><xdr:spPr/></xdr:pic></xdr:oneCellAnchor></xdr:wsDr>',
            "xl/media/image3.png": "png",
            "xl/styles.xml": f'<styleSheet {NS}><fonts><font><name val="ＭＳ Ｐゴシック"/></font></fonts><borders><border/></borders><cellXfs><xf numFmtId="0" borderId="0"/></cellXfs></styleSheet>',
        }
        with tempfile.TemporaryDirectory() as d:
            path = os.path.join(d, "t.xlsx")
            with zipfile.ZipFile(path, "w") as z:
                for name, body in parts.items():
                    z.writestr(name, body)
            self.assertEqual([(p.kind, p.image) for p in xlsx.page(path, 1).shapes], [("picture", "image3.png")])
            self.assertEqual((xlsx.image(path, "image3.png"), xlsx.image(path, "none.png")), (b"png", None))

    def test_a_line_turned_a_quarter_is_drawn_in_the_outline_its_anchor_holds(self):
        # Excel saves an elbow line going down as one going across, turned 270 degrees: the anchor holds the
        # turned outline (160,100)-(360,200), the line before turning is 100 wide and 200 high about the same center
        drawing = anchored_drawing(elbow('rot="16200000" flipH="1"'))
        self.assertIn('<g transform="translate(210.00 50.00) rotate(270.00 50.00 100.00)">', drawing)
        self.assertIn('d="M0,0H50.0V200.0H100.0"', drawing)

    def test_a_turn_that_rounds_to_90_degrees_also_takes_the_outline_before_turning(self):
        for rot in ("5400000", "5399999"):
            with self.subTest(rot=rot):
                self.assertIn('<g transform="translate(210.00 50.00) rotate(90.00 50.00 100.00)">', anchored_drawing(elbow(f'rot="{rot}"')))

    def test_a_line_not_turned_is_drawn_in_its_anchor(self):
        drawing = anchored_drawing(elbow(""))
        self.assertIn('<g transform="translate(160.00 100.00)">', drawing)
        self.assertIn('d="M0,0H100.0V100.0H200.0"', drawing)

    def test_a_line_turned_in_a_group_keeps_the_outline_its_xfrm_gives(self):
        group = ('<xdr:grpSp><xdr:nvGrpSpPr><xdr:cNvPr id="2" name="g"/><xdr:cNvGrpSpPr/></xdr:nvGrpSpPr><xdr:grpSpPr><a:xfrm>'
                 f'<a:off x="{160 * 9525}" y="{100 * 9525}"/><a:ext cx="{200 * 9525}" cy="{100 * 9525}"/>'
                 f'<a:chOff x="{160 * 9525}" y="{100 * 9525}"/><a:chExt cx="{200 * 9525}" cy="{100 * 9525}"/></a:xfrm></xdr:grpSpPr>'
                 + elbow('rot="5400000"') + '</xdr:grpSp>')
        self.assertIn('<g transform="translate(210.00 50.00) rotate(90.00 50.00 100.00)">', anchored_drawing(group))


class Placing(unittest.TestCase):
    def test_a_ruled_block_is_a_table_and_single_cells_are_lines(self):
        c = cells({(0, 0): "題名", (2, 0): "氏名", (2, 1): "山田", (3, 0): "住所", (3, 1): "東京"}, ruled=[(2, 0), (2, 1), (3, 0), (3, 1)])
        got = sheet.place(page(c), {"areas": [{"range": "A1:F1", "kind": "title"}, {"range": "A3:B4", "kind": "table"}]})
        self.assertEqual(got.markdown, "# 題名\n\n| 氏名 | 山田 |\n|---|---|\n| 住所 | 東京 |\n")
        self.assertEqual((got.doubts, got.text["written"], got.text["cells_not_found_in_the_document"]), ([], 5, 0))

    def test_merged_cells_make_an_html_table_with_spans(self):
        c = cells({(0, 0): "見出し", (1, 0): "a", (1, 1): "b"}, ruled=[(0, 0), (0, 1), (1, 0), (1, 1)], merged={(0, 0): (0, 1)})
        got = sheet.place(page(c), {"areas": [{"range": "A1:B2", "kind": "table"}]})
        self.assertIn('<tr><td colspan="2">見出し', got.markdown)

    def test_cells_in_no_area_are_written_last_and_asked_about(self):
        c = cells({(0, 0): "題名", (5, 0): "欄外"})
        ids = lambda answers=None: sheet.place(page(c), {"areas": [{"range": "A1:F1", "kind": "title"}]}, answers)
        got = ids()
        self.assertEqual(([d["id"] for d in got.doubts], got.doubts[0]["choices"], got.text["in_no_area"]), (["loose"], ["accept", "into", "omit"], 1))
        self.assertIn("<!-- どの領域にも入らなかったもの -->\n| 欄外 |", got.markdown)
        off = sheet.place(page(c), {"areas": [{"range": "A1", "kind": "title"}, {"range": "A40:F50", "kind": "table"}, {"range": "1A", "kind": "table"}]})
        self.assertEqual(([d["id"] for d in off.doubts], off.areas[0].cells), (["range-2", "range-3", "loose"], {(0, 0): "題名"}))
        left = ids({"loose": {"choice": "omit"}})
        self.assertEqual((left.doubts, left.text["omitted"], "欄外" in left.markdown), ([], 1, False))
        moved = ids({"loose": {"choice": "into", "area": 1}})
        self.assertEqual((moved.doubts, moved.text["written"], moved.answers_not_applied), ([], 2, []))

    def test_a_table_with_no_ruled_cell_is_doubted_and_may_be_omitted(self):
        c = cells({(0, 0): "a", (0, 1): "b", (1, 0): "c", (1, 1): "d"})
        hint = {"areas": [{"range": "A1:B2", "kind": "table"}]}
        self.assertEqual([d["id"] for d in sheet.place(page(c), hint).doubts], ["kind-1"])
        got = sheet.place(page(c), hint, {"kind-1": {"choice": "omit"}})
        self.assertEqual((got.doubts, got.markdown.strip(), got.text["omitted"]), ([], "", 4))

    def test_a_note_tied_to_a_cell_is_its_footnote(self):
        c = cells({(0, 0): "氏名"})
        note = Shape(id="7", box=[200, 80, 100, 40], kind="shape", text="旧字体も可")
        line = Line(id="8", box=[30, 10, 170, 70], ends=[(200, 80), (30, 10)], connects=["7", None])
        got = sheet.place(page(c, [note], [line]), {"areas": [{"range": "A1:F7", "kind": "text"}]})
        self.assertEqual(got.markdown, "氏名[^3-1]  \n\n[^3-1]: 旧字体も可\n")

    def test_an_area_with_a_picture_is_shown_as_a_picture(self):
        c = cells({(0, 0): "グラフの題"})
        got = sheet.place(page(c, [Shape(id="2", box=[10, 30, 200, 80], kind="picture", geometry="chart")]), {"areas": [{"range": "A1:F7", "kind": "figure", "label": "推移"}]}, None, 1)
        self.assertIn("![推移](area_1.png)", got.markdown)
        self.assertEqual(([d["id"] for d in got.doubts], got.areas[0].pictured), (["charts"], True))

    def test_a_title_is_written_as_its_text_though_a_picture_lies_in_it(self):
        pg = page(cells({(0, 0): "年間計画"}), [Shape(id="2", box=[10, 30, 200, 80], kind="picture")])
        got = lambda kind, forms=None: sheet.place(pg, {"areas": [{"range": "A1:F7", "kind": kind, "label": "題"}]}, None, 0, forms).markdown
        self.assertNotIn("area_1.png", got("title"))
        self.assertEqual(got("title"), "# 年間計画\n")
        self.assertIn("![題](area_1.png)", got("text"))
        self.assertIn("![題](area_1.png)", got("title", {"title": ["picture", "words"]}))


    def flow_page(self):
        """Columns 住民 | 窓口 headed by cells, a step in each tied by an arrow, and a second arrow whose far end reaches nothing."""
        c = cells({(0, 0): "住民", (0, 1): "窓口"}, ruled=[(r, col) for r in range(6) for col in (0, 1)])
        step = lambda i, x, y, t: Shape(id=i, box=[x, y, 40, 12], kind="shape", text=t, geometry="roundRect")
        lines = [Line(id="8", box=[0, 0, 0, 0], ends=[(50, 50), (70, 90)], connects=["1", "2"], arrow=(False, True)),
                 Line(id="9", box=[0, 0, 0, 0], ends=[(90, 96), (200, 110)], connects=["2", None], arrow=(False, True))]
        return page(c, [step("1", 10, 44, "出す"), step("2", 70, 84, "受ける")], lines)

    def test_a_flow_over_cells_is_read_with_the_lanes_its_cells_head(self):
        hint = {"areas": [{"range": "A1:B6", "kind": "flow", "label": "流れ"}]}
        got = sheet.place(self.flow_page(), hint)
        a = got.areas[0]
        self.assertEqual([(l["name"], l["start"], l["end"]) for l in a.flow.structure["lanes"]], [("住民", 0, 60), ("窓口", 60, 120)])
        self.assertEqual([(n["name"], n["lane"]) for n in a.flow.structure["nodes"]], [("出す", "住民"), ("受ける", "窓口")])
        for said in ("| 住民 | 窓口 |", "![流れ](area_1.png)", '  subgraph lane1["住民"]', '    n1["出す"]', "  n1 --> n2"):  # the cells, the picture, then the flow
            self.assertIn(said, got.markdown)
        self.assertEqual(([d["id"] for d in got.doubts], got.doubts[0]["choices"], got.doubts[0]["options"][0]["value"]), (["flow-1-e9b"], ["accept", "set", "all"], "A=-"))
        answered = sheet.place(self.flow_page(), hint, {"flow-1-e9b": {"choice": "set", "value": "A=-"}})
        self.assertEqual((answered.doubts, answered.settled, answered.answers_not_applied), ([], ["flow-1-e9b"], []))
        drawn = sheet.place(self.flow_page(), hint, None, 0, {"flow": ["picture", "steps", "redraw"]}).markdown
        self.assertIn("1. 【住民】出す", drawn)
        self.assertIn("](flow_1.svg)", drawn)

    def test_a_flow_with_no_tied_line_is_doubted(self):
        c = cells({(0, 0): "住民"})
        got = sheet.place(page(c, [Shape(id="1", box=[10, 44, 40, 12], kind="shape", text="出す")]), {"areas": [{"range": "A1:B6", "kind": "flow"}]})
        self.assertEqual([(d["id"], d["shows"]) for d in got.doubts], [("kind-1", "図形に結ばれた線がありません")])


class Facts(unittest.TestCase):
    def test_look_and_find_say_what_the_file_holds(self):
        c = cells({(2, 0): "氏名", (4, 3): "備考"}, ruled=[(2, 0), (2, 1)])
        pg = page(c, [Shape(id="2", box=[70, 90, 100, 20], kind="shape", text="備考の注")])
        self.assertIn("- A3 罫線[上下左右] 「氏名」", sheetfacts.look(pg, "A3:B3"))
        self.assertEqual(sheetfacts.find(pg, "備考"), "- セル D5 「備考」\n- 図形 B5:C6 「備考の注」\n")
        self.assertIn("- A3:B3（セル 2 個、うち文字あり 1 個）", sheetfacts.facts(pg))
        self.assertEqual((sheetfacts.cell_range("b2:A1"), sheetfacts.cell_range("x")), ((0, 0, 1, 1), None))


if __name__ == "__main__":
    unittest.main()
