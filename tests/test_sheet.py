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


class Placing(unittest.TestCase):
    def test_a_ruled_block_is_a_table_and_single_cells_are_lines(self):
        c = cells({(0, 0): "題名", (2, 0): "氏名", (2, 1): "山田", (3, 0): "住所", (3, 1): "東京"}, ruled=[(2, 0), (2, 1), (3, 0), (3, 1)])
        got = sheet.place(page(c), {"areas": [{"range": "A1:F1", "kind": "title"}, {"range": "A3:B4", "kind": "table"}]})
        self.assertEqual(got.markdown, "題名  \n\n| 氏名 | 山田 |\n|---|---|\n| 住所 | 東京 |\n")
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
