"""Write testdata/placements.json: small slides made up here, placed by the first implementation.

  python3 -I next/internal/place/make_testdata.py

Each case holds a page (in the shape cmd/readdump writes), the lines its picture draws, areas.json, answers and forms,
and the placement the first implementation makes of them (in the shape checks/place_same.py compares).
"""
import json
import os
import random
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.join(HERE, "..", "..", "..")
sys.path.insert(0, os.path.join(ROOT, "src"))
sys.path.insert(0, os.path.join(ROOT, "next", "checks"))
from docslice.materials import Line, Page, Paragraph, Shape, Table  # noqa: E402
from docslice.place import place  # noqa: E402
from place_same import answers_to, dump, made_up  # noqa: E402

W, H = 960.0, 540.0
WORDS = ["売上", "計画", "申請", "承認", "確認する", "Plan", "review", "ＡＢＣ", "ﾃｽﾄ", "２０２６年", "a|b", "注意：", "結果", "次へ", "完了", "差し戻し", "&amp;"]


def page_of(d):
    return Page(number=d["number"], width=d["width"], height=d["height"],
                paragraphs=[Paragraph(frame=p["frame"], text=p["text"], level=p.get("level", 0), owner=p.get("owner")) for p in d.get("paragraphs", [])],
                tables=[Table(box=t["box"], rows=t["rows"], id=t.get("id")) for t in d.get("tables", [])],
                shapes=[Shape(id=s["id"], box=s["box"], kind=s["kind"], text=s.get("text", ""), geometry=s.get("geometry"), frame_only=s.get("frame_only", False),
                              group=s.get("group"), image=s.get("image"), turned=s.get("turned")) for s in d.get("shapes", [])],
                lines=[Line(id=ln["id"], box=ln["box"], ends=[tuple(e) for e in ln["ends"]], path=[tuple(p) for p in ln.get("path", [])],
                            connects=list(ln.get("connects", [None, None])), dashed=ln.get("dashed", False), arrow=tuple(ln.get("arrow", [False, False])),
                            group=ln.get("group")) for ln in d.get("lines", [])],
                page_number_boxes=d.get("page_number_boxes", []), backdrop=d.get("backdrop", []),
                backdrop_texts=[(b, t) for b, t in d.get("backdrop_texts", [])])


def line(id, a, b, connects=(None, None), arrow=(False, True), path=None, dashed=False):
    xs, ys = [p[0] for p in (path or [a, b])], [p[1] for p in (path or [a, b])]
    out = dict(id=id, box=[min(xs), min(ys), max(xs) - min(xs), max(ys) - min(ys)], ends=[list(a), list(b)], connects=list(connects), arrow=list(arrow), dashed=dashed)
    if path:
        out["path"] = [list(p) for p in path]
    return out


def spelled(frame, text, rnd, marker=""):
    """The lines a picture draws for a paragraph: its text cut into one to three pieces, stacked in its frame."""
    cuts = sorted(rnd.sample(range(1, len(text)), min(len(text) - 1, rnd.randint(0, 2)))) if len(text) > 1 else []
    pieces = [text[i:j] for i, j in zip([0] + cuts, cuts + [len(text)])]
    out, y = [], frame[1] + 2
    for k, piece in enumerate(pieces):
        w = 12.0 * len(piece) + (14 if k == 0 and marker else 0)
        out.append([frame[0] + 2, y, w, 14.0, (marker if k == 0 else "") + piece])
        y += 16
    return out


