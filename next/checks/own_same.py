"""Hold what the Go own drawer makes of every sheet of the workbooks named against the first implementation's.

  python3 -I next/checks/own_same.py [--pictures] FILE.xlsx...

Without --pictures, a stand-in for the browser keeps the web page each implementation hands it; the pages (the SVG of the
sheet, charts and EMF images placed) and the count of chart holes must be the same to the byte. Both draw from one
cache, so the Go side takes the charts and EMF pictures LibreOffice made for the first; start with an empty
DOCSLICE_CACHE of your own to have each make them (--pictures does).

With --pictures, each draws with the real browser from a cache of its own, and the pictures (to the pixel) and the lines
of text are held against each other. Exits 1 when a sheet differs.
"""
import glob
import hashlib
import json
import os
import shutil
import subprocess
import sys
import tempfile

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(HERE, "..", "..", "src"))
sys.path.insert(0, HERE)
from docslice.draw import libreoffice  # noqa: E402
from docslice.draw.own import Own  # noqa: E402
from docslice.formats import xlsx  # noqa: E402
from read_same import differ  # noqa: E402

STAND_IN = """#!/bin/sh
for a in "$@"; do
  case "$a" in
    --print-to-pdf=*) out="${a#--print-to-pdf=}" ;;
    file://*) web="${a#file://}" ;;
  esac
done
cp "$web" "$out.kept.html" && : > "$out"
"""


def first(path, pictures):
    drawer, out = Own(), []
    for n in range(1, xlsx.count(path) + 1):
        page = xlsx.page(path, n)
        if page.cells is None:
            out.append(dict(chart=os.path.basename(drawer.chart_picture(path, n) or "")))
            continue
        drawer.pdf(path, n)
        one = dict(holes=drawer.undrawn[(path, n)])
        if pictures:
            pic = drawer.picture(path, n)
            one["picture"] = dict(w=pic.w, h=pic.h, scale=pic.scale, sha=hashlib.sha256(bytes(pic.px)).hexdigest())
            one["lines"] = json.loads(json.dumps(drawer.text_lines(path, n)))
        out.append(one)
    return out


def main(files, pictures):
    with tempfile.TemporaryDirectory() as d:
        binary = os.path.join(d, "owndump")
        subprocess.run(["go", "build", "-o", binary, "./cmd/owndump"], cwd=os.path.join(HERE, ".."), check=True)
        if pictures:
            caches = [os.path.join(d, "first"), os.path.join(d, "go")]
        else:
            stand_in = os.path.join(d, "browser")
            with open(stand_in, "w") as f:
                f.write(STAND_IN)
            os.chmod(stand_in, 0o755)
            os.environ["DOCSLICE_BROWSER"] = stand_in
            caches = [os.environ.get("DOCSLICE_CACHE") or os.path.join(d, "cache")] * 2
        bad = sheets = 0
        for path in files:
            os.environ["DOCSLICE_CACHE"] = caches[0]
            old = first(path, pictures)
            kept = libreoffice.file_cache(path)
            if not pictures:  # set the first implementation's pages aside, so the Go side draws its own
                aside = os.path.join(kept, "first")
                shutil.rmtree(aside, ignore_errors=True)
                os.makedirs(aside)
                for f in glob.glob(os.path.join(kept, "sheet*")):
                    shutil.move(f, aside)
            ran = subprocess.run([binary, path] + (["pictures"] if pictures else []), capture_output=True, text=True, env=dict(os.environ, DOCSLICE_CACHE=caches[1]))
            if ran.returncode:
                print(f"{os.path.basename(path)}: owndump failed: {ran.stderr.strip()[:300]}")
                bad += 1
                continue
            lines = differ(old, json.loads(ran.stdout), "sheets")
            size = 0
            if not pictures:
                for f in sorted(glob.glob(os.path.join(aside, "*.kept.html"))):
                    a, b = open(f, "rb").read(), open(os.path.join(kept, os.path.basename(f)), "rb").read()
                    size += len(a)
                    if a != b:
                        at = next((i for i, (x, y) in enumerate(zip(a, b)) if x != y), min(len(a), len(b)))
                        lines.append(f"{os.path.basename(f)[:-14]}: pages differ at byte {at}: {a[max(0, at - 70):at + 50].decode('utf-8', 'replace')!r} != {b[max(0, at - 70):at + 50].decode('utf-8', 'replace')!r}")
                for f in glob.glob(os.path.join(kept, "sheet*")):
                    os.remove(f)
                shutil.rmtree(aside)
            sheets += len(old)
            print(f"{os.path.basename(path)}: sheets {len(old)} | holes {sum(p.get('holes', 0) for p in old)}" + (f" | bytes of pages {size}" if not pictures else "") + f" | differences {len(lines)}")
            for line in lines[:8]:
                print("  " + line[:420])
            bad += bool(lines)
    print(f"files {len(files)} | sheets {sheets} | files that differ {bad}")
    raise SystemExit(1 if bad else 0)


if __name__ == "__main__":
    args = [a for a in sys.argv[1:] if a != "--pictures"]
    if not args:
        raise SystemExit(__doc__)
    main(args, "--pictures" in sys.argv[1:])
