"""What the file records about a page, for the agent that draws the areas: the numbered parts, each with the grid squares it touches.

These are facts, not areas. A text frame's box is where the file puts the frame; drawn text may run past it.
"""
import re

from .grid import col_name, square_box
from .materials import cut, unmarked
from .parts import parts


def squares(box, cell, cols, rows):
    """The squares a box touches, as "B2-H5"."""
    clamp = lambda v, top: max(0, min(top - 1, int(v // cell)))
    x0, x1 = clamp(box[0], cols), clamp(box[0] + max(box[2] - 0.01, 0), cols)
    y0, y1 = clamp(box[1], rows), clamp(box[1] + max(box[3] - 0.01, 0), rows)
    return f"{col_name(x0)}{y0 + 1}-{col_name(x1)}{y1 + 1}"


def facts(page, cols):
    cell = page.width / cols
    rows = int(-(-page.height // cell))
    numbered = parts(page)
    held = {i for p in numbered for i in p.ids}
    tables = {t.id: t for t in page.tables}

    def one(p):
        d = dict(n=p.n, type=p.type, squares=squares(p.box, cell, cols, rows), starts=p.starts)
        if p.paragraphs:
            d["paragraphs"] = p.paragraphs
        if p.type == "表":
            t = tables[next(iter(p.ids))]
            d.update(rows=len(t.rows), columns=max((len(r) for r in t.rows), default=0))
        return d

    return dict(
        cols=cols, rows=rows, parts=[one(p) for p in numbered],
        shapes_without_a_number=sum(1 for s in page.shapes if s.id not in held),
        lines=dict(count=len(page.lines), tied_at_both_ends=sum(1 for ln in page.lines if all(ln.connects))),
        page_number_frames=[squares(b, cell, cols, rows) for b in page.page_number_boxes],
    )


def _listing(page, cols, keep):
    """Lines of text for the page's things that `keep(box, text)` lets through: numbered parts, shapes without a number, lines."""
    cell = page.width / cols
    rows = int(-(-page.height // cell))
    sq = lambda box: squares(box, cell, cols, rows)
    flat = lambda t, n=40: cut(re.sub(r"\s+", " ", t).strip(), n)
    numbered = parts(page)
    number = {i: p.n for p in numbered for i in p.ids}
    shapes = {s.id: s for s in page.shapes}
    tables = {t.id: t for t in page.tables}

    def name(ident):  # how a line's end is told: the thing the file ties it to
        s = shapes.get(ident)
        if s is None:
            return "（ページにない図形）"
        if s.text:
            said = f"「{flat(s.text, 20)}」"
        else:  # a drawing of several shapes: the text is often on another shape of its group
            said = f"文字のない図形（{s.geometry or s.kind}）"
            near = [flat(o.text, 20) for o in page.shapes if s.group and o.group == s.group and o.text]
            said += f"、同じグループ {s.group} の文字「{'」「'.join(near[:3])}」" if near else ""
        return (f"部品 {number[ident]} " if ident in number else "") + said + f" {sq(s.box)}"

    out = []
    for p in numbered:
        ident = next(iter(p.ids))
        text = "\n".join(q.text for q in page.paragraphs if q.owner in p.ids)
        if not keep(p.box, text or p.starts):
            continue
        extra = f" {len(tables[ident].rows)} 行" if p.type == "表" else ""
        group = shapes[ident].group if ident in shapes else None
        out.append(f"- 部品 {p.n} {p.type}{extra} {sq(p.box)}" + (f" グループ {group}" if group else "") + (f" 「{flat(text or p.starts)}」" if (text or p.starts) else ""))
    for s in page.shapes:
        if s.id not in number and keep(s.box, s.text):
            out.append(f"- 番号のない{'画像' if s.kind == 'picture' else '図形'}（{s.geometry or s.kind}） {sq(s.box)}" + (f" グループ {s.group}" if s.group else ""))
    for ln in page.lines:
        if not keep(ln.box, ""):
            continue
        end = lambda k: name(ln.connects[k]) if ln.connects[k] else f"結ばれていない端 {sq([*ln.ends[k], 0, 0])}"
        sign = ("点線" if ln.dashed else "線") + ("、矢印なし" if not any(ln.arrow) else "、矢印は" + "と".join(w for w, on in zip(("始点", "終点"), ln.arrow) if on))
        out.append(f"- {sign}: {end(0)} から {end(1)} へ" + (f" グループ {ln.group}" if ln.group else ""))
    return out


def look(page, where, cols):
    """What the file holds in a range of grid squares: the parts, the shapes without a number, and the lines with what each end is tied to."""
    a, _, b = str(where).upper().replace("-", ":").partition(":")
    box = square_box(a, b or a, page.width / cols)
    if box is None:
        raise SystemExit("a range is written B2 or B2:H5, in the squares of grid.png")
    meets = lambda o: o[0] < box[0] + box[2] and box[0] < o[0] + max(o[2], 1) and o[1] < box[1] + box[3] and box[1] < o[1] + max(o[3], 1)
    out = _listing(page, cols, lambda o, text: meets(o))
    return "\n".join([f"# {where} にあるもの（マスは {cols} 列）"] + (out or ["- 何もない"])) + "\n"


def find(page, word, cols):
    """Where a text is: the parts that hold it, and the lines tied to them."""
    bare = lambda t: re.sub(r"\s+", "", unmarked(t))
    out = _listing(page, cols, lambda o, text: bool(text) and bare(word) in bare(text))
    holders = {s.id for s in page.shapes if s.text and bare(word) in bare(s.text)}
    groups = {s.group for s in page.shapes if s.id in holders and s.group}
    holders |= {s.id for s in page.shapes if s.group in groups}  # a line may be tied to another shape of the text's group
    tied = [ln.box for ln in page.lines if set(ln.connects) & holders]
    out += [l for l in _listing(page, cols, lambda o, text: not text and o in tied) if l.startswith(("- 線", "- 点線"))]
    return "\n".join(out or ["- 見つからない"]) + "\n"