def random_page(rnd, number):
    page = dict(number=number, width=W, height=H, paragraphs=[], tables=[], shapes=[], lines=[])
    drawn = []
    for k in range(rnd.randint(0, 5)):  # shapes, some holding paragraphs
        x, y = rnd.uniform(0, W - 120), rnd.uniform(0, H - 60)
        w, h = rnd.choice([80.0, 120.0, 200.0, 300.0]), rnd.choice([30.0, 50.0, 80.0])
        kind = "picture" if rnd.random() < 0.25 else "shape"
        s = dict(id=f"s{k + 1}", box=[x, y, w, h], kind=kind, geometry=rnd.choice(["rect", "diamond", "ellipse", None, "chart" if kind == "picture" else "rect"]))
        if rnd.random() < 0.15:
            s["group"] = "g1"
        if rnd.random() < 0.1:
            s["frame_only"] = True
        if rnd.random() < 0.05:
            s["turned"] = [x - 5, y - 5, w + 10, h + 10]
        if kind == "shape" and rnd.random() < 0.3:
            s["text"] = rnd.choice(WORDS)
        page["shapes"].append(s)
    for k in range(rnd.randint(0, 6)):  # paragraphs, most drawn
        owner = rnd.choice([s["id"] for s in page["shapes"]] + [None, None]) if page["shapes"] else None
        frame = next((list(s["box"]) for s in page["shapes"] if s["id"] == owner), None) or [rnd.uniform(0, W - 300), rnd.uniform(0, H - 60), 300.0, 50.0]
        text = "".join(rnd.choice(WORDS) for _ in range(rnd.randint(1, 3)))
        if rnd.random() < 0.1:
            text += "\n" + rnd.choice(WORDS)
        p = dict(frame=frame, text=text, level=rnd.choice([0, 0, 0, 1, 2]), owner=owner)
        page["paragraphs"].append(p)
        how = rnd.random()
        if how < 0.7:
            drawn += spelled(frame, text.replace("\n", ""), rnd, rnd.choice(["", "", "・", "1."]))
        elif how < 0.8:  # drawn below its frame
            drawn += spelled([frame[0], frame[1] + frame[3] + 4, frame[2], frame[3]], text.replace("\n", ""), rnd)
    if rnd.random() < 0.3:  # a table, its cells drawn
        x, y = rnd.uniform(0, W - 300), rnd.uniform(0, H - 100)
        rows = [[rnd.choice(WORDS) for _ in range(rnd.randint(1, 3))] for _ in range(rnd.randint(1, 3))]
        page["tables"].append(dict(box=[x, y, 300.0, 20.0 * len(rows)], rows=rows, id=f"t{number}"))
        for r, row in enumerate(rows):
            for c, cell in enumerate(row):
                drawn.append([x + 100 * c + 2, y + 20 * r + 2, 12.0 * len(cell), 14.0, cell])
    for _ in range(rnd.randint(0, 3)):  # text the file does not hold
        drawn.append([rnd.uniform(0, W), rnd.uniform(0, H), 60.0, 14.0, rnd.choice(WORDS)])
    if rnd.random() < 0.4:
        drawn.append([W - 40, H - 30, 10.0, 14.0, str(number)])  # the page number
    if rnd.random() < 0.2:
        page["page_number_boxes"] = [[W - 100, 10.0, 80.0, 20.0]]
        drawn.append([W - 90, 12.0, 10.0, 14.0, "‹#›"])
    if rnd.random() < 0.2:
        page["backdrop"] = [[0.0, H - 20, W, 20.0]]
    shapes = [s for s in page["shapes"] if not s.get("frame_only")]
    for k in range(rnd.randint(0, 4)):  # lines, some tied to shapes
        if len(shapes) >= 2 and rnd.random() < 0.7:
            a, b = rnd.sample(shapes, 2)
            pa = (a["box"][0] + a["box"][2] / 2, a["box"][1] + a["box"][3] / 2)
            pb = (b["box"][0] + b["box"][2] / 2, b["box"][1] + b["box"][3] / 2)
            page["lines"].append(line(f"l{k + 1}", pa, pb, (a["id"] if rnd.random() < 0.8 else None, b["id"] if rnd.random() < 0.8 else None),
                                      (False, rnd.random() < 0.8)))
        else:
            pa = (rnd.uniform(0, W), rnd.uniform(0, H))
            page["lines"].append(line(f"l{k + 1}", pa, (pa[0] + rnd.uniform(-200, 200), pa[1] + rnd.uniform(-100, 100))))
    rnd.shuffle(drawn)
    return page, drawn


