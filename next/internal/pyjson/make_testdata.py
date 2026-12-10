"""Write testdata/dumped.json: values made up here, as json.dumps(ensure_ascii=False) writes them, on one line and indented.

  python3 -I next/internal/pyjson/make_testdata.py

A value is kept as the text written on one line: numbers with a point or an exponent are floats, others ints.
"""
import json
import os
import random

HERE = os.path.dirname(os.path.abspath(__file__))
FLOATS = [0.0, -0.0, 1.0, 0.1, 1 / 3, 1e16, 1e15, 123456789012345678.0, 1e-4, 1e-5, 5e-324, 1.7976931348623157e308, 2.5, -1e22, 100.0, 1e21, 0.000123, 96 / 72]
STRINGS = ["", "a", "日本語", 'q"uote', "back\\slash", "\n\r\t\b\f", "\x00\x01\x1f", "\x7f\x85  ", "\U0001f600", "</script>", "é́"]


def value(rnd, depth):
    pick = rnd.random()
    if depth > 3 or pick < 0.5:
        return rnd.choice([None, True, False, 0, -7, 2 ** 53, rnd.choice(FLOATS), rnd.choice(STRINGS), rnd.uniform(-1e3, 1e3)])
    if pick < 0.75:
        return [value(rnd, depth + 1) for _ in range(rnd.randint(0, 4))]
    return {rnd.choice(STRINGS) + str(k): value(rnd, depth + 1) for k in range(rnd.randint(0, 4))}


def main():
    rnd = random.Random(20261211)
    values = FLOATS + STRINGS + [[], {}, [[]], {"": {}}] + [value(rnd, 0) for _ in range(200)]
    cases = [dict(line=json.dumps(v, ensure_ascii=False), indent1=json.dumps(v, ensure_ascii=False, indent=1), indent2=json.dumps(v, ensure_ascii=False, indent=2))
             for v in values]
    with open(os.path.join(HERE, "testdata", "dumped.json"), "w", encoding="utf-8") as f:
        json.dump(cases, f, ensure_ascii=False, separators=(",", ":"))
    print(len(cases), "values")


if __name__ == "__main__":
    main()
