"""Hold the Go placer and Markdown writer against the first implementation's, for slides.

  python3 -I next/checks/place_same.py [--no-flow] [--seed N] [--tries N] FILE.pptx...

For each page: the areas kept for it in the work folders of .docslice/cases.json, then areas made up at random
(ranges, named parts, cuts, wrong ones), each placed once and then again with answers made up from its doubts.
--no-flow leaves out areas of kind flow. Exits 1 when a file differs.
"""
import json
import math
import os
import random
import subprocess
import sys
import tempfile

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.join(HERE, "..", "..")
sys.path.insert(0, os.path.join(ROOT, "src"))
from docslice.draw import drawer  # noqa: E402
from docslice.formats import reader  # noqa: E402
from docslice.grid import col_name  # noqa: E402
from docslice.parts import parts as numbered  # noqa: E402
from docslice.place import CHOICES, KINDS, PARTS, parts_of, place  # noqa: E402
from docslice.write import blocks, markdown  # noqa: E402


def item(it):
    return dict(kind=it.kind, box=list(it.box[:4]), text=it.text, level=it.level, marker=it.marker, rows=it.rows, drawn=it.drawn,
                source=[it.source[0] or "", it.source[1]] if it.source else None, seq=list(it.seq) if it.seq else None)


def flow(f):
    return f and dict(lines=f.lines, steps=f.steps, by_position=f.by_position, unsettled=f.unsettled, boxes=f.boxes, applied=f.applied, refused=f.refused,
                      other_unsettled=f.other_unsettled, other_boxes=f.other_boxes, not_in_file=f.not_in_file, structure=f.structure)


def dump(p):
    core = ("id", "what", "areas", "boxes", "choices")
    return dict(
        areas=[dict(n=a.n, hint=a.hint, kind=a.kind, label=a.label, items=[item(i) for i in a.items], boxes=[list(b[:4]) for b in a.boxes], shapes=a.shapes,
                    pictures=a.pictures, links=a.links, box=a.box, form=a.form or "", forms=a.forms, left_out=a.left_out, omitted=a.omitted, cut=a.cut,
                    members=[s.id for s in a.members], blanked=a.blanked, parts=parts_of(a), flow=flow(a.flow)) for a in p.areas],
        doubts=[dict(id=d["id"], what=d["what"], areas=list(d["areas"]), boxes=[list(b[:4]) for b in d["boxes"]], more={k: v for k, v in d.items() if k not in core},
                     choices=d["choices"]) for d in p.doubts],
        loose=[item(i) for i in p.loose], loose_parts=[list(x.box) for x in p.loose_parts], settled=p.settled, loose_omitted=p.loose_omitted,
        answers_not_applied=p.answers_not_applied, refusals=p.refusals, blocks=[list(b) for b in blocks(p)], markdown=markdown(p), text=p.text)


def same(a, b, at=""):
    """Where two values differ, or None: numbers may differ in the last places, an empty list is no list."""
    if isinstance(a, (int, float)) and isinstance(b, (int, float)) and not isinstance(a, bool) and not isinstance(b, bool):
        return None if math.isclose(a, b, rel_tol=1e-9, abs_tol=1e-9) else f"{at}: {a} != {b}"
    if (a is None or a == []) and (b is None or b == []):
        return None
    if isinstance(a, dict) and isinstance(b, dict):
        for k in sorted(set(a) | set(b)):
            if k not in a or k not in b:
                return f"{at}.{k}: only one side has it"
            d = same(a[k], b[k], f"{at}.{k}")
            if d:
                return d
        return None
    if isinstance(a, list) and isinstance(b, list):
        if len(a) != len(b):
            return f"{at}: {len(a)} != {len(b)} items: {str(a)[:160]} != {str(b)[:160]}"
        return next((d for d in (same(x, y, f"{at}[{i}]") for i, (x, y) in enumerate(zip(a, b))) if d), None)
    return None if a == b else f"{at}: {str(a)[:160]!r} != {str(b)[:160]!r}"


def made_up(rnd, page, flow):
    cols = rnd.choice([12, 12, 12, 8, 20])
    rows = max(1, math.ceil(page.height / (page.width / cols)))
    kinds = [k for k in KINDS if flow or k != "flow"]
    count = len(numbered(page))
    sq = lambda: f"{col_name(rnd.randrange(cols))}{rnd.randrange(rows) + 1}"
    areas = []
    for _ in range(rnd.randint(1, 6)):
        a = dict(kind=rnd.choice(kinds), label=rnd.choice(["", "図", "a|b"]))
        how = rnd.random()
        if how < 0.6 or not count:
            a["from"], a["to"] = sq(), sq()
        elif how < 0.85:
            a["parts"] = rnd.sample(range(1, count + 1), min(count, rnd.randint(1, 3)))
        else:
            a["parts"], a["from"], a["to"] = [rnd.randint(1, count + 1)], sq(), rnd.choice([sq(), "??"])
        if rnd.random() < 0.15:
            a["omit"] = rnd.choice([True, [f"{sq()}:{sq()}"], [sq()], ["x"]])
        if rnd.random() < 0.3:
            a["as"] = rnd.choice(["picture", "words", "picture,words", ["words", "picture"], "steps", "mermaid", "redraw,picture", "nothing"])
        areas.append(a)
    if rnd.random() < 0.3:  # the whole page too, so things lie in two areas
        areas.append({"from": "A1", "to": f"{col_name(cols - 1)}{rows}", "kind": rnd.choice(kinds)})
    forms = {} if rnd.random() < 0.7 else {rnd.choice(kinds): rnd.choice([["picture"], "words,picture", ["mermaid", "words"]])}
    return dict(cols=cols, areas=areas), forms


