"""Write testdata/: two small files, and what the first implementation's commands make of work folders made up here.

  python3 -I next/internal/steps/make_testdata.py

book.xlsx and slides.pptx are next/internal/read/testdata/book and slides, zipped. Nothing below draws a page, but
arrange, answer and replies need a drawer to be made: the own drawer for a sheet asks for a browser.

where.json: boxes over a page, and what boxes.where makes of them; relation.json: what boxes.relation makes of what a
box says it is to another; spot.json: boxes.spot; uri.json: pathlib's as_uri.

The cases of document.json, arrange.json, answer.json and replies.json each hold a work folder (its files, and the ones
made newer than the rest), what is asked, and the files the command wrote, what it printed and how it refused, with
the work folder written WORK.
"""
import argparse
import contextlib
import io
import json
import os
import pathlib
import random
import sys
import tempfile
import zipfile

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.join(HERE, "..", "..", "..")
sys.path.insert(0, os.path.join(ROOT, "src"))
from docslice import arrange, boxes, cli  # noqa: E402
from docslice.formats import reader  # noqa: E402

OUT = os.path.join(HERE, "testdata")
OLD, NEW = 1_700_000_000, 1_700_000_100


def zipped(name, ext):
    root = os.path.join(HERE, "..", "read", "testdata", name)
    path = os.path.join(OUT, name + ext)
    with zipfile.ZipFile(path, "w", zipfile.ZIP_DEFLATED) as z:
        for folder, _, files in sorted(os.walk(root)):
            for f in sorted(files):
                full = os.path.join(folder, f)
                info = zipfile.ZipInfo(os.path.relpath(full, root).replace(os.sep, "/"), (1980, 1, 1, 0, 0, 0))
                with open(full, "rb") as src:
                    z.writestr(info, src.read(), zipfile.ZIP_DEFLATED)
    return path


BOOK, SLIDES = zipped("book", ".xlsx"), zipped("slides", ".pptx")
FILES = {"book.xlsx": BOOK, "slides.pptx": SLIDES}


def dump(name, value):
    with open(os.path.join(OUT, name), "w", encoding="utf-8") as f:
        json.dump(value, f, ensure_ascii=False, indent=1)
    print(name, len(value))


# what a box covers


def where_cases(rnd):
    out = []
    for file, number in (("book.xlsx", 1), ("book.xlsx", 2), ("slides.pptx", 1), ("slides.pptx", 2)):
        page = reader(FILES[file]).page(FILES[file], number)
        w, h = page.width, page.height
        areas = [dict(n=k + 1, box=[round(rnd.uniform(-10, w), 1), round(rnd.uniform(-10, h), 1), round(rnd.uniform(0, w / 2), 1), round(rnd.uniform(0, h / 2), 1)])
                 for k in range(4)] + [dict(n=9, box=None), dict(n=5, box=[100, 50, 40, 30])]
        for _ in range(40):
            box = [round(rnd.uniform(-20, w + 20), 1), round(rnd.uniform(-20, h + 20), 1), round(rnd.uniform(0, w), 1), round(rnd.uniform(0, h), 1)]
            if rnd.random() < 0.2:  # on the edges of cells
                box = [rnd.choice([0, 10, w]), rnd.choice([0, 15, h]), rnd.choice([0, 0.01, 30]), rnd.choice([0, 0.01, 15])]
            cols = rnd.choice([12, 24, 5, 1])
            rng, named, over = boxes.where(page, box, cols, areas)
            out.append(dict(file=file, page=number, box=box, cols=cols, areas=areas, range=rng, parts=named, over=over))
        for box in ([140, 50, 10, 10], [90, 50, 10, 10], [100, 80, 5, 5], [100, 40, 5, 10], [139.9, 79.9, 5, 5]):  # on the edges of area 5
            rng, named, over = boxes.where(page, box, 12, areas)
            out.append(dict(file=file, page=number, box=box, cols=12, areas=areas, range=rng, parts=named, over=over))
    return out


def relation_cases():
    page = reader(SLIDES).page(SLIDES, 1)
    areas = [dict(n=1, box=[10, 10, 100, 50]), dict(n=2, box=None), dict(n=3, box=[200, 100, 10, 10])]
    kept = [dict(letter="A", range="B2"), dict(letter="B", range="A1:C3"), dict(letter="C", range="D4")]
    out = []
    for rel in (None, "", False, 0, "on", "refer", "note", 1, ["on"]):
        for to in (None, "A", "B", "Z", 1, 2, 3, 4, 1.0, True, ["A"], ""):
            try:
                got = dict(made=boxes.relation(page, 12, areas, kept, "B", rel, to))
            except ValueError as e:
                got = dict(refused=str(e))
            out.append(dict(rel=rel, to=to, **got))
    return dict(areas=areas, boxes=kept, cases=out)


