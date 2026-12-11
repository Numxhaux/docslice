"""The text this checkout writes for a set of files, taken so that two checkouts can be held against each other.

  python3 -I tests/outputs.py take CASES OUT   run every case with this checkout's CLI; OUT/NAME holds what each wrote
  python3 -I tests/outputs.py same A B         name every file that differs between two such folders; exits 1 when any does

CASES is a JSON file: [{"name": "c02", "file": "samples/raw/C/c02.pptx", "work": ".docslice/try_c02"}, ...]
work is a folder an earlier run left. Only what an agent or a person wrote is taken from it: pN/areas.json, pN/answers.json,
forms.json, hidden.json, outline.json and replies.json. Each case then runs grid and build over the pages that have areas
(over every page when none has), document, answer --from when there is a replies.json, and arrange when there is an outline.json.

Kept: every .md, .json, .svg and .html, and commands.txt (each command's exit code and what it printed, the case's folder
written WORK and the file FILE, a traceback cut to its last line). Pictures are not kept: they vary with the programs that draw them.
"""
import filecmp
import json
import os
import re
import shutil
import subprocess
import sys

HERE = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
CLI = [sys.executable, "-I", os.path.join(HERE, "bin", "docslice-py")]
PAGE_INPUTS = ("areas.json", "answers.json")
INPUTS = ("forms.json", "hidden.json", "outline.json", "replies.json")
KEPT = (".md", ".json", ".svg", ".html", ".txt")


def _pages(work):
    found = [int(m.group(1)) for name in os.listdir(work) for m in [re.fullmatch(r"p(\d+)", name)]
             if m and os.path.exists(os.path.join(work, name, "areas.json"))]
    return sorted(found)


def take_one(case, out):
    file, given = os.path.abspath(case["file"]), os.path.abspath(case["work"])
    work = os.path.join(out, case["name"])
    os.makedirs(work)
    pages = _pages(given)
    for n in pages:
        os.makedirs(os.path.join(work, f"p{n}"))
        for name in PAGE_INPUTS:
            if os.path.exists(os.path.join(given, f"p{n}", name)):
                shutil.copy(os.path.join(given, f"p{n}", name), os.path.join(work, f"p{n}", name))
    for name in INPUTS:
        if os.path.exists(os.path.join(given, name)):
            shutil.copy(os.path.join(given, name), os.path.join(work, name))
    named = ["--pages", ",".join(map(str, pages))] if pages else []  # no areas at all: every page, as a file of charts alone needs none
    commands = [["grid", file, work] + named, ["build", file, work] + named, ["document", file, work]]
    if os.path.exists(os.path.join(work, "replies.json")):
        commands.append(["answer", file, work, "--from", os.path.join(work, "replies.json")])
    if os.path.exists(os.path.join(work, "outline.json")):
        commands += [["arrange", "list", file, work], ["arrange", "apply", file, work]]
    plain = lambda text: text.replace(work, "WORK").replace(file, "FILE")
    error = lambda text: "\n".join(text.splitlines()[-1:]) if text.startswith("Traceback") else text  # which error, not on which line
    log, failed = [], 0
    for command in commands:
        ran = subprocess.run(CLI + command, capture_output=True, text=True)
        failed += ran.returncode != 0
        log += [plain("$ docslice " + " ".join(command)), f"exit {ran.returncode}", plain(ran.stdout).rstrip("\n"), error(plain(ran.stderr)).rstrip("\n"), ""]
    with open(os.path.join(work, "commands.txt"), "w", encoding="utf-8") as f:
        f.write("\n".join(log))
    for folder, _, names in os.walk(work, topdown=False):
        for name in names:
            if not name.endswith(KEPT):
                os.remove(os.path.join(folder, name))
        if not os.listdir(folder):
            os.rmdir(folder)
    return len(pages), failed


def take(cases, out):
    if os.path.exists(out):
        raise SystemExit(f"{out} is there already; name a new folder")
    with open(cases, encoding="utf-8") as f:
        listed = json.load(f)
    os.environ.setdefault("DOCSLICE_CACHE", os.path.abspath(os.path.join(".docslice", "cache")))
    os.makedirs(out)
    for case in listed:
        pages, failed = take_one(case, os.path.abspath(out))
        print(f"{case['name']} pages {pages} | commands that failed {failed}", flush=True)


def _files(root):
    return {os.path.relpath(os.path.join(folder, name), root) for folder, _, names in os.walk(root) for name in names}


def same(a, b):
    left, right = _files(a), _files(b)
    lines = [f"only in {a}: {name}" for name in sorted(left - right)] + [f"only in {b}: {name}" for name in sorted(right - left)]
    lines += [f"differs: {name}" for name in sorted(left & right) if not filecmp.cmp(os.path.join(a, name), os.path.join(b, name), shallow=False)]
    print("\n".join(lines) if lines else f"same: {len(left)} files")
    if lines:
        raise SystemExit(1)


if __name__ == "__main__":
    if len(sys.argv) != 4 or sys.argv[1] not in ("take", "same"):
        raise SystemExit(__doc__)
    (take if sys.argv[1] == "take" else same)(sys.argv[2], sys.argv[3])
