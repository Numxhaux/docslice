"""Hold the Go sheet placer against the first implementation's.

  python3 -I next/checks/sheetplace_same.py [--seed N] [--tries N] FILE.xlsx...

For each sheet with cells: the areas kept for it in the work folders of .docslice/cases.json, then ranges made up at
random (round its cells and shapes, past its end, wrongly written), each placed once and then again with answers made
up from its doubts. No range names row 0: the two differ there on purpose (docslice#9). Exits 1 when a file differs.
"""
import bisect
import json
import os
import random
import subprocess
import sys
import tempfile

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
from place_same import ROOT, flow, kept_for, same  # noqa: E402
from docslice.formats import reader  # noqa: E402
from docslice.place import CHOICES, KINDS  # noqa: E402
from docslice.sheet import place  # noqa: E402
from docslice.sheetfacts import range_name  # noqa: E402


def dump(p):
    core = ("id", "what", "areas", "boxes", "choices")
    return dict(
        areas=[dict(n=a.n, kind=a.kind, label=a.label, said=list(a.said), rng=list(a.rng), box=a.box, cells=[[r, c, v] for (r, c), v in a.cells.items()],
                    parts=[x.id for x in a.parts], omitted=a.omitted, pictured=a.pictured, written_as=a.written_as, shown_too=a.shown_too, ruled=a.ruled,
                    flow=flow(a.flow), facts=a.facts) for a in p.areas],
        doubts=[dict(id=d["id"], what=d["what"], areas=list(d["areas"]), boxes=[list(b[:4]) for b in d["boxes"]], more={k: v for k, v in d.items() if k not in core},
                     choices=d["choices"]) for d in p.doubts],
        settled=p.settled, answers_not_applied=p.answers_not_applied, refusals=p.refusals, blocks=[list(b) for b in p.blocks], markdown=p.markdown, text=p.text)


def by_cell(d):
    """Cells in one order: which cell came first is not part of a placement."""
    for a in d["areas"]:
        a["cells"] = sorted(a["cells"])
    return d


def made_up(rnd, page):
    s = page.cells
    nr, nc = len(s.ys) - 1, len(s.xs) - 1
    spots = list(s.text)
    for p in page.shapes + page.lines:  # round the things over the cells too
        spots.append((max(0, bisect.bisect_right(s.ys, p.box[1] + p.box[3] / 2) - 1), max(0, bisect.bisect_right(s.xs, p.box[0] + p.box[2] / 2) - 1)))

    def rng():
        how = rnd.random()
        if how < 0.06:
            return rnd.choice(["", "A", "3", "A1:B", "x:y", "A1:B2:C3", "ａ1", " b2 : d9 ", "$A$1:$C$3", "ZZZZ9", "A99999999"])
        if how < 0.12:
            return range_name(nr + rnd.randrange(3), rnd.randrange(nc + 3), nr + 5, nc + 5)
        r, c = rnd.choice(spots) if spots and how < 0.9 else (rnd.randrange(nr), rnd.randrange(nc))
        r1, c1 = max(0, r - rnd.choice([0, 0, 1, 3, 10])), max(0, c - rnd.choice([0, 0, 1, 2, 8]))
        r2, c2 = r + rnd.choice([0, 0, 1, 3, 10, 40]), c + rnd.choice([0, 0, 1, 2, 8, 30])
        if rnd.random() < 0.1:
            return range_name(r1, c1, r1, c1).split(":")[0]  # one cell
        if rnd.random() < 0.05:
            return range_name(r2, c2, r1, c1)  # written from its far end
        return range_name(r1, c1, r2, c2)

    areas = []
    for _ in range(rnd.randint(1, 6)):
        a = dict(range=rng(), kind=rnd.choice(list(KINDS)), label=rnd.choice(["", "表", "a|b"]))
        if rnd.random() < 0.04:
            del a["range"]
        if rnd.random() < 0.12:
            a["omit"] = True
        if rnd.random() < 0.3:
            a["as"] = rnd.choice(["picture", "steps", "mermaid", "redraw,steps", ["redraw", "mermaid"], "words", "nothing"])
        areas.append(a)
    if rnd.random() < 0.25:  # the whole sheet too, so things lie in two areas
        areas.append(dict(range=range_name(0, 0, nr - 1, nc - 1), kind=rnd.choice(list(KINDS))))
    forms = {} if rnd.random() < 0.6 else {rnd.choice(list(KINDS)): rnd.choice([["picture"], ["steps", "redraw"], ["mermaid", "picture"], ["words"]])}
    return dict(areas=areas), forms


