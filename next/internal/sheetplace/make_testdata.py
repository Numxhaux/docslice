"""Write testdata/placements.json: small sheets made up here, placed by the first implementation.

  python3 -I next/internal/sheetplace/make_testdata.py

Each case holds a page (in the shape cmd/readdump writes), areas.json, answers, forms and the count of charts not
drawn, and the placement the first implementation makes of them (in the shape checks/sheetplace_same.py compares).
No range names row 0: the two differ there on purpose (docslice#9).
"""
import json
import os
import random
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.join(HERE, "..", "..", "..")
sys.path.insert(0, os.path.join(ROOT, "src"))
sys.path.insert(0, os.path.join(ROOT, "next", "checks"))
from docslice.materials import Cells, Line, Page, Shape  # noqa: E402
from docslice.sheet import place  # noqa: E402
from sheetplace_same import answers_to, by_cell, dump, made_up  # noqa: E402

WORDS = ["売上", "申請", "承認", "Plan", "ＡＢＣ", "ﾃｽﾄ", "2026/12/11", "a|b", "注意", "1,000", "&amp;", "x\ny", " 前後に空白 ", "<tag>"]


def page_of(d):
    c = d.get("cells")
    cells = c and Cells(name=c["name"], text={(r, k): v for r, k, v in c["text"]}, border={(r, k): s for r, k, s in c["border"]},
                        merged={(r, k): (r2, k2) for r, k, r2, k2 in c["merged"]}, xs=c["xs"], ys=c["ys"], hidden=c.get("hidden", False))
    return Page(number=d["number"], width=d["width"], height=d["height"], name=d.get("name", ""),
                shapes=[Shape(id=s["id"], box=s["box"], kind=s["kind"], text=s.get("text", ""), geometry=s.get("geometry"), frame_only=s.get("frame_only", False),
                              group=s.get("group"), image=s.get("image")) for s in d.get("shapes", [])],
                lines=[Line(id=ln["id"], box=ln["box"], ends=[tuple(e) for e in ln["ends"]], path=[tuple(p) for p in ln.get("path", [])],
                            connects=list(ln.get("connects", [None, None])), dashed=ln.get("dashed", False), arrow=tuple(ln.get("arrow", [False, False])),
                            group=ln.get("group")) for ln in d.get("lines", [])],
                cells=cells)


def line(id, a, b, connects=(None, None), arrow=(False, True)):
    return dict(id=id, box=[min(a[0], b[0]), min(a[1], b[1]), abs(b[0] - a[0]), abs(b[1] - a[1])], ends=[list(a), list(b)], connects=list(connects), arrow=list(arrow))


def grid(nr, nc, w=64.0, h=20.0):
    return [k * w for k in range(nc + 1)], [k * h for k in range(nr + 1)]


def sheet(number, nr, nc, text, border=(), merged=(), shapes=(), lines=(), w=64.0, h=20.0):
    xs, ys = grid(nr, nc, w, h)
    return dict(number=number, width=xs[-1], height=ys[-1], name=f"Sheet{number}", shapes=list(shapes), lines=list(lines),
                cells=dict(name=f"Sheet{number}", text=[list(t) for t in text], border=[list(b) for b in border], merged=[list(m) for m in merged], xs=xs, ys=ys))


ALL = dict(left="thin", right="thin", top="thin", bottom="thin")


