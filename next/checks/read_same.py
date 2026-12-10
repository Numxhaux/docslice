"""Hold what the Go readers hand over against what the first implementation's readers do, for every page of the files named.

  python3 -I next/checks/read_same.py FILE...

Numbers may differ by 1e-9 of their size; everything else must be the same. Exits 1 when a page differs.
"""
import dataclasses
import json
import os
import subprocess
import sys
import tempfile

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(HERE, "..", "..", "src"))
from docslice.formats import reader  # noqa: E402


def first(path):
    r = reader(path)
    count = r.count(path)
    pages = []
    for n in range(1, count + 1):
        try:
            pg = r.page(path, n)
        except Exception as e:  # what it cannot read, the new one must not read either
            pages.append({"error": f"{type(e).__name__}: {e}"})
            continue
        d = dataclasses.asdict(dataclasses.replace(pg, cells=None))
        d["backdrop_texts"] = [[list(b), t] for b, t in pg.backdrop_texts]
        if pg.cells is not None:
            c = pg.cells
            d["cells"] = dict(name=c.name, text=[[r_, c_, v] for (r_, c_), v in c.text.items()], border=[[r_, c_, v] for (r_, c_), v in c.border.items()],
                              merged=[[*a, *b] for a, b in c.merged.items()], xs=c.xs, ys=c.ys, hidden=c.hidden)
        pages.append(json.loads(json.dumps(d)))
    return dict(count=count, titles=getattr(r, "titles", lambda p: None)(path), hidden=getattr(r, "hidden", lambda p: [])(path), pages=pages)


def differ(a, b, at=""):
    """Where two values differ, as lines; none when they are the same."""
    if isinstance(a, float) or isinstance(b, float):
        if isinstance(a, (int, float)) and isinstance(b, (int, float)) and abs(a - b) <= 1e-9 * max(1.0, abs(a), abs(b)):
            return []
        return [f"{at}: {a!r} != {b!r}"]
    if type(a) is not type(b):
        return [f"{at}: {a!r} != {b!r}"]
    if isinstance(a, dict):
        return [line for k in sorted(set(a) | set(b)) for line in (differ(a[k], b[k], f"{at}.{k}") if k in a and k in b else [f"{at}.{k}: only on one side"])]
    if isinstance(a, list):
        if len(a) != len(b):
            return [f"{at}: {len(a)} items != {len(b)} items"]
        return [line for i, (x, y) in enumerate(zip(a, b)) for line in differ(x, y, f"{at}[{i}]")]
    return [] if a == b else [f"{at}: {a!r} != {b!r}"]


def main(files):
    with tempfile.TemporaryDirectory() as d:
        binary = os.path.join(d, "readdump")
        subprocess.run(["go", "build", "-o", binary, "./cmd/readdump"], cwd=os.path.join(HERE, ".."), check=True)
        bad = pages = 0
        for path in files:
            old = first(path)
            ran = subprocess.run([binary, path], capture_output=True, text=True)
            if ran.returncode:
                print(f"{os.path.basename(path)}: readdump failed: {ran.stderr.strip()}")
                bad += 1
                continue
            new = json.loads(ran.stdout)
            lines = differ({k: v for k, v in old.items() if k != "pages"}, {k: v for k, v in new.items() if k != "pages"})
            unread = 0
            for n, (a, b) in enumerate(zip(old["pages"], new["pages"]), 1):
                pages += 1
                if "error" in a or "error" in b:
                    unread += 1
                    if not ("error" in a and "error" in b):
                        lines.append(f"p{n}: read by one side only: {a.get('error') or b.get('error')}")
                    continue
                lines += differ(a, b, f"p{n}")
            print(f"{os.path.basename(path)}: pages {old['count']} | neither reads {unread} | differences {len(lines)}")
            for line in lines[:12]:
                print("  " + line[:220])
            bad += bool(lines)
    print(f"files {len(files)} | pages {pages} | files that differ {bad}")
    raise SystemExit(1 if bad else 0)


if __name__ == "__main__":
    if len(sys.argv) < 2:
        raise SystemExit(__doc__)
    main(sys.argv[1:])
