"""docslice: the commands an agent calls. No command calls a model.

  docslice pages    FILE                  how many pages the file has, then a line for each sheet the workbook does not show: hidden p2 NAME
  docslice grid     FILE WORK [--pages]   WORK/pN/grid.png (the page under a lettered grid), parts.png (the file's parts, numbered), facts.json
  docslice look     FILE PAGE RANGE       what the file holds there. A sheet (A3:N85): cells with their merges, ruled sides and text, and what lies over them.
                                           A slide (B2:H5, squares of grid.png): the parts, the shapes without a number, the lines and what each end is tied to
  docslice find     FILE PAGE TEXT        where the text is: a sheet's cells and shapes; a slide's parts and the lines tied to them
  docslice crop     FILE WORK PAGE RANGE  WORK/pN/crop_RANGE.png: the picture of that range alone, with the grid's names on it
  docslice build    FILE WORK [--pages] [--KIND PARTS ...]
                                           for each page with WORK/pN/areas.json: page.md, doubts.json, areas.png, area_K.png, doubt_ID.png,
                                           and for a flow flow_K.json (what was read: lanes and the lane each is within, boxes and the lanes each is in, lines, and how each was found)
  docslice document FILE WORK             WORK/document.md (every page, in order), WORK/doubts.json (what is left to settle)
                                           and WORK/questions.html (the same doubts for a person: pick an answer or write freely, copy the answers)
                                           and WORK/flows.html (for a person: each flow's picture beside the flow drawn again from what was read)
                                           and WORK/areas.html (for a person: each page with its areas, to draw boxes over and comment on);
                                           prints "open NAME file://..." for each of the three pages with something on it
  docslice answer   FILE WORK --from replies.json   take every answer in the file (- reads them from standard input), then write the document again.
                                           What a person wrote freely ("said") is not taken as an answer: it is kept beside the doubt
                                           (doubts.json "note"), printed for the agent, and the doubt stays open until the agent acts on it
                                           What a person wrote under a flow in flows.html ({"page": 3, "flow": 2, "said": "..."}) is kept in
                                           WORK/feedback.json and printed for the agent; it changes nothing by itself
                                           What a person drew in areas.html ({"page": 3, "boxes": [{"kind": "flow", "at": [x, y, w, h], "said": "..."}], "said": "..."};
                                           kind is an area's kind, "omit" for what need not be written, or "?" when the person left it open; "ordered": true says
                                           the page is to be read in the order of its boxes; a box may say what it is to another box or area:
                                           "as": "on" (a note on it) or "refer" (written apart, referred to from it), "to": a box's letter or an area's number;
                                           at in parts of the picture's width and height) is kept in WORK/area_feedback.json with each box's range,
                                           drawn on WORK/pN/drawn.png and printed for the agent; it changes nothing by itself
  docslice answer   FILE WORK PAGE DOUBT CHOICE [--area N] [--kind K]   settle one doubt and rebuild the page
  docslice arrange  list FILE WORK        WORK/blocks.md: the document in pieces (an area, a note, what lay in no area), each with its id
  docslice arrange  apply FILE WORK       WORK/arranged.md: the pieces in the order and under the headings WORK/outline.json says,
                                           and WORK/arranged.json (every piece placed once, none changed, no heading level skipped)
  docslice doctor                         which outside programs are found, and what each is needed for
  docslice rules                          the user's standing rules: "rules PATH" and the text of DOCSLICE.md, from the folder the command
                                           runs in or the nearest one above it; "no rules" when there is none or it is empty

A doubt in doubts.json lists the choices it takes:
  accept   it is fine as it is            merge   the two areas are one          into --area N   put the things into area N
  drop     the area is not needed         kind --kind K   the area is of this kind       omit   it need not be written: leave it out of the document
A doubt that lists options is a question: its picture numbers the texts and letters the lines, and each option says what it would set.
  CHOICE is then the number of an option (1 keeps it as it is), or, when none fits, an answer written the way the options are: "name=2 A=1".
  into and kind may be written as into=3 and kind=figure. Any other words are refused.
  flow-N is what no question covers: accept leaves that as it is; all settles every question of that flow as it stands.
An answer holds for the areas.json it was given to; rewriting areas.json clears the page's answers.

--pages takes numbers and ranges: 3,5-9. Without it, every page.
--hidden include|skip (grid, build, document) says whether the sheets the workbook does not show are read. Without it, as last said, else include.
The choice is kept in WORK/hidden.json. A sheet left out keeps its number and is in no document; the commands say which were left out.

With DOCSLICE_IMAGE set to an image built from this repository's Dockerfile, every command runs inside a container of it with no network
(DOCSLICE_CONTAINER names the program, docker by default). The file's folder, WORK and the cache are mounted at their own paths.

areas.json is written by the agent, from the pictures and facts.json:
  {"cols": 12, "areas": [{"parts": [1, 2], "kind": "text", "label": "..."}, {"from": "B2", "to": "H5", "kind": "figure", "label": "..."}]}
  for a sheet, from grid.png, facts.md, look and find: {"areas": [{"range": "A3:N85", "kind": "table", "label": "..."}]}  (the sheet's own columns and rows)
An area names numbered parts (parts.png, facts.json), or grid squares (grid.png; both ends included), or both.
A named part goes to its area whole; everything else goes to the area it lies in. "omit": true on an area leaves what is in it out of the document; "omit": ["F2:G3"] on an area written as its picture paints what lies in those squares out of the picture, a group as one, where the file puts it, keeping what holds text, what text or a line runs over and what a line is tied to (doubt blank-N). kind is one of title text table form figure flow image note other. flow is a figure whose lines are tied to its shapes, on a slide or over a sheet's cells: it is also written out as a Mermaid flowchart, each lane a group
("as": "steps" on the area writes numbered steps instead). What was read is kept as flow_K.json and drawn again as flow_K.svg.

An option named after a kind says what the areas of that kind are written as, parts in the order given:
  docslice build FILE WORK --flow picture,mermaid,redraw --table picture,words
  picture  the file's picture of the area      words  its paragraphs and tables (a sheet's cells are always written; picture adds the picture)
  for a flow:  steps | mermaid  the flow in words      redraw  the flow drawn again from flow_K.json (flow_K.svg): every box and line where
  the file has it, what position settled in orange, what is not settled in red, for a person to hold against the picture
The choice is kept in WORK/forms.json and holds for every later build, answer and document; --flow "" clears it. An area's own "as" comes first.
"""
import argparse
import hashlib
import json
import os
import pathlib
import re
import shutil
import sys

