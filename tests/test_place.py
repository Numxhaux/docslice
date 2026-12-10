import json
import types
import os
import sys
import unittest

sys.path.insert(0, os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))), "src"))
from docslice import grid
from docslice.image import Canvas
from docslice.materials import Line, Page, Paragraph, Shape, Table
from docslice.place import match_paragraphs, place, reading_order
from docslice.write import markdown

HINT = {"cols": 10, "areas": [{"from": "A1", "to": "J2", "kind": "text", "label": "上"}, {"from": "A3", "to": "J5", "kind": "figure", "label": "下の図"}]}


def page(**kw):
    return Page(number=7, width=1000, height=500, **kw)


class Grid(unittest.TestCase):
    def test_square_names_cover_both_ends(self):
        self.assertEqual(grid.square_box("B2", "C3", 100), [100, 100, 200, 200])
        self.assertEqual(grid.square_box("C3", "B2", 100), [100, 100, 200, 200])
        self.assertEqual(grid.square_box("AA1", "AA1", 10), [260, 0, 10, 10])
        self.assertIsNone(grid.square_box("B2", "3C", 100))

    def test_column_names_round_trip(self):
        for i in range(40):
            self.assertEqual(grid.col_index(grid.col_name(i)), i)


class Match(unittest.TestCase):
    def test_wrapped_paragraph_is_written_from_the_file(self):
        para = Paragraph(frame=[0, 0, 400, 60], text="あいう えお")
        lines = [[10, 30, 100, 20, "えお"], [10, 5, 100, 20, "あいう"], [500, 5, 50, 20, "別"]]
        matched, rest = match_paragraphs([para], lines)
        self.assertEqual([[b[4] for b in got] for _, got, _ in matched], [["あいう", "えお"]])
        self.assertEqual([b[4] for b in rest], ["別"])

    def test_drawn_list_marker_is_not_text(self):
        para = Paragraph(frame=[0, 0, 400, 30], text="項目")
        (_, got, marker), = match_paragraphs([para], [[10, 5, 100, 20, "•項目"]])[0]
        self.assertEqual(marker, "•")
        (_, got, marker), = match_paragraphs([para], [[30, 5, 100, 20, "項目"], [10, 5, 10, 20, "■"]])[0]
        self.assertEqual((marker, len(got)), ("■", 2))

    def test_letters_are_never_taken_as_a_marker(self):
        para = Paragraph(frame=[0, 0, 400, 30], text="終了")
        matched, rest = match_paragraphs([para], [[10, 5, 100, 20, "通知して終了"]])
        self.assertEqual((matched, len(rest)), ([], 1))

    def test_reading_order_is_rows_then_left_to_right(self):
        boxes = [[200, 11, 10, 20], [10, 50, 10, 20], [10, 10, 10, 20]]
        self.assertEqual(reading_order(boxes), [boxes[2], boxes[0], boxes[1]])


class Place(unittest.TestCase):
    def test_paragraph_follows_its_lines_and_figure_text_is_not_written(self):
        pg = page(paragraphs=[Paragraph(frame=[0, 0, 900, 60], text="本文です"), Paragraph(frame=[100, 300, 100, 40], text="箱")],
                  shapes=[Shape(id="2", box=[100, 300, 100, 40], kind="shape", text="箱")])
        placed = place(pg, [[10, 10, 100, 20, "本文"], [10, 250, 100, 20, "です"], [110, 310, 30, 20, "箱"]], HINT)
        self.assertEqual([d["id"] for d in placed.doubts], ["para-1-2"])
        md = markdown(placed)
        self.assertIn("本文です", md)
        self.assertIn("![下の図](area_2.png)", md)
        self.assertNotIn("箱", md)

    def test_a_turned_shape_stretches_its_area_by_what_it_covers_once_turned(self):
        # a tall arrow turned a quarter covers 200-400 across and 380-420 down
        pg = page(shapes=[Shape(id="1", box=[280, 300, 40, 200], turned=[200, 380, 200, 40], kind="shape", geometry="circularArrow")])
        placed = place(pg, [], HINT)
        self.assertEqual(placed.areas[1].box, [200, 380, 200, 40])

    def test_a_cut_paints_out_what_lies_in_it_and_keeps_what_text_or_a_line_runs_over(self):
        hint = {"cols": 10, "areas": [{"from": "A1", "to": "J5", "kind": "figure", "label": "図", "omit": ["A1:E5"]}]}
        pic = lambda i, x, **kw: Shape(id=i, box=[x, 100, 50, 50], kind="picture", image=f"{i}.png", **kw)
        pg = page(shapes=[pic("1", 100), pic("2", 300), pic("3", 450, group="g"), pic("4", 550, group="g"), pic("5", 700)],
                  lines=[Line(id="9", box=[300, 50, 0, 200], ends=[(320, 50), (320, 250)])])
        placed = place(pg, [], hint)
        self.assertEqual(placed.areas[0].blanked, [[[98.0, 98.0, 54.0, 54.0]]])  # 1 alone; 2 has a line over it; 3 and 4 go as one group, centred past the cut
        self.assertEqual([d["id"] for d in placed.doubts], ["blank-1"])

    def test_a_cut_keeps_a_group_whole_when_one_of_it_has_text(self):
        hint = {"cols": 10, "areas": [{"from": "A1", "to": "J5", "kind": "figure", "label": "図", "omit": ["A1:J5"]}]}
        pg = page(shapes=[Shape(id="1", box=[100, 100, 50, 50], kind="picture", image="a.png", group="g"),
                          Shape(id="2", box=[160, 100, 80, 50], kind="shape", text="氏名", group="g")])
        placed = place(pg, [], hint)
        self.assertEqual(placed.areas[0].blanked, [])
        self.assertEqual([d["id"] for d in placed.doubts], ["blank-1"])

    def test_table_is_written_from_the_file_and_its_drawn_lines_are_dropped(self):
        pg = page(tables=[Table(box=[0, 0, 900, 100], rows=[["名前", "値"], ["a|b", "1"]])])
        hint = {"cols": 10, "areas": [{"from": "A1", "to": "J2", "kind": "table", "label": ""}]}
        placed = place(pg, [[10, 10, 50, 20, "名前値"], [10, 120, 50, 20, "a|b1"]], hint)
        self.assertEqual(placed.doubts, [])
        self.assertEqual(markdown(placed), "| 名前 | 値 |\n| --- | --- |\n| a／b | 1 |\n")

    def test_doubts_are_reported_not_hidden(self):
        pg = page(paragraphs=[Paragraph(frame=[0, 400, 900, 40], text="はみ出し")], lines=[Line(id="9", box=[50, 50, 0, 300], ends=[(50, 50), (50, 350)])])
        hint = {"cols": 10, "areas": [{"from": "A1", "to": "J2", "kind": "text", "label": ""}, {"from": "A3", "to": "J4", "kind": "figure", "label": ""},
                                      {"from": "A9", "to": "Z", "kind": "figure", "label": ""}]}
        placed = place(pg, [[10, 410, 100, 20, "はみ出し"]], hint)
        self.assertEqual(sorted(d["id"] for d in placed.doubts), ["across-1-2", "empty-2", "grid-3", "kind-1", "loose"])
        self.assertIn("はみ出し", markdown(placed))

    def test_page_number_and_layout_decoration_are_left_out_quietly(self):
        pg = page(backdrop=[[0, 0, 1000, 40]])
        hint = {"cols": 10, "areas": [{"from": "A1", "to": "J1", "kind": "title", "label": ""}, {"from": "I5", "to": "J5", "kind": "note", "label": ""}]}
        placed = place(pg, [[950, 470, 20, 20, "7"]], hint)
        self.assertEqual(placed.doubts, [])
        self.assertTrue(all(a.left_out for a in placed.areas))

    def test_a_title_is_written_as_its_text_though_a_picture_lies_in_it(self):
        pg = page(paragraphs=[Paragraph(frame=[0, 0, 400, 60], text="年間計画")], shapes=[Shape(id="2", box=[800, 10, 100, 60], kind="picture")])
        drawn = [[10, 10, 100, 20, "年間計画"]]
        area = lambda kind, **more: {"cols": 10, "areas": [dict({"from": "A1", "to": "J1", "kind": kind, "label": "題"}, **more)]}
        self.assertEqual(markdown(place(pg, drawn, area("title"))), "# 年間計画\n")
        self.assertIn("![題](area_1.png)", markdown(place(pg, drawn, area("text"))))
        self.assertIn("![題](area_1.png)", markdown(place(pg, drawn, area("title"), None, {"title": ["picture", "words"]})))


    def test_a_title_is_a_heading_and_what_follows_its_first_paragraph_is_text(self):
        pg = page(paragraphs=[Paragraph(frame=[0, 0, 400, 60], text="年間\n計画"), Paragraph(frame=[0, 60, 400, 30], text="2026 年度")])
        placed = place(pg, [[10, 10, 100, 20, "年間"], [10, 30, 100, 20, "計画"], [10, 65, 100, 20, "2026 年度"]], {"cols": 10, "areas": [{"from": "A1", "to": "J1", "kind": "title", "label": ""}]})
        self.assertEqual(markdown(placed), "# 年間 計画\n\n2026 年度\n")


