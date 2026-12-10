import os
import argparse
import html
import json
import re
import sys
import tempfile
import time
import unittest
from unittest import mock

sys.path.insert(0, os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))), "src"))
from docslice import cli
from docslice.boxes import drawn, html_page, relation, spot, where
from docslice.image import Canvas
from docslice.marks import rgb
from docslice.materials import Page


class Where(unittest.TestCase):
    def test_a_box_to_the_page_edge_names_the_last_square(self):
        pg = Page(number=1, width=1200, height=600)
        rng, _, _ = where(pg, [900, 0, 300, 600], 12, [])
        self.assertEqual(rng, "J1:L6")

    def test_a_box_names_the_areas_it_overlaps(self):
        pg = Page(number=1, width=1200, height=600)
        _, _, over = where(pg, [0, 0, 150, 150], 12, [dict(n=1, box=[100, 100, 50, 50]), dict(n=2, box=[500, 500, 50, 50])])
        self.assertEqual(over, [1])


class Relation(unittest.TestCase):
    pg = Page(number=1, width=1200, height=600)
    boxes = [dict(letter="A", range="A1:B2"), dict(letter="B", range="D3")]
    areas = [dict(n=2, box=[0, 0, 600, 300]), dict(n=3)]

    def test_a_box_with_nothing_to_say_of_another_keeps_nothing(self):
        self.assertEqual(relation(self.pg, 12, self.areas, self.boxes, "A", None, None), {})

    def test_a_note_on_another_box_names_that_box_and_its_range(self):
        self.assertEqual(relation(self.pg, 12, self.areas, self.boxes, "A", "on", "B"), {"as": "on", "to": "B", "to_range": "D3"})

    def test_a_box_referred_to_from_an_area_names_the_area_and_its_range(self):
        self.assertEqual(relation(self.pg, 12, self.areas, self.boxes, "A", "refer", 2), {"as": "refer", "to": 2, "to_range": "A1:F3"})

    def test_a_box_referred_to_from_another_box_and_a_note_on_an_area_keep_their_relation(self):
        self.assertEqual(relation(self.pg, 12, self.areas, self.boxes, "A", "refer", "B")["as"], "refer")
        self.assertEqual(relation(self.pg, 12, self.areas, self.boxes, "A", "on", 2)["as"], "on")

    def test_true_is_not_area_1(self):
        with self.assertRaises(ValueError):
            relation(self.pg, 12, [dict(n=1, box=[0, 0, 10, 10])], self.boxes, "A", "on", True)

    def test_an_area_with_no_box_has_no_range(self):
        self.assertIsNone(relation(self.pg, 12, self.areas, self.boxes, "A", "refer", 3)["to_range"])

    def test_what_names_nothing_on_the_page_is_refused(self):
        for rel, to in (("on", "A"), ("on", "C"), ("on", 9), ("on", True), ("on", None), ("near", "B"), (None, "B"), (["on"], "B")):
            with self.subTest(rel=rel, to=to), self.assertRaises(ValueError):
                relation(self.pg, 12, self.areas, self.boxes, "A", rel, to)


