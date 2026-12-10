import os
import sys
import unittest

sys.path.insert(0, os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))), "src"))
from docslice.boxes import where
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


if __name__ == "__main__":
    unittest.main()