class Accounting(unittest.TestCase):
    def test_a_paragraph_the_picture_does_not_spell_is_written_from_the_file_and_counted(self):
        pg = page(paragraphs=[Paragraph(frame=[0, 0, 100, 40], text="解説書", owner="1"), Paragraph(frame=[90, 0, 200, 40], text="デジタル庁", owner="2"),
                              Paragraph(frame=[0, 100, 300, 40], text="本文", owner="3")])
        drawn = [[5, 10, 250, 20, "解説書デジタル庁"], [5, 110, 50, 20, "本文"], [600, 110, 50, 20, "絵だけの文字"]]  # two frames drawn as one line
        placed = place(pg, drawn, {"cols": 10, "areas": [{"from": "A1", "to": "J5", "kind": "text"}]})
        self.assertEqual(markdown(placed), "解説書\n\nデジタル庁\n\n本文\n\n絵だけの文字\n")
        self.assertEqual(placed.text, dict(paragraphs=3, written=3, in_figures=0, in_no_area=0, not_matched_to_the_picture=2, drawn_lines_not_in_the_file=1, written_by_answers_not_in_the_file=0, omitted=0, not_found_in_the_document=0))
        self.assertEqual([d["id"] for d in placed.doubts], ["undrawn"])


class ReadBack(unittest.TestCase):
    def test_text_missing_from_the_written_page_is_found(self):
        from docslice.write import not_found
        pg = page(paragraphs=[Paragraph(frame=[0, 0, 900, 60], text="本文です", owner="1")], tables=[Table(box=[0, 120, 900, 60], rows=[["氏名", "山田|太郎"]], id="t")])
        placed = place(pg, [[10, 10, 100, 20, "本文です"]], {"cols": 10, "areas": [{"from": "A1", "to": "J5", "kind": "text"}]})
        text = markdown(placed)
        self.assertEqual((not_found(placed, text), placed.text["not_found_in_the_document"], [d["id"] for d in placed.doubts]), ([], 0, []))
        self.assertEqual([t for t, _ in not_found(placed, text.replace("本文です", "本文").replace("氏名", ""))], ["本文です", "氏名"])


class Looking(unittest.TestCase):
    def test_look_and_find_tell_what_a_slide_holds(self):
        from docslice import facts
        pg = page(shapes=[Shape(id="1", box=[100, 100, 80, 40], kind="shape", text="受付", geometry="rect"),
                          Shape(id="2", box=[500, 100, 80, 40], kind="shape", geometry="ellipse", group="g"),
                          Shape(id="3", box=[500, 150, 80, 20], kind="shape", text="確認", group="g", frame_only=True)],
                  paragraphs=[Paragraph(frame=[100, 100, 80, 40], text="受付", owner="1"), Paragraph(frame=[500, 150, 80, 20], text="確認", owner="3")],
                  lines=[Line(id="9", box=[180, 120, 320, 0], ends=[(180, 120), (500, 120)], connects=["1", "2"], arrow=(False, True))])
        seen = facts.look(pg, "B2:C2", 10)
        self.assertIn("- 部品 1 図形 B2-B2 「受付」", seen)
        self.assertIn("- 線、矢印は終点: 部品 1 「受付」 B2-B2 から 文字のない図形（ellipse）、同じグループ g の文字「確認」 F2-F2 へ", seen)
        self.assertNotIn("部品 2", seen)
        self.assertEqual(facts.look(pg, "A5", 10), "# A5 にあるもの（マスは 10 列）\n- 何もない\n")
        self.assertEqual(len(facts.find(pg, "確認", 10).strip().split("\n")), 2)  # the text, and the line tied to its group


