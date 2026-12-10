import os
import sys
import unittest
import xml.etree.ElementTree as ET

sys.path.insert(0, os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))), "src"))
from docslice.formats.pptx import _turned

A = "http://schemas.openxmlformats.org/drawingml/2006/main"


def xfrm(rot=None):
    return ET.fromstring(f'<a:xfrm xmlns:a="{A}"' + (f' rot="{rot}"' if rot is not None else "") + "/>")


class Turned(unittest.TestCase):
    def test_a_quarter_turn_swaps_width_and_height_about_the_centre(self):
        self.assertEqual([round(v, 6) for v in _turned([100, 50, 40, 200], xfrm(5400000))], [20, 130, 200, 40])

    def test_no_turn_or_a_half_turn_leaves_the_box(self):
        self.assertIsNone(_turned([100, 50, 40, 200], xfrm()))
        b = _turned([100, 50, 40, 200], xfrm(10800000))
        self.assertTrue(b is None or [round(v, 6) for v in b] == [100, 50, 40, 200])

    def test_an_eighth_turn_covers_the_corners(self):
        b = _turned([0, 0, 100, 100], xfrm(2700000))
        self.assertAlmostEqual(b[2], 100 * 2 ** 0.5)
        self.assertAlmostEqual(b[0] + b[2] / 2, 50)


if __name__ == "__main__":
    unittest.main()
