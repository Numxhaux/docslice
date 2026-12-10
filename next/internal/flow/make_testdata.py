"""Write testdata/flows.json: small flows made up here, read by the first implementation.

  python3 -I next/internal/flow/make_testdata.py

Each case holds a page (in the shape cmd/readdump writes), the box to read, the form, answers, and the ids of shapes
other areas name and of pictures left out, then the flow the first implementation reads (null when it reads none).
The structure is kept as the text json.dumps writes, to be held against pyjson.Dump to the byte.
"""
import json
import os
import random
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.join(HERE, "..", "..", "..")
sys.path.insert(0, os.path.join(ROOT, "src"))
from docslice import flow  # noqa: E402
from docslice.materials import Cells, Line, Page, Shape  # noqa: E402

TEXTS = ["申請する", "確認する", "承認", "差し戻す", "完了", "Plan", "ＡＢＣ", "受付\n担当", ""]


def page_of(d):
    c = d.get("cells")
    cells = c and Cells(name=c["name"], text={(r, k): v for r, k, v in c["text"]}, border={(r, k): s for r, k, s in c["border"]},
                        merged={(r, k): (r2, k2) for r, k, r2, k2 in c["merged"]}, xs=c["xs"], ys=c["ys"])
    return Page(number=d.get("number", 1), width=d["width"], height=d["height"],
                shapes=[Shape(id=s["id"], box=s["box"], kind=s.get("kind", "shape"), text=s.get("text", ""), geometry=s.get("geometry"),
                              frame_only=s.get("frame_only", False), group=s.get("group"), image=s.get("image")) for s in d.get("shapes", [])],
                lines=[Line(id=ln["id"], box=ln["box"], ends=[tuple(e) for e in ln["ends"]], path=[tuple(p) for p in ln.get("path", [])],
                            connects=list(ln.get("connects", [None, None])), dashed=ln.get("dashed", False), arrow=tuple(ln.get("arrow", [False, True])),
                            group=ln.get("group")) for ln in d.get("lines", [])],
                backdrop_texts=[(b, t) for b, t in d.get("backdrop_texts", [])], cells=cells)


def line(id, a, b, connects=(None, None), arrow=(False, True), path=None, dashed=False):
    a, b = [float(v) for v in a], [float(v) for v in b]  # a reader gives every place as a float
    path = path and [[float(v) for v in p] for p in path]
    pts = path or [a, b]
    xs, ys = [p[0] for p in pts], [p[1] for p in pts]
    out = dict(id=id, box=[min(xs), min(ys), max(xs) - min(xs), max(ys) - min(ys)], ends=[list(a), list(b)], connects=list(connects), arrow=list(arrow), dashed=dashed)
    if path:
        out["path"] = [list(p) for p in path]
    return out


def shape(id, x, y, text="", w=120.0, h=40.0, **more):
    return dict(id=id, box=[float(x), float(y), float(w), float(h)], kind="shape", text=text, geometry=more.pop("geometry", "rect"), **more)


def chain(rows=True, columns=False, dangling=False, labels=True, nameless=False, elbow=False, parted=False, nested=False, layout=False, bare=False):
    shapes = [shape("a", 200, 100, "申請する"), shape("b", 400, 100, "" if nameless else "確認する"),
              shape("c", 600, 90, "可否", 100, 60, geometry="flowChartDecision"), shape("d", 600, 260, "承認する"), shape("e", 800, 100, "差し戻す"),
              shape("f", 800, 260, "保管", geometry="flowChartMagneticDisk")]
    lines = [line("l1", (320, 120), (400, 120), ("a", "b")), line("l2", (520, 120), (600, 120), ("b", "c")),
             line("l3", (650, 150), (660, 260), ("c", "d")), line("l4", (700, 120), (800, 120), ("c", None)),
             line("l5", (720, 280), (800, 280), (None, None), arrow=(True, True))]
    if elbow:
        lines.append(line("l6", (860, 140), (260, 140), ("e", "a"), path=[(860, 140), (860, 200), (260, 200), (260, 140)], dashed=True))
    if dangling:
        lines.append(line("l7", (920, 140), (930, 400), ("e", None)))
        lines.append(line("l8", (60, 480), (160, 500)))
    if rows:
        shapes += [shape("h1", 20, 60, "申請者", 100, 150), shape("h2", 20, 220, "承認者", 100, 150)]
    if columns:
        shapes += [shape("v1", 180, 10, "受付", 360, 30), shape("v2", 560, 10, "審査", 380, 30)]
    if labels:
        shapes += [shape("t1", 740, 95, "否", 40, 20, frame_only=True), shape("t2", 660, 190, "可", 40, 20, frame_only=True)]
    if parted:  # plain lines along the lanes' edges, running on among the boxes
        lines += [line("r1", (20, 215), (950, 215), arrow=(False, False)), line("r2", (20, 375), (950, 375), arrow=(False, False))]
        if columns:
            lines.append(line("c1", (550, 5), (550, 500), arrow=(False, False)))
    if nested:  # a header further from the boxes, spanning the two
        shapes.append(shape("h0", 0, 60, "本社", 15, 310))
    if bare:  # a line that ends at a text standing on its own, and one whose end is answered with such a text
        shapes += [shape("m1", 890, 420, "メモ", 40, 20, frame_only=True), shape("m2", 400, 470, "控え", 40, 20, frame_only=True)]
        lines += [line("b1", (860, 140), (905, 418), ("e", None)), line("b2", (640, 300), (470, 440), ("d", None))]
    page = dict(width=960.0, height=540.0, shapes=shapes, lines=lines)
    if layout:  # headers that come from the layout
        page["backdrop_texts"] = [[[0.0, 60.0, 15.0, 150.0], "上段"], [[0.0, 220.0, 15.0, 150.0], "下段"]]
    return page


