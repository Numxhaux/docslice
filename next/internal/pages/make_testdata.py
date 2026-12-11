"""Write testdata/pages.json: entries made up here, written as the three pages for a person by the first implementation.

  python3 -I next/internal/pages/make_testdata.py

questions: doubts as the work folder's doubts.json keeps them, with their page, and ask.html_page's text.
areas: pages as boxes.html_page takes them, and its text. flows: flows as redraw.compare_page takes them, and its text.
"""
import json
import os
import random
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(HERE, "..", "..", "..", "src"))
from docslice import ask, boxes, redraw  # noqa: E402
from docslice.place import KINDS  # noqa: E402

WORDS = ["", "申請", "a <b> & \"c\" 'd'", "長い文がここに入る。", "p3/area_1.png", "x\ny", "ﾃｽﾄ"]
TITLES = ["deck.pptx", "見積 <v2>.xlsx", "a & b's.pptx"]
CHOICES = ["accept", "merge", "into", "drop", "kind", "omit", "set", "all"]


def doubt(rnd, page):
    dd = dict(id=f"{rnd.choice(['overlap', 'kind', 'loose', 'flow', 'empty'])}-{rnd.randint(1, 30)}", what=rnd.choice(WORDS[1:]))
    if rnd.random() < 0.5:
        dd["areas"] = rnd.sample([1, 2, 3, 7, 12], rnd.randint(0, 3))
    if rnd.random() < 0.4:
        dd["options"] = [dict(says=rnd.choice(WORDS), value=rnd.choice(["", "a=b", "1=into 2"])) for _ in range(rnd.randint(0, 4))]
    if rnd.random() < 0.7:
        dd["choices"] = rnd.sample(CHOICES, rnd.randint(0, 5))
    if rnd.random() < 0.5:
        dd["kind"] = rnd.choice(list(KINDS) + ["nothing"])
    if rnd.random() < 0.5:
        dd["texts"] = {str(k): rnd.choice(WORDS) for k in range(1, rnd.randint(1, 4))}
    if rnd.random() < 0.5:
        dd["lines"] = {chr(65 + k): rnd.choice(WORDS) for k in range(rnd.randint(0, 3))}
    if rnd.random() < 0.5:
        dd["count"] = rnd.choice([0, 1, 12])
    if rnd.random() < 0.5:
        dd["shows"] = rnd.choice(["", "表", "a<b"])
    if rnd.random() < 0.3:
        dd["note"] = rnd.choice(WORDS)
    return dict(dd, page=page, picture=f"p{page}/doubt_{dd['id']}.png")


def questions(rnd):
    out, page = [], 1
    for _ in range(rnd.randint(0, 14)):
        page += rnd.choice([0, 0, 1, 3])
        out.append(doubt(rnd, page))
    return out


def areas(rnd):
    pages = []
    for _ in range(rnd.randint(0, 6)):
        number = rnd.randint(1, 20)
        listed = []
        for n in range(1, rnd.randint(1, 5)):
            at = rnd.choice([None, [round(rnd.random(), 4) for _ in range(4)], [0.0, 0.5, 1.0, 0.25]])
            listed.append([n, rnd.choice(list(boxes.COLORS) + ["nothing"]), rnd.choice(WORDS), rnd.random() < 0.4, at])
        pages.append([number, f"p{number}/areas.png" if rnd.random() < 0.8 else "a&b/<x>.png", listed])
    return pages


def flows(rnd):
    out = []
    for _ in range(rnd.randint(0, 6)):
        page, area = rnd.randint(1, 20), rnd.randint(1, 9)
        counts = dict(nodes=rnd.randint(0, 20), lines=rnd.randint(0, 20), position=rnd.randint(0, 5), unsettled=rnd.randint(0, 5))
        out.append([page, area, rnd.choice(WORDS), f"p{page}/area_{area}.png", rnd.choice([f"p{page}/flow_{area}.svg", "a&b/\"x\".svg"]), counts])
    return out


def main():
    rnd = random.Random(20261211)
    cases = dict(questions=[], areas=[], flows=[])
    for _ in range(12):
        title = rnd.choice(TITLES)
        q, a, f = questions(rnd), areas(rnd), flows(rnd)
        cases["questions"].append(dict(title=title, doubts=q, html=ask.html_page(q, title)))
        cases["areas"].append(dict(title=title, pages=a, html=boxes.html_page([tuple(p[:2]) + ([tuple(x) for x in p[2]],) for p in a], title)))
        cases["flows"].append(dict(title=title, flows=f, html=redraw.compare_page([tuple(x) for x in f], title)))
    with open(os.path.join(HERE, "testdata", "pages.json"), "w", encoding="utf-8") as f:
        json.dump(cases, f, ensure_ascii=False, separators=(",", ":"))
    print({k: len(v) for k, v in cases.items()})


if __name__ == "__main__":
    main()