def spot_cases(rnd):
    out = []
    for _ in range(40):
        box = [rnd.choice([0, 5, rnd.uniform(0, 900), round(rnd.uniform(0, 900), 1)]) for _ in range(4)]
        size = [rnd.choice([960, 540.5, rnd.uniform(1, 2000)]) for _ in range(2)]
        out.append(dict(box=box, size=size, spot=boxes.spot(box, size)))
    out += [dict(box=None, size=[1, 1], spot=boxes.spot(None, [1, 1])), dict(box=[1, 2, 3, 4], size=None, spot=boxes.spot([1, 2, 3, 4], None)),
            dict(box=[], size=[1, 1], spot=None)]
    return out


def uri_cases():
    paths = ["/w/questions.html", "/a b/c%d/日本語/x.html", "/x/#?;=&+$,@!'()*[]~_.-/y", "/tab\tand\nline", "/ü/ﾃｽﾄ/\U0001f600"]
    return [dict(path=p, uri=pathlib.Path(p).as_uri()) for p in paths]


# work folders


def lay(work, files, newer=()):
    for rel, text in files.items():
        path = os.path.join(work, rel)
        os.makedirs(os.path.dirname(path), exist_ok=True)
        with open(path, "w", encoding="utf-8") as f:
            f.write(text)
        os.utime(path, (NEW, NEW) if rel in newer else (OLD, OLD))


def written(work, names):
    out = {}
    for name in names:
        path = os.path.join(work, name)
        if os.path.exists(path):
            with open(path, encoding="utf-8") as f:
                out[name] = f.read()
    return out


def run(work, call, refusals=(SystemExit,)):
    """What a command prints and how it refuses, with the work folder written WORK."""
    said, refused = io.StringIO(), None
    with contextlib.redirect_stdout(said):
        try:
            call()
        except refusals as e:
            refused = str(e)
    uri = pathlib.Path(work).as_uri()
    plain = lambda s: s and s.replace(uri, "WORKURI").replace(work, "WORK")
    return plain(said.getvalue()), plain(refused)


def jsonl(v):
    return json.dumps(v, ensure_ascii=False, indent=1)


def report(doubts=(), areas=None, text=None, size=None):
    out = {}
    if areas is not None:
        out["areas"] = areas
    out["doubts"] = list(doubts)
    if text is not None:
        out["text"] = text
    if size is not None:
        out["size"] = size
    return jsonl(out)


FLOW = jsonl(dict(lanes=[], lane_lines=[], nodes=[dict(id="n1", name="申請", shape="図形", box=[0, 0, 50, 20], basis="file"), dict(id="n2", name="", shape="丸", box=[0, 40, 10, 10], basis="position"),
                                                   dict(id="n3", name="承認", shape="図形", box=[0, 80, 50, 20], basis="unsettled")],
                  lines=[{"from": "n1", "to": "n3", "from_basis": "file", "to_basis": "position", "label": "", "label_basis": "", "dashed": False, "arrow": True, "points": [[25, 20], [25, 80]]},
                         {"from": None, "to": "n1", "from_basis": "unsettled", "to_basis": "file", "label": "はい", "label_basis": "position", "dashed": False, "arrow": True, "points": [[90, 10], [50, 10]]}]))

DOUBT_KIND = dict(id="kind-2", what="種類が怪しい", areas=[2], kind="table", choices=["accept", "kind", "omit"])
DOUBT_FLOW = dict(id="flow-3-q1", what="線の先が分からない", areas=[3], options=[dict(says="そのまま", value=""), dict(says="A は B へ", value="A=B"), dict(says="A <は> C へ", value="A=C")],
                  texts={"1": "申請", "2": "承認"}, lines={"A": "1 → ?"}, count=2, shows="線")
DOUBT_LOOSE = dict(id="loose-4", what="どの領域にも入らない文字", areas=[], choices=["accept", "into", "omit"], note="前のメモ")
DOUBT_GRID = dict(id="grid-1", what="範囲が重なる", areas=[1, 2])
AREAS = [dict(n=1, kind="title", label="見出し", box=[10, 10, 300, 40]), dict(n=2, kind="table", label="表 <1>", box=[10, 60, 300, 200]),
         dict(n=3, kind="flow", label="流れ", box=[320, 60, 200, 300]), dict(n=4, kind="text", label="", box=None)]