class Answers(unittest.TestCase):
    def setUp(self):
        self.pg = page(paragraphs=[Paragraph(frame=[0, 0, 900, 60], text="本文です", owner="1"), Paragraph(frame=[0, 450, 900, 40], text="外", owner="2")],
                       lines=[Line(id="9", box=[50, 150, 0, 100], ends=[(50, 150), (50, 250)])])
        self.drawn = [[10, 10, 100, 20, "本文"], [10, 250, 100, 20, "です"], [10, 460, 100, 20, "外"]]
        self.hint = {"cols": 10, "areas": [{"from": "A1", "to": "J2", "kind": "text"}, {"from": "A3", "to": "J4", "kind": "figure"}]}

    def ids(self, answers=None):
        placed = place(self.pg, self.drawn, self.hint, answers)
        return sorted(d["id"] for d in placed.doubts), placed

    def test_each_doubt_lists_its_choices(self):
        got, placed = self.ids()
        self.assertEqual(got, ["across-1-2", "empty-2", "kind-1", "loose", "para-1-2"])
        self.assertEqual({d["id"]: d["choices"] for d in placed.doubts}["para-1-2"], ["accept", "merge", "into"])

    def test_accept_settles_and_keeps_the_placement(self):
        got, placed = self.ids({"kind-1": {"choice": "accept"}})
        self.assertEqual((got, placed.settled), (["across-1-2", "empty-2", "loose", "para-1-2"], ["kind-1"]))

    def test_omit_leaves_it_out_of_the_document_and_counts_it(self):
        from docslice.write import markdown
        got, placed = self.ids({"kind-1": {"choice": "omit"}, "loose": {"choice": "omit"}})
        self.assertEqual(got, ["across-1-2", "empty-2", "para-1-2"])
        self.assertEqual((placed.text["written"], placed.text["in_no_area"], placed.text["omitted"], placed.text["paragraphs"]), (0, 0, 2, 2))
        self.assertNotIn("本文", markdown(placed))
        self.assertNotIn("外", markdown(placed))
        said = dict(self.hint, areas=[dict(self.hint["areas"][0], omit=True), self.hint["areas"][1]])  # the same, said in areas.json
        self.assertNotIn("kind-1", [d["id"] for d in place(self.pg, self.drawn, said).doubts])

    def test_merge_makes_one_area(self):
        got, placed = self.ids({"para-1-2": {"choice": "merge"}})
        self.assertEqual((got, len(placed.areas)), (["kind-1", "loose"], 1))

    def test_into_moves_things(self):
        got, placed = self.ids({"loose": {"choice": "into", "area": 1}, "para-1-2": {"choice": "into", "area": 2}})
        self.assertEqual(got, ["across-1-2", "kind-1", "kind-2"])  # the figure now holds a paragraph and nothing drawn
        self.assertEqual(markdown(placed), "![](area_1.png)\n\n外\n\n![](area_2.png)\n")

    def test_an_answer_that_fits_nothing_is_reported(self):
        _, placed = self.ids({"empty-7": {"choice": "drop"}, "para-1-2": {"choice": "drop"}, "kind-2": {"choice": "accept"}, "loose": {"choice": "into", "area": 9}})
        self.assertEqual(sorted(placed.answers_not_applied), ["empty-7", "kind-2", "loose", "para-1-2"])