from . import ask
from . import boxes as B
from . import marks
from . import grid as G
from . import sheet, sheetfacts
from .draw import DRAWERS, drawer
from . import facts as F
from .facts import facts
from .formats import reader
from .parts import parts
from .place import CHOICES, place
from . import redraw
from .place import KINDS, PARTS, parts_said
from .write import markdown, needs_picture, picture_name, redraw_name

GREEN, RED, ORANGE, PURPLE, BLUE = (5, 150, 105), (220, 38, 38), (217, 119, 6), (162, 28, 175), (37, 99, 235)


def _pad(box, by):
    return [box[0] - by, box[1] - by, box[2] + 2 * by, box[3] + 2 * by]


HIDDEN = ("include", "skip")


def hidden_said(work):
    """Whether the sheets the workbook does not show are read, as last said with --hidden. Read when nothing was said."""
    path = os.path.join(work, "hidden.json")
    if not os.path.exists(path):
        return HIDDEN[0]
    with open(path, encoding="utf-8") as f:
        return json.load(f)["hidden"]


def left_out(file, work):
    """The numbers of the hidden sheets that are not read."""
    return getattr(reader(file), "hidden", lambda path: [])(file) if hidden_said(work) == "skip" else []


def wanted(file, work):
    """The numbers of the pages that are read. A sheet keeps its number whether or not the ones before it are read."""
    out = left_out(file, work)
    return [n for n in range(1, reader(file).count(file) + 1) if n not in out]


def _say_hidden(args):
    if getattr(args, "hidden", None):
        os.makedirs(args.work, exist_ok=True)
        _write_json(os.path.join(args.work, "hidden.json"), dict(hidden=args.hidden))


def _pages(args):
    total = reader(args.file).count(args.file)
    out = left_out(args.file, args.work)
    if out:
        print("hidden sheets left out:", " ".join(f"p{n}" for n in out))
    if not getattr(args, "pages", None):
        return wanted(args.file, args.work)
    return [n for n in _named(args, total) if n not in out]


def _named(args, total):
    out = []
    for part in args.pages.split(","):
        m = re.fullmatch(r"(\d+)(?:-(\d+))?", part.strip())
        if not m:
            raise SystemExit(f"--pages: {part!r} is not a number or a range")
        out += range(int(m.group(1)), int(m.group(2) or m.group(1)) + 1)
    bad = [n for n in out if not 1 <= n <= total]
    if bad:
        raise SystemExit(f"--pages: no page {bad[0]}; the file has {total}")
    return out


def _folder(work, number):
    return os.path.join(work, f"p{number}")


def _write_json(path, data):
    with open(path, "w", encoding="utf-8") as f:
        json.dump(data, f, ensure_ascii=False, indent=1)


def _areas_mark(out):
    with open(os.path.join(out, "areas.json"), "rb") as f:
        return hashlib.sha256(f.read()).hexdigest()


def _saved(out):
    """(answers, notes) given to this page's doubts; they hold only for the areas they were given to."""
    path = os.path.join(out, "answers.json")
    if not os.path.exists(path):
        return {}, {}
    with open(path, encoding="utf-8") as f:
        saved = json.load(f)
    return (saved["answers"], saved.get("notes", {})) if saved.get("areas") == _areas_mark(out) else ({}, {})


def _answers(out):
    return _saved(out)[0]


def _save(out, answers, notes):
    _write_json(os.path.join(out, "answers.json"), dict(areas=_areas_mark(out), answers=answers, notes=notes))


