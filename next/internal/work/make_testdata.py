"""Write testdata/kept.json: answers, notes, forms and what is said of hidden sheets, made up here and kept in a work
folder by the first implementation.

  python3 -I next/internal/work/make_testdata.py

pages: an areas.json, the answers and notes given for it, the answers.json _save writes, and what _saved reads back
from it, also once the areas.json has changed. forms: what forms.json holds, as cmd_build writes it. hidden: the
hidden.json _say_hidden writes.
"""
import argparse
import json
import os
import random
import sys
import tempfile

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(HERE, "..", "..", "..", "src"))
from docslice import cli  # noqa: E402

IDS = ["overlap-1", "kind-2", "loose-3", "flow-4", "flow-4-q1", "para-12", "empty-5", "grid-1"]
WORDS = ["", "表にする", "a \"quoted\" \\ word", "x\ny\tz", "ﾃｽﾄ", "</script>", "\U0001f600"]


def answer(rnd):
    one = dict(choice=rnd.choice(["accept", "merge", "into", "drop", "kind", "omit", "set", "all"]))
    if rnd.random() < 0.3:
        one["area"] = rnd.randint(1, 12)
    if rnd.random() < 0.3:
        one["kind"] = rnd.choice(["table", "figure", "図"])
    if rnd.random() < 0.3:
        one["value"] = rnd.choice(["a=b", "1=into 2", "x"])
    return one


def page(rnd, folder):
    hint = json.dumps(dict(areas=[dict(range=rnd.choice(["A1:C3", "B2"]), kind="table")], cols=rnd.choice([12, 24])), ensure_ascii=False, indent=rnd.choice([None, 1]))
    with open(os.path.join(folder, "areas.json"), "w", encoding="utf-8") as f:
        f.write(hint)
    answers = {k: answer(rnd) for k in rnd.sample(IDS, rnd.randint(0, 5))}
    notes = {k: rnd.choice(WORDS[1:]) for k in rnd.sample(IDS, rnd.randint(0, 3))}
    cli._save(folder, answers, notes)
    with open(os.path.join(folder, "answers.json"), encoding="utf-8") as f:
        kept = f.read()
    read = cli._saved(folder)
    with open(os.path.join(folder, "areas.json"), "a", encoding="utf-8") as f:
        f.write(" ")
    after = cli._saved(folder)
    return dict(areas=hint, answers=list(answers.items()), notes=list(notes.items()), kept=kept, read=[list(read[0].items()), list(read[1].items())],
                after=[list(after[0].items()), list(after[1].items())])


def main():
    rnd = random.Random(20261211)
    out = dict(pages=[], forms=[], hidden=[])
    with tempfile.TemporaryDirectory() as tmp:
        for k in range(30):
            folder = os.path.join(tmp, f"p{k + 1}")
            os.makedirs(folder)
            out["pages"].append(page(rnd, folder))
        for k in range(10):
            forms = {kind: rnd.sample(["picture", "words", "steps", "mermaid", "redraw"], rnd.randint(1, 3)) for kind in rnd.sample(["flow", "figure", "表", "table"], rnd.randint(0, 4))}
            work = os.path.join(tmp, f"forms{k}")
            os.makedirs(work)
            cli._write_json(os.path.join(work, "forms.json"), forms)
            with open(os.path.join(work, "forms.json"), encoding="utf-8") as f:
                out["forms"].append(dict(forms=list(forms.items()), kept=f.read(), read=list(cli.forms_of(work).items())))
        for said in cli.HIDDEN:
            work = os.path.join(tmp, f"hidden-{said}")
            cli._say_hidden(argparse.Namespace(hidden=said, work=work))
            with open(os.path.join(work, "hidden.json"), encoding="utf-8") as f:
                out["hidden"].append(dict(said=said, kept=f.read(), read=cli.hidden_said(work)))
        out["unsaid"] = cli.hidden_said(os.path.join(tmp, "nothing"))
        missing = os.path.join(tmp, "nothing")
        os.makedirs(missing)
        out["none"] = [list(x.items()) for x in cli._saved(missing)] + [list(cli.forms_of(missing).items())]
    with open(os.path.join(HERE, "testdata", "kept.json"), "w", encoding="utf-8") as f:
        json.dump(out, f, ensure_ascii=False, indent=1)
    print({k: len(v) for k, v in out.items()})


if __name__ == "__main__":
    main()
