"""A placement as Markdown. Text and tables are the file's; a figure is a picture and nothing else."""
import re

from .place import as_text, parts_of


def needs_picture(area):
    return "picture" in parts_of(area)


def needs_redraw(area):
    return "redraw" in parts_of(area) and bool(area.flow)


def redraw_name(area):
    return f"flow_{area.n}.svg"


def picture_name(area):
    return f"area_{area.n}.png"


def _table(rows):
    cell = lambda c: str(c).replace("\n", " ").replace("|", "／")
    width = max(len(r) for r in rows)
    pad = lambda r: list(r) + [""] * (width - len(r))
    out = ["| " + " | ".join(cell(c) for c in pad(rows[0])) + " |", "|" + " --- |" * width]
    return out + ["| " + " | ".join(cell(c) for c in pad(r)) + " |" for r in rows[1:]]


def _items(items):
    out, listing = [], False
    for it in items:
        if it.kind == "table":
            if it.rows:
                out += [""] + _table(it.rows) + [""]
            listing = False
            continue
        text = it.text.replace("\n", "  \n")
        if it.kind == "paragraph" and (it.marker or it.level):
            lead = it.marker + " " if re.fullmatch(r"\(?\d+[.)]", it.marker) else "- "
            if not listing:
                out.append("")
            out.append("  " * it.level + lead + text.replace("\n", "\n" + "  " * it.level + "  "))
            listing = True
        else:
            out += ["", text]
            listing = False
    return out


def _heading(items):
    """A title's first paragraph as a heading; what follows it as it is."""
    k = next((k for k, it in enumerate(items) if it.kind != "table" and it.text.strip()), None)
    if k is None:
        return _items(items)
    return _items(items[:k]) + ["", "# " + re.sub(r"\s*\n\s*", " ", items[k].text.strip()), ""] + _items(items[k + 1:])


def not_found(placement, text):
    """[(text, box)] of what should be in the Markdown and is not: each paragraph and table cell of the areas written as text, and of no area."""
    bare = lambda t: re.sub(r"[\s|／]", "", str(t))
    flat = bare(text)
    kept = [it for a in placement.areas if not (a.left_out or a.omitted or a.box is None or not as_text(a)) for it in a.items]
    kept += [] if placement.loose_omitted else list(placement.loose)
    out = []
    for it in kept:
        for t in ([c for row in it.rows or [] for c in row] if it.kind == "table" else [it.text]):
            if bare(t) and bare(t) not in flat:
                out.append((str(t), it.box))
    return out


def blocks(placement):
    """[(key, Markdown)]: each area's text under its number, then what lies in no area under "loose"."""
    tidy = lambda md: re.sub(r"\n{3,}", "\n\n", "\n".join(md)).strip("\n")
    out = []
    for a in placement.areas:
        if a.left_out or a.omitted:
            continue
        md = []
        if a.box is None:
            md += ["（何も入らなかった）"]
        else:
            for part in parts_of(a):
                if part == "picture":
                    md += ["", f"![{a.label}]({picture_name(a)})"]
                elif part == "redraw" and a.flow:
                    md += ["", f"![{a.label}（読み取った構造から描いた図）]({redraw_name(a)})"]
                elif part in ("flow", "steps", "mermaid") and a.flow:
                    md += [""] + a.flow.lines
                elif part == "words":
                    md += _heading(a.items) if a.kind == "title" else _items(a.items)
        out.append((str(a.n), tidy(md)))
    if (placement.loose or placement.loose_parts) and not placement.loose_omitted:
        md = _items(placement.loose)  # no heading: the doubt says they are there, and shapes without text have nothing to write
        if md:
            out.append(("loose", tidy(["<!-- どの領域にも入らなかったもの -->"] + md)))
    return [(k, md) for k, md in out if md]


def markdown(placement):
    return "\n\n".join(md for _, md in blocks(placement)) + "\n"