def cmd_answer(args):
    if not args.replies:
        if args.page is None or not args.doubt or not args.choice:
            raise SystemExit("answer needs PAGE DOUBT CHOICE, or --from FILE")
        print(_answer(args))
        return
    if args.replies == "-":
        replies = json.load(sys.stdin)
    else:
        with open(args.replies, encoding="utf-8") as f:
            replies = json.load(f)
    taken, noted, refused, passed, on_flows, on_areas = 0, [], [], 0, [], []
    for r in replies:
        if "boxes" in r:  # what a person drew over a page in areas.html
            try:
                on_areas.append(_keep_boxes(args, int(r["page"]), r["boxes"], str(r.get("said", "")).strip(), bool(r.get("ordered"))))
            except (SystemExit, FileNotFoundError, KeyError, TypeError, ValueError) as e:
                refused.append(f"p{r.get('page')} boxes: {e}")
            continue
        if "flow" in r:  # what a person wrote under a flow in flows.html
            try:
                on_flows.append(_keep_feedback(args, int(r["page"]), int(r["flow"]), str(r.get("said", "")).strip()))
            except (SystemExit, FileNotFoundError) as e:
                refused.append(f"p{r['page']} flow {r['flow']}: {e}")
            continue
        if str(r.get("said", "")).strip():
            try:
                noted.append(_keep_said(args, int(r["page"]), r["id"], r["said"].strip()))
            except (SystemExit, FileNotFoundError) as e:
                refused.append(f"p{r['page']} {r['id']}: {e}")
            continue
        said = str(r.get("answer", "")).strip()
        if said in ("", "?", "？"):  # left open by whoever answered
            passed += 1
            continue
        one = argparse.Namespace(file=args.file, work=args.work, draw=args.draw, page=int(r["page"]), doubt=r["id"], choice=said, area=r.get("area"), kind=r.get("kind"))
        try:
            _answer(one)
            taken += 1
        except (SystemExit, FileNotFoundError) as e:
            refused.append(f"p{r['page']} {r['id']}: {e}")
    cmd_document(args)
    print(f"answers {len(replies)} | taken {taken} | written freely {len(noted)} | on flows {len(on_flows)} | on areas {len(on_areas)} | left open {passed} | refused {len(refused)}")
    for line in refused:
        print("  " + line)
    if on_flows:
        print("written under a flow, for the agent to check the flow against (kept in WORK/feedback.json; nothing was changed):")
        for page, area, said in on_flows:
            print(f"  p{page} flow {area} ({os.path.join(_folder(args.work, page), f'area_{area}.png')}, flow_{area}.json): {json.dumps(said, ensure_ascii=False)}")
    if on_areas:
        print("drawn over the areas, for the agent to check the areas against (kept in WORK/area_feedback.json; nothing was changed):")
        for k in on_areas:
            print(f"  p{k['page']} ({k['picture']}, areas built now in thin frames)" + (", to be read in the order of the boxes" if k["ordered"] else "")
                  + (f": {json.dumps(k['said'], ensure_ascii=False)}" if k["said"] else ""))
            for b in k["boxes"]:
                print(f"    {b['letter']} {b['kind']} {b['range']}" + (f" parts {','.join(map(str, b['parts']))}" if b["parts"] else "")
                      + (f" over areas {','.join(map(str, b['over']))}" if b["over"] else " over no area")
                      + (f" {b['as']} {'box' if isinstance(b['to'], str) else 'area'} {b['to']} {b['to_range']}" if b.get("as") else "")
                      + (f": {json.dumps(b['said'], ensure_ascii=False)}" if b["said"] else ""))
    if noted:
        print("written freely, for the agent to read and act on (each doubt stays open; rewrite areas.json or answer it):")
        for page, doubt, picture, said in noted:
            print(f"  p{page} {doubt} ({picture}): {json.dumps(said, ensure_ascii=False)}")


def _keep_feedback(args, page, area, said):
    """Keep what a person wrote under a flow, unread, in WORK/feedback.json: the agent checks the flow against it."""
    out = _folder(args.work, page)
    if not os.path.exists(os.path.join(out, f"flow_{area}.json")):
        raise SystemExit(f"p{page} has no flow in area {area}")
    if not said:
        raise SystemExit("nothing was written")
    path = os.path.join(args.work, "feedback.json")
    kept = []
    if os.path.exists(path):
        with open(path, encoding="utf-8") as f:
            kept = [k for k in json.load(f) if (k["page"], k["flow"]) != (page, area)]
    kept.append(dict(page=page, flow=area, said=said, picture=f"p{page}/area_{area}.png", read=f"p{page}/flow_{area}.json", drawn=f"p{page}/flow_{area}.svg"))
    _write_json(path, sorted(kept, key=lambda k: (k["page"], k["flow"])))
    return page, area, said


