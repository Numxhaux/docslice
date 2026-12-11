import os
import sys
import tempfile
import unittest
import xml.etree.ElementTree as ET
import zipfile

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "src"))

from docslice import sheet, sheetfacts
from docslice.formats import pptx, xlsx
from docslice.materials import LOWERED, RAISED, STRUCK, Cells, Page, Shape, cut, marked, unmarked
from docslice.place import squash

A = 'xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"'
NS = 'xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"'
REL = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"


def body(paras, styles=""):
    return ET.fromstring(f"<a:txBody {A}><a:bodyPr/><a:lstStyle>{styles}</a:lstStyle>{paras}</a:txBody>")


def run(text, **attrs):
    return f'<a:r><a:rPr {" ".join(f"{k}={v!r}" for k, v in attrs.items())}/><a:t xml:space="preserve">{text}</a:t></a:r>'


class Marked(unittest.TestCase):
    def test_a_mark_covers_the_runs_it_spans_and_leaves_spaces_outside(self):
        self.assertEqual(marked([("締切は ", ()), ("3月", {STRUCK}), ("1日 ", {STRUCK}), ("3月15日", ())]), "締切は ~~3月1日~~ 3月15日")
        self.assertEqual(marked([("取り消し", {STRUCK}), ("2", {STRUCK, RAISED}), (" 残る", ())]), "~~取り消し<sup>2</sup>~~ 残る")
        self.assertEqual(marked([("H", ()), ("2", {LOWERED}), ("O", ())]), "H<sub>2</sub>O")

    def test_a_mark_closes_at_a_line_break(self):
        self.assertEqual(marked([("a", {STRUCK}), ("\n", ()), ("b", {STRUCK})]), "~~a~~\n~~b~~")

    def test_an_empty_run_does_not_split_a_mark_and_marked_spaces_get_none(self):
        self.assertEqual(marked([("a", {STRUCK}), ("", ()), ("b", {STRUCK})]), "~~ab~~")
        self.assertEqual(marked([("a", ()), ("  ", {STRUCK}), ("b", ())]), "a  b")

    def test_a_cut_counts_no_mark_and_closes_the_marks_it_leaves_open(self):
        self.assertEqual(cut("H<sub>2</sub>O ~~消す~~", 5), "H<sub>2</sub>O ~~消~~")
        self.assertEqual(cut("~~a<sup>bc</sup>d~~", 2), "~~a<sup>b</sup>~~")
        self.assertEqual((cut("ab~~cd~~", 2), cut("plain", 3)), ("ab", "pla"))
        self.assertEqual(cut("~~a<sup>b</sup>c~~d<sub>e</sub>f", 5), "~~a<sup>b</sup>c~~d<sub>e</sub>")
        self.assertEqual((cut("x</sup>y" * 9, 3), cut("価格 ~~ 未定", 40)), ("x</sup>yx", "価格 ~~ 未定"))

    def test_unmarked_text_is_what_the_file_spells(self):
        self.assertEqual(unmarked("締切は ~~3月1日~~ x<sup>2</sup> H<sub>2</sub>O"), "締切は 3月1日 x2 H2O")
        self.assertEqual(squash("~~3月 1日~~"), "3月1日")
        self.assertEqual((unmarked(None), squash(None)), ("", ""))


class Shapes(unittest.TestCase):
    def test_a_run_says_its_strike_and_its_baseline(self):
        tx = body("<a:p>" + run("承認者: ") + run("山田", strike="dblStrike") + run(" 佐藤") + "</a:p>"
                  "<a:p>" + run("x") + run("2", baseline="30000") + run(" H") + run("2", baseline="-25000") + run("O") + "</a:p>")
        self.assertEqual([t for t, _, _ in pptx._paragraphs(tx)], ["承認者: ~~山田~~ 佐藤", "x<sup>2</sup> H<sub>2</sub>O"])

    def test_a_run_takes_the_list_style_of_its_level_unless_it_says_otherwise(self):
        styles = '<a:lvl1pPr><a:defRPr strike="sngStrike"/></a:lvl1pPr>'
        tx = body("<a:p>" + run("消す") + run("残す", strike="noStrike") + "</a:p><a:p><a:pPr lvl=\"1\"/>" + run("二段目") + "</a:p>", styles)
        self.assertEqual([t for t, _, _ in pptx._paragraphs(tx)], ["~~消す~~残す", "二段目"])

    def test_a_run_without_properties_takes_the_list_style(self):
        tx = body('<a:p><a:r><a:t>素の run</a:t></a:r></a:p>', '<a:lvl1pPr><a:defRPr strike="sngStrike"/></a:lvl1pPr>')
        self.assertEqual([t for t, _, _ in pptx._paragraphs(tx)], ["~~素の run~~"])

    def test_a_baseline_of_naught_clears_an_inherited_raise(self):
        tx = body("<a:p>" + run("上") + run("並", baseline="0") + "</a:p>", '<a:lvl1pPr><a:defRPr baseline="30000"/></a:lvl1pPr>')
        self.assertEqual([t for t, _, _ in pptx._paragraphs(tx)], ["<sup>上</sup>並"])

    def test_a_paragraph_loses_the_spaces_around_it(self):
        tx = body("<a:p>" + run("  前後に空白 ", strike="sngStrike") + "</a:p>")
        self.assertEqual([t for t, _, _ in pptx._paragraphs(tx)], ["~~前後に空白~~"])