def box(x, y, w=120.0, h=40.0):
    return [x, y, w, h]


def flow_page(rows_of_lanes=True, columns_of_lanes=False, dangling=False, labels=True):
    """Boxes A -> B -> (diamond) -> C / D, with lane heads at the left and/or above, and a label on a branch."""
    shapes = [dict(id="a", box=box(200, 100), kind="shape", text="申請する", geometry="rect"),
              dict(id="b", box=box(400, 100), kind="shape", text="確認する", geometry="rect"),
              dict(id="c", box=box(600, 90, 100, 60), kind="shape", text="可否", geometry="flowChartDecision"),
              dict(id="d", box=box(600, 260), kind="shape", text="承認する", geometry="rect"),
              dict(id="e", box=box(800, 100), kind="shape", text="差し戻す", geometry="rect")]
    lines = [line("l1", (320, 120), (400, 120), ("a", "b")), line("l2", (520, 120), (600, 120), ("b", "c")),
             line("l3", (650, 150), (660, 260), ("c", "d")), line("l4", (700, 120), (800, 120), ("c", None))]
    if dangling:
        lines.append(line("l5", (920, 140), (930, 400), ("e", None)))  # its end is tied to nothing and near nothing
        lines.append(line("l6", (60, 480), (160, 500), (None, None)))
    if rows_of_lanes:
        shapes += [dict(id="h1", box=[20.0, 60.0, 100.0, 150.0], kind="shape", text="申請者", geometry="rect"),
                   dict(id="h2", box=[20.0, 220.0, 100.0, 150.0], kind="shape", text="承認者", geometry="rect")]
    if columns_of_lanes:
        shapes += [dict(id="v1", box=[180.0, 10.0, 360.0, 30.0], kind="shape", text="受付", geometry="rect"),
                   dict(id="v2", box=[560.0, 10.0, 380.0, 30.0], kind="shape", text="審査", geometry="rect")]
    if labels:
        shapes.append(dict(id="t1", box=[740.0, 95.0, 40.0, 20.0], kind="shape", text="否", frame_only=True))
        shapes.append(dict(id="t2", box=[660.0, 190.0, 40.0, 20.0], kind="shape", text="可", frame_only=True))
    paragraphs = [dict(frame=s["box"], text=s["text"], owner=s["id"]) for s in shapes if s.get("text")]
    page = dict(number=2, width=W, height=H, shapes=shapes, lines=lines, paragraphs=paragraphs)
    drawn = [[p["frame"][0] + 4, p["frame"][1] + 4, 12.0 * len(p["text"]), 14.0, p["text"]] for p in paragraphs]
    return page, drawn


