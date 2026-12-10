import os
import sys
import unittest

sys.path.insert(0, os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))), "src"))
from docslice.boxes import drawn, relation, where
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

    def test_an_area_with_no_box_has_no_range(self):
        self.assertIsNone(relation(self.pg, 12, self.areas, self.boxes, "A", "refer", 3)["to_range"])

    def test_what_names_nothing_on_the_page_is_refused(self):
        for rel, to in (("on", "A"), ("on", "C"), ("on", 9), ("on", True), ("on", None), ("near", "B"), (None, "B")):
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


if __name__ == "__main__":
    unittest.main()
