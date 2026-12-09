"""The numbered parts of a page an agent can name when it draws areas: what the file records as one thing.

A part is a table, a picture that stands alone, or a shape that holds text. Shapes without text, pictures inside a group
and lines get no number; an area takes those in by where they lie.
"""
from dataclasses import dataclass


@dataclass
class Part:
    n: int
    type: str  # "表" | "画像" | "文字" (a frame that only holds text) | "図形" (a drawn shape with text)
    box: list
    ids: frozenset  # ids of the shapes and tables it stands for
    paragraphs: int = 0
    starts: str = ""


def parts(page):
    found = []
    for s in page.shapes:
        if s.kind == "picture":
            if not s.group:  # a picture inside a group is part of a drawing
                found.append(("画像", s.box, {s.id}))
        elif s.text:
            found.append(("文字" if s.frame_only else "図形", s.box, {s.id}))
    for t in page.tables:
        found.append(("表", t.box, {t.id}))
    out = []
    for kind, box, ids in sorted(found, key=lambda f: (f[1][1], f[1][0])):
        paras = [p for p in page.paragraphs if p.owner in ids]
        starts = paras[0].text.split("\n")[0][:30] if paras else ""
        if kind == "表":
            t = next(t for t in page.tables if t.id in ids)
            starts = " / ".join(c[:12] for c in t.rows[0][:6]) if t.rows else ""
        out.append(Part(n=len(out) + 1, type=kind, box=box, ids=frozenset(ids), paragraphs=len(paras), starts=starts))
    return out
