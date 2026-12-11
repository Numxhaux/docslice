"""The document in pieces, and the pieces put in the order an agent says. No piece's text is changed.

  docslice arrange list  FILE WORK   WORK/blocks.md: every piece with its id, kind, label and first words
  docslice arrange apply FILE WORK   WORK/arranged.md from WORK/outline.json, and WORK/arranged.json (the check)

A piece is one area of a page (p3-2), a note over a sheet's cells (p6-note1), or what lay in no area (p3-loose).

outline.json, written by the agent:
  {"outline": [{"heading": "申請の流れ", "level": 1},                 a heading that is not in the file
               {"block": "p3-1", "as": "heading", "level": 2},      a piece of one line, written as a heading
               {"block": "p3-2"}],                                  a piece, as it is
   "omit": ["p3-loose"]}                                            pieces left out of the document
Checked: every piece is placed once or omitted; a piece neither placed nor omitted is written at the end and named;
a heading is at most one level deeper than the one before it; a piece made a heading is a single line of text.
"""
import json
import os
import re

from . import sheet
from .cli import _folder, _saved, forms_of, wanted
from .draw import drawer
from .formats import reader
from .materials import cut
from .place import place
from .write import blocks as slide_blocks


def pieces(file, work):
    """[{id, page, kind, label, text}] in the document's order, from the pages that have areas."""
    r, d, out = reader(file), drawer(None, file), []
    titles = getattr(r, "titles", lambda path: None)(file)
    for n in wanted(file, work):
        folder = _folder(work, n)
        if not os.path.exists(os.path.join(folder, "areas.json")):
            if os.path.exists(os.path.join(folder, "page.md")):  # a page that needs no areas: a sheet that is a chart
                with open(os.path.join(folder, "page.md"), encoding="utf-8") as f:
                    out.append(dict(id=f"p{n}-1", page=n, kind="figure", label=titles[n - 1] if titles else "", text=f.read().strip("\n")))
            continue
        with open(os.path.join(folder, "areas.json"), encoding="utf-8") as f:
            hint = json.load(f)
        page, answers = r.page(file, n), _saved(folder)[0]
        if page.cells is not None:
            placed = sheet.place(page, hint, answers, 0, forms_of(work))
            found = placed.blocks
        else:
            placed = place(page, d.text_lines(file, n), hint, answers, forms_of(work))
            found = slide_blocks(placed)
        by_n = {str(a.n): a for a in placed.areas}
        for key, text in found:
            a = by_n.get(key)
            out.append(dict(id=f"p{n}-{key}", page=n, kind=a.kind if a else "note" if key.startswith("note") else "in no area", label=a.label if a else "",
                            text=re.sub(r"(!\[[^\]]*\]\()((?:area_\d+\.png|chart\.png|flow_\d+\.svg)\))", rf"\g<1>p{n}/\g<2>", text)))
    return out, titles


def listing(file, work):
    found, titles = pieces(file, work)
    md, page = [f"# {os.path.basename(file)} のかたまり（{len(found)} 個）", ""], None
    for b in found:
        if b["page"] != page:
            page = b["page"]
            md += ["", f"## ページ {page}" + (f"（シートの名前: {titles[page - 1]}）" if titles else "")]
        lines = b["text"].split("\n")
        first = cut(re.sub(r"\s+", " ", next((ln for ln in lines if ln.strip() and not ln.startswith("![")), lines[0])), 40)
        md.append(f"- {b['id']} | {b['kind']} | {len(lines)} 行 | {b['label']} | 「{first}」")
    with open(os.path.join(work, "blocks.md"), "w", encoding="utf-8") as f:
        f.write("\n".join(md) + "\n")
    print(f"pieces {len(found)} on {len({b['page'] for b in found})} pages -> {os.path.join(work, 'blocks.md')}")


def apply(file, work):
    found, _ = pieces(file, work)
    by_id = {b["id"]: b for b in found}
    with open(os.path.join(work, "outline.json"), encoding="utf-8") as f:
        said = json.load(f)
    omit = [i for i in said.get("omit", []) if i in by_id]
    md, used, problems, level, added = [], [], [], 0, 0
    for k, e in enumerate(said.get("outline", [])):
        deep = e.get("level")
        if "heading" in e or e.get("as") == "heading":
            if not isinstance(deep, int) or not 1 <= deep <= 6:
                problems.append(f"entry {k + 1}: a heading needs a level from 1 to 6")
                deep = max(level, 1)
            elif deep > level + 1:
                problems.append(f"entry {k + 1}: level {deep} follows level {level}")
            level = deep
        if "heading" in e:
            md += [f"{'#' * deep} {str(e['heading']).strip()}", ""]
            added += 1
            continue
        b = by_id.get(e.get("block"))
        if b is None:
            problems.append(f"entry {k + 1}: no piece {e.get('block')!r}")
            continue
        if b["id"] in used or b["id"] in omit:
            problems.append(f"entry {k + 1}: {b['id']} is placed twice, or placed and omitted")
            continue
        used.append(b["id"])
        text = b["text"]
        if e.get("as") != "heading" and re.search(r"(?m)^# ", text):  # a title placed as it is
            level = 1
        if e.get("as") == "heading":
            one = [re.sub(r"^#+ ", "", ln.strip()) for ln in text.split("\n") if ln.strip()]  # a title is a heading already; its level is the one said here
            if len(one) != 1 or one[0].startswith(("|", "!", "<", ">", "[^")):
                problems.append(f"entry {k + 1}: {b['id']} is not one line of text; it is written as it is")
            else:
                text = f"{'#' * deep} {one[0]}"
        md += [f"<!-- {b['id']} -->", text, ""]
    left = [b for b in found if b["id"] not in used and b["id"] not in omit]
    if left:  # nothing goes missing by being forgotten
        md += ["<!-- 並べ方に無かったもの -->", ""]
        for b in left:
            md += [f"<!-- {b['id']} -->", b["text"], ""]
    doc = "\n".join(md).rstrip("\n") + "\n"
    # the pieces are copied, not rewritten: each placed piece's lines are in the document as they were (a heading's, behind its marks)
    bare = lambda t: re.sub(r"(?m)^#+ |[ \t]+$", "", t)  # (a line made a heading loses the two spaces that end a line)
    changed = [i for i in used + [b["id"] for b in left] if bare(by_id[i]["text"]) not in bare(doc)]
    with open(os.path.join(work, "arranged.md"), "w", encoding="utf-8") as f:
        f.write(doc)
    report = dict(pieces=len(found), placed=len(used), omitted=omit, not_in_the_outline=[b["id"] for b in left], headings_added=added,
                  headings_from_pieces=sum(1 for e in said.get("outline", []) if e.get("as") == "heading"), pieces_changed=changed, problems=problems,
                  moved=sum(1 for a, b in zip(used, [b["id"] for b in found if b["id"] in used]) if a != b))
    with open(os.path.join(work, "arranged.json"), "w", encoding="utf-8") as f:
        json.dump(report, f, ensure_ascii=False, indent=1)
    print(" | ".join(f"{k.replace('_', ' ')} {len(v) if isinstance(v, list) else v}" for k, v in report.items()))
    for p in problems[:20]:
        print("  " + p)