def answers_to(rnd, placed, hint):
    ns = [k + 1 for k in range(len(hint["areas"]))] + [99]
    out = {}
    for d in placed.doubts:
        kind = d["id"].split("-")[0]
        if rnd.random() < 0.7:
            v = dict(choice=rnd.choice(list(CHOICES[kind]) + ["accept", "nonsense"]))
            if kind == "flow" and "options" in d and rnd.random() < 0.8:  # one of the question's own options, or words of one's own
                v = dict(choice="set", value=rnd.choice([o["value"] for o in d["options"]] + ["A=1", "name=1 A=2", "B=-", "A=1+2", "name=ほか", "A=x B", "C=1", "A=9"]))
            if rnd.random() < 0.8:
                v["area"] = rnd.choice(d["areas"] or ns)
            if rnd.random() < 0.6:
                v["kind"] = rnd.choice(list(KINDS))
            out[d["id"]] = v
    if rnd.random() < 0.2:
        out[rnd.choice(["empty-99", "loose", "kind-1", "overlap-1-2", "undrawn", "x"])] = dict(choice=rnd.choice(["accept", "omit", "drop", "into"]), area=1)
    return out


def kept_for(path):
    """{page: [(hint, answers, forms)]} from the cases' work folders."""
    out = {}
    with open(os.path.join(ROOT, ".docslice", "cases.json"), encoding="utf-8") as f:
        cases = json.load(f)
    for c in cases:
        if os.path.abspath(os.path.join(ROOT, c["file"])) != os.path.abspath(path):
            continue
        work = os.path.join(ROOT, c["work"])
        forms = json.load(open(os.path.join(work, "forms.json"), encoding="utf-8")) if os.path.exists(os.path.join(work, "forms.json")) else {}
        for name in sorted(os.listdir(work)):
            if name[:1] == "p" and name[1:].isdigit() and os.path.exists(os.path.join(work, name, "areas.json")):
                hint = json.load(open(os.path.join(work, name, "areas.json"), encoding="utf-8"))
                saved = os.path.join(work, name, "answers.json")
                answers = json.load(open(saved, encoding="utf-8")).get("answers", {}) if os.path.exists(saved) else {}
                out.setdefault(int(name[1:]), []).append((hint, answers, forms))
                if answers:
                    out[int(name[1:])].append((hint, {}, forms))
    return out


def main(args):
    flow, seed, tries, files = True, 1, 3, []
    while args:
        a = args.pop(0)
        if a == "--no-flow":
            flow = False
        elif a == "--seed":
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
            r, dr, kept, cases, old = reader(path), drawer(None, path), kept_for(path), [], []
            for n in range(1, r.count(path) + 1):
                page, lines = r.page(path, n), dr.text_lines(path, n)
                tried = list(kept.get(n, []))
                for _ in range(tries):
                    hint, forms = made_up(rnd, page, flow)
                    tried.append((hint, {}, forms))
                    tried.append((hint, None, forms))  # answers made up from the doubts of the placement before
                for hint, answers, forms in tried:
                    if not flow and any(a.get("kind") == "flow" for a in hint.get("areas") or []):
                        continue
                    if answers is None:
                        answers = answers_to(rnd, place(page, lines, json.loads(json.dumps(hint)), {}, forms), hint)
                    try:
                        placed = dump(place(page, lines, json.loads(json.dumps(hint)), json.loads(json.dumps(answers)), forms))
                    except KeyError:  # an answer sends what is loose into an area another answer took away (docslice#8)
                        seen["fell over"] = seen.get("fell over", 0) + 1
                        continue
                    cases.append(dict(page=n, hint=hint, answers=answers, forms=forms))
                    old.append(placed)
                    for a in old[-1]["areas"]:
                        seen["flows"] = seen.get("flows", 0) + bool(a["flow"])
                    for k in [x["id"].split("-")[0] + ("?" if "options" in x["more"] else "") for x in old[-1]["doubts"]] + ["settled"] * len(old[-1]["settled"]) + ["refused"] * len(old[-1]["refusals"]):
                        seen[k] = seen.get(k, 0) + 1
            asked = os.path.join(d, "cases.json")
            with open(asked, "w", encoding="utf-8") as f:
                json.dump(cases, f, ensure_ascii=False)
            p = subprocess.run([os.path.join(d, "placedump"), path, asked], capture_output=True, text=True)
            lines = [f"placedump failed: {p.stderr.strip()[-400:]}"] if p.returncode else []
            for c, a, b in zip(cases, old, json.loads(p.stdout) if not p.returncode else []):
                diff = same(json.loads(json.dumps(a)), b)
                if diff:
                    lines.append(f"p{c['page']} {diff}\n      hint {json.dumps(c['hint'], ensure_ascii=False)[:300]}\n      answers {json.dumps(c['answers'], ensure_ascii=False)[:200]} forms {c['forms']}")
            total += len(cases)
            print(f"{os.path.basename(path)}: placements {len(cases)} | differences {len(lines)}", flush=True)
            for line in lines[:6]:
                print("  " + line[:900])
            bad += bool(lines)
    print("met:", " ".join(f"{k} {v}" for k, v in sorted(seen.items())))
    print(f"files {len(files)} | placements {total} | files that differ {bad}")
    raise SystemExit(1 if bad else 0)


if __name__ == "__main__":
    if len(sys.argv) < 2:
        raise SystemExit(__doc__)
    main(sys.argv[1:])
