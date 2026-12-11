"""Hold the Go answer against the first implementation's, over the cases of .docslice/cases.json.

  python3 -I next/checks/answer_same.py [NAME...]

For each case both sides build and join the pages. Then replies are made from the doubts left open, and given to both
sides: a file of replies (answers that fit and that do not, words written freely, words under a flow, boxes drawn
over a page), then answers one at a time (a doubt answered, answered again, and one that is not there). Held against
each other: what each command prints and exits with, and every file kept; drawn.png may differ in the pixels of its
arrow heads (see HEAD). Exits 1 when a case differs.
"""
import json
import os
import re
import subprocess
import sys
import tempfile

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
from build_same import FALLS_OVER, OLD, copied, same_files  # noqa: E402
from draw_same import pixels  # noqa: E402
from place_same import ROOT  # noqa: E402

sys.path.insert(0, os.path.join(ROOT, "src"))
from docslice.place import KINDS  # noqa: E402


def ran(cmd, args, stdin=None):
    p = subprocess.run(cmd + args, capture_output=True, text=True, input=stdin)
    return p.returncode, p.stdout, p.stderr.strip().splitlines()[-1:] if p.returncode else []


# An arrow's head is turned with atan2, cos and sin, whose last digit is the platform's own: Go's and Python's differ,
# and so do Python's from one system to the next. Where a head's edge falls on a pixel's edge that digit moves it by a
# pixel. drawn.png, the one picture with arrows between whole boxes, may differ by this many pixels a picture.
HEAD = 400


def apart(x, y):
    """How many pixels two pictures of one size differ in."""
    (w, h, p), (w2, h2, q) = pixels_of(x), pixels_of(y)
    return sum(p[i:i + 3] != q[i:i + 3] for i in range(0, len(p), 3)) if (w, h) == (w2, h2) else w * h


def pixels_of(path):
    with open(path, "rb") as f:
        return pixels(f.read())


def answer(dd, turn):
    """An answer to a doubt that fits it: its members beside page and id."""
    choices = dd.get("choices") or []
    if dd.get("options"):
        return {"answer": str(turn % len(dd["options"]) + 1)}
    if not choices:
        return {"answer": "accept"}
    choice = choices[turn % len(choices)]
    if choice == "into":
        return {"answer": "into", "area": (dd.get("areas") or [1])[turn % max(1, len(dd.get("areas") or []))]}
    if choice == "kind":
        return {"answer": "kind", "kind": [k for k in KINDS if k != dd.get("kind")][turn % (len(KINDS) - 1)]}
    return {"answer": choice}


def replies(work):
    """Replies to what a built and joined work folder leaves open."""
    with open(os.path.join(work, "doubts.json"), encoding="utf-8") as f:
        doubts = json.load(f)["doubts"]
    out = []
    for i, dd in enumerate(doubts):
        at = {"page": dd["page"], "id": dd["id"]}
        out.append([dict(at, said="ここは違うと思う  "), dict(at, **answer(dd, i)), dict(at, **answer(dd, i + 1)), dict(at, answer="？"),
                    dict(at, answer="zzz"), dict(at, answer="into", area=99), dict(at, answer="9")][i % 7])
    pages = sorted(int(n[1:]) for n in os.listdir(work) if re.fullmatch(r"p\d+", n))
    for n in pages:
        for name in sorted(os.listdir(os.path.join(work, f"p{n}"))):
            m = re.fullmatch(r"flow_(\d+)\.json", name)
            if m:
                out.append({"page": n, "flow": int(m.group(1)), "said": " 矢印の向きが逆 "})
    if pages:
        n = pages[0]
        out += [{"page": n, "flow": 98, "said": "無い図"}, {"page": n, "id": "nothing-1", "answer": "accept"},
                {"page": n, "said": "上から読む", "ordered": True, "boxes": [
                    {"kind": "note", "at": [0.1, 0.1, 0.3, 0.2], "said": " 注 ", "as": "refer", "to": 1},
                    {"kind": "zzz", "at": [0.5, 0.55, 0.4, 0.3], "as": "on", "to": "A"}, {"kind": "table", "at": [0.0, 0.8, 1.0, 0.2]}]},
                {"page": pages[-1], "boxes": [{"kind": "text", "at": [0.2, 0.2, 0.2, 0.2], "as": "on", "to": "Q"}]},
                {"page": pages[-1], "boxes": [], "said": ""}]
    return out