class FlowSteps(unittest.TestCase):
    def shapes(self):
        box = lambda i, x, y, text="", geometry="roundRect", **kw: Shape(id=i, box=[x, y, 80, 40], kind="shape", text=text, geometry=geometry, **kw)
        return [box("1", 100, 100, "受付"), box("2", 300, 100, "", "diamond"), box("3", 500, 100, "終了"), box("4", 300, 300, "差戻し"), box("5", 700, 300, "別件"),
                Shape(id="6", box=[310, 110, 60, 20], kind="shape", text="可否", frame_only=True),
                Shape(id="7", box=[420, 100, 30, 15], kind="shape", text="Yes", frame_only=True)]

    def lines(self):
        line = lambda i, a, b, tie, **kw: Line(id=i, box=[0, 0, 1, 1], ends=[a, b], connects=tie, arrow=(False, True), **kw)
        return [line("11", (180, 120), (300, 120), ["1", "2"]), line("12", (380, 120), (500, 120), ["2", "3"]),
                line("13", (340, 140), (340, 300), ["2", None]), line("14", (100, 320), (300, 320), [None, "4"], dashed=True)]

    def steps(self, form=None, answers=None, **kw):
        from docslice import flow
        return flow.build(page(shapes=self.shapes(), lines=self.lines(), **kw), [0, 0, 1000, 500], form, answers)

    def test_lines_that_go_on_from_a_box_are_written_under_its_step(self):
        from docslice import flow
        box = lambda i, x, y, text: Shape(id=i, box=[x, y, 80, 40], kind="shape", text=text, geometry="roundRect")
        line = lambda i, a, b, **kw: Line(id=i, box=[0, 0, 1, 1], ends=[(0, 0), (1, 1)], connects=[a, b], **kw)
        shapes = [box("1", 100, 100, "受付"), box("2", 300, 100, "入力"), box("3", 300, 300, "台帳"), box("4", 300, 500, "検索\n照会")]
        lines = [line("11", "1", "2", arrow=(False, True)), line("12", "2", "3", arrow=(False, True), dashed=True), line("13", "3", "4", arrow=(False, False), dashed=True)]
        f = flow.build(page(shapes=shapes, lines=lines), [0, 0, 1000, 600], "steps", None)
        self.assertEqual(f.lines[:4], ["1. 受付", "2. 入力", "   - ⇢ 台帳", "     - … 検索 照会"])
        self.assertNotIn("手順につながらない線:", f.lines)

    def test_a_picture_inside_a_box_is_drawn_as_part_of_that_box(self):
        from docslice import flow
        box = lambda i, x, y, w, h, text: Shape(id=i, box=[x, y, w, h], kind="shape", text=text, geometry="rect")
        pic = Shape(id="9", box=[150, 150, 60, 40], kind="picture", image="people.png")
        line = Line(id="11", box=[0, 0, 1, 1], ends=[(300, 160), (500, 160)], connects=["1", "2"], arrow=(False, True))
        outer, inner = box("0", 50, 50, 400, 300, "ID provider"), box("1", 100, 100, 200, 120, "身元確認")
        f = flow.build(page(shapes=[outer, inner, box("2", 500, 100, 200, 120, "受付"), pic], lines=[line]), [0, 0, 1000, 500], "mermaid", None)
        self.assertEqual(len(f.structure["nodes"]), 3)
        self.assertEqual([n["name"] for n in f.structure["nodes"] if n["drawn_with"]["images"]], ["身元確認"])

    def test_a_line_tied_to_a_nameless_box_inside_a_named_one_is_tied_to_the_named_one(self):
        from docslice import flow
        box = lambda i, x, y, w, h, text="", geometry="rect": Shape(id=i, box=[x, y, w, h], kind="shape", text=text, geometry=geometry)
        shapes = [box("1", 100, 100, 200, 120, "申請者"), box("2", 280, 150, 18, 22), box("3", 500, 100, 200, 120, "IDプロバイダ"),
                  box("4", 495, 150, 18, 22), box("5", 560, 150, 60, 40, geometry="can")]
        lines = [Line(id="11", box=[0, 0, 1, 1], ends=[(298, 160), (495, 160)], connects=["2", "4"], arrow=(False, True)),
                 Line(id="12", box=[0, 0, 1, 1], ends=[(600, 220), (590, 190)], connects=["3", "5"], arrow=(False, True))]
        st = flow.build(page(shapes=shapes, lines=lines), [0, 0, 1000, 500], "mermaid", None).structure
        name = {n["id"]: n["name"] for n in st["nodes"]}
        self.assertEqual(len(st["nodes"]), 3)  # the two small boxes go into their named boxes; the store of data stays a step
        self.assertIn(("申請者", "IDプロバイダ"), [(name[ln["from"]], name[ln["to"]]) for ln in st["lines"]])

    def test_a_text_inside_a_box_with_no_box_inside_it_is_part_of_that_box_not_a_label(self):
        from docslice import flow
        box = lambda i, x, y, w, h, text, frame_only=False: Shape(id=i, box=[x, y, w, h], kind="shape", text=text, geometry="rect", frame_only=frame_only)
        shapes = [box("1", 100, 100, 300, 150, "身元確認"), box("2", 200, 140, 180, 80, "属性情報で識別する", True),
                  box("3", 100, 400, 300, 60, "受付"), box("4", 260, 300, 60, 30, "登録", True)]
        line = Line(id="11", box=[0, 0, 1, 1], ends=[(250, 250), (250, 400)], connects=["1", "3"], arrow=(False, True))
        st = flow.build(page(shapes=shapes, lines=[line]), [0, 0, 1000, 500], "mermaid", None).structure
        self.assertEqual(sorted(n["name"] for n in st["nodes"]), ["受付", "身元確認 属性情報で識別する"])
        self.assertEqual([ln["label"] for ln in st["lines"]], ["登録"])

    def test_a_long_label_written_beside_a_line_goes_to_that_line(self):
        from docslice import flow
        box = lambda i, x, y, w, h, text, frame_only=False: Shape(id=i, box=[x, y, w, h], kind="shape", text=text, geometry="rect", frame_only=frame_only)
        shapes = [box("1", 100, 100, 200, 100, "上"), box("2", 100, 400, 200, 100, "下"),
                  box("3", 206, 260, 260, 50, "とても長いラベルの文字です", True)]
        line = Line(id="11", box=[0, 0, 1, 1], ends=[(203, 200), (203, 400)], connects=["1", "2"], arrow=(False, True))
        st = flow.build(page(shapes=shapes, lines=[line]), [0, 0, 1000, 600], "mermaid", None).structure
        self.assertEqual([ln["label"] for ln in st["lines"]], ["とても長いラベルの文字です"])

    def test_the_structure_says_how_each_end_was_found_and_is_drawn_again(self):
        from docslice import redraw
        f = self.steps("steps")
        st = f.structure
        self.assertEqual([n["name"] for n in st["nodes"] if n["name"]][:2], ["受付", "可否"])
        self.assertEqual(sorted({ln["to_basis"] for ln in st["lines"]} | {ln["from_basis"] for ln in st["lines"]}), ["file", "position", "unsettled"])
        self.assertNotIn("＊", json.dumps(st, ensure_ascii=False))
        self.assertEqual(st["nodes"][1]["drawn_with"], dict(shapes=["diamond"], images=[]))
        drawn = redraw.svg(st, [0, 0, 1000, 500])
        self.assertIn("受付", drawn)
        self.assertEqual(drawn.count("<polyline"), len(st["lines"]))

    def test_the_flow_drawn_again_shows_images_and_brackets_as_what_they_are(self):
        from docslice import redraw
        node = lambda i, shape, box, name="", shapes=(), images=(): dict(id=i, name=name, shape=shape, box=box, basis="file", drawn_with=dict(shapes=list(shapes), images=[dict(name=m, box=box) for m in images]))
        st = dict(lanes=[], lane_lines=[], lines=[{"from": "n1", "to": "n2", "from_basis": "file", "to_basis": "file", "label": "", "label_basis": "", "dashed": False, "arrow": True, "points": [[50, 20], [100, 20]]},
                                                  {"from": "n3", "to": "n5", "from_basis": "file", "to_basis": "file", "label": "", "label_basis": "", "dashed": False, "arrow": False, "points": [[20, 80], [100, 120]]}],
                  nodes=[node("n1", "絵", [0, 0, 50, 40], "台帳", images=["a.png"]), node("n2", "図形", [100, 0, 80, 40], "受付"), node("n3", "図形", [10, 60, 10, 40], shapes=["leftBracket"]),
                         node("n4", "絵", [104, 4, 10, 10], images=["b.png"]), node("n5", "丸", [100, 110, 20, 20])])
        drawn = redraw.svg(st, [0, 0, 200, 150], "", {"a.png": b"a", "b.png": b"b"})
        self.assertEqual((drawn.count("<image"), drawn.count("<rect") - 1, drawn.count("（名前なし）")), (2, 1, 0))  # one frame, 受付's: an image is its own box, a bracket and a round mark need no name
        self.assertIn('<path d="M20.0,60.0 H10.0 V100.0 H20.0"', drawn)
        self.assertLess(drawn.index("受付"), drawn.index('x="104.0"'))  # the mark laid on 受付 is drawn after it
        self.assertEqual(redraw.svg(st, [0, 0, 200, 150]).count("<rect") - 1, 2)  # without the image files, the image's box is drawn as a box

    def test_a_kind_is_written_as_the_parts_said_for_it(self):
        from docslice.place import Area, parts_of, parts_said
        self.assertEqual(parts_said("picture,mermaid,redraw"), ["picture", "mermaid", "redraw"])
        self.assertIsNone(parts_said("nonsense"))
        self.assertEqual(parts_of(Area(n=1, hint=[0, 0, 1, 1], label="", kind="flow")), ["picture", "flow"])
        self.assertEqual(parts_of(Area(n=1, hint=[0, 0, 1, 1], label="", kind="text")), ["words"])
        self.assertEqual(parts_of(Area(n=1, hint=[0, 0, 1, 1], label="", kind="text", forms=["picture"])), ["picture"])

    def test_steps_follow_the_tied_lines_and_gaps_are_counted(self):
        f = self.steps("steps")
        self.assertEqual(f.lines[:7], ["1. 受付", "2. 可否", "   - → 3 へ", "   - Yes → 4 へ", "3. 差戻し", "4. 終了", ""])  # the dashed line into 差戻し comes from no box: it is counted and not written
        self.assertIn("線につながっていない箱: 別件", f.lines)
        self.assertEqual((f.steps, f.unsettled), (4, 1))

    def test_lanes_lead_each_step_when_the_layout_has_them(self):
        lanes = [([0, 50, 40, 150], "窓口"), ([0, 200, 40, 250], "裏方")]
        f = self.steps("steps", backdrop_texts=lanes)
        self.assertEqual((f.lines[0], f.lines[4]), ("1. 【窓口】受付", "3. 【裏方】差戻し"))
        chart = self.steps(backdrop_texts=lanes).lines  # left to itself a flow is a Mermaid chart, each lane a group
        self.assertEqual(chart[:4], ["```mermaid", "flowchart LR", '  subgraph lane1["窓口"]', '    n1["受付"]'])
        self.assertIn('  subgraph lane2["裏方"]', chart)

    def test_without_lanes_the_same_flow_is_a_mermaid_chart(self):
        f = self.steps()
        self.assertEqual(f.lines[:11], ["```mermaid", "flowchart LR", '  n1["受付"]', '  n2{"可否"}', '  n3["差戻し"]', '  n4["終了"]', '  n5["別件"]',
                                        "  n1 --> n2", '  n2 -->|"Yes"| n4', "  n2 --> n3", "```"])
        self.assertEqual((f.steps, f.unsettled), (4, 1))
        self.assertEqual(self.steps("mermaid", backdrop_texts=[([0, 50, 40, 150], "窓口"), ([0, 200, 40, 250], "裏方")]).lines[0], "```mermaid")

    def test_lanes_both_ways_lead_each_step_column_first(self):
        heads = [([0, 50, 40, 150], "窓口"), ([0, 200, 40, 250], "裏方"), ([50, 0, 400, 40], "受付"), ([450, 0, 500, 40], "交付")]
        f = self.steps("steps", backdrop_texts=heads)
        self.assertEqual((f.lines[0], f.lines[4], f.lines[5]), ("1. 【受付｜窓口】受付", "3. 【受付｜裏方】差戻し", "4. 【交付｜窓口】終了"))

    def lanes_on_the_page(self, parted=True):
        """Columns 住民 | 市区町村 (窓口 | 審査), headed by boxes on the page and parted by lines; one step in each column."""
        from docslice import flow
        box = lambda i, x, y, w, h, text: Shape(id=i, box=[x, y, w, h], kind="shape", text=text, geometry="rect")
        shapes = [box("h1", 0, 0, 200, 40, "住民"), box("h2", 200, 0, 400, 20, "市区町村"), box("h3", 200, 20, 200, 20, "窓口"), box("h4", 400, 20, 200, 20, "審査"),
                  box("1", 60, 100, 80, 40, "出す"), box("2", 260, 200, 80, 40, "受ける"), box("3", 460, 300, 80, 40, "決める")]
        lines = [Line(id="a", box=[0, 0, 0, 0], ends=[(100, 140), (300, 200)], connects=["1", "2"], arrow=(False, True)),
                 Line(id="b", box=[0, 0, 0, 0], ends=[(300, 240), (500, 300)], connects=["2", "3"], arrow=(False, True))]
        if parted:
            lines += [Line(id=f"d{x}", box=[0, 0, 0, 0], ends=[(x, 40), (x, 400)]) for x in (0, 200, 400, 600)] + [Line(id="foot", box=[0, 0, 0, 0], ends=[(0, 400), (600, 400)])]
        return flow.build(page(shapes=shapes, lines=lines), [0, 0, 1000, 500], "steps")

    def test_boxes_parted_by_lines_head_lanes_and_one_that_spans_others_holds_them(self):
        f = self.lanes_on_the_page()
        st = f.structure
        self.assertEqual([(l["id"], l["name"], l["within"], l["start"], l["end"], l["runs"]) for l in st["lanes"]],
                         [("l1", "住民", None, 0, 200, "down"), ("l2", "市区町村", None, 200, 600, "down"), ("l3", "窓口", "l2", 200, 400, "down"), ("l4", "審査", "l2", 400, 600, "down")])
        self.assertEqual([(n["name"], n["lane"], n["lanes"]) for n in st["nodes"]], [("出す", "住民", ["l1"]), ("受ける", "窓口", ["l3"]), ("決める", "審査", ["l4"])])
        self.assertEqual((len(st["lines"]), len(st["lane_lines"]), f.unsettled), (2, 5, 0))  # the lines that part the lanes are not lines of the flow
        self.assertEqual(f.lines[:3], ["1. 【住民】出す", "2. 【窓口】受ける", "3. 【審査】決める"])

    def test_boxes_side_by_side_that_no_line_parts_stay_boxes(self):
        st = self.lanes_on_the_page(parted=False).structure
        self.assertEqual((st["lanes"], len(st["nodes"]), {n["lane"] for n in st["nodes"]}), ([], 7, {""}))

    def test_a_lane_runs_to_the_lines_drawn_along_its_edges_though_its_header_is_smaller(self):
        from docslice import flow
        box = lambda i, x, y, w, h, text: Shape(id=i, box=[x, y, w, h], kind="shape", text=text, geometry="rect")
        shapes = [box("h1", 0, 8, 40, 84, "住民"), box("h2", 0, 108, 40, 84, "窓口"), box("1", 100, 94, 80, 26, "出す"), box("2", 300, 180, 80, 26, "受ける")]
        lines = [Line(id="a", box=[0, 0, 0, 0], ends=[(180, 107), (300, 193)], connects=["1", "2"], arrow=(False, True))]
        lines += [Line(id=f"d{y}", box=[0, 0, 0, 0], ends=[(0, y), (600, y)]) for y in (0, 100, 200)]
        st = flow.build(page(shapes=shapes, lines=lines), [0, 0, 1000, 500]).structure
        self.assertEqual([(l["name"], l["start"], l["end"]) for l in st["lanes"]], [("住民", 0, 100), ("窓口", 100, 200)])
        self.assertEqual([(n["name"], n["lane"]) for n in st["nodes"]], [("出す", "窓口"), ("受ける", "窓口")])  # each sticks out past the header, not past the line

    def test_a_layout_header_that_spans_others_is_the_lane_they_are_within(self):
        heads = [([0, 50, 20, 300], "担当課"), ([20, 50, 20, 150], "窓口"), ([20, 200, 20, 150], "裏方"), ([0, 0, 40, 40], "住民")]
        f = self.steps("steps", backdrop_texts=heads)
        self.assertEqual([(l["name"], l["within"]) for l in f.structure["lanes"]], [("住民", None), ("担当課", None), ("窓口", "l2"), ("裏方", "l2")])
        self.assertEqual((f.lines[0], f.lines[4]), ("1. 【窓口】受付", "3. 【裏方】差戻し"))
        from docslice import redraw
        self.assertIn("担当課 / 窓口", redraw.svg(f.structure, [0, 0, 1000, 500]))

    def test_the_chart_holds_a_lane_within_the_lane_it_is_within_in_the_order_they_lie(self):
        from docslice import flow
        heads = [([0, 50, 20, 300], "担当課"), ([20, 50, 20, 150], "窓口"), ([20, 200, 20, 150], "裏方"), ([0, 0, 40, 40], "住民")]
        chart = self.steps(backdrop_texts=heads).lines
        self.assertEqual(chart[2:13], ['  subgraph lane1["担当課"]', '    subgraph lane2["窓口"]', '      n1["受付"]', '      n2{"可否"}', '      n4["終了"]', "    end",
                                       '    subgraph lane3["裏方"]', '      n3["差戻し"]', '      n5["別件"]', "    end", "  end"])
        box = lambda i, y, text: Shape(id=i, box=[100, y, 80, 40], kind="shape", text=text, geometry="roundRect")
        up = flow.build(page(shapes=[box("1", 300, "始め"), box("2", 100, "終り")], lines=[Line(id="9", box=[0, 0, 1, 1], ends=[(140, 300), (140, 140)], connects=["1", "2"], arrow=(False, True))],
                             backdrop_texts=[([0, 50, 40, 150], "上"), ([0, 200, 40, 150], "下")]), [0, 0, 400, 400]).lines
        self.assertEqual(up[2:8], ['  subgraph lane1["上"]', '    n2["終り"]', "  end", '  subgraph lane2["下"]', '    n1["始め"]', "  end"])  # 下 is met first, 上 lies first

    def test_a_box_with_no_name_is_written_with_none(self):
        from docslice import flow
        box = lambda i, x, text: Shape(id=i, box=[x, 100, 80, 40], kind="shape", text=text, geometry="rect")
        pg = page(shapes=[box("1", 100, "受付"), box("2", 300, "")], lines=[Line(id="9", box=[0, 0, 1, 1], ends=[(180, 120), (300, 120)], connects=["1", "2"], arrow=(False, True))])
        self.assertEqual(flow.build(pg, [0, 0, 1000, 500]).lines, ["```mermaid", "flowchart LR", '  n1["受付"]', '  n2[" "]', "  n1 --> n2", "```"])
        self.assertEqual(flow.build(pg, [0, 0, 1000, 500], "steps").lines[:2], ["1. 受付", "2."])

    def test_a_line_with_an_end_at_no_box_is_left_out_of_the_chart_and_still_counted(self):
        from docslice import flow
        loose = Line(id="15", box=[0, 0, 1, 1], ends=[(950, 20), (950, 480)], connects=[None, None], arrow=(False, False))
        f = flow.build(page(shapes=self.shapes(), lines=self.lines() + [loose]), [0, 0, 1000, 500])
        self.assertEqual((len(f.structure["lines"]), f.unsettled), (5, 3))  # the dashed line's end and the two ends of the loose line
        self.assertEqual(f.lines[-1], "```")  # the chart, and under it nothing the file does not say
        self.assertFalse(any(l.startswith("  u") for l in f.lines))

    def lanes_of_a_sheet(self, gap=False):
        """Columns 住民 | 窓口 headed by ruled cells in row 2, their side rules running down the sheet; a ruled title cell in row 0, apart from them, and beside them a text no rule boxes."""
        from docslice import flow
        from docslice.materials import Cells
        all_round = dict(left="thin", right="thin", top="thin", bottom="thin")
        border = {(0, 0): all_round, (2, 0): all_round, (2, 1): all_round}
        border.update({(r, c): dict(left="thin", right="thin") for r in range(4 if gap else 3, 7) for c in (0, 1)})
        cells = Cells(name="s", text={(0, 0): "区分", (2, 0): "住民", (2, 1): "窓口", (2, 2): "備考"}, border=border, merged={}, xs=[0, 200, 400, 600], ys=[0, 20, 40, 60, 100, 240, 340, 440])
        shapes = [Shape(id="1", box=[60, 150, 80, 40], kind="shape", text="出す", geometry="roundRect"), Shape(id="2", box=[260, 250, 80, 40], kind="shape", text="受ける", geometry="roundRect")]
        lines = [Line(id="a", box=[0, 0, 0, 0], ends=[(140, 170), (260, 270)], connects=["1", "2"], arrow=(False, True))]
        return flow.build(page(shapes=shapes, lines=lines, cells=cells), [0, 0, 1000, 500], "steps")

    def test_ruled_cells_of_a_sheet_head_lanes_when_their_rules_run_on_down(self):
        f = self.lanes_of_a_sheet()
        self.assertEqual([(l["name"], l["start"], l["end"], l["runs"]) for l in f.structure["lanes"]], [("住民", 0, 200, "down"), ("窓口", 200, 400, "down")])  # 区分 has no rule under it, 備考 is not ruled all round
        self.assertEqual(f.lines[:2], ["1. 【住民】出す", "2. 【窓口】受ける"])

    def test_cells_whose_rules_stop_short_of_the_flow_head_no_lane(self):
        self.assertEqual(self.lanes_of_a_sheet(gap=True).structure["lanes"], [])

    def test_a_text_over_a_shape_names_it_though_a_line_from_the_shape_runs_under_the_text_frame(self):
        from docslice import flow
        over = Shape(id="6", box=[300, 95, 80, 60], kind="shape", text="可否", frame_only=True)  # its frame reaches below the shape, over line 13
        beside = Shape(id="9", box=[345, 142, 30, 12], kind="shape", text="いいえ", frame_only=True)  # a second text at the shape, by line 13
        st = flow.build(page(shapes=[s for s in self.shapes() if s.id != "6"] + [over, beside], lines=self.lines()), [0, 0, 1000, 500]).structure
        self.assertEqual((st["nodes"][1]["name"], [ln["label"] for ln in st["lines"]]), ("可否", ["", "Yes", "いいえ", ""]))

    def test_shapes_laid_exactly_over_each_other_are_one_step(self):
        from docslice import flow
        shapes = self.shapes() + [Shape(id="9", box=[500, 100, 80, 40], kind="shape", text="", geometry="roundRect")]
        f = flow.build(page(shapes=shapes, lines=self.lines()), [0, 0, 1000, 500], "steps")
        self.assertEqual(f.lines[:8], self.steps("steps").lines[:8])

    def test_texts_round_a_nameless_shape_are_shared_out_together(self):
        from docslice import flow
        box = lambda i, x, y, text="", geometry="roundRect": Shape(id=i, box=[x, y, 80, 40], kind="shape", text=text, geometry=geometry)
        word = lambda i, b, text: Shape(id=i, box=b, kind="shape", text=text, frame_only=True)
        line = lambda i, a, b, tie: Line(id=i, box=[0, 0, 1, 1], ends=[a, b], connects=tie, arrow=(False, True))
        shapes = [box("1", 100, 100, "受付"), box("2", 300, 100, "", "diamond"), box("3", 500, 100, "交付"), box("4", 300, 300, "差戻し")]
        lines = [line("11", (180, 120), (300, 120), ["1", "2"]), line("12", (380, 120), (500, 120), ["2", "3"]), line("13", (340, 140), (340, 300), ["2", "4"])]
        words = [word("6", [250, 80, 60, 18], "可否"), word("7", [385, 112, 25, 15], "Yes"), word("8", [332, 145, 16, 12], "No")]
        f = flow.build(page(shapes=shapes + words, lines=lines), [0, 0, 1000, 500], "steps")
        self.assertEqual(f.lines[:5], ["1. 受付", "2. 可否", "   - No → 3 へ", "   - Yes → 4 へ", "3. 差戻し"])
        # the same word laid twice in one place is read once, and a text that sits nearer something else leaves it open
        twice = flow.build(page(shapes=shapes + words + [word("9", [385, 112, 25, 15], "Yes")], lines=lines), [0, 0, 1000, 500], "steps")
        self.assertEqual(twice.lines[:5], f.lines[:5])
        loose = flow.build(page(shapes=shapes + words[:2] + [word("8", [345, 142, 16, 12], "No")], lines=lines), [0, 0, 1000, 500], "steps")
        self.assertEqual(loose.lines[1:4], ["2. 可否", "   - No → 3 へ", "   - Yes → 4 へ"])
        self.assertEqual((loose.unsettled, loose.structure["nodes"][1]["basis"]), (3, "unsettled"))
        # the open spot is one question: its texts numbered, its lines lettered, the present reading first among the options
        q, = loose.asks
        self.assertEqual((q["key"], q["texts"], q["options"][0]["value"]), ("n2", {"1": "可否", "2": "Yes", "3": "No"}, "name=1 B=2 C=3"))
        self.assertEqual([m[0] for m in q["marks"]], ["1", "2", "3", "A", "B", "C"])
        again = lambda given: flow.build(page(shapes=shapes + words[:2] + [word("8", [345, 142, 16, 12], "No")], lines=lines), [0, 0, 1000, 500], "steps", given)
        kept = again({"n2": "accept"})
        self.assertEqual((kept.lines[1:4], kept.asks, kept.applied), (["2. 可否", "   - No → 3 へ", "   - Yes → 4 へ"], [], ["n2"]))
        self.assertEqual(again({"*": "accept"}).lines[1:4], kept.lines[1:4])
        turned = again({"n2": "name=1 B=3 C=2"})
        self.assertEqual((turned.lines[1:4], turned.unsettled), (["2. 可否", "   - Yes → 3 へ", "   - No → 4 へ"], 0))
        typed = again({"n2": "name=可否 C=はい"})  # a text of the file by its words; a text the file does not hold is counted; an unused one is set aside
        self.assertEqual((typed.lines[1:3], typed.not_in_file), (["2. 可否", "   - はい → 3 へ"], 1))
        self.assertIn("Yes  \nNo", typed.lines)  # as they are, with no word of the tool's
        self.assertEqual([t["text"] for t in typed.structure["texts"]], ["Yes", "No"])
        two = [types.SimpleNamespace(text="台帳"), types.SimpleNamespace(text="台帳")]  # two things of one name: words cannot say which
        self.assertIsInstance(flow.read_answer("A=台帳", two, [None], False), str)
        self.assertEqual(flow.read_answer("A=2", two, [None], False)[2], [2])
        bad = again({"n2": "name=7"})
        self.assertEqual((list(bad.refused), bad.applied, len(bad.asks)), (["n2"], [], 1))

    def test_a_question_also_offers_the_lines_passing_by_its_texts(self):
        from docslice import flow
        box = lambda i, x, y, text="", geometry="roundRect": Shape(id=i, box=[x, y, 80, 40], kind="shape", text=text, geometry=geometry)
        word = lambda i, b, text: Shape(id=i, box=b, kind="shape", text=text, frame_only=True)
        line = lambda i, a, b, tie, **kw: Line(id=i, box=[0, 0, 1, 1], ends=[a, b], connects=tie, arrow=(False, True), **kw)
        shapes = [box("1", 100, 100, "受付"), box("2", 300, 100, "", "diamond"), box("3", 500, 100, "交付"), box("4", 300, 300, "差戻し"),
                  word("6", [250, 80, 60, 18], "可否"), word("7", [385, 112, 25, 15], "Yes"), word("8", [345, 142, 16, 12], "No")]
        lines = [line("11", (180, 120), (300, 120), ["1", "2"]), line("12", (380, 120), (500, 120), ["2", "3"]), line("13", (340, 140), (340, 300), ["2", "4"]),
                 line("15", (140, 140), (370, 300), ["1", "4"], path=[(140, 140), (140, 165), (370, 165), (370, 300)])]  # passes under 2, tied elsewhere
        again = lambda given=None: flow.build(page(shapes=shapes, lines=lines), [0, 0, 1000, 500], "steps", given)
        q, = again().asks
        self.assertEqual(q["lines"]["D"], "受付 → 差戻し")
        self.assertIn("   - No → 3 へ", again({"n2": "name=1 B=2 D=3"}).lines[:3])
        self.assertIn("   - Yes No → 4 へ", again({"n2": "name=1 B=2+3"}).lines)  # two texts on one line keep a space between them

    def test_what_another_area_names_is_not_left_over_here(self):
        from docslice import flow
        build = lambda others: flow.build(page(shapes=self.shapes(), lines=self.lines()), [0, 0, 1000, 500], "steps", others=others)
        self.assertIn("線につながっていない箱: 別件", build(frozenset()).lines)
        self.assertFalse(any("別件" in ln for ln in build(frozenset({"5"})).lines))

    def test_a_line_end_that_reaches_nothing_is_asked_about(self):
        f = self.steps("steps")
        q = next(q for q in f.asks if q["key"] == "e14a")
        self.assertEqual((q["texts"], [o["value"] for o in q["options"]]), ({"1": "受付", "2": "可否", "3": "Yes"}, ["A=-", "A=1", "A=2", "A=3"]))
        self.assertFalse(any("？" in ln for ln in f.lines))
        tied = self.steps("steps", answers={"e14a": "A=1"})
        self.assertIn("   - ⇢ 差戻し", tied.lines[:3])
        self.assertNotIn("e14a", [q["key"] for q in tied.asks])
        settled = self.steps("steps", answers={"e14a": "accept"})  # tied to nothing, and that is settled: still not a box of the file
        self.assertEqual((any("相手なし" in ln for ln in settled.lines), settled.unsettled), (False, 0))
        self.assertEqual([(ln["from"], ln["from_basis"]) for ln in settled.structure["lines"] if ln["from"] is None], [(None, "file")])
        self.assertEqual(list(self.steps("steps", answers={"e14a": "A=どこか"}).refused), ["e14a"])

    def test_a_group_whose_tied_shapes_overlap_is_one_step(self):
        from docslice import flow
        box = lambda i, x, text="", **kw: Shape(id=i, box=[x, 100, 80, 40], kind="shape", text=text, geometry="roundRect", **kw)
        line = lambda i, a, b, tie: Line(id=i, box=[0, 0, 1, 1], ends=[a, b], connects=tie, arrow=(False, True))
        icon = [box("a", 300, "確認", group="g"), Shape(id="b", box=[310, 110, 20, 20], kind="shape", text="", geometry="ellipse", group="g")]
        f = flow.build(page(shapes=[box("1", 100, "受付"), box("3", 500, "終了")] + icon,
                            lines=[line("11", (180, 120), (300, 120), ["1", "a"]), line("12", (330, 120), (500, 120), ["b", "3"])]), [0, 0, 1000, 500], "steps")
        self.assertEqual(f.lines[:3], ["1. 受付", "2. 確認", "3. 終了"])

    def test_no_tied_line_is_no_flow_and_the_area_says_so(self):
        from docslice import flow
        pg = page(shapes=self.shapes(), lines=[Line(id="11", box=[0, 0, 1, 1], ends=[(180, 120), (300, 120)])])
        self.assertIsNone(flow.build(pg, [0, 0, 1000, 500]))
        placed = place(pg, [], {"cols": 10, "areas": [{"from": "A1", "to": "J5", "kind": "flow", "label": "図"}]})
        self.assertEqual([d["id"] for d in placed.doubts], ["kind-1"])
        self.assertEqual(markdown(placed), "![図](area_1.png)\n")