class Cells_(unittest.TestCase):
    def read(self):
        parts = {
            "xl/workbook.xml": f'<workbook {NS}><sheets><sheet name="s" sheetId="1" r:id="rId1"/></sheets></workbook>',
            "xl/_rels/workbook.xml.rels": f'<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="{REL}/worksheet" Target="worksheets/sheet1.xml"/></Relationships>',
            "xl/styles.xml": f'<styleSheet {NS}><fonts><font><name val="Calibri"/></font><font><strike/></font><font><strike val="0"/></font><font><strike val="false"/><vertAlign val="subscript"/></font></fonts><borders><border/></borders>'
                             '<cellXfs><xf fontId="0"/><xf fontId="1"/><xf fontId="2"/><xf fontId="3"/></cellXfs></styleSheet>',
            "xl/sharedStrings.xml": f'<sst {NS}><si><t>全体</t></si>'
                                    '<si><r><t xml:space="preserve">一部: </t></r><r><rPr><strike/></rPr><t>消した語</t></r><r><rPr><sz val="11"/></rPr><t xml:space="preserve"> 残る</t></r></si></sst>',
            "xl/worksheets/sheet1.xml": f'<worksheet {NS}><sheetData><row r="1"><c r="A1" t="s" s="1"><v>0</v></c><c r="B1" t="s"><v>1</v></c><c r="C1" t="s" s="1"><v>1</v></c></row>'
                                        '<row r="2"><c r="A2" s="1"><v>12</v></c><c r="B2" s="2"><v>13</v></c>'
                                        '<c r="C2" t="inlineStr"><is><r><t>m</t></r><r><rPr><vertAlign val="superscript"/></rPr><t>2</t></r></is></c>'
                                        '<c r="D2" t="inlineStr" s="1"><is><t>行内</t></is></c><c r="E2" s="3"><v>2</v></c></row></sheetData></worksheet>',
        }
        with tempfile.TemporaryDirectory() as d:
            path = os.path.join(d, "t.xlsx")
            with zipfile.ZipFile(path, "w") as z:
                for name, text in parts.items():
                    z.writestr(name, text)
            return xlsx.page(path, 1).cells.text

    def test_a_cell_says_the_strike_of_its_font_and_of_its_runs(self):
        self.assertEqual(self.read(), {
            (0, 0): "~~全体~~",
            (0, 1): "一部: ~~消した語~~ 残る",
            (0, 2): "~~一部: 消した語~~ 残る",  # a run without properties takes the cell's font; one with them, its own
            (1, 0): "~~12~~", (1, 1): "13",
            (1, 2): "m<sup>2</sup>", (1, 3): "~~行内~~", (1, 4): "<sub>2</sub>",
        })


class Writing(unittest.TestCase):
    def test_find_reads_through_the_marks(self):
        c = Cells(name="s", text={(0, 0): "締切は ~~3月1日~~"}, border={}, merged={}, xs=[0, 60, 120], ys=[0, 20, 40])
        pg = Page(number=1, width=120, height=40, cells=c, shapes=[Shape(id="2", box=[0, 20, 60, 20], kind="shape", text="H<sub>2</sub>O")])
        self.assertEqual(sheetfacts.find(pg, "は3月"), "- セル A1 「締切は ~~3月1日~~」\n")
        self.assertIn("H<sub>2</sub>O", sheetfacts.find(pg, "H2O"))
        pg.shapes[0].text = "x" * 38 + "H<sub>2</sub>O ~~消す~~"
        self.assertIn("「" + "x" * 38 + "H<sub>2</sub>」", sheetfacts.look(pg, "A1:B2"))

    def test_a_merged_table_keeps_the_raise_and_lower_as_tags(self):
        c = Cells(name="s", text={(0, 0): "x<sup>2</sup> < 4", (1, 0): "a", (1, 1): "b"}, border={}, merged={(0, 0): (0, 1)},
                  xs=[0, 60, 120], ys=[0, 20, 40])
        self.assertIn("<td colspan=\"2\">x<sup>2</sup> &lt; 4", "".join(sheet._table(c, c.text)))
        c.text[(1, 0)] = "H<sub>2</sub>O <b>"
        self.assertIn("<td>H<sub>2</sub>O &lt;b&gt;", "".join(sheet._table(c, c.text)))

    def test_find_on_a_slide_reads_through_the_marks(self):
        from docslice import facts
        from docslice.materials import Paragraph
        pg = Page(number=1, width=960, height=540, shapes=[Shape(id="1", box=[100, 100, 200, 40], kind="shape", text="締切は ~~3月1日~~", geometry="rect")],
                  paragraphs=[Paragraph(frame=[100, 100, 200, 40], text="締切は ~~3月1日~~", owner="1")])
        self.assertIn("締切は ~~3月1日~~", facts.find(pg, "は3月", 10))
        pg.paragraphs[0].text = "x" * 38 + "H<sub>2</sub>O ~~消す~~"
        self.assertIn("「" + "x" * 38 + "H<sub>2</sub>」", facts.look(pg, "A1:J10", 10))


if __name__ == "__main__":
    unittest.main()