def made_cases():
    """Cases made by hand, each for a road the random ones rarely take."""
    out = []
    fp, fd = flow_page()
    whole = dict(cols=12, areas=[dict(**{"from": "A1", "to": "L7"}, kind="flow", label="流れ")])
    out.append(("flow with lanes in rows", fp, fd, whole, {}, {}))
    out.append(("flow as steps", fp, fd, dict(cols=12, areas=[dict(**{"from": "A1", "to": "L7"}, kind="flow", **{"as": "steps"})]), {}, {}))
    out.append(("flow said as redraw and words for its kind", fp, fd, whole, {}, {"flow": "redraw,words,mermaid"}))
    fp2, fd2 = flow_page(rows_of_lanes=False, columns_of_lanes=True)
    out.append(("flow with lanes in columns", fp2, fd2, whole, {}, {}))
    fp3, fd3 = flow_page(rows_of_lanes=True, columns_of_lanes=True, dangling=True, labels=False)
    out.append(("flow with lanes both ways and ends tied to nothing", fp3, fd3, whole, {}, {}))
    out.append(("flow accepted as it is", fp3, fd3, whole, {"flow-1": {"choice": "accept"}}, {}))
    out.append(("flow, every question accepted", fp3, fd3, whole, {"flow-1": {"choice": "all"}}, {}))
    out.append(("flow answers refused", fp3, fd3, whole, None, {}))  # filled in below from the questions asked
    out.append(("flow with no line tied to a shape", dict(number=1, width=W, height=H, shapes=[dict(id="a", box=box(10, 10), kind="shape", text="x")]),
                [], dict(cols=12, areas=[dict(**{"from": "A1", "to": "L7"}, kind="flow")]), {}, {}))
    pic = dict(number=1, width=W, height=H, shapes=[dict(id="p1", box=box(100, 100, 100, 100), kind="picture", image="image1.png"),
                                                    dict(id="p2", box=box(300, 100, 100, 100), kind="picture", image="image1.png"),
                                                    dict(id="s1", box=box(500, 100, 100, 100), kind="shape", text="残す"),
                                                    dict(id="g1a", box=box(100, 300, 50, 50), kind="shape", group="g"),
                                                    dict(id="g1b", box=box(160, 300, 50, 50), kind="shape", group="g")],
               lines=[line("l1", (250, 150), (290, 150), (None, "p2"))])
    out.append(("a cut blanks a picture and keeps what holds text or a tied line", pic, [],
                dict(cols=12, areas=[dict(**{"from": "A1", "to": "L7"}, kind="figure", omit=["B2:B3", "C2:D3", "F2:G3", "B5:C6"])]), {}, {}))
    out.append(("a cut written wrongly", pic, [], dict(cols=12, areas=[dict(**{"from": "A1", "to": "L7"}, kind="figure", omit=["x"])]), {}, {}))
    two = dict(number=3, width=W, height=H, paragraphs=[dict(frame=[100.0, 100.0, 400.0, 60.0], text="一つ目の段落です", owner="s1"),
                                                         dict(frame=[100.0, 300.0, 300.0, 30.0], text="下の段落", owner=None)],
               shapes=[dict(id="s1", box=[100.0, 100.0, 400.0, 60.0], kind="shape")], tables=[dict(box=[600.0, 300.0, 200.0, 40.0], rows=[["a", "b|c"], ["x\ny"]], id="t1")])
    drawn = [[102.0, 102.0, 120.0, 14.0, "一つ目の"], [102.0, 140.0, 120.0, 14.0, "段落です"], [102.0, 302.0, 60.0, 14.0, "下の段落"],
             [602.0, 302.0, 12.0, 14.0, "a"], [702.0, 302.0, 40.0, 14.0, "b|c"], [500.0, 500.0, 60.0, 14.0, "余白の字"], [930.0, 520.0, 10.0, 14.0, "3"]]
    split = dict(cols=12, areas=[dict(**{"from": "A2", "to": "C3"}, kind="text"), dict(**{"from": "D2", "to": "G3"}, kind="text"), dict(**{"from": "A1", "to": "L7"}, kind="note")])
    out.append(("a paragraph split over two areas, inside a third", two, drawn, split, {}, {}))
    out.append(("the split answered, overlaps preferred", two, drawn, split,
                {"para-1-2": {"choice": "into", "area": 2}, "overlap-1-3": {"choice": "into", "area": 3}, "overlap-2-3": {"choice": "accept"}}, {}))
    out.append(("areas merged and dropped", two, drawn, split, {"across-1-2": {"choice": "merge"}, "para-1-2": {"choice": "merge"}, "empty-3": {"choice": "drop"}}, {}))
    named = dict(cols=12, areas=[dict(parts=[2, 1], kind="text", label="部品"), dict(parts=[1], kind="table"), dict(parts=[9], kind="text"),
                                 dict(**{"from": "J1", "to": "L1"}, kind="title")])
    out.append(("parts named, one twice and one unknown", two, drawn, named, {}, {}))
    out.append(("loose omitted, kind set, kind omitted", two, drawn, dict(cols=12, areas=[dict(**{"from": "A2", "to": "G3"}, kind="figure"), dict(**{"from": "J5", "to": "L7"}, kind="image")]),
                {"loose": {"choice": "omit"}, "kind-1": {"choice": "kind", "kind": "text"}, "kind-2": {"choice": "omit"}, "x-1": {"choice": "accept"}}, {}))
    out.append(("loose sent into an area", two, drawn, dict(cols=12, areas=[dict(**{"from": "A2", "to": "G3"}, kind="title")]),
                {"loose": {"choice": "into", "area": 1}}, {"title": ["picture", "words"]}))
    out.append(("an empty area round the page number and one on the backdrop", dict(two, backdrop=[[0.0, 0.0, 60.0, 60.0]]), drawn,
                dict(cols=12, areas=[dict(**{"from": "L7", "to": "L7"}, kind="other"), dict(**{"from": "A1", "to": "A1"}, kind="other"), dict(**{"from": "F6", "to": "F6"}, kind="other")]), {}, {}))
    return out


