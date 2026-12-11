"""Write testdata/flows.json: what the first implementation's flow_of asks and uses for flows made up here.

  python3 -I next/internal/doubt/make_testdata.py

The flows are the ones next/internal/flow/make_testdata.py makes up, read as area 3 with answers given to it.
"""
import json
import os
import random
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(HERE, "..", "..", "..", "src"))
sys.path.insert(0, os.path.join(HERE, "..", "flow"))
from docslice.place import flow_of  # noqa: E402
from make_testdata import GARBAGE, chain, page_of, random_flow  # noqa: E402


def main():
    rnd = random.Random(20261211)
    pages = [chain(), chain(columns=True, dangling=True, labels=False)] + [random_flow(rnd) for _ in range(20)]
    cases = []
    for page in pages:
        box = [0.0, 0.0, page["width"], page["height"]]
        f, asked, _, _ = flow_of(page_of(page), 3, box, None, {}, frozenset())
        tries = [{}, {"flow-3": {"choice": "accept"}}, {"flow-3": {"choice": "all"}}, {"flow-2": {"choice": "all"}}]
        if asked:
            mine = {d["id"]: rnd.choice([dict(choice="accept"), dict(choice="set", value=rnd.choice(GARBAGE)), dict(choice="set", value=""), dict(choice="drop")]
                                       + [dict(choice="set", value=o["value"]) for o in d.get("options", [])]) for d in asked if "options" in d}
            tries += [mine, dict(mine, **{"flow-3": {"choice": "accept"}})]
        for answers in tries:
            form = rnd.choice([None, "steps"])
            f, doubts, used, refused = flow_of(page_of(page), 3, box, form, answers, frozenset())
            cases.append(dict(page=page, box=box, answers=answers, form=form or "",
                              want=None if f is None else dict(doubts=[dict(id=d["id"], what=d["what"], areas=d["areas"], within=d.get("within", 0), boxes=d["boxes"],
                                                                            count=d.get("count")) for d in doubts], used=sorted(used), refused=refused, steps=f.steps)))
    with open(os.path.join(HERE, "testdata", "flows.json"), "w", encoding="utf-8") as f:
        json.dump(cases, f, ensure_ascii=False, separators=(",", ":"))
    print(len(cases), "cases")


if __name__ == "__main__":
    main()
