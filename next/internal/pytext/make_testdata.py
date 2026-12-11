"""Write testdata/text.json: how Python splits, quotes, joins and squashes made-up texts.

  python3 -I next/internal/pytext/make_testdata.py

"escaped" lists, as [first, last] runs, every code point repr writes as an escape; "unassigned" those this Python's
Unicode has no character at.
"""
import json
import os
import random
import re
import sys
import unicodedata

HERE = os.path.dirname(os.path.abspath(__file__))
POOL = (list(" \t\n\r\x0b\x0c\x1c\x1d\x1e\x1f\x85\xa0      　​") + list("ab'\"\\|<>&") + ["\x00", "\x07", "\x7f", "\x9f", "\xad", "é",
        "ｱ", "ﾊﾞ", "Ａ", "①", "㍿", "", "", "\U000f0000", "\U0001f600", "\U000e0001", "́", "가", "가", "見", "﻿", "�"])


def squash(text):
    return "".join(c for c in unicodedata.normalize("NFKC", text or "") if not c.isspace() and not "" <= c <= "")


def main():
    rnd = random.Random(20261211)
    texts = ["", " ", "a", "a b", " a\n b ", "x \n\n y", "x\t \ny", "'", '"', "'\"", "\\n"] + ["".join(rnd.choice(POOL) for _ in range(rnd.randint(1, 12))) for _ in range(600)]
    cases = [dict(text=t, fields=t.split(), repr=repr(t), join=re.sub(r"\s*\n\s*", "<br>", t), breaks=re.sub(r"[ \t]*\n\s*", "  \n", t), squash=squash(t),
                  strip=t.strip(), flat=" ".join(t.split())[:5]) for t in texts]
    escaped, start = [], None
    for c in range(sys.maxunicode + 2):
        esc = c <= sys.maxunicode and not 0xD800 <= c <= 0xDFFF and chr(c) not in "'\\" and repr(chr(c)) != "'" + chr(c) + "'"
        if esc and start is None:
            start = c
        elif not esc and start is not None and not 0xD800 <= c <= 0xDFFF:
            escaped.append([start, c - 1])
            start = None
    unassigned, start = [], None
    for c in range(sys.maxunicode + 2):
        cn = c <= sys.maxunicode and unicodedata.category(chr(c)) == "Cn"
        if cn and start is None:
            start = c
        elif not cn and start is not None:
            unassigned.append([start, c - 1])
            start = None
    with open(os.path.join(HERE, "testdata", "text.json"), "w", encoding="utf-8") as f:
        json.dump(dict(unicode=unicodedata.unidata_version, cases=cases, escaped=escaped, unassigned=unassigned), f, ensure_ascii=True, separators=(",", ":"))
    print(len(cases), "texts,", len(escaped), "escaped runs")


if __name__ == "__main__":
    main()