PAGE_MD = "# 見出し\n\n## 表\n\n![表](area_2.png)\n\n![流れ](flow_3.svg)\n\n![x](area_x.png) ![g](chart.png) ![o](other.png) [l](area_2.png)\n"


def document_cases():
    cases = [
        dict(name="slides, one built page with doubts, areas and a flow", file="slides.pptx", files={
            "p1/page.md": PAGE_MD, "p1/areas.json": "{}", "p1/areas.png": "",
            "p1/doubts.json": report([DOUBT_KIND, DOUBT_FLOW, DOUBT_LOOSE], AREAS, dict(paragraphs=10, written=8, in_no_area=2), [960, 540]),
            "p1/flow_3.json": FLOW}),
        dict(name="slides, a page whose areas are newer than its document", file="slides.pptx", newer=["p2/areas.json"], files={
            "p1/page.md": "一行目\n", "p1/doubts.json": report([], [], dict(paragraphs=1, written=1)),
            "p2/page.md": "古い\n", "p2/areas.json": "{}", "p2/doubts.json": report([DOUBT_GRID], AREAS[:2])}),
        dict(name="a book, every sheet", file="book.xlsx", files={
            "p1/page.md": PAGE_MD + "\n## 下の見出し\n本文\n", "p1/areas.json": "{}", "p1/areas.png": "",
            "p1/doubts.json": report([DOUBT_GRID, DOUBT_KIND], AREAS, dict(cells=12, written=10, in_no_area=2), [800.5, 1200]),
            "p3/page.md": "![グラフ](chart.png)\n", "p3/doubts.json": report([], [], None)}),
        dict(name="a book, hidden sheets skipped", file="book.xlsx", hidden="skip", files={
            "p1/page.md": "\n\n本文だけ\n\n\n", "p1/doubts.json": report([], AREAS[:1], dict(cells=3, written=3)),
            "p2/page.md": "隠れたシート\n", "p2/doubts.json": report([DOUBT_LOOSE], [], dict(cells=1)),
            "p3/page.md": "（グラフだけのシート。絵にできなかった）\n", "p3/doubts.json": report([dict(id="charts", what="グラフを絵にできなかった", areas=[], choices=["accept"])], [], dict(cells=0, shape_texts=4))}),
        dict(name="a book, nothing built", file="book.xlsx", files={"hidden.json": jsonl(dict(hidden="include"))}),
        dict(name="slides, areas pictured with no size", file="slides.pptx", files={
            "p2/page.md": "x\n", "p2/areas.png": "", "p2/doubts.json": report([DOUBT_FLOW], AREAS, dict(paragraphs=2))}),
    ]
    out = []
    for c in cases:
        with tempfile.TemporaryDirectory() as work:
            lay(work, c["files"], c.get("newer", ()))
            args = argparse.Namespace(file=FILES[c["file"]], work=work, hidden=c.get("hidden"))
            printed, refused = run(work, lambda: cli.cmd_document(args))
            out.append(dict(c, printed=printed, refused=refused, written=written(work, ["document.md", "doubts.json", "questions.html", "areas.html", "flows.html", "hidden.json"])))
    return out


# arrange

PIECES = {"p1/page.md": "# 申請の手引き\n", "p2/page.md": "| a | b |\n|---|---|\n| 1 | 2 |\n", "p3/page.md": "\n手順は次の通り。  \n二行目\n\n![図](area_1.png)\n"}
ONE_LINE = {"p1/page.md": "## 概要  \n", "p2/page.md": "本文の一行\n", "p3/page.md": "![グラフ](chart.png)\n"}


def outline(rnd, ids):
    entries = []
    for _ in range(rnd.randint(0, 8)):
        pick = rnd.random()
        if pick < 0.3:
            entries.append(dict(heading=rnd.choice(["はじめに", " 前後 ", "Plan"]), level=rnd.choice([1, 2, 3, 4, 7, 0])))
        elif pick < 0.45:
            entries.append(dict(block=rnd.choice(ids), level=rnd.choice([1, 2, 3]), **{"as": "heading"}))
        elif pick < 0.5:
            entries.append(dict(block=rnd.choice(["p9-1", "p1-2"])))
        else:
            entries.append(dict(block=rnd.choice(ids)))
    return dict(outline=entries, omit=rnd.sample(ids + ["p7-1"], rnd.randint(0, 2)))