def _keep_boxes(args, page, drawn, said, ordered=False):
    """Keep what a person drew over a page in WORK/area_feedback.json, with the range each box would be named by, and draw it
    on WORK/pN/drawn.png: the agent checks the areas against it."""
    out = _folder(args.work, page)
    with open(os.path.join(out, "areas.json"), encoding="utf-8") as f:
        cols = json.load(f).get("cols") or 12
    with open(os.path.join(out, "doubts.json"), encoding="utf-8") as f:
        report = json.load(f)
    doubtful = {n for dd in report["doubts"] for n in dd.get("areas", [])}
    areas = [dict(a, doubtful=a["n"] in doubtful) for a in report["areas"]]
    if not drawn and not said:
        raise SystemExit("nothing was drawn or written")
    pg, canvas = reader(args.file).page(args.file, page), drawer(args.draw, args.file).picture(args.file, page)
    w, h = canvas.w / canvas.scale, canvas.h / canvas.scale  # the size areas.png was drawn at, in page units
    kept_boxes = []
    for i, b in enumerate(drawn):
        x, y, bw, bh = (float(v) for v in b["at"])
        box = [round(x * w, 1), round(y * h, 1), round(bw * w, 1), round(bh * h, 1)]
        kind = b.get("kind") if b.get("kind") in B.COLORS else B.UNSURE
        rng, named, over = B.where(pg, box, cols, areas)
        kept_boxes.append(dict(letter=B.letter(i), kind=kind, said=str(b.get("said", "")).strip(), box=box, range=rng, parts=named, over=over))
    for b, k in zip(drawn, kept_boxes):
        k.update(B.relation(pg, cols, areas, kept_boxes, k["letter"], b.get("as"), b.get("to")))
    B.drawn(canvas, areas, kept_boxes).save(os.path.join(out, "drawn.png"))
    path = os.path.join(args.work, "area_feedback.json")
    kept = []
    if os.path.exists(path):
        with open(path, encoding="utf-8") as f:
            kept = [k for k in json.load(f) if k["page"] != page]
    one = dict(page=page, said=said, ordered=ordered, boxes=kept_boxes, picture=f"p{page}/drawn.png")
    _write_json(path, sorted(kept + [one], key=lambda k: k["page"]))
    return one


def _keep_said(args, page, doubt, said):
    """Keep what a person wrote beside the doubt, unread: the agent decides what it means."""
    out = _folder(args.work, page)
    with open(os.path.join(out, "doubts.json"), encoding="utf-8") as f:
        open_doubts = {dd["id"] for dd in json.load(f)["doubts"]}
    if doubt not in open_doubts:
        raise SystemExit(f"p{page} has no open doubt {doubt!r}; open: {', '.join(sorted(open_doubts)) or 'none'}")
    answers, notes = _saved(out)
    notes[doubt] = said
    _save(out, answers, notes)
    build_page(reader(args.file), drawer(args.draw, args.file), args.file, page, out)
    return page, doubt, os.path.join(out, f"doubt_{doubt}.png"), said


def _answer(args):
    out = _folder(args.work, args.page)
    again = lambda: build_page(reader(args.file), drawer(args.draw, args.file), args.file, args.page, out)
    with open(os.path.join(out, "doubts.json"), encoding="utf-8") as f:
        open_doubts = {dd["id"]: dd for dd in json.load(f)["doubts"]}
    answers, notes = _saved(out)
    if args.doubt not in open_doubts and args.doubt in answers:  # answered before: take that answer back, then answer anew
        del answers[args.doubt]
        _save(out, answers, notes)
        open_doubts = {dd["id"]: dd for dd in again()["doubts"]}
    if args.doubt not in open_doubts:
        raise SystemExit(f"p{args.page} has no open doubt {args.doubt!r}; open: {', '.join(open_doubts) or 'none'}")
    allowed = CHOICES[args.doubt.split("-")[0]]
    options, value, said = open_doubts[args.doubt].get("options", []), None, args.choice.strip()
    choice, area, kind = said, args.area, args.kind
    if said.isdigit() and options:  # one of the options the doubt lists
        if not 1 <= int(said) <= len(options):
            raise SystemExit(f"{args.doubt} lists options 1 to {len(options)}")
        choice, value = ("accept", None) if said == "1" else ("set", options[int(said) - 1]["value"])
    elif "=" in said and options and "set" in allowed:  # written out, in the way the options are written
        choice, value = "set", said
    elif "=" in said:  # written out: into=3, kind=図
        slot, _, v = (part.strip() for part in said.partition("="))
        if slot in ("into", "area", "領域") and v.isdigit():
            choice, area = "into", int(v)
        elif slot in ("kind", "種類"):
            choice, kind = "kind", v
    fits = (choice in allowed and (choice != "set" or value) and (choice != "into" or area is not None)
            and (choice != "kind" or kind in KINDS))
    if not fits:
        takes = [c for c in allowed if c != "set"] + (["the number of an option", "an answer written like the options"] if options else [])
        raise SystemExit(f"p{args.page} {args.doubt}: {said!r} is not an answer it takes. It takes: {', '.join(takes) or 'no answer; rewrite areas.json'}")
    answers[args.doubt] = {k: v for k, v in dict(choice=choice, area=area, kind=kind, value=value).items() if v is not None}
    _save(out, answers, notes)
    report = again()
    if args.doubt in report["answers_not_applied"]:
        del answers[args.doubt]  # an answer that does not fit is not kept
        _save(out, answers, notes)
        again()
        why = report.get("refusals", {}).get(args.doubt, "is the area one of the doubt's areas?")
        raise SystemExit(f"{args.doubt}: the answer did not fit ({why})")
    if notes.pop(args.doubt, None) is not None:
        _save(out, answers, notes)
        report = again()
    return f"p{args.page} doubts {' '.join(dd['id'] for dd in report['doubts']) or 0} | settled {' '.join(report['settled']) or 0}"


def cmd_pages(args):
    r = reader(args.file)
    print(r.count(args.file))
    for n in getattr(r, "hidden", lambda path: [])(args.file):
        print(f"hidden p{n} {r.titles(args.file)[n - 1].removesuffix('（非表示）')}")