def main():
    rnd = random.Random(20261211)
    cases, seen = [], {}

    def keep(name, page, drawn, hint, answers, forms):
        try:
            placed = place(page_of(page), drawn, json.loads(json.dumps(hint)), json.loads(json.dumps(answers)), forms)
        except KeyError:  # docslice#8: an answer sends what is loose into an area another answer took away
            return None
        d = dump(placed)
        # In Go, invalid grid areas stay open until rewritten (docslice#11).
        grid_accepts = {key for key in d["settled"] if key.startswith("grid-")}
        if grid_accepts:
            without_grid = {key: value for key, value in answers.items() if key not in grid_accepts}
            d = dump(place(page_of(page), drawn, json.loads(json.dumps(hint)), without_grid, forms))
            stale = set(d["answers_not_applied"]) | grid_accepts
            d["answers_not_applied"] = [key for key in answers if key in stale]
        cases.append(dict(name=name, page=page, drawn=drawn, hint=hint, answers=answers, forms=forms, want=json.loads(json.dumps(d))))
        for k in [x["id"].split("-")[0] for x in d["doubts"]] + ["settled"] * len(d["settled"]) + ["refused"] * len(d["refusals"]) + ["flows"] * sum(bool(a["flow"]) for a in d["areas"]):
            seen[k] = seen.get(k, 0) + 1
        return placed

    for name, page, drawn, hint, answers, forms in made_cases():
        if answers is None:  # a value for each question that is none of its options, then one that is
            asked = place(page_of(page), drawn, json.loads(json.dumps(hint)), {}, forms).doubts
            answers = {}
            for k, d in enumerate(x for x in asked if "options" in x):
                answers[d["id"]] = dict(choice="set", value=["A=x B", "name=ほか", "A=9", "C=1", "B=-", d["options"][0]["value"] if d["options"] else "A=1"][k % 6])
        keep(name, page, drawn, hint, answers, forms)
    for n in range(60):
        page, drawn = random_page(rnd, n % 9 + 1)
        hint, forms = made_up(rnd, page_of(page), True)
        first = keep(f"random {n}", page, drawn, hint, {}, forms)
        if first is not None:
            keep(f"random {n} answered", page, drawn, hint, answers_to(rnd, first, hint), forms)
    out = os.path.join(HERE, "testdata", "placements.json")
    os.makedirs(os.path.dirname(out), exist_ok=True)
    with open(out, "w", encoding="utf-8") as f:
        json.dump(cases, f, ensure_ascii=False, separators=(",", ":"))
    print(len(cases), "cases;", " ".join(f"{k} {v}" for k, v in sorted(seen.items())))


if __name__ == "__main__":
    main()