class Arrows(unittest.TestCase):
    def test_an_arrow_is_drawn_from_a_box_to_what_it_is_a_note_on(self):
        canvas = Canvas(200, 100, bytes([255]) * 200 * 100 * 3)
        boxes = [dict(letter="A", kind="note", box=[10, 40, 20, 20], **{"as": "on", "to": 2})]
        c = drawn(canvas, [dict(n=2, kind="table", doubtful=False, box=[150, 40, 20, 20])], boxes)
        at = lambda x, y: tuple(c.px[(y * c.w + x) * 3:(y * c.w + x) * 3 + 3])
        self.assertEqual(at(100, 50), rgb("note"))  # half way between the two centres
        self.assertEqual(at(100, 20), (255, 255, 255))

    def test_without_a_relation_no_arrow_is_drawn(self):
        canvas = Canvas(200, 100, bytes([255]) * 200 * 100 * 3)
        c = drawn(canvas, [dict(n=2, kind="table", doubtful=False, box=[150, 40, 20, 20])], [dict(letter="A", kind="note", box=[10, 40, 20, 20])])
        self.assertEqual(tuple(c.px[(50 * c.w + 100) * 3:(50 * c.w + 100) * 3 + 3]), (255, 255, 255))

    def test_the_arrow_starts_at_the_box_centre_and_its_head_is_at_the_other_end(self):
        canvas = Canvas(200, 100, bytes([255]) * 200 * 100 * 3)
        boxes = [dict(letter="A", kind="note", box=[10, 40, 60, 40], **{"as": "on", "to": "B"}), dict(letter="B", kind="table", box=[150, 50, 20, 20])]
        c = drawn(canvas, [], boxes)
        at = lambda x, y: tuple(c.px[(y * c.w + x) * 3:(y * c.w + x) * 3 + 3])
        self.assertEqual(at(45, 60), rgb("note"))  # from the centre of A (40, 60), not its right edge
        self.assertEqual(at(150, 56), rgb("note"))  # on the head's lower arm, at B's centre (160, 60)
        self.assertEqual(at(60, 66), (255, 255, 255))  # no head at A

    def test_a_note_has_a_solid_arrow_and_a_reference_a_dashed_one(self):
        for rel, inked in (("on", True), ("refer", False)):
            canvas = Canvas(200, 100, bytes([255]) * 200 * 100 * 3)
            c = drawn(canvas, [dict(n=2, kind="table", doubtful=False, box=[150, 40, 20, 20])],
                      [dict(letter="A", kind="note", box=[10, 40, 20, 20], **{"as": rel, "to": 2})])
            with self.subTest(rel=rel):  # 60 from the start of the line: in a gap of a dashed line
                self.assertEqual(tuple(c.px[(50 * c.w + 80) * 3:(50 * c.w + 80) * 3 + 3]) == rgb("note"), inked)

    def test_an_area_with_no_box_gets_no_arrow(self):
        canvas = Canvas(200, 100, bytes([255]) * 200 * 100 * 3)
        c = drawn(canvas, [dict(n=3, kind="table", doubtful=False)], [dict(letter="A", kind="note", box=[10, 40, 20, 20], **{"as": "refer", "to": 3})])
        self.assertEqual(tuple(c.px[(50 * c.w + 100) * 3:(50 * c.w + 100) * 3 + 3]), (255, 255, 255))


class Line(unittest.TestCase):
    def ink(self, c, x, y):
        return tuple(c.px[(y * c.w + x) * 3:(y * c.w + x) * 3 + 3]) == (0, 0, 0)

    def test_a_line_is_centred_on_its_points(self):
        c = Canvas(100, 100, bytes([255]) * 100 * 100 * 3)
        c.line((0, 50), (100, 50), (0, 0, 0), width=4)
        self.assertEqual([self.ink(c, 50, y) for y in range(47, 54)], [False, True, True, True, True, False, False])

    def test_a_dashed_line_has_gaps_and_a_solid_one_has_none(self):
        dashed, solid = (Canvas(100, 100, bytes([255]) * 100 * 100 * 3) for _ in range(2))
        dashed.line((0, 50), (100, 50), (0, 0, 0), width=2, dashed=True)
        solid.line((0, 50), (100, 50), (0, 0, 0), width=2)
        self.assertEqual((self.ink(dashed, 5, 50), self.ink(dashed, 13, 50)), (True, False))
        self.assertTrue(self.ink(solid, 13, 50))

    def test_a_dashed_arrow_has_a_dashed_line(self):
        c = Canvas(100, 100, bytes([255]) * 100 * 100 * 3)
        c.arrow((0, 50), (100, 50), (0, 0, 0), width=2, dashed=True)
        self.assertFalse(self.ink(c, 13, 50))

    def test_a_line_of_no_length_is_a_dot(self):
        c = Canvas(10, 10, bytes([255]) * 10 * 10 * 3)
        c.line((5, 5), (5, 5), (0, 0, 0), width=2)
        self.assertTrue(self.ink(c, 5, 5))

    def test_a_line_mostly_off_the_picture_draws_its_part_on_it_without_stepping_along_the_rest(self):
        c = Canvas(100, 100, bytes([255]) * 100 * 100 * 3)
        start = time.monotonic()
        c.line((50, 50), (50, 5e7), (0, 0, 0), width=2)
        self.assertLess(time.monotonic() - start, 1)
        self.assertEqual(tuple(c.px[(90 * 100 + 50) * 3:(90 * 100 + 50) * 3 + 3]), (0, 0, 0))
        self.assertEqual(tuple(c.px[(40 * 100 + 50) * 3:(40 * 100 + 50) * 3 + 3]), (255, 255, 255))

    def test_a_line_wholly_off_the_picture_draws_nothing(self):
        c = Canvas(100, 100, bytes([255]) * 100 * 100 * 3)
        c.line((-500, 50), (-10, 5e7), (0, 0, 0), width=2)
        self.assertEqual(set(c.px), {255})