def arrange_cases(rnd):
    fixed = [
        dict(name="every piece in order under headings", pieces=PIECES, outline=dict(outline=[dict(heading="手引き", level=1), dict(block="p1-1"), dict(heading="表", level=2), dict(block="p2-1"), dict(block="p3-1")])),
        dict(name="levels that jump, are missing or are not numbers", pieces=PIECES, outline=dict(outline=[
            dict(heading="a", level=3), dict(heading="b"), dict(heading="c", level="2"), dict(heading="d", level=2.0), dict(heading="e", level=0), dict(heading="f", level=7),
            dict(heading="h", level=2), dict(heading="i", level=4)])),
        dict(name="a level written true", pieces=PIECES, outline=dict(outline=[dict(heading="g", level=True), dict(heading="h", level=2)])),
        dict(name="a title placed as it is resets the level", pieces=PIECES, outline=dict(outline=[dict(heading="x", level=1), dict(heading="y", level=2), dict(block="p1-1"), dict(heading="z", level=3)])),
        dict(name="pieces made headings", pieces=ONE_LINE, outline=dict(outline=[dict(block="p1-1", level=1, **{"as": "heading"}), dict(block="p2-1", level=2, **{"as": "heading"}),
                                                                             dict(block="p3-1", level=2, **{"as": "heading"})])),
        dict(name="a piece of more than one line made a heading", pieces=PIECES, outline=dict(outline=[dict(block="p3-1", level=1, **{"as": "heading"}), dict(block="p2-1", **{"as": "heading"})])),
        dict(name="placed twice, placed and omitted, no such piece", pieces=PIECES, outline=dict(outline=[dict(block="p1-1"), dict(block="p1-1"), dict(block="p2-1"), dict(block="p9-1"),
                                                                                                      dict(block=None), dict(block=3), dict()], omit=["p2-1", "p9-9", "p3-1"])),
        dict(name="nothing said: every piece is left at the end", pieces=PIECES, outline=dict()),
        dict(name="out of order", pieces=PIECES, outline=dict(outline=[dict(block="p3-1"), dict(block="p1-1"), dict(block="p2-1")])),
        dict(name="hidden sheets skipped", pieces=PIECES, hidden="skip", outline=dict(outline=[dict(block="p2-1"), dict(block="p3-1")])),
        dict(name="a heading that is a number or nothing", pieces=PIECES, outline=dict(outline=[dict(heading=5, level=1), dict(heading=None, level=1), dict(heading=2.5, level=1)])),
        dict(name="a page with no page.md", pieces={"p2/page.md": "only\n"}, outline=dict(outline=[dict(block="p2-1")])),
    ]
    made = [dict(name=f"made up {k}", pieces=rnd.choice([PIECES, ONE_LINE]), hidden=rnd.choice([None, "skip"]), outline=outline(rnd, ["p1-1", "p2-1", "p3-1"])) for k in range(40)]
    out = []
    for c in fixed + made:
        with tempfile.TemporaryDirectory() as work:
            files = dict(c["pieces"], **{"outline.json": jsonl(c["outline"])})
            if c.get("hidden"):
                files["hidden.json"] = jsonl(dict(hidden=c["hidden"]))
            lay(work, files)
            listed, _ = run(work, lambda: arrange.listing(BOOK, work))
            printed, refused = run(work, lambda: arrange.apply(BOOK, work))
            out.append(dict(name=c["name"], file="book.xlsx", files=files, printed=listed + printed, refused=refused,
                            written=written(work, ["blocks.md", "arranged.md", "arranged.json"])))
    return out


# answers read and refused before a page is drawn: the page's areas.json names a kind there is not, so building it
# again stops before it draws, with the answer kept

HINT = jsonl(dict(areas=[dict(range="A1:A2", kind="bogus")]))


