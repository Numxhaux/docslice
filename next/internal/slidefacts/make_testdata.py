"""Write testdata/facts.json: the facts, looks and finds the first implementation gives for slides made up here.

  python3 -I next/internal/slidefacts/make_testdata.py

The slides are the ones next/internal/place/make_testdata.py makes up. Facts are kept as the text json.dumps writes.
"""
import json
import os
import random
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.join(HERE, "..", "..", "..")
sys.path.insert(0, os.path.join(ROOT, "src"))
sys.path.insert(0, os.path.join(HERE, "..", "place"))
from docslice.facts import facts, find, look  # noqa: E402
from make_testdata import flow_page, page_of, random_page  # noqa: E402

LOOKS = ["A1", "b2:h5", "C3-E4", "L7:A1", "AB1", "x", "A0", "", "Z99"]
FINDS = ["申請", "確 認", "ＡＢＣ", "nothing here", "a|b", ""]


def main():
    rnd = random.Random(20261211)
    pages = [flow_page(columns_of_lanes=True)[0]] + [random_page(rnd, n % 9 + 1)[0] for n in range(30)]
    cases = []
    for page in pages:
        cols = rnd.choice([12, 12, 8, 20])
        p = page_of(page)
        looks = {}
        for where in LOOKS:
            try:
                looks[where] = look(p, where, cols)
            except SystemExit:
                looks[where] = None
        cases.append(dict(page=page, cols=cols, facts=json.dumps(facts(p, cols), ensure_ascii=False), looks=looks, finds={w: find(p, w, cols) for w in FINDS}))
    with open(os.path.join(HERE, "testdata", "facts.json"), "w", encoding="utf-8") as f:
        json.dump(cases, f, ensure_ascii=False, separators=(",", ":"))
    print(len(cases), "cases")


if __name__ == "__main__":
    main()
