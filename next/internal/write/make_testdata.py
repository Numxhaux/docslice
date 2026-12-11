"""Write testdata/written.json: placements made up here, written by the first implementation.

  python3 -I next/internal/write/make_testdata.py

Each case holds a placement (its areas and what lies in no area) and the blocks, the Markdown and what the first
implementation finds missing from a text that leaves some out.
"""
import json
import os
import random
import sys
import types

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.join(HERE, "..", "..", "..")
sys.path.insert(0, os.path.join(ROOT, "src"))
from docslice.place import Area, Item, Placement  # noqa: E402
from docslice.write import blocks, markdown, not_found  # noqa: E402

TEXTS = ["見出し", "本文の段落", "  前後に空白  ", "改行\nのある段落", "a|b", "全角／斜線", "", "   ", "1. 番号", "(2) 括弧", "最後の行\n\n空行の後"]
MARKERS = ["", "", "", "・", "1.", "(3)", "2)", "①", "a.", "12."]
KINDS = ["title", "text", "table", "form", "figure", "flow", "image", "note", "other"]
PARTS = [None, None, None, ["picture"], ["words"], ["picture", "words"], ["redraw", "steps"], ["mermaid", "picture", "words"], []]


def random_item(rnd, k):
    if rnd.random() < 0.15:
        rows = [[rnd.choice(TEXTS) for _ in range(rnd.randint(0, 3))] for _ in range(rnd.randint(0, 3))]
        if rows and not rows[0]:
            rows[0] = ["先頭"]
        return dict(kind="table", box=[0.0, 10.0 * k, 100.0, 20.0], rows=rows)
    return dict(kind=rnd.choice(["paragraph", "paragraph", "row"]), box=[0.0, 10.0 * k, 100.0, 20.0], text=rnd.choice(TEXTS), level=rnd.choice([0, 0, 1, 2]),
                marker=rnd.choice(MARKERS), drawn=rnd.random() < 0.8)


def random_placement(rnd):
    areas = []
    for n in range(1, rnd.randint(1, 4) + 1):
        a = dict(n=n, kind=rnd.choice(KINDS), label=rnd.choice(["", "図", "ラベル"]), items=[random_item(rnd, k) for k in range(rnd.randint(0, 5))],
                 box=None if rnd.random() < 0.15 else [0.0, 0.0, 100.0, 100.0], forms=rnd.choice(PARTS), links=rnd.choice([0, 0, 1]),
                 pictures=rnd.choice([0, 0, 1]), left_out=rnd.random() < 0.1, omitted=rnd.random() < 0.1,
                 flow=rnd.choice([None, None, ["```mermaid", "flowchart LR", "  n1[\"申請\"]", "```"], ["1. 申請する", "2. 確認する"]]))
        areas.append(a)
    return dict(areas=areas, loose=[random_item(rnd, k) for k in range(rnd.choice([0, 0, 1, 3]))], loose_parts=rnd.choice([0, 0, 1]),
                loose_omitted=rnd.random() < 0.2)


def python(d):
    item = lambda i: Item(i["kind"], i["box"], text=i.get("text", ""), level=i.get("level", 0), marker=i.get("marker", ""), rows=i.get("rows"), drawn=i.get("drawn", True))
    areas = []
    for a in d["areas"]:
        areas.append(Area(n=a["n"], hint=[0.0, 0.0, 1.0, 1.0], kind=a["kind"], label=a["label"], items=[item(i) for i in a["items"]], box=a["box"],
                          forms=a["forms"], links=a["links"], pictures=a["pictures"], left_out=a["left_out"], omitted=a["omitted"],
                          flow=a["flow"] and types.SimpleNamespace(lines=a["flow"])))
    return Placement(areas=areas, doubts=[], loose=[item(i) for i in d["loose"]], loose_parts=[object()] * d["loose_parts"], loose_omitted=d["loose_omitted"])


def main():
    rnd = random.Random(20261211)
    made = [dict(areas=[dict(n=1, kind="title", label="", items=[dict(kind="table", box=[0.0, 0.0, 1.0, 1.0], rows=[["表", "a|b"], ["x\ny"]]),
                                                                    dict(kind="paragraph", box=[0.0, 1.0, 1.0, 1.0], text="  題\n 二行目 "),
                                                                    dict(kind="paragraph", box=[0.0, 2.0, 1.0, 1.0], text="次", marker="・", level=1)],
                                 box=[0.0, 0.0, 1.0, 1.0], forms=None, links=1, pictures=0, left_out=False, omitted=False, flow=None)],
                 loose=[], loose_parts=1, loose_omitted=False),
            dict(areas=[dict(n=1, kind="text", label="", items=[dict(kind="paragraph", box=[0.0, 0.0, 1.0, 1.0], text="一\n二", marker="1.", level=2),
                                                                   dict(kind="paragraph", box=[0.0, 1.0, 1.0, 1.0], text="続き", marker="(2)"),
                                                                   dict(kind="row", box=[0.0, 2.0, 1.0, 1.0], text="行", marker="・")],
                                 box=[0.0, 0.0, 1.0, 1.0], forms=None, links=0, pictures=0, left_out=False, omitted=False, flow=None)],
                 loose=[dict(kind="paragraph", box=[5.0, 5.0, 1.0, 1.0], text="どこにもない")], loose_parts=0, loose_omitted=False)]
    cases = []
    for d in made + [random_placement(rnd) for _ in range(80)]:
        p = python(d)
        md = markdown(p)
        cut = md[: len(md) // 2]  # a text that leaves out its second half
        cases.append(dict(placement=d, want=dict(blocks=[list(b) for b in blocks(p)], markdown=md, cut=cut, not_found=[[t, b] for t, b in not_found(p, cut)])))
    os.makedirs(os.path.join(HERE, "testdata"), exist_ok=True)
    with open(os.path.join(HERE, "testdata", "written.json"), "w", encoding="utf-8") as f:
        json.dump(cases, f, ensure_ascii=False, separators=(",", ":"))
    print(len(cases), "cases")


if __name__ == "__main__":
    main()
