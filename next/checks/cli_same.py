"""Hold the Go commands pages, grid, crop, look and find against the first implementation's, for the files named.

  python3 -I next/checks/cli_same.py FILE...

For each file: what `pages` and `grid` print; every file `grid` keeps (text to the byte, pictures to the pixel); one
`crop`; and the answers to look and find questions made from each page's own contents, good and bad ones.
Both sides draw from $DOCSLICE_CACHE, so the pictures come from the same PDFs. Exits 1 when a file differs.
"""
import json
import os
import re
import subprocess
import sys
import tempfile

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.join(HERE, "..", "..")
sys.path.insert(0, os.path.join(ROOT, "src"))
sys.path.insert(0, HERE)
from docslice import facts as F  # noqa: E402
from docslice import sheetfacts  # noqa: E402
from docslice.formats import reader  # noqa: E402
from draw_same import pixels  # noqa: E402

FIRST = [sys.executable, "-I", os.path.join(ROOT, "bin", "docslice-py")]


def questions(path):
    """[(page, kind, what, cols)] from what each page holds."""
    r, out = reader(path), []
    for n in range(1, r.count(path) + 1):
        page = r.page(path, n)
        texts = [re.sub(r"\s+", " ", t).strip() for t in ([s.text for s in page.shapes] + ([] if page.cells is None else [v for _, v in sorted(page.cells.text.items())]))]
        texts = [t for t in texts if t]
        words = [t[:3] for t in texts[:3]] + [t[1:9] for t in texts[3:5]] + [t[:2] + "  \n" + t[2:4] for t in texts[5:6]] + ["zzzz", ""]
        if page.cells is None and not path.lower().endswith((".xlsx", ".xlsm")):
            looks = [("A1:L7", 12), ("B2", 12), ("c3-h5", 12), ("L1:A9", 12), ("zz", 12), ("AA1", 12), ("B2:K9", 20), ("H4", 5)]
        elif page.cells is None:
            continue
        else:
            blocks = re.findall(r"^- ([A-Z]+\d+(?::[A-Z]+\d+)?)", sheetfacts.facts(page), re.M)
            looks = [(w, 12) for w in ["A1:Z80", "B2", "$c$3:h20", "A1", "AZ200:A1", "3A", "A1:ZZ3"] + blocks[:3] + blocks[-2:]]
        out += [(n, "look", w, c) for w, c in looks] + [(n, "find", w, 12) for w in words]
    return out


def answer(path, pages, q):
    n, kind, what, cols = q
    page = pages.setdefault(n, reader(path).page(path, n))
    try:
        if page.cells is None:
            return (F.find if kind == "find" else F.look)(page, what, cols)
        return (sheetfacts.find(page, what) if kind == "find" else sheetfacts.look(page, what))
    except SystemExit as e:
        return f"error: {e}"


def ran(cmd, args):
    p = subprocess.run(cmd + args, capture_output=True, text=True)
    return p.returncode, p.stdout, p.stderr.strip().splitlines()[-1:] if p.returncode else []


def same_files(a, b):
    lines, count = [], 0
    names = lambda d: sorted(os.path.relpath(os.path.join(dp, f), d) for dp, _, fs in os.walk(d) for f in fs)
    if names(a) != names(b):
        return [f"files kept differ: only one side has {sorted(set(names(a)) ^ set(names(b)))[:6]}"], 0
    for name in names(a):
        x, y = open(os.path.join(a, name), "rb").read(), open(os.path.join(b, name), "rb").read()
        count += 1
        if name.endswith(".png"):
            if pixels(x) != pixels(y):
                lines.append(f"{name}: pictures differ ({pixels(x)[:2]} and {pixels(y)[:2]})")
        elif x != y:
            at = next((i for i, (p, q) in enumerate(zip(x, y)) if p != q), min(len(x), len(y)))
            lines.append(f"{name}: differs at byte {at}: {x[max(0, at - 60):at + 40].decode('utf-8', 'replace')!r} != {y[max(0, at - 60):at + 40].decode('utf-8', 'replace')!r}")
    return lines, count


def main(files):
    with tempfile.TemporaryDirectory() as d:
        go, dump = os.path.join(d, "docslice"), os.path.join(d, "factsdump")
        subprocess.run(["go", "build", "-o", d, "./cmd/docslice", "./cmd/factsdump"], cwd=os.path.join(HERE, ".."), check=True)
        bad = 0
        for k, path in enumerate(files):
            lines, wa, wb = [], os.path.join(d, f"first{k}"), os.path.join(d, f"go{k}")
            sheet = path.lower().endswith((".xlsx", ".xlsm"))
            for args in (["pages", path], ["grid", path, "WORK"], ["grid", path, "WORK", "--pages", "1", "--cols", "7"], ["grid", path, "WORK", "--pages", "0"],
                         ["grid", path, "WORK", "--pages", "1,x"], ["crop", path, "WORK", "1", "A1:F20" if sheet else "b2:D4"], ["crop", path, "WORK", "1", "??"],
                         ["look", path, "1", "B2"], ["find", path, "1", "の", "--cols", "9"], ["grid", path, "WORK", "--hidden", "skip", "--pages", "1-2"], ["pages"]):
                a = ran(FIRST, [wa if x == "WORK" else x for x in args])
                b = ran([go], [wb if x == "WORK" else x for x in args])
                a, b = [json.loads(json.dumps(v).replace(wa, "WORK")) for v in a], [json.loads(json.dumps(v).replace(wb, "WORK")) for v in b]
                if a[0] == b[0] == 2:
                    continue  # both refuse the command line; each says so in its own words
                if a[:2] == b[:2] and a[0] == 1 and re.match(r"[\w.]+Error: ", "".join(a[2])):
                    continue  # the first implementation fell over (docslice#5, #6); the Go one stops at the same place and says why
                if a != b:
                    lines.append(f"{' '.join(args[:1] + args[2:])}: {str(a)[:300]} != {str(b)[:300]}")
            more, kept = same_files(wa, wb)
            lines += more
            qs = questions(path)
            asked = os.path.join(d, "questions.json")
            with open(asked, "w", encoding="utf-8") as f:
                json.dump([dict(page=n, kind=kind, what=what, cols=cols) for n, kind, what, cols in qs], f, ensure_ascii=False)
            p = subprocess.run([dump, path, asked], capture_output=True, text=True)
            if p.returncode:
                lines.append(f"factsdump failed: {p.stderr.strip()[:300]}")
            else:
                pages = {}
                for q, new in zip(qs, json.loads(p.stdout)):
                    old = answer(path, pages, q)
                    if old != new:
                        at = next((i for i, (x, y) in enumerate(zip(old, new)) if x != y), min(len(old), len(new)))
                        lines.append(f"p{q[0]} {q[1]} {q[2]!r} cols {q[3]}: differs at {at}: {old[max(0, at - 50):at + 40]!r} != {new[max(0, at - 50):at + 40]!r}")
            print(f"{os.path.basename(path)}: files kept {kept} | questions {len(qs)} | differences {len(lines)}", flush=True)
            for line in lines[:8]:
                print("  " + line[:520])
            bad += bool(lines)
    print(f"files {len(files)} | files that differ {bad}")
    raise SystemExit(1 if bad else 0)


if __name__ == "__main__":
    if len(sys.argv) < 2:
        raise SystemExit(__doc__)
    main(sys.argv[1:])
