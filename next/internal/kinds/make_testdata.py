"""Write testdata/kinds.json: the kinds, parts and choices of the first implementation, and the parts it reads from words.

  python3 -I next/internal/kinds/make_testdata.py
"""
import json
import os
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(HERE, "..", "..", "..", "src"))
from docslice.place import CHOICES, KINDS, PARTS, PICTURE_KINDS, TEXT_KINDS, parts_said  # noqa: E402

SAID = [[], ["picture"], ["words", "picture"], ["x", "steps", "mermaid"], ["redraw", "redraw"], ["flow"], ["Picture"], [""], ["nothing"]]
with open(os.path.join(HERE, "testdata", "kinds.json"), "w", encoding="utf-8") as f:
    json.dump(dict(kinds=list(KINDS.items()), parts=list(PARTS), choices=CHOICES, picture=list(PICTURE_KINDS), text=list(TEXT_KINDS),
                   said=[[s, parts_said(s)] for s in SAID]), f, ensure_ascii=False, indent=1)