def cmd_grid(args):
    _say_hidden(args)
    r, d = reader(args.file), drawer(args.draw, args.file)
    for n in _pages(args):
        page = r.page(args.file, n)
        out = _folder(args.work, n)
        os.makedirs(out, exist_ok=True)
        if page.cells is None and args.file.lower().endswith((".xlsx", ".xlsm")):  # a sheet that is a chart and nothing else: no areas to decide
            print(f"p{n} a chart and nothing else")
            continue
        if page.cells is not None:  # a sheet: areas are named by its own columns and rows
            made = sheetfacts.pictures(d.picture(args.file, n), page.cells)
            for name, canvas in made:
                canvas.save(os.path.join(out, name))
            with open(os.path.join(out, "facts.md"), "w", encoding="utf-8") as f:
                f.write(sheetfacts.facts(page))
            print(f"p{n}", " ".join(name for name, _ in made), "facts.md", "|", page.name, "(hidden)" if page.cells.hidden else "")
            continue
        canvas = d.picture(args.file, n)
        made, _ = G.pictures(canvas, page.width, page.height, args.cols)
        for part in parts(page):  # the numbered parts, on a picture of their own so the grid stays readable
            canvas.frame(part.box, PURPLE, width=1.5)
            canvas.text(part.box[0] + 2, part.box[1] + 2, str(part.n), PURPLE, dot=2, back=(255, 255, 255))
        made.append(("parts.png", canvas))
        for name, canvas in made:
            canvas.save(os.path.join(out, name))
        _write_json(os.path.join(out, "facts.json"), dict(facts(page, args.cols), pictures_of_the_page=[name for name, _ in made]))
        print(f"p{n}", " ".join(name for name, _ in made), "facts.json")


def cmd_look(args):
    page = reader(args.file).page(args.file, args.page)
    if page.cells is None:
        print((F.find if args.command == "find" else F.look)(page, args.what, args.cols), end="")
        return
    print((sheetfacts.find(page, args.what) if args.command == "find" else sheetfacts.look(page, args.what)), end="")


def cmd_crop(args):
    """The picture of one range, as large as the page's picture has it: for a closer look than grid.png gives."""
    page, d = reader(args.file).page(args.file, args.page), drawer(args.draw, args.file)
    out = _folder(args.work, args.page)
    os.makedirs(out, exist_ok=True)
    if page.cells is not None:
        rng = sheetfacts.cell_range(args.what)
        if rng is None:
            raise SystemExit("a range is written A3 or A3:N85")
        canvas = sheetfacts.pictures(d.picture(args.file, args.page), page.cells, piece=rng)
    else:
        a, _, b = args.what.upper().replace("-", ":").partition(":")
        box = G.square_box(a, b or a, page.width / args.cols)
        if box is None:
            raise SystemExit("a range is written B2 or B2:H5, in the squares of grid.png")
        canvas = G.pictures(d.picture(args.file, args.page), page.width, page.height, args.cols)[0][0][1].crop(box)
    path = os.path.join(out, "crop_" + re.sub(r"[^A-Za-z0-9]+", "-", args.what.upper()) + ".png")
    canvas.save(path)
    print(path)


def forms_of(work):
    """{kind: ["picture", "mermaid"]}: what the areas of each kind are written as, as build last said."""
    path = os.path.join(work, "forms.json")
    if not os.path.exists(path):
        return {}
    with open(path, encoding="utf-8") as f:
        return json.load(f)


def cmd_build(args):
    _say_hidden(args)
    r, d = reader(args.file), drawer(args.draw, args.file)
    said = {k: getattr(args, "as_" + k) for k in KINDS if getattr(args, "as_" + k) is not None}
    if said:
        forms = forms_of(args.work)
        for kind, parts in said.items():
            if parts and parts_said(parts) != parts.split(","):
                raise SystemExit(f"--{kind} {parts}: the parts are {' '.join(PARTS)}, joined by commas")
            forms.pop(kind, None) if not parts else forms.update({kind: parts.split(",")})
        os.makedirs(args.work, exist_ok=True)
        _write_json(os.path.join(args.work, "forms.json"), forms)
    for n in _pages(args):
        out = _folder(args.work, n)
        if hasattr(d, "chart_picture") and r.page(args.file, n).cells is None:  # a sheet that is a chart and nothing else
            os.makedirs(out, exist_ok=True)
            found = d.chart_picture(args.file, n)
            if found:
                shutil.copy(found, os.path.join(out, "chart.png"))
            with open(os.path.join(out, "page.md"), "w", encoding="utf-8") as f:
                f.write("![グラフ](chart.png)\n" if found else "（グラフだけのシート。絵にできなかった）\n")
            _write_json(os.path.join(out, "doubts.json"), dict(doubts=[] if found else [dict(id="charts", what="グラフを絵にできなかった", areas=[], choices=["accept"])]))
            print(f"p{n} a chart and nothing else", "" if found else "(not drawn)")
            continue
        if not os.path.exists(os.path.join(out, "areas.json")):
            print(f"p{n} no areas.json")
            continue
        report = build_page(r, d, args.file, n, out)
        print(f"p{n} areas {len(report['areas'])} doubts {' '.join(dd['id'] for dd in report['doubts']) or 0}")