def random_sheet(rnd, number):
    nr, nc = rnd.randint(3, 30), rnd.randint(2, 12)
    w, h = rnd.choice([64.0, 20.0, 100.0]), rnd.choice([20.0, 8.0])
    text, border, merged, taken = [], [], [], set()
    for _ in range(rnd.randint(0, 5)):  # merged cells
        r, c = rnd.randrange(nr), rnd.randrange(nc)
        r2, c2 = min(nr - 1, r + rnd.randint(0, 2)), min(nc + 1, c + rnd.randint(0, 3))  # a merge can run past the cells in use
        if (r, c) == (r2, c2) or any((i, j) in taken for i in range(r, r2 + 1) for j in range(c, c2 + 1)):
            continue
        taken |= {(i, j) for i in range(r, r2 + 1) for j in range(c, c2 + 1)}
        merged.append((r, c, r2, c2))
    for r in range(nr):
        for c in range(nc):
            if rnd.random() < 0.35:
                text.append((r, c, rnd.choice(WORDS)))
            if rnd.random() < 0.3:
                border.append((r, c, dict(rnd.sample(sorted(ALL.items()), rnd.randint(1, 4)))))
    rnd.shuffle(text)
    shapes, lines = [], []
    xs, ys = grid(nr, nc, w, h)
    for k in range(rnd.randint(0, 4)):
        x, y = rnd.uniform(0, xs[-1]), rnd.uniform(0, ys[-1])
        kind = rnd.choice(["shape", "shape", "picture"])
        s = dict(id=f"s{k + 1}", box=[x, y, rnd.choice([40.0, 120.0]), rnd.choice([20.0, 40.0])], kind=kind, geometry=rnd.choice(["rect", "chart" if kind == "picture" else "diamond", None]))
        if kind == "shape" and rnd.random() < 0.6:
            s["text"] = rnd.choice(WORDS + ["注記です", "  "])
        shapes.append(s)
    for k in range(rnd.randint(0, 4)):  # lines, many from a note to a cell
        notes = [s for s in shapes if s["kind"] == "shape"]
        if notes and rnd.random() < 0.7:
            s = rnd.choice(notes)
            a = (s["box"][0] + s["box"][2] / 2, s["box"][1] + s["box"][3] / 2)
            b = (rnd.uniform(-10, xs[-1] + 10), rnd.uniform(0, ys[-1]))
            lines.append(line(f"l{k + 1}", a, b, (s["id"] if rnd.random() < 0.6 else None, None)) if rnd.random() < 0.5 else line(f"l{k + 1}", b, a, (None, s["id"])))
        else:
            a = (rnd.uniform(0, xs[-1]), rnd.uniform(0, ys[-1]))
            lines.append(line(f"l{k + 1}", a, (a[0] + rnd.uniform(-100, 100), a[1] + rnd.uniform(-50, 50))))
    return sheet(number, nr, nc, text, border, merged, shapes, lines, w, h)


def boxed(r, c):
    return (r, c, dict(ALL))