def answer_cases():
    doubts = report([DOUBT_KIND, DOUBT_FLOW, DOUBT_LOOSE, DOUBT_GRID, dict(id="overlap-5", what="重なる", areas=[1, 2])], AREAS)
    asks = [("kind-2", c) for c in ["accept", " omit ", "kind=figure", "種類=table", "kind=図", "kind = text", "merge", "into=2", "2", "x"]]
    asks += [("flow-3-q1", c) for c in ["1", "2", "3", "4", "0", "01", "１", "２", "A=Z", "all", "set", "accept", "", "٣", "1.0"]]
    asks += [("loose-4", c) for c in ["into=3", "area=１", "領域= 2", "into=x", "into=0", "into", "omit", "accept", "drop", "kind=text"]]
    asks += [("grid-1", c) for c in ["accept", "1"]]
    asks += [("overlap-5", c) for c in ["merge", "into=1"]]
    asks += [("nothing-1", "accept"), ("para-9", "accept"), ("kind-2", "merge")]
    out = []
    for doubt, choice in asks:
        with tempfile.TemporaryDirectory() as work:
            files = {"p1/areas.json": HINT, "p1/doubts.json": doubts}
            lay(work, files)
            cli._save(os.path.join(work, "p1"), {"para-9": dict(choice="accept"), "kind-2": dict(choice="omit")} if doubt in ("para-9",) else {}, {"loose-4": "メモ"})
            with open(os.path.join(work, "p1", "answers.json"), encoding="utf-8") as f:
                files["p1/answers.json"] = f.read()
            args = argparse.Namespace(file=BOOK, work=work, draw=None, page=1, doubt=doubt, choice=choice, area=None, kind=None)
            printed, refused = run(work, lambda: cli._answer(args))
            out.append(dict(file="book.xlsx", files=files, doubt=doubt, choice=choice, printed=printed, refused=refused, written=written(work, ["p1/answers.json"])))
    return out


def replies_cases():
    doubts = report([DOUBT_KIND, DOUBT_FLOW, DOUBT_LOOSE], AREAS, dict(cells=3, written=3), [800, 600])
    files = {"p1/areas.json": HINT, "p1/doubts.json": doubts, "p1/page.md": "本文\n", "p1/flow_3.json": FLOW, "p3/page.md": "![グラフ](chart.png)\n", "p3/doubts.json": report([], [])}
    replies = [
        [dict(page=1, flow=3, said="  矢印が逆  "), dict(page="1", flow="3", said="上書き"), dict(page=1, flow=2, said="x"), dict(page=1, flow=3, said=""), dict(page=3, flow=1, said="y")],
        [dict(page=1, id="kind-2", answer="?"), dict(page=1, id="kind-2", answer="？"), dict(page=1, id="kind-2"), dict(page=1, id="nothing-1", answer="accept"),
         dict(page=1, id="kind-2", answer="drop"), dict(page=1, id="kind-2", answer="omit")],
        [dict(page=1, id="loose-4", said="この文字は表の注記"), dict(page=1, id="gone-1", said="z")],
        [dict(page=1, boxes=[], said=""), dict(page=1, boxes=[]), dict(page=2, boxes=[dict(at=[0, 0, 1, 1])])],
        [dict(page="x", boxes=[])],
        [dict(page=1, flow=3, said="a"), dict(page=1, flow=3, said="b"), dict(page=1, id="flow-3-q1", answer="9")],
    ]
    out = []
    for k, rs in enumerate(replies):
        with tempfile.TemporaryDirectory() as work:
            lay(work, files)
            with open(os.path.join(work, "replies.json"), "w", encoding="utf-8") as f:
                json.dump(rs, f, ensure_ascii=False)
            args = argparse.Namespace(file=BOOK, work=work, draw=None, hidden=None, replies=os.path.join(work, "replies.json"), page=None, doubt=None, choice=None)
            printed, refused = run(work, lambda: cli.cmd_answer(args))
            out.append(dict(file="book.xlsx", files=files, replies=rs, printed=printed, refused=refused,
                            written=written(work, ["feedback.json", "area_feedback.json", "p1/answers.json", "document.md", "doubts.json", "questions.html", "flows.html"])))
    return out


# a page drawn and built, then answered: this runs the own drawer (a browser and poppler)

DRAWN_HINT = jsonl(dict(areas=[dict(range="A1:A2", kind="text", label="見出し")]))
BOXES = [dict(at=[0.0, 0.0, 0.5, 0.5], kind="table", said=" 表 "), dict(at=[0.1, 0.1, 0.2, 0.2], kind="zzz", **{"as": "on", "to": "A"}),
         dict(at=[0.5, 0.5, 0.4, 0.4], **{"as": "refer", "to": 1}), dict(at=[0.9, 0.9, 0.3, 0.3], kind="omit", said=3)]