def _union_boxes(boxes):
    x0, y0 = min(b[0] for b in boxes), min(b[1] for b in boxes)
    return [x0, y0, max(b[0] + b[2] for b in boxes) - x0, max(b[1] + b[3] for b in boxes) - y0]


def build_page(r, d, file, number, out):
    page = r.page(file, number)
    with open(os.path.join(out, "areas.json"), encoding="utf-8") as f:
        hint = json.load(f)
    answers, notes = _saved(out)
    unknown = sorted({str(a.get("kind")) for a in hint.get("areas") or [] if a.get("kind") not in KINDS})
    if unknown:
        raise SystemExit(f"p{number} areas.json: kind {' '.join(unknown)} is not one of {' '.join(KINDS)}")
    forms = forms_of(os.path.dirname(os.path.abspath(out)))
    canvas = d.picture(file, number)
    if page.cells is not None:
        placed = sheet.place(page, hint, answers, getattr(d, "undrawn", {}).get((file, number), 0), forms)
        text, pictured = placed.markdown, lambda a: a.pictured
    else:
        placed = place(page, d.text_lines(file, number), hint, answers, forms)
        text, pictured = markdown(placed), needs_picture
    for name in os.listdir(out):
        if re.fullmatch(r"(area|doubt)_.*\.png|flow_\d+\.(json|svg)", name):
            os.remove(os.path.join(out, name))
    with open(os.path.join(out, "page.md"), "w", encoding="utf-8") as f:
        f.write(text)

    by_n = {a.n: a for a in placed.areas}
    for a in placed.areas:
        if a.box and (pictured(a) or getattr(a, "flow", None)) and not a.omitted:
            shown = canvas
            if getattr(a, "blanked", None):  # what areas.json leaves out, painted over where the file puts it, in what lies behind it
                shown = canvas.copy()
                for boxes in a.blanked:
                    behind = canvas.around(_union_boxes(boxes))
                    for b in boxes:
                        shown.fill(b, behind)
            shown.crop(_pad(a.box, 6)).save(os.path.join(out, picture_name(a)))
        if getattr(a, "flow", None) and not a.omitted:
            _write_json(os.path.join(out, f"flow_{a.n}.json"), a.flow.structure)
            names = sorted({im["name"] for nd in a.flow.structure["nodes"] for im in nd["drawn_with"]["images"]})
            read = getattr(r, "image", lambda path, name: None)
            images = {name: data for name in names for data in [read(file, name)] if data}
            folder = os.path.join(os.path.dirname(os.path.abspath(out)), "images")  # the image files the boxes carry, for a look at what each symbol is
            os.makedirs(folder, exist_ok=True) if images else None
            for name, data in images.items():
                if not os.path.exists(os.path.join(folder, name)):
                    with open(os.path.join(folder, name), "wb") as f:
                        f.write(data)
            with open(os.path.join(out, redraw_name(a)), "w", encoding="utf-8") as f:  # always: flows.html shows it, also when the page does not
                f.write(redraw.svg(a.flow.structure, _pad(a.box, 6), a.label[:60], images))

    def frame(c, a, color):
        c.frame(_pad(a.box or a.hint, 3), color, width=4, dashed=a.box is None)
        b = a.box or a.hint
        c.text(b[0] + 3, b[1] + 3, str(a.n), color, dot=2, back=(255, 255, 255))

    for dd in placed.doubts:
        involved = [by_n[n] for n in dd["areas"] if n in by_n]
        boxes = dd["boxes"] + [a.box or a.hint for a in involved]
        if not boxes:
            continue
        c = canvas.copy()
        if dd["id"] == "loose":
            involved, view = [a for a in placed.areas if a.box], [0, 0, page.width, page.height]
        else:
            x0, y0 = min(b[0] for b in boxes), min(b[1] for b in boxes)
            w, h = max(b[0] + b[2] for b in boxes) - x0, max(b[1] + b[3] for b in boxes) - y0
            wide, high = (260, 170) if dd.get("marks") else (700, 400)
            px, py = max(30, (wide - w) / 2), max(30, (high - h) / 2)  # a small spot is shown with what is around it
            view = [x0 - px, y0 - py, w + 2 * px, h + 2 * py]
        for a in involved:
            frame(c, a, GREEN if dd["id"] == "loose" else RED)
        if not dd["id"].startswith("empty") and not dd.get("marks"):
            for b in dd["boxes"]:
                c.frame(_pad(b, 3), ORANGE, width=3)
        for label, at in dd.get("marks", []):  # what the question's options call each text (a number) and line (a letter)
            if len(at) == 4:  # a text: its frame, with the number at the frame's left
                c.frame(at, RED, width=1)
                c.text(at[0] - 11, at[1] + 1, label, RED, dot=1.5, back=(255, 255, 255))
            else:  # a line: the letter on it
                c.text(at[0] - 5, at[1] - 6, label, BLUE, dot=1.5, back=(255, 255, 255))
        c.crop(view).save(os.path.join(out, f"doubt_{dd['id']}.png"))
    doubtful = {n for dd in placed.doubts for n in dd["areas"]}
    c = canvas.copy()
    for a in placed.areas:
        if a.box:
            marks.area(c, _pad(a.box, 3), a.n, a.kind, a.n in doubtful)
    c.save(os.path.join(out, "areas.png"))

    report = dict(text=placed.text, settled=placed.settled, answers_not_applied=placed.answers_not_applied, refusals=placed.refusals,
                  doubts=[dict({k: v for k, v in dd.items() if k not in ("boxes", "marks")}, picture=f"doubt_{dd['id']}.png",
                               **({"note": notes[dd["id"]]} if dd["id"] in notes else {})) for dd in placed.doubts],
                  areas=[dict(n=a.n, kind=a.kind, label=a.label, box=a.box and [round(v, 1) for v in a.box], left_out=a.left_out, omitted=a.omitted,
                              facts=a.facts if page.cells is not None else dict(items=len(a.items), shapes=a.shapes, pictures=a.pictures, links=a.links)) for a in placed.areas],
                  size=[round(canvas.w / canvas.scale, 1), round(canvas.h / canvas.scale, 1)])  # areas.png in page units
    _write_json(os.path.join(out, "doubts.json"), report)
    return report


