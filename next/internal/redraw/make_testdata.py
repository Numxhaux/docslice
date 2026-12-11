"""Write testdata/svg.json: flow structures made up here, drawn again by the first implementation's redraw.svg.

  python3 -I next/internal/redraw/make_testdata.py

Each case holds a structure in the shape flow_K.json keeps, the area it was read in, a title, the image files by name
(base64), and the SVG.
"""
import base64
import json
import os
import random
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(HERE, "..", "..", "..", "src"))
from docslice import redraw  # noqa: E402

SHAPES = ["図形", "データ", "分岐", "丸", "文字", "絵", "書類", "端子"]
NAMES = ["", "申請", "承認する", "Plan review", "長い名前がここに入って箱の幅を超えるので折り返される", "a b c", "<&>\"'", "ﾃｽﾄ ＡＢＣ", "x" * 40, "  ", "⺀⺁ 間"]
BASES = ["file", "position", "unsettled"]
LABELS = ["", "はい", "いいえ", "Yes", "差し戻し された 場合は ここへ 戻る", "<b>"]


def num(rnd, lo, hi):
    v = rnd.uniform(lo, hi)
    return rnd.choice([round(v), round(v, 1), round(v, 2), v])


def made_up(rnd):
    bx, by = num(rnd, 0, 200), num(rnd, 0, 200)
    area = [bx, by, num(rnd, 50, 600), num(rnd, 50, 400)]
    nodes, images = [], {}
    for k in range(rnd.randint(0, 7)):
        box = [num(rnd, bx - 20, bx + 500), num(rnd, by - 20, by + 300), rnd.choice([num(rnd, 0, 200), 3, 6, 50, 39.9]), rnd.choice([num(rnd, 0, 80), 5, 6, 16, 20])]
        n = dict(id=f"n{k + 1}", name=rnd.choice(NAMES), shape=rnd.choice(SHAPES), box=box, basis=rnd.choice(BASES))
        if rnd.random() < 0.4:
            n["name_box"] = rnd.choice([[box[0] + 2, box[1] + 2, 20, 10], [num(rnd, 0, 500), num(rnd, 0, 300), num(rnd, 0, 100), num(rnd, 0, 30)]])
        if rnd.random() < 0.6:
            shapes = rnd.sample(["rect", "leftBracket", "rightBrace", "flowChartProcess"], rnd.randint(0, 2))
            ims = []
            for j in range(rnd.randint(0, 2)):
                name = rnd.choice(["image1.png", "pic.JPG", "b.jpeg", "c.emf", "gone.png"])
                ims.append(dict(name=name, box=[num(rnd, 0, 400), num(rnd, 0, 300), num(rnd, 1, 80), num(rnd, 1, 80)]))
                if name != "gone.png":
                    images[name] = bytes(rnd.randrange(256) for _ in range(rnd.randint(0, 9)))
            n["drawn_with"] = dict(shapes=shapes, images=ims)
        nodes.append(n)
    ids = [n["id"] for n in nodes] + [None, None]
    lines = []
    for _ in range(rnd.randint(0, 6)):
        pts = [[num(rnd, bx - 30, bx + 520), num(rnd, by - 30, by + 320)] for _ in range(rnd.choice([0, 1, 2, 2, 3, 4, 5]))]
        lines.append({"from": rnd.choice(ids), "to": rnd.choice(ids), "from_basis": rnd.choice(BASES), "to_basis": rnd.choice(BASES), "label": rnd.choice(LABELS),
                      "label_basis": rnd.choice(BASES + [""]), "dashed": rnd.random() < 0.3, "arrow": rnd.random() < 0.7, "points": pts})
    lanes = []
    if rnd.random() < 0.5:
        runs = rnd.choice(["across", "down"])
        for k in range(rnd.randint(1, 4)):
            a = num(rnd, 0, 300)
            within = rnd.choice([None] + [ln["id"] for ln in lanes])
            lanes.append(dict(id=f"l{k + 1}", name=rnd.choice(["営業", "経理", "Lane & <x>", ""]), within=within, start=a, end=a + num(rnd, 10, 100), runs=runs))
    lane_lines = [[[num(rnd, 0, 400), num(rnd, 0, 300)], [num(rnd, 0, 400), num(rnd, 0, 300)]] for _ in range(rnd.randint(0, 2))]
    return dict(structure=dict(lanes=lanes, lane_lines=lane_lines, nodes=nodes, lines=lines), box=area, title=rnd.choice(["", "p3 フロー 2", "a <b> & c"]),
                images={k: base64.b64encode(v).decode() for k, v in images.items()})


def main():
    rnd = random.Random(20261211)
    cases = [made_up(rnd) for _ in range(120)]
    for c in cases:
        c["svg"] = redraw.svg(c["structure"], c["box"], c["title"], {k: base64.b64decode(v) for k, v in c["images"].items()})
    with open(os.path.join(HERE, "testdata", "svg.json"), "w", encoding="utf-8") as f:
        json.dump(cases, f, ensure_ascii=False, separators=(",", ":"))
    print(len(cases), "cases")


if __name__ == "__main__":
    main()