class Facts(unittest.TestCase):
    def test_materials_are_named_by_the_squares_they_touch(self):
        from docslice.facts import facts, squares
        self.assertEqual(squares([100, 100, 200, 100], 100, 10, 5), "B2-C2")
        self.assertEqual(squares([-50, 450, 2000, 500], 100, 10, 5), "A5-J5")
        pg = page(tables=[Table(box=[0, 200, 1000, 100], rows=[["a", "b"], ["c"]], id="8")], paragraphs=[Paragraph(frame=[0, 0, 500, 50], text="題\n続き", owner="4")],
                  shapes=[Shape(id="4", box=[0, 0, 500, 50], kind="shape", text="題\n続き", frame_only=True), Shape(id="6", box=[0, 400, 50, 50], kind="shape")],
                  lines=[Line(id="9", box=[0, 0, 1, 1], ends=[(0, 0), (1, 1)], connects=["4", "5"])])
        f = facts(pg, 10)
        self.assertEqual(f["parts"], [dict(n=1, type="文字", squares="A1-E1", starts="題", paragraphs=1), dict(n=2, type="表", squares="A3-J3", starts="a / b", rows=2, columns=2)])
        self.assertEqual((f["rows"], f["shapes_without_a_number"], f["lines"]), (5, 1, dict(count=1, tied_at_both_ends=1)))

    def test_a_named_part_goes_to_its_area_whole_wherever_its_lines_are_drawn(self):
        pg = page(paragraphs=[Paragraph(frame=[0, 0, 400, 40], text="左の段", owner="4"), Paragraph(frame=[500, 0, 400, 40], text="右の段です", owner="5")],
                  shapes=[Shape(id="4", box=[0, 0, 400, 40], kind="shape", text="左の段", frame_only=True),
                          Shape(id="5", box=[500, 0, 400, 40], kind="shape", text="右の段です", frame_only=True)])
        drawn = [[10, 10, 100, 20, "左の段"], [510, 10, 100, 20, "右の段"], [510, 60, 100, 20, "です"]]  # the last line runs below its frame
        hint = {"areas": [{"parts": [2], "kind": "text", "label": ""}, {"parts": [1], "kind": "text", "label": ""}]}
        placed = place(pg, drawn, hint)
        self.assertEqual(placed.doubts, [])
        self.assertEqual(markdown(placed), "右の段です\n\n左の段\n")
        one = place(pg, drawn, {"areas": [{"parts": [2, 1], "kind": "text"}]})  # within an area, parts are written in the order named
        self.assertEqual(markdown(one), "右の段です\n\n左の段\n")
        again = place(pg, drawn, {"areas": [{"parts": [1], "kind": "text"}, {"parts": [1, 9], "kind": "text"}]})
        self.assertEqual([d["id"] for d in again.doubts if d["id"].startswith("grid")], ["grid-2"])