def singles(work):
    """Answers given one at a time: the command's arguments after the file and the work folder."""
    with open(os.path.join(work, "doubts.json"), encoding="utf-8") as f:
        doubts = json.load(f)["doubts"]
    out = []
    for i, dd in enumerate(doubts[:6]):
        a = answer(dd, i)
        args = [str(dd["page"]), dd["id"], a["answer"]]
        if i % 2 and a["answer"] in ("into", "kind"):  # written out
            args[2] = f"into={a['area']}" if a["answer"] == "into" else f"種類 = {a['kind']}"
        else:
            args += (["--area", str(a["area"])] if "area" in a else []) + (["--kind", a["kind"]] if "kind" in a else [])
        out.append(args)
    if doubts:
        dd = doubts[0]
        again = answer(dd, 1)
        out.append([str(dd["page"]), dd["id"], again["answer"]] + (["--area", str(again["area"])] if "area" in again else []) + (["--kind", again["kind"]] if "kind" in again else []))
        out += [[str(dd["page"]), dd["id"], "zzz"], [str(dd["page"]), "nothing-1", "accept"], [str(dd["page"]), dd["id"]]]
    return out


def main(names):
    with open(os.path.join(ROOT, ".docslice", "cases.json"), encoding="utf-8") as f:
        cases = [c for c in json.load(f) if (not names or c["name"] in names) and (c["name"], "document") not in FALLS_OVER]
    bad = files = commands = heads = 0
    with tempfile.TemporaryDirectory() as d:
        subprocess.run(["go", "build", "-o", d, "./cmd/docslice"], cwd=os.path.join(HERE, ".."), check=True)
        new_cli = [os.path.join(d, "docslice")]
        for c in cases:
            file, a, b = os.path.join(ROOT, c["file"]), os.path.join(d, c["name"], "a", "w"), os.path.join(d, c["name"], "b", "w")
            pages = copied(os.path.join(ROOT, c["work"]), a)
            copied(os.path.join(ROOT, c["work"]), b)
            lines = []

            def both(args, stdin=None):
                nonlocal commands
                commands += 1
                old, new = ran(OLD, args(a), stdin), ran(new_cli, args(b), stdin)
                old, new = (old[0], old[1].replace(a, "WORK"), [ln.replace(a, "WORK") for ln in old[2]]), (new[0], new[1].replace(b, "WORK"), [ln.replace(b, "WORK") for ln in new[2]])
                if old != new:
                    lines.append(f"{' '.join(args('WORK')[2:])[:80]}: {old[0]} {old[1][-500:]!r} {old[2]} != {new[0]} {new[1][-500:]!r} {new[2]}")

            both(lambda w: ["build", file, w] + (["--pages", ",".join(map(str, pages))] if pages else []))
            both(lambda w: ["document", file, w])
            said = json.dumps(replies(a), ensure_ascii=False)
            for w in (a, b):
                with open(os.path.join(w, "replies.json"), "w", encoding="utf-8") as f:
                    f.write(said)
            both(lambda w: ["answer", file, w, "--from", os.path.join(w, "replies.json")])
            both(lambda w: ["answer", file, w, "--from", "-"], said)
            for args in singles(a):
                both(lambda w: ["answer", file, w] + args)
            both(lambda w: ["document", file, w])
            more, count, _ = same_files(a, b)
            files += count
            for line in more:
                name = line.split(":")[0]
                if os.path.basename(name) == "drawn.png" and "pictures differ" in line and (n := apart(os.path.join(a, name), os.path.join(b, name))) <= HEAD:
                    heads += n
                    continue
                lines.append(line)
            print(f"{c['name']}: pages {len(pages)} | files {count} | differences {len(lines)}", flush=True)
            for line in lines[:8]:
                print("  " + line[:900])
            bad += bool(lines)
    print(f"cases {len(cases)} | commands {commands} | files {files} | pixels of arrow heads apart {heads} | cases that differ {bad}")
    raise SystemExit(1 if bad else 0)


if __name__ == "__main__":
    main(sys.argv[1:])