def made_cases():
    out = []
    # a note pointing twice at one cell, another note at the same cell, a note pointing at an empty cell whose left
    # neighbour's text runs over it, and one pointing where no text is
    notes = [dict(id="n1", box=[300.0, 10.0, 100.0, 30.0], kind="shape", text="一つ目の注記"),
             dict(id="n2", box=[300.0, 60.0, 100.0, 30.0], kind="shape", text="二つ目\n注記"),
             dict(id="n3", box=[300.0, 110.0, 100.0, 30.0], kind="shape", text="どこも指さない"),
             dict(id="n4", box=[300.0, 160.0, 100.0, 30.0], kind="shape", text="線のない注記")]
    lines = [line("p1", (300, 25), (30, 30), ("n1", None)), line("p2", (300, 30), (40, 35), (None, None)),
             line("p3", (300, 75), (30, 30), ("n2", None)), line("p4", (300, 80), (150, 50), ("n2", None)),
             line("p5", (300, 125), (100, 190), ("n3", None))]
    text = [(1, 0, "指される"), (2, 1, "はみ出す長い字"), (5, 0, "a&amp;b"), (6, 0, "表|の字")]
    pointed = sheet(1, 10, 4, text, shapes=notes, lines=lines)
    out.append(("footnotes: one cell twice, a left neighbour, a pointer to nothing", pointed, dict(areas=[dict(range="A1:D10", kind="table")]), {}, {}, 0))
    out.append(("footnotes in no area", pointed, dict(areas=[]), {}, {}, 0))
    out.append(("pointer accepted, loose taken in", pointed, dict(areas=[dict(range="A1:B3", kind="text")]),
                {"pointer-p5": {"choice": "accept"}, "loose": {"choice": "into", "area": 1}, "missing": {"choice": "accept"}}, {}, 0))
    out.append(("loose omitted", pointed, dict(areas=[dict(range="A1:B3", kind="text")]), {"loose": {"choice": "omit"}}, {}, 0))
    merged = sheet(2, 6, 6, [(0, 0, "見出し"), (0, 2, "右"), (2, 1, "結合\nした字"), (2, 2, "隠れる"), (4, 4, "下")],
                   border=[boxed(0, 0), boxed(2, 1), boxed(2, 2), boxed(3, 1), boxed(3, 2), boxed(4, 4)], merged=[(2, 1, 3, 3), (4, 4, 5, 7)])
    out.append(("a merged cell over two areas goes where most of it is", merged,
                dict(areas=[dict(range="A1:B2", kind="title"), dict(range="B3:C4", kind="table"), dict(range="D3:F6", kind="table", label="右")]), {}, {}, 0))
    out.append(("a merged cell as an HTML table", merged, dict(areas=[dict(range="A1:F6", kind="table")]), {}, {}, 0))
    out.append(("kinds answered, one omitted", merged, dict(areas=[dict(range="A1:F2", kind="figure"), dict(range="A3:F6", kind="text")]),
                {"kind-1": {"choice": "kind", "kind": "title"}, "kind-2": {"choice": "omit"}, "kind-9": {"choice": "omit"}, "x": {"choice": "accept"}}, {}, 0))
    charts = sheet(3, 6, 4, [(0, 0, "表題")], shapes=[dict(id="c1", box=[10.0, 30.0, 100.0, 60.0], kind="picture", geometry="chart"),
                                                    dict(id="i1", box=[150.0, 30.0, 60.0, 60.0], kind="picture", image="image1.png")])
    out.append(("charts not drawn, a picture in a table", charts, dict(areas=[dict(range="A1:D6", kind="table", label="グラフ")]), {}, {}, 2))
    out.append(("charts accepted, picture said for the kind", charts, dict(areas=[dict(range="A1:A1", kind="text"), dict(range="A2:D6", kind="image")]),
                {"charts": {"choice": "accept"}}, {"text": ["picture"]}, 1))
    out.append(("ranges written wrongly or outside the sheet", charts,
                dict(areas=[dict(range="ZZ1", kind="text"), dict(range="A7:B9", kind="text"), dict(range="x", kind="text"), dict(kind="text"), dict(range=" $a$1 : $b$2 ", kind="note")]), {}, {}, 0))
    # a flow over cells: lanes headed by boxed cells at the left, one line tied to nothing at its end
    xs = [0.0, 80.0] + [80.0 + 100 * k for k in range(1, 6)]
    flow_text = [(0, 0, "申請者"), (2, 0, "承認者")]
    flow_border = [(r, c, dict(ALL)) for r in range(4) for c in range(1)] + [(1, c, dict(bottom="thin")) for c in range(1, 6)]
    flow_shapes = [dict(id="a", box=[100.0, 10.0, 80.0, 20.0], kind="shape", text="出す"), dict(id="b", box=[300.0, 10.0, 80.0, 20.0], kind="shape", text="見る"),
                   dict(id="c", box=[300.0, 50.0, 80.0, 20.0], kind="shape", text="決める", geometry="flowChartDecision")]
    flow_lines = [line("f1", (180, 20), (300, 20), ("a", "b")), line("f2", (340, 30), (340, 50), ("b", "c")), line("f3", (380, 60), (460, 70), ("c", None))]
    fs = dict(number=4, width=xs[-1], height=80.0, name="Flow", shapes=flow_shapes, lines=flow_lines,
              cells=dict(name="Flow", text=[list(t) for t in flow_text], border=[list(b) for b in flow_border], merged=[[0, 0, 1, 0], [2, 0, 3, 0]], xs=xs, ys=[0.0, 20.0, 40.0, 60.0, 80.0]))
    out.append(("a flow over cells with lanes", fs, dict(areas=[dict(range="A1:F4", kind="flow", **{"as": "redraw,steps"})]), {}, {}, 0))
    out.append(("a flow said as mermaid for its kind", fs, dict(areas=[dict(range="A1:F4", kind="flow")]), {}, {"flow": ["mermaid", "picture"]}, 0))
    out.append(("a flow with nothing tied", sheet(5, 3, 3, [(0, 0, "字")]), dict(areas=[dict(range="A1:C3", kind="flow")]), {}, {}, 0))
    out.append(("a flow's questions answered with what is not an option", fs, dict(areas=[dict(range="A1:F4", kind="flow")]), None, {}, 0))
    lines_only = sheet(6, 4, 3, [(0, 0, "一行目"), (1, 1, "二行目\n続き"), (3, 2, "三行目")])
    out.append(("one cell a row, none ruled, is written as lines", lines_only, dict(areas=[dict(range="A1:C4", kind="table")]), {}, {}, 0))
    out.append(("a title's first row is a heading", lines_only, dict(areas=[dict(range="A1:C4", kind="title")]), {}, {}, 0))
    return out