def cmd_document(args):
    """Join the built pages. A page that is not built, or whose areas are newer than its document, is named and not passed over."""
    _say_hidden(args)
    pages, out_of_it = wanted(args.file, args.work), left_out(args.file, args.work)
    total = len(pages)
    md, left, missing, totals, flows, drawable = [], [], [], {}, [], []
    titles = getattr(reader(args.file), "titles", lambda path: None)(args.file)
    for n in pages:
        out = _folder(args.work, n)
        page_md, areas = os.path.join(out, "page.md"), os.path.join(out, "areas.json")
        md.append(f"<!-- page {n} -->")
        if titles:
            md += ["", f"# シート {n}: {titles[n - 1]}"]
        if not os.path.exists(page_md) or os.path.exists(areas) and os.path.getmtime(areas) > os.path.getmtime(page_md):
            missing.append(n)
            md += ["", "（このページはまだ作られていない）", ""]
            continue
        with open(page_md, encoding="utf-8") as f:
            text = f.read()
        md += ["", re.sub(r"(!\[[^\]]*\]\()((?:area_\d+\.png|chart\.png|flow_\d+\.svg)\))", rf"\g<1>p{n}/\g<2>", text.replace("\n## ", "\n### ") if titles else text).strip("\n"), ""]
        with open(os.path.join(out, "doubts.json"), encoding="utf-8") as f:
            report = json.load(f)
        left += [dict(dd, page=n, picture=f"p{n}/doubt_{dd['id']}.png") for dd in report["doubts"]]
        if os.path.exists(os.path.join(out, "areas.png")):
            doubtful = {k for dd in report["doubts"] for k in dd.get("areas", [])}
            drawable.append((n, f"p{n}/areas.png", [(a["n"], a["kind"], a["label"], a["n"] in doubtful, B.spot(a.get("box"), report.get("size")))
                                                    for a in report["areas"]]))
        for a in report["areas"]:
            path = os.path.join(out, f"flow_{a['n']}.json")
            if os.path.exists(path):
                with open(path, encoding="utf-8") as f:
                    st = json.load(f)
                found = [n["basis"] for n in st["nodes"] if n["name"]] + [b for ln in st["lines"] for b in (ln["from_basis"], ln["to_basis"], ln["label_basis"])]
                flows.append((n, a["n"], a["label"], f"p{n}/area_{a['n']}.png", f"p{n}/flow_{a['n']}.svg",
                              dict(nodes=sum(1 for x in st["nodes"] if x["name"]), lines=len(st["lines"]), position=found.count("position"), unsettled=found.count("unsettled"))))
        for k, v in report.get("text", {}).items():  # where the file's text went, over the whole file
            totals[k] = totals.get(k, 0) + v
    with open(os.path.join(args.work, "document.md"), "w", encoding="utf-8") as f:
        f.write("\n".join(md).rstrip("\n") + "\n")
    _write_json(os.path.join(args.work, "doubts.json"), dict(pages=total, not_built=missing, hidden_sheets_left_out=out_of_it, text=totals, doubts=left))
    with open(os.path.join(args.work, "questions.html"), "w", encoding="utf-8") as f:
        f.write(ask.html_page(left, os.path.basename(args.file)))
    if drawable:
        with open(os.path.join(args.work, "areas.html"), "w", encoding="utf-8") as f:
            f.write(B.html_page(drawable, os.path.basename(args.file)))
    if flows:
        with open(os.path.join(args.work, "flows.html"), "w", encoding="utf-8") as f:
            f.write(redraw.compare_page(flows, os.path.basename(args.file)))
    print(f"pages {total} | not built {len(missing)}" + (f" | hidden sheets left out {len(out_of_it)}" if out_of_it else "") + f" | doubts {len(left)} on {len({dd['page'] for dd in left})} pages" + (f" | flows {len(flows)} -> flows.html" if flows else "") + (" | areas -> areas.html" if drawable else ""))
    print("text " + " | ".join(f"{k.replace('_', ' ')} {v}" for k, v in totals.items()))
    for name, there in (("questions.html", left), ("flows.html", flows), ("areas.html", drawable)):
        if there:  # for a person to open: the pages with something to answer or to look over
            print(f"open {name} " + pathlib.Path(os.path.abspath(os.path.join(args.work, name))).as_uri())