def answers_to(rnd, placed, hint):
    ns = [k + 1 for k in range(len(hint["areas"]))] + [99]
    out = {}
    for d in placed.doubts:
        kind = d["id"].split("-")[0]
        if rnd.random() < 0.7:
            v = dict(choice=rnd.choice(list(CHOICES[kind]) + ["accept", "nonsense"]))
            if kind == "flow" and "options" in d and rnd.random() < 0.8:
                v = dict(choice="set", value=rnd.choice([o["value"] for o in d["options"]] + ["A=1", "name=1 A=2", "B=-", "A=1+2", "name=ほか", "A=x B", "C=1", "A=9"]))
            if rnd.random() < 0.8:
                v["area"] = rnd.choice(d["areas"] or ns)
            if rnd.random() < 0.6:
                v["kind"] = rnd.choice(list(KINDS))
            out[d["id"]] = v
    if rnd.random() < 0.3:
        out[rnd.choice(["kind-1", "kind-2", "kind-99", "loose", "flow-1", "x", "kind-x"])] = dict(choice=rnd.choice(["accept", "omit", "kind", "into", "all"]), area=rnd.choice(ns), kind=rnd.choice(list(KINDS)))
    return out


def main(args):
    seed, tries, files = 1, 3, []
    while args:
        a = args.pop(0)
        if a == "--seed":
            seed = int(args.pop(0))
        elif a == "--tries":
            tries = int(args.pop(0))
        else:
            files.append(a)
    bad = total = 0
    seen = {}
    with tempfile.TemporaryDirectory() as d:
        subprocess.run(["go", "build", "-o", d, "./cmd/placedump"], cwd=os.path.join(HERE, ".."), check=True)
        for path in files:
            rnd = random.Random(f"{seed}{os.path.basename(path)}")
            r, kept, cases, old = reader(path), kept_for(path), [], []
            for n in range(1, r.count(path) + 1):
                page = r.page(path, n)
                if page.cells is None:
                    continue
                tried = [(h, a, f, 0) for h, a, f in kept.get(n, [])]
                for _ in range(tries):
                    hint, forms = made_up(rnd, page)
                    charts = rnd.choice([0, 0, 0, 2])
                    tried.append((hint, {}, forms, charts))
                    tried.append((hint, None, forms, charts))  # answers made up from the doubts of the placement before
                for hint, answers, forms, charts in tried:
                    fresh = lambda v: json.loads(json.dumps(v))
                    if answers is None:
                        answers = answers_to(rnd, place(page, fresh(hint), {}, charts, forms), hint)
                    cases.append(dict(page=n, hint=hint, answers=answers, forms=forms, charts=charts))
                    old.append(dump(place(page, fresh(hint), fresh(answers), charts, forms)))
                    for a in old[-1]["areas"]:
                        seen["flows"] = seen.get("flows", 0) + bool(a["flow"])
                        seen[f"as {a['written_as']}"] = seen.get(f"as {a['written_as']}", 0) + 1
                    seen["html tables"] = seen.get("html tables", 0) + ("<table>" in old[-1]["markdown"])
                    seen["footnotes"] = seen.get("footnotes", 0) + ("[^" in old[-1]["markdown"])
                    for k in [x["id"].split("-")[0] + ("?" if "options" in x["more"] else "") for x in old[-1]["doubts"]] + ["settled"] * len(old[-1]["settled"]) + ["refused"] * len(old[-1]["refusals"]):
                        seen[k] = seen.get(k, 0) + 1
            asked = os.path.join(d, "cases.json")
            with open(asked, "w", encoding="utf-8") as f:
                json.dump(cases, f, ensure_ascii=False)
            p = subprocess.run([os.path.join(d, "placedump"), path, asked], capture_output=True, text=True)
            lines = [f"placedump failed: {p.stderr.strip()[-400:]}"] if p.returncode else []
            for c, a, b in zip(cases, old, json.loads(p.stdout) if not p.returncode else []):
                diff = same(by_cell(json.loads(json.dumps(a))), by_cell(b))
                if diff:
                    lines.append(f"p{c['page']} {diff}\n      hint {json.dumps(c['hint'], ensure_ascii=False)[:300]}\n      answers {json.dumps(c['answers'], ensure_ascii=False)[:200]} forms {c['forms']} charts {c['charts']}")
            total += len(cases)
            print(f"{os.path.basename(path)}: placements {len(cases)} | differences {len(lines)}", flush=True)
            for line in lines[:5]:
                print("  " + line[:900])
            bad += bool(lines)
    print("met:", " ".join(f"{k} {v}" for k, v in sorted(seen.items())))
    print(f"files {len(files)} | placements {total} | files that differ {bad}")
    raise SystemExit(1 if bad else 0)


if __name__ == "__main__":
    if len(sys.argv) < 2:
        raise SystemExit(__doc__)
    main(sys.argv[1:])