class Image(unittest.TestCase):
    def test_ppm_in_png_out(self):
        c = Canvas.from_ppm(b"P6\n4 2\n255\n" + bytes([255] * 24), scale=2)
        c.fill((0, 0, 1, 1), (255, 0, 0))
        self.assertEqual(bytes(c.px[:6]), b"\xff\x00\x00\xff\x00\x00")
        self.assertEqual((c.crop((1, 0, 1, 1)).w, c.crop((1, 0, 1, 1)).h), (2, 2))
        self.assertTrue(c.png().startswith(b"\x89PNG"))


class Questions(unittest.TestCase):
    def test_the_page_lists_each_doubt_with_what_can_be_answered(self):
        from docslice import ask
        doubts = [dict(page=3, id="flow-2-n9", what="どれが <名前> ですか", picture="p3/doubt_flow-2-n9.png", texts={"1": "Yes"}, lines={"A": "受付 → 可否"},
                       options=[dict(says="いまのまま", value="name=1"), dict(says="線 A のラベル = 1「Yes」", value="A=1")], write="同じ書き方で書く", choices=["accept", "set"]),
                  dict(page=4, id="overlap-2-3", what="重なる所にものがある", picture="p4/doubt_overlap-2-3.png", areas=[2, 3], choices=["accept", "merge", "into"])]
        page = ask.html_page(doubts, "a<b>.pptx")
        self.assertEqual(page.count("<section "), 2)
        for part in ("どれが &lt;名前&gt; ですか", "a&lt;b&gt;.pptx", 'data-page="3" data-id="flow-2-n9"', "2. 線 A のラベル = 1「Yes」", "自分で書く", "領域 3 に入れる",
                     "2 つの領域を 1 つにする", "分からない", 'src="p3/doubt_flow-2-n9.png"'):
            self.assertIn(part, page)
        self.assertEqual(page.count("自分で書く"), 2)  # every doubt can be answered in words
        self.assertEqual(page.count('data-sets="said"'), 2)  # saved as said, not as an answer the CLI reads
        self.assertNotIn("name=1 A=2", page)

    def test_the_flows_page_gives_each_flow_a_box_to_write_in(self):
        from docslice import redraw
        counts = dict(nodes=3, lines=2, position=1, unsettled=0)
        page = redraw.compare_page([(3, 2, "a<b>", "p3/area_2.png", "p3/flow_2.svg", counts), (5, 1, "c", "p5/area_1.png", "p5/flow_1.svg", counts)], "a<b>.pptx")
        self.assertEqual(page.count('<textarea class="said"'), 2)
        for part in ('data-page="3" data-flow="2"', 'data-page="5" data-flow="1"', 'id="save"', "a&lt;b&gt;", "page: Number(b.dataset.page), flow: Number(b.dataset.flow), said:"):
            self.assertIn(part, page)


if __name__ == "__main__":
    unittest.main()