def cmd_arrange(args):
    from . import arrange  # (arrange reads this module)
    (arrange.listing if args.what == "list" else arrange.apply)(args.file, args.work)


def cmd_rules(args):
    from . import rules
    print(rules.said(os.getcwd()))


def cmd_doctor(args):
    """Say which outside programs are here. Nothing is installed or changed."""
    from .draw.own import BROWSERS
    browser = os.environ.get("DOCSLICE_BROWSER") or next((b for b in BROWSERS if os.path.exists(b) or shutil.which(b)), None)
    found = lambda tool: shutil.which(tool)
    rows = [("python", sys.version.split()[0] if sys.version_info >= (3, 11) else None, "3.11 or later", "everything"),
            ("soffice (LibreOffice)", found("soffice"), "on PATH", "pictures of slides; pictures of a sheet's charts and EMF images"),
            ("pdftoppm (poppler)", found("pdftoppm"), "on PATH", "every picture"),
            ("pdftotext (poppler)", found("pdftotext"), "on PATH", "where the drawn text lies"),
            ("pdfinfo (poppler)", found("pdfinfo"), "on PATH", "pictures of slides"),
            ("a Chromium browser", browser, "Chrome or Chromium, or DOCSLICE_BROWSER set to its program", "pictures of sheets")]
    for name, got, want, use in rows:
        print(f"{'ok     ' if got else 'missing'}  {name}: {got or 'not found (' + want + ')'}  - for {use}")
    lacking = [name for name, got, _, _ in rows if not got]
    print("slides (.pptx): " + ("ready" if not any(n in lacking for n in ("python", "soffice (LibreOffice)", "pdftoppm (poppler)", "pdftotext (poppler)", "pdfinfo (poppler)")) else "not ready"))
    print("sheets (.xlsx): " + ("ready" if not any(n in lacking for n in ("python", "pdftoppm (poppler)", "pdftotext (poppler)", "a Chromium browser")) else "not ready")
          + ("" if found("soffice") else " (charts and EMF images are not drawn without soffice)"))
    if lacking:
        raise SystemExit(1)


def main(argv=None):
    ap = argparse.ArgumentParser(prog="docslice", description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--draw", choices=sorted(DRAWERS), default=None, help="who draws the page (default: $DOCSLICE_DRAW, else libreoffice for slides and own for sheets)")
    sub = ap.add_subparsers(dest="command", required=True)
    p = sub.add_parser("pages")
    p.add_argument("file")
    p.set_defaults(run=cmd_pages)
    for name, run in (("grid", cmd_grid), ("build", cmd_build), ("document", cmd_document)):
        p = sub.add_parser(name)
        p.add_argument("file")
        p.add_argument("work")
        p.add_argument("--hidden", choices=HIDDEN, help="whether the sheets the workbook does not show are read (default: as last said, else include); kept in WORK")
        if name != "document":
            p.add_argument("--pages")
        if name == "build":
            for kind, name in KINDS.items():
                p.add_argument("--" + kind, dest="as_" + kind, metavar="PARTS", help=f"what the areas of this kind ({name}) are written as: " + ",".join(PARTS))
        if name == "grid":
            p.add_argument("--cols", type=int, default=12)
        p.set_defaults(run=run)
    p = sub.add_parser("crop")
    p.add_argument("file")
    p.add_argument("work")
    p.add_argument("page", type=int)
    p.add_argument("what")
    p.add_argument("--cols", type=int, default=12)
    p.set_defaults(run=cmd_crop)
    for name in ("look", "find"):
        p = sub.add_parser(name)
        p.add_argument("file")
        p.add_argument("page", type=int)
        p.add_argument("what")
        p.add_argument("--cols", type=int, default=12, help="for a slide: the grid's columns, as given to grid")
        p.set_defaults(run=cmd_look)
    p = sub.add_parser("arrange")
    p.add_argument("what", choices=("list", "apply"))
    p.add_argument("file")
    p.add_argument("work")
    p.set_defaults(run=cmd_arrange)
    sub.add_parser("doctor").set_defaults(run=cmd_doctor)
    sub.add_parser("rules").set_defaults(run=cmd_rules)
    p = sub.add_parser("answer")
    p.add_argument("file")
    p.add_argument("work")
    p.add_argument("page", type=int, nargs="?")
    p.add_argument("doubt", nargs="?")
    p.add_argument("choice", nargs="?")
    p.add_argument("--from", dest="replies", help='a file of answers: [{"page": 3, "id": "flow-2-n331", "answer": "2"}, {"page": 3, "id": "kind-1", "said": "free words"}, ...]')
    p.add_argument("--area", type=int)
    p.add_argument("--kind")
    p.set_defaults(run=cmd_answer)
    args = ap.parse_args(argv)
    if os.environ.get("DOCSLICE_IMAGE") and args.command != "rules":  # set outside the container only: the image does not carry it
        from . import container
        raise SystemExit(container.run(sys.argv[1:] if argv is None else argv, args))
    args.run(args)


if __name__ == "__main__":
    main()
