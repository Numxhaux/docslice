import os
import sys
import tempfile
import unittest

sys.path.insert(0, os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))), "src"))
from docslice import rules


class Rules(unittest.TestCase):
    def setUp(self):
        self.top = os.path.realpath(tempfile.mkdtemp())
        self.deep = os.path.join(self.top, "a", "b")
        os.makedirs(self.deep)

    def write(self, folder, text):
        path = os.path.join(folder, rules.NAME)
        with open(path, "w", encoding="utf-8") as f:
            f.write(text)
        return path

    def test_the_nearest_file_above_is_the_one_read(self):
        self.write(self.top, "遠い")
        near = self.write(os.path.join(self.top, "a"), "近い\n")
        self.assertEqual(rules.said(self.deep), f"rules {near}\n近い")

    def test_an_empty_file_is_no_rules(self):
        self.write(self.deep, " \n")
        self.assertEqual(rules.said(self.deep), "no rules")


if __name__ == "__main__":
    unittest.main()
