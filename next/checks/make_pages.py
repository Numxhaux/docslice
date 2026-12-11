"""Write the fixed text of the three pages for a person (styles, scripts, words) from the first implementation's, as
the templates next/internal/pages fills in.

  python3 -I next/checks/make_pages.py

Each page is made with no entry and the title @@TITLE@@; what an empty page says in place of entries is cut to @@BODY@@,
and the count of entries to @@COUNT@@.
"""
import os
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(HERE, "..", "..", "src"))
from docslice import ask, boxes, redraw  # noqa: E402

OUT = os.path.join(HERE, "..", "internal", "pages", "templates")


def cut(text, old, new):
    assert text.count(old) == 1, old
    return text.replace(old, new)


pages = {
    "questions.html": cut(ask.html_page([], "@@TITLE@@"), "<p>答える所は残っていません。</p>", "@@BODY@@"),
    "areas.html": cut(cut(boxes.html_page([], "@@TITLE@@"), "（0 ページ）", "（@@COUNT@@ ページ）"), "\n<script>", "@@BODY@@\n<script>"),
    "flows.html": cut(cut(redraw.compare_page([], "@@TITLE@@"), "（0 枚）", "（@@COUNT@@ 枚）"), "\n<script>", "@@BODY@@\n<script>"),
}
for name, text in pages.items():
    with open(os.path.join(OUT, name), "w", encoding="utf-8") as f:
        f.write(text)
    print(name, len(text), text.count("@@TITLE@@"))
