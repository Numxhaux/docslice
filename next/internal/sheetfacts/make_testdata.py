"""Write testdata/facts.json: the facts, looks and finds the first implementation gives for sheets made up here.

  python3 -I next/internal/sheetfacts/make_testdata.py

The sheets are the ones next/internal/sheetplace/make_testdata.py makes up. A range that names row 0 is left out of
the looks: the two differ there on purpose (docslice#9).
"""
import json
import os
import random
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.join(HERE, "..", "..", "..")
sys.path.insert(0, os.path.join(ROOT, "src"))
sys.path.insert(0, os.path.join(HERE, "..", "sheetplace"))
from docslice.sheetfacts import band_end, cell_range, facts, find, look, named, range_name  # noqa: E402
from make_testdata import made_cases, page_of, random_sheet  # noqa: E402

LOOKS = ["A1", "a1:c3", " $B$2 : $D$9 ", "C3:A1", "A1:AZ400", "x", "A", "", "B2:B2"]
FINDS = ["申請", "注 意", "ＡＢＣ", "nothing here", "a|b", "注記", ""]


def main():
    rnd = random.Random(20261211)
    pages = [c[1] for c in made_cases()][::3] + [random_sheet(rnd, n % 9 + 1) for n in range(30)]
    cases = []
    for page in pages:
        p = page_of(page)
        looks = {}
        for where in LOOKS:
            try:
                looks[where] = look(p, where)
            except SystemExit:
                looks[where] = None
        cases.append(dict(page=page, facts=facts(p), looks=looks, finds={w: find(p, w) for w in FINDS}))
    edges = [[0.0, 10.0, 10.0, 50.0, 51.0, 100.0, 100.0, 200.0], [0.0], [0.0, 5.0], [0.0, 30.0, 60.0, 61.0, 91.0, 91.0]]
    bands = [dict(edges=e, gap=g, named=named(e, g), ends=[band_end(named(e, g), i, len(e) - 1) for i in range(len(e) - 1)]) for e in edges for g in (15, 30)]
    ranges = {t: cell_range(t) for t in ["A1", "a3:n85", "$C$3:$A$1", " B2 ", "AA10:AB11", "A", "1", "A1:", "A1:B2:C3", "ａ1", "A1 :B2", "ZZ9"]}
    names = [[r1, c1, r2, c2, range_name(r1, c1, r2, c2)] for r1, c1, r2, c2 in [(0, 0, 0, 0), (2, 0, 84, 13), (0, 26, 0, 27), (9, 51, 3, 2)]]
    with open(os.path.join(HERE, "testdata", "facts.json"), "w", encoding="utf-8") as f:
        json.dump(dict(sheets=cases, bands=bands, ranges=ranges, names=names), f, ensure_ascii=False, separators=(",", ":"))
    print(len(cases), "cases")


if __name__ == "__main__":
    main()
