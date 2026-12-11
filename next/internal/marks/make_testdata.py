"""Write testdata/marks.json: areas, a person's boxes and arrows made up here, marked by the first implementation.

  python3 -I next/internal/marks/make_testdata.py

Each case is a blank picture of a size and scale, what is marked on it in order, and the pixels after, compressed.
"""
import base64
import json
import os
import random
import sys
import zlib

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(HERE, "..", "..", "..", "src"))
from docslice import marks  # noqa: E402
from docslice.image import Canvas  # noqa: E402

KINDS = list(marks.COLORS) + ["", "nothing"]


def box(rnd, w, h):
    x, y = rnd.uniform(-20, w), rnd.uniform(-20, h)
    return [round(x, rnd.choice([0, 1, 2])), round(y, 1), round(rnd.uniform(0, w), 1), round(rnd.uniform(0, h), 1)]


def made_up(rnd, k):
    w, h, scale = rnd.randint(40, 160), rnd.randint(30, 120), rnd.choice([1.0, 1.5, 2.0, 0.75])
    ops = []
    for _ in range(rnd.randint(1, 4)):
        what = rnd.choice(["area", "person", "link"]) if k >= 3 else ["area", "person", "link"][k]
        if what == "area":
            ops.append(dict(op="area", box=box(rnd, w, h), n=rnd.choice([1, 7, 12, 105]), kind=rnd.choice(KINDS), doubtful=rnd.random() < 0.5))
        elif what == "person":
            ops.append(dict(op="person", box=box(rnd, w, h), letter=rnd.choice(["A", "B", "Z", "AA", "AB"]), kind=rnd.choice(KINDS)))
        else:
            start = [round(rnd.uniform(0, w), 1), round(rnd.uniform(0, h), 1)]
            end = rnd.choice([[start[0] + rnd.uniform(-60, 60), start[1]], [start[0], start[1] + rnd.uniform(-60, 60)], [rnd.uniform(-10, w + 10), rnd.uniform(-10, h + 10)]])
            ops.append(dict(op="link", start=start, end=[round(v, 1) for v in end], kind=rnd.choice(KINDS), refer=rnd.random() < 0.5))
    return dict(w=w, h=h, scale=scale, ops=ops)


def mark(case):
    pw, ph = int(case["w"] * case["scale"]), int(case["h"] * case["scale"])
    c = Canvas(pw, ph, b"\xff" * (pw * ph * 3), case["scale"])
    for o in case["ops"]:
        if o["op"] == "area":
            marks.area(c, o["box"], o["n"], o["kind"], o["doubtful"])
        elif o["op"] == "person":
            marks.person(c, o["box"], o["letter"], o["kind"])
        else:
            marks.link(c, tuple(o["start"]), tuple(o["end"]), o["kind"], "refer" if o["refer"] else "on")
    return dict(case, px=base64.b64encode(zlib.compress(bytes(c.px), 9)).decode())


def main():
    rnd = random.Random(20261211)
    cases = [mark(made_up(rnd, k)) for k in range(60)]
    with open(os.path.join(HERE, "testdata", "marks.json"), "w", encoding="utf-8") as f:
        json.dump(dict(colors=marks.COLORS, rgb={k: marks.rgb(k) for k in KINDS}, cases=cases), f, ensure_ascii=False, separators=(",", ":"))
    print(len(cases), "cases")


if __name__ == "__main__":
    main()
