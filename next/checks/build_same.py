"""Hold the Go build against the first implementation's, over the cases of .docslice/cases.json.

  python3 -I next/checks/build_same.py [NAME...]

For each case (all of them, or the ones named): what an agent or a person wrote is copied from its work folder into
two new ones, and each side builds the pages that have an areas.json (every page when none has). Held against each
other: what build prints, and every file it keeps: text to the byte, pictures to the pixel, JSON by value (and how
many JSON files are not the same bytes is said). Exits 1 when a case differs.
"""
import json
import os
import re
import shutil
import sys
import tempfile
import subprocess

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
from cli_same import pixels, ran  # noqa: E402
from place_same import ROOT, same  # noqa: E402

OLD = [sys.executable, "-I", os.path.join(ROOT, "bin", "docslice-py")]


# the commands after build: (name, the files of the work folder it needs, its arguments)
STEPS = [("document", (), lambda file, work: ["document", file, work]),
         ("list", (), lambda file, work: ["arrange", "list", file, work]),
         ("apply", ("outline.json",), lambda file, work: ["arrange", "apply", file, work]),
         ("answer", ("replies.json",), lambda file, work: ["answer", file, work, "--from", os.path.join(work, "replies.json")])]
FALLS_OVER = {("i02", "document")}  # docslice#3


def copied(given, work):
    """Copy the inputs of a work folder; return the pages that have areas."""
    os.makedirs(work)
    pages = []
    for name in ("forms.json", "hidden.json", "outline.json", "replies.json"):
        if os.path.exists(os.path.join(given, name)):
            shutil.copy(os.path.join(given, name), work)
    for name in sorted(os.listdir(given)):
        m = re.fullmatch(r"p(\d+)", name)
        if m and os.path.exists(os.path.join(given, name, "areas.json")):
            os.makedirs(os.path.join(work, name))
            pages.append(int(m.group(1)))
            for f in ("areas.json", "answers.json"):
                if os.path.exists(os.path.join(given, name, f)):
                    shutil.copy(os.path.join(given, name, f), os.path.join(work, name))
    return sorted(pages)


def same_files(a, b):
    lines, count, loose = [], 0, 0
    names = lambda d: sorted(os.path.relpath(os.path.join(dp, f), d) for dp, _, fs in os.walk(d) for f in fs)
    if names(a) != names(b):
        return [f"files kept differ: only one side has {sorted(set(names(a)) ^ set(names(b)))[:6]}"], 0, 0
    for name in names(a):
        x, y = open(os.path.join(a, name), "rb").read(), open(os.path.join(b, name), "rb").read()
        count += 1
        if name.endswith(".png") and not name.startswith("images") and os.path.basename(name) != "chart.png":  # those two are files copied, not pictures made
            if pixels(x) != pixels(y):
                lines.append(f"{name}: pictures differ ({pixels(x)[:2]} and {pixels(y)[:2]})")
        elif x != y and name.endswith(".json"):
            diff = same(json.loads(x), json.loads(y))
            loose += 1
            if diff:
                lines.append(f"{name}: {diff}")
        elif x != y:
            at = next((i for i, (p, q) in enumerate(zip(x, y)) if p != q), min(len(x), len(y)))
            lines.append(f"{name}: differs at byte {at}: {x[max(0, at - 60):at + 40].decode('utf-8', 'replace')!r} != {y[max(0, at - 60):at + 40].decode('utf-8', 'replace')!r}")
    return lines, count, loose


def main(names):
    names_only = [n[1:] for n in names if n.startswith('+')]  # +document: only that command after build
    names = [n for n in names if not n.startswith('+')]
    with open(os.path.join(ROOT, ".docslice", "cases.json"), encoding="utf-8") as f:
        cases = [c for c in json.load(f) if not names or c["name"] in names]
    bad = files = loose = 0
    with tempfile.TemporaryDirectory() as d:
        subprocess.run(["go", "build", "-o", d, "./cmd/docslice"], cwd=os.path.join(HERE, ".."), check=True)
        for c in cases:
            file, a, b = os.path.join(ROOT, c["file"]), os.path.join(d, c["name"], "a", "w"), os.path.join(d, c["name"], "b", "w")
            pages = copied(os.path.join(ROOT, c["work"]), a)
            copied(os.path.join(ROOT, c["work"]), b)
            args = ["--pages", ",".join(map(str, pages))] if pages else []
            old, new = ran(OLD, ["build", file, a] + args), ran([os.path.join(d, "docslice")], ["build", file, b] + args)
            lines = []
            if old[:2] != new[:2]:
                lines.append(f"build prints differ: {old[0]} {old[1][-300:]!r} {old[2]} != {new[0]} {new[1][-300:]!r} {new[2]}")
            for name, needs, args in STEPS:
                if names_only and name not in names_only or any(not os.path.exists(os.path.join(a, need)) for need in needs):
                    continue
                old, new = ran(OLD, args(file, a)), ran([os.path.join(d, "docslice")], args(file, b))
                if old[0] and old[2] and re.match(r"[\w.]+Error: ", old[2][0]) and (c["name"], name) in FALLS_OVER:
                    continue  # the first implementation falls over here; the files it left behind are not held against the new ones
                old, new = (old[0], old[1].replace(a, "WORK")), (new[0], new[1].replace(b, "WORK"))
                if old != new:
                    lines.append(f"{name} prints differ: {old[0]} {old[1][-400:]!r} != {new[0]} {new[1][-400:]!r}")
            if any((c["name"], name) in FALLS_OVER for name, _, _ in STEPS):
                print(f"{c['name']}: pages {len(pages)} | the first implementation falls over (files not compared) | differences {len(lines)}", flush=True)
                bad += bool(lines)
                continue
            more, count, by_value = same_files(a, b)
            files, loose = files + count, loose + by_value
            lines += more
            print(f"{c['name']}: pages {len(pages)} | files {count} | differences {len(lines)}", flush=True)
            for line in lines[:8]:
                print("  " + line[:700])
            bad += bool(lines)
    print(f"cases {len(cases)} | files {files} | JSON files the same by value only {loose} | cases that differ {bad}")
    raise SystemExit(1 if bad else 0)


if __name__ == "__main__":
    main(sys.argv[1:])