def main():
    rnd = random.Random(20261211)
    cases, seen, fell = [], {}, []

    def keep(name, page, hint, answers, forms, charts):
        fresh = lambda v: json.loads(json.dumps(v))
        try:
            placed = place(page_of(page), fresh(hint), fresh(answers), charts, forms)
        except ValueError:  # the first implementation falls over: kept with no placement to hold the Go one against
            fell.append(dict(name=name, page=page, hint=hint, answers=answers, forms=forms, charts=charts))
            return None
        d = by_cell(fresh(dump(placed)))
        cases.append(dict(name=name, page=page, hint=hint, answers=answers, forms=forms, charts=charts, want=d))
        for k in [x["id"].split("-")[0] for x in d["doubts"]] + ["settled"] * len(d["settled"]) + ["refused"] * len(d["refusals"]) + ["flows"] * sum(bool(a["flow"]) for a in d["areas"]):
            seen[k] = seen.get(k, 0) + 1
        seen["html tables"] = seen.get("html tables", 0) + ("<table>" in d["markdown"])
        seen["footnotes"] = seen.get("footnotes", 0) + ("[^" in d["markdown"])
        return placed

    for name, page, hint, answers, forms, charts in made_cases():
        if answers is None:
            asked = place(page_of(page), json.loads(json.dumps(hint)), {}, charts, forms).doubts
            answers = {d["id"]: dict(choice="set", value=v) for d, v in zip((x for x in asked if "options" in x), ["A=x B", "name=ほか", "A=9", "C=1", "B=-", "A=1+2"])}
        keep(name, page, hint, answers, forms, charts)
    for n in range(50):
        page = random_sheet(rnd, n % 9 + 1)
        hint, forms = made_up(rnd, page_of(page))
        charts = rnd.choice([0, 0, 0, 2])
        first = keep(f"random {n}", page, hint, {}, forms, charts)
        if first is not None:
            keep(f"random {n} answered", page, hint, answers_to(rnd, first, hint), forms, charts)
    out = os.path.join(HERE, "testdata", "placements.json")
    os.makedirs(os.path.dirname(out), exist_ok=True)
    with open(out, "w", encoding="utf-8") as f:
        json.dump(cases, f, ensure_ascii=False, separators=(",", ":"))
    with open(os.path.join(HERE, "testdata", "falls_over.json"), "w", encoding="utf-8") as f:
        json.dump(fell, f, ensure_ascii=False, separators=(",", ":"))
    print(len(cases), "cases,", len(fell), "falling over;", " ".join(f"{k} {v}" for k, v in sorted(seen.items())))


if __name__ == "__main__":
    main()