def nameless(passing=False, close=False):
    """A nameless diamond with lines to three boxes, and texts beside it: its name, and labels for some lines."""
    shapes = [shape("x", 400, 200, "", 100, 60, geometry="flowChartDecision"), shape("a", 150, 215, "入力"), shape("b", 650, 120, "受理"),
              shape("c", 650, 300, "却下"),
              shape("w0", 410, 170, "審査する", 80, 20, frame_only=True), shape("w1", 540, 180, "はい", 30, 16, frame_only=True),
              shape("w2", 540, 270, "いいえ" if not close else "はい", 30, 16, frame_only=True)]
    lines = [line("e1", (270, 230), (400, 230), ("a", "x")), line("e2", (500, 220), (650, 140), ("x", "b")), line("e3", (500, 240), (650, 320), ("x", "c"))]
    if passing:
        shapes.append(shape("d", 150, 400, "別件"))
        lines.append(line("e4", (270, 420), (650, 330), ("d", "c")))
        shapes.append(shape("w3", 560, 300, "保留", 30, 16, frame_only=True))
    return dict(width=900.0, height=500.0, shapes=shapes, lines=lines)


def random_flow(rnd):
    shapes, lines = [], []
    for k in range(rnd.randint(2, 7)):
        shapes.append(shape(f"s{k}", 40 + 150 * (k % 5), 60 + 120 * (k // 5) + rnd.choice([0, 0, 15]), rnd.choice(TEXTS),
                            geometry=rnd.choice(["rect", "rect", "flowChartDecision", "ellipse", "can", "flowChartDocument", None])))
    for k in range(rnd.randint(1, 8)):
        a, b = rnd.sample(shapes, 2)
        pa = (a["box"][0] + a["box"][2], a["box"][1] + a["box"][3] / 2)
        pb = (b["box"][0], b["box"][1] + b["box"][3] / 2)
        if rnd.random() < 0.15:
            pb = (pb[0] + rnd.uniform(-300, 300), pb[1] + rnd.uniform(-100, 200))
        lines.append(line(f"l{k}", pa, pb, (a["id"] if rnd.random() < 0.8 else None, b["id"] if rnd.random() < 0.7 else None),
                          (rnd.random() < 0.1, rnd.random() < 0.85), dashed=rnd.random() < 0.1))
    for k in range(rnd.randint(0, 3)):  # labels by the lines, as frames that draw nothing
        ln = rnd.choice(lines)
        mx, my = (ln["ends"][0][0] + ln["ends"][1][0]) / 2, (ln["ends"][0][1] + ln["ends"][1][1]) / 2
        shapes.append(shape(f"t{k}", mx - 10 + rnd.uniform(-20, 20), my - 20, rnd.choice(["はい", "いいえ", "Yes", "可"]), 30, 16, frame_only=True))
    if rnd.random() < 0.3:
        shapes += [shape("h1", 0, 40, "部署A", 30, 120, geometry="rect"), shape("h2", 0, 170, "部署B", 30, 120)]
        if rnd.random() < 0.6:
            lines.append(line("lane", (0, 165), (800, 165), arrow=(False, False)))
    if rnd.random() < 0.2:
        shapes.append(dict(id="p1", box=[700.0, 300.0, 80.0, 80.0], kind="picture", image="image1.png"))
        lines.append(line("lp", (680.0, 340.0), (700.0, 340.0), (None, "p1")))
    return dict(width=800.0, height=420.0, shapes=shapes, lines=lines)


def sheet_flow():
    """A flow over cells: lanes headed by cells ruled on all four sides, at the left."""
    ALL = dict(left="thin", right="thin", top="thin", bottom="thin")
    xs = [0.0, 80.0] + [80.0 + 100 * k for k in range(1, 6)]
    ys = [0.0, 20.0, 40.0, 60.0, 80.0]
    shapes = [shape("a", 100, 10, "出す", 80, 20), shape("b", 300, 10, "見る", 80, 20), shape("c", 300, 50, "決める", 80, 20, geometry="flowChartDecision")]
    lines = [line("f1", (180, 20), (300, 20), ("a", "b")), line("f2", (340, 30), (340, 50), ("b", "c")), line("f3", (380, 60), (460, 70), ("c", None)),
             line("f4", (80, 40), (580, 40), arrow=(False, False))]
    return dict(width=xs[-1], height=ys[-1], shapes=shapes, lines=lines,
                cells=dict(name="Flow", text=[[0, 0, "申請者"], [2, 0, "承認者"]], border=[[r, 0, dict(ALL)] for r in range(4)], merged=[[0, 0, 1, 0], [2, 0, 3, 0]], xs=xs, ys=ys))


def read(page, box, form, answers, others, hidden):
    f = flow.build(page_of(page), box, form, answers, frozenset(others), frozenset(hidden))
    if f is None:
        return None
    asks = [dict(key=q["key"], question=q["question"], box=q["box"], write=q["write"], options=q["options"], texts=q["texts"], lines=q["lines"],
                 marks=[[m[0], list(m[1])] for m in q["marks"]]) for q in f.asks]
    return dict(lines=f.lines, steps=f.steps, by_position=f.by_position, unsettled=f.unsettled, boxes=f.boxes, asks=asks, applied=f.applied, refused=f.refused,
                other_unsettled=f.other_unsettled, other_boxes=f.other_boxes, not_in_file=f.not_in_file, structure=json.dumps(f.structure, ensure_ascii=False))


GARBAGE = ["A=x B", "name=ほか", "A=9", "C=1", "B=-", "A=1+2", "A=1+1", "名前=1", "=", "A", "a=2", "name=3 A=1"]


def main():
    rnd = random.Random(20261211)
    cases = []

    def keep(name, page, box, form=None, answers=None, others=(), hidden=()):
        want = read(page, box, form, answers or {}, others, hidden)
        cases.append(dict(name=name, page=page, box=box, form=form or "", answers=answers or {}, others=list(others), hidden=list(hidden), want=want))
        return want

    def answered(name, page, box, form=None, others=()):
        """Read once, then again with each question given one of its options, words of one's own, or nonsense."""
        first = keep(name, page, box, form, others=others)
        if first and first["asks"]:
            answers = {}
            for k, q in enumerate(first["asks"]):
                answers[q["key"]] = rnd.choice([o["value"] for o in q["options"]] + GARBAGE + ["accept"])
            keep(name + ", answered", page, box, form, answers, others)
            keep(name + ", every question accepted", page, box, form, {"*": "accept"}, others)

    whole = [0.0, 0.0, 960.0, 540.0]
    answered("lanes in rows", chain(), whole)
    answered("lanes in rows, as steps", chain(), whole, "steps")
    answered("lanes in columns", chain(rows=False, columns=True), whole)
    answered("lanes both ways, ends tied to nothing", chain(columns=True, dangling=True, labels=False), whole, "steps")
    answered("a nameless box and an elbow line", chain(rows=False, nameless=True, elbow=True), whole)
    answered("others named elsewhere", chain(), whole, others=("e", "f"))
    keep("a picture hidden", chain(), whole, hidden=("f",))
    answered("lanes parted by lines, one header spanning two", chain(parted=True, nested=True), whole)
    answered("lanes both ways parted by lines, as steps", chain(columns=True, parted=True), whole, "steps")
    answered("lanes from the layout", chain(rows=False, layout=True), whole)
    answered("lines ending at bare texts", chain(rows=False, bare=True), whole)
    for name, page in [("texts shared out at a nameless shape", nameless()), ("texts shared out, a line passing by", nameless(passing=True)),
                       ("texts shared out, two the same", nameless(close=True)), ("texts shared out, both", nameless(True, True))]:
        answered(name, page, [0.0, 0.0, 900.0, 500.0])
        answered(name + ", as steps", page, [0.0, 0.0, 900.0, 500.0], "steps")
    answered("lines ending at bare texts, as steps", chain(parted=True, bare=True, dangling=True), whole, "steps")
    keep("no line tied to a shape", dict(width=300.0, height=200.0, shapes=[shape("a", 10, 10, "x")], lines=[line("l", (0, 0), (5, 5))]), [0.0, 0.0, 300.0, 200.0])
    answered("over cells", sheet_flow(), [0.0, 0.0, 580.0, 80.0])
    answered("over cells, as steps", sheet_flow(), [0.0, 0.0, 580.0, 80.0], "steps")
    for n in range(90):
        page = random_flow(rnd)
        answered(f"random {n}", page, [0.0, 0.0, 800.0, 420.0], rnd.choice([None, "steps", "mermaid"]))
    with open(os.path.join(HERE, "testdata", "flows.json"), "w", encoding="utf-8") as f:
        json.dump(cases, f, ensure_ascii=False, separators=(",", ":"))
    print(len(cases), "cases;", sum(1 for c in cases if c["want"] and c["want"]["asks"]), "ask;", sum(1 for c in cases if c["want"] and c["want"]["refused"]), "refuse")


if __name__ == "__main__":
    os.makedirs(os.path.join(HERE, "testdata"), exist_ok=True)
    main()