class Spot(unittest.TestCase):
    def test_a_box_as_parts_of_the_picture(self):
        self.assertEqual(spot([10, 20, 50, 40], [200, 100]), [0.05, 0.2, 0.25, 0.4])

    def test_without_a_box_or_a_size_there_is_no_spot(self):
        self.assertIsNone(spot(None, [200, 100]))
        self.assertIsNone(spot([10, 20, 50, 40], None))


class Page_(unittest.TestCase):
    def test_the_page_carries_the_relations_and_where_each_area_is(self):
        page = html_page([(1, "p1/areas.png", [(2, "table", "t", False, [0.1, 0.2, 0.3, 0.4])])], "x")
        self.assertEqual(json.loads(html.unescape(re.search(r'data-relations="([^"]*)"', page)[1])), {"on": "付ける", "refer": "参照にする"})
        self.assertEqual(json.loads(html.unescape(re.search(r'data-areas="([^"]*)"', page)[1])), [{"n": 2, "at": [0.1, 0.2, 0.3, 0.4]}])


class Keeping(unittest.TestCase):
    """answer --from keeps what a person drew: the relations reach area_feedback.json and drawn.png."""

    def keep(self, drawn_boxes):
        work = tempfile.mkdtemp()
        os.makedirs(os.path.join(work, "p1"))
        with open(os.path.join(work, "p1", "areas.json"), "w") as f:
            json.dump({"cols": 12}, f)
        with open(os.path.join(work, "p1", "doubts.json"), "w") as f:
            json.dump({"doubts": [], "areas": [dict(n=2, kind="table", box=[80, 0, 40, 20])]}, f)
        saved = []
        reader, drawer = mock.MagicMock(), mock.MagicMock()
        reader.return_value.page.return_value = Page(number=1, width=200, height=100)
        drawer.return_value.picture.return_value = Canvas(200, 100, bytes([255]) * 200 * 100 * 3)
        with mock.patch.object(cli, "reader", reader), mock.patch.object(cli, "drawer", drawer), \
                mock.patch.object(Canvas, "save", lambda c, path: saved.append((path, c))):
            cli._keep_boxes(argparse.Namespace(file="x.pptx", work=work, draw=None), 1, drawn_boxes, "")
        with open(os.path.join(work, "area_feedback.json")) as f:
            return json.load(f)[0]["boxes"], saved

    def test_relations_are_kept_with_the_other_end_and_drawn(self):
        boxes, saved = self.keep([dict(kind="note", at=[0.05, 0.4, 0.1, 0.2], **{"as": "on", "to": "B"}),
                                  dict(kind="table", at=[0.75, 0.4, 0.1, 0.2], **{"as": "refer", "to": 2})])
        self.assertEqual([(b["as"], b["to"], b["to_range"]) for b in boxes], [("on", "B", boxes[1]["range"]), ("refer", 2, "E1:H2")])
        (path, c), = saved
        self.assertTrue(path.endswith("drawn.png"))
        self.assertEqual(tuple(c.px[(50 * c.w + 90) * 3:(50 * c.w + 90) * 3 + 3]), rgb("note"))  # between A and B

    def test_a_box_that_names_itself_is_refused(self):
        with self.assertRaises(ValueError):
            self.keep([dict(kind="note", at=[0.05, 0.4, 0.1, 0.2], **{"as": "on", "to": "A"})])


if __name__ == "__main__":
    unittest.main()