STEPS = [("boxes", BOXES, "ページ全体  "), ("boxes", BOXES[:1], ""), ("boxes", [dict(at=[0, 0, 1, 1], **{"as": "bad"})], ""), ("boxes", [dict(at=[0, 0, 1])], ""),
         ("boxes", [dict(at=[0, 0, 1, 1], to=7, **{"as": "on"})], ""), ("boxes", [], "書いただけ"), ("boxes", [], ""),
         ("answer", "loose", "into=9"), ("answer", "loose", "drop"), ("answer", "loose", "omit"), ("answer", "loose", "accept"), ("said", "charts", "グラフは要らない"),
         ("answer", "charts", "accept"), ("answer", "loose", "into=1")]


def drawn_case():
    with tempfile.TemporaryDirectory() as work:
        os.environ["DOCSLICE_CACHE"] = os.path.join(work, "cache")
        lay(work, {"p1/areas.json": DRAWN_HINT})
        out, steps = os.path.join(work, "p1"), []
        printed, refused = run(work, lambda: cli.main(["build", BOOK, work, "--pages", "1"]))
        steps.append(dict(step="build", printed=printed, refused=refused, written=written(work, ["p1/doubts.json", "p1/page.md", "p1/answers.json"])))
        for step, doubt, said in STEPS:
            if step == "boxes":
                args = argparse.Namespace(file=BOOK, work=work, draw=None)
                printed, refused = run(work, lambda: cli._keep_boxes(args, 1, doubt, said, bool(said)), (SystemExit, ValueError, KeyError, TypeError))
                steps.append(dict(step=step, boxes=doubt, said=said, printed=printed, refused=refused, written=written(work, ["area_feedback.json"])))
                continue
            if step == "answer":
                args = argparse.Namespace(file=BOOK, work=work, draw=None, page=1, doubt=doubt, choice=said, area=None, kind=None)
                printed, refused = run(work, lambda: print(cli._answer(args)))
            else:
                args = argparse.Namespace(file=BOOK, work=work, draw=None)
                printed, refused = run(work, lambda: cli._keep_said(args, 1, doubt, said))
            steps.append(dict(step=step, doubt=doubt, said=said, printed=printed, refused=refused, written=written(work, ["p1/doubts.json", "p1/page.md", "p1/answers.json"])))
    return dict(file="book.xlsx", areas=DRAWN_HINT, steps=steps)


# the pages asked for, and what is said of a kind's areas


def choose_cases():
    out = []
    for hidden in ("include", "skip"):
        for asked in ["", "1", "3,1", "1-3", " 2 ", "2-1", "1,2,2", "0", "4", "1-4", "1,x", "1-", "-1", "1,,2", "٣", "１", "1 - 2", "1\t"]:
            with tempfile.TemporaryDirectory() as work:
                lay(work, {"hidden.json": jsonl(dict(hidden=hidden))})
                args = argparse.Namespace(file=BOOK, work=work, pages=asked)
                got = []
                printed, refused = run(work, lambda: got.extend(cli._pages(args)))
                out.append(dict(hidden=hidden, asked=asked, pages=got, printed=printed, refused=refused))
    return out


FORMS = [[dict(flow="steps,picture")], [dict(flow="steps,picture"), dict(flow="")], [dict(flow="mermaid", figure="picture"), dict(figure="words,redraw")],
         [dict(flow="pictures")], [dict(flow="steps,,picture")], [dict(table="")], [dict(flow="picture"), dict(flow="steps", text="")], [dict(image="redraw,picture,words")]]


def forms_cases():
    out = []
    for said in FORMS:
        with tempfile.TemporaryDirectory() as work:
            steps = []
            for one in said:
                args = argparse.Namespace(file=BOOK, work=work, draw=None, hidden=None, pages="1", **{"as_" + k: one.get(k) for k in cli.KINDS})
                printed, refused = run(work, lambda: cli.cmd_build(args))
                steps.append(dict(said=[[k, one[k]] for k in cli.KINDS if k in one], printed=printed, refused=refused, written=written(work, ["forms.json"])))
            out.append(steps)
    return out


def main():
    rnd = random.Random(20261211)
    dump("where.json", where_cases(rnd))
    dump("relation.json", relation_cases())
    dump("spot.json", spot_cases(rnd))
    dump("uri.json", uri_cases())
    dump("document.json", document_cases())
    dump("arrange.json", arrange_cases(rnd))
    dump("answer.json", answer_cases())
    dump("replies.json", replies_cases())
    dump("choose.json", choose_cases())
    dump("forms.json", forms_cases())
    dump("drawn.json", drawn_case())


if __name__ == "__main__":
    main()
