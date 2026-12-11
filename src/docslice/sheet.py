"""A sheet's cells and the things over them, put into the areas an agent named, and written as Markdown.

An area is a range of cells, both ends included: {"range": "A3:N85", "kind": "table", "label": "..."}. On the picture only some
columns and rows carry a name; a name stands for the band up to the next named one, and an area's end runs to the end of its band
unless another area was said to be there.

What goes into an area: each cell with text, and each shape, picture or line over the cells, by its centre. A merged cell is one
thing: it goes to the area that holds most of it, and the area then reaches to its ends. Where areas overlap, the smallest takes it.

Written without a heading per area. Cells keep the file's rows and columns, columns with no text left out; with merged cells the
table is an HTML table, so the spans are exact. An area with one cell in every row and no cell ruled on all four sides is written as
lines, whatever its kind. A shape's text is written apart from the cells, as a quote at the end of the sheet; where a line runs
from the shape to a cell, the cell gets a footnote mark and the text is the footnote. An area called 図 or 画像, and any area a
picture lies in, is shown as a picture; the text of its shapes is then not written out. Cells and shapes in no area are written at the end.
"""
import bisect
import html
import re
from dataclasses import dataclass, field

from .place import PICTURE_KINDS, flow_of, parts_said
from .sheetfacts import COL_GAP, ROW_GAP, band_end, cell_range, named, range_name

LINE_KINDS = ("title", "text", "note")


@dataclass
class Area:
    n: int
    kind: str
    label: str
    said: tuple  # the range as the agent wrote it
    rng: tuple  # the range it stands for
    box: list | None = None
    cells: dict = field(default_factory=dict)
    parts: list = field(default_factory=list)  # shapes and lines over the cells
    omitted: bool = False
    pictured: bool = False
    written_as: str | None = None  # "lines" | "table"
    shown_too: bool = False  # its picture is written because the kind was said to have one, not because it holds one
    ruled: int = 0  # cells ruled on all four sides
    flow: object = None  # for a flow: what was read from the shapes and lines over the cells, and from the cells that head its lanes
    said_as: object = None  # what the agent said to write it as ("as")
    left_out = False

    @property
    def hint(self):
        return self.box

    @property
    def facts(self):
        count = lambda test: sum(1 for p in self.parts if test(p))
        return dict(range=range_name(*self.rng), cells=len(self.cells), written_as=self.written_as, ruled_cells=self.ruled,
                    shapes=count(lambda p: getattr(p, "kind", "") == "shape"), pictures=count(lambda p: getattr(p, "kind", "") == "picture"),
                    lines=count(lambda p: not hasattr(p, "kind")))


@dataclass
class Placement:
    areas: list
    doubts: list
    markdown: str
    settled: list
    answers_not_applied: list
    text: dict  # where the sheet's cells and shape texts went
    refusals: dict = field(default_factory=dict)
    blocks: list = field(default_factory=list)  # [(key, Markdown)]: each area under its number, each note, then "loose"


def _table(s, cells):
    """Rows and columns as in the file. With merged cells it is an HTML table, so that the spans are exact."""
    clean = lambda t: re.sub(r"\s*\n\s*", "<br>", str(t).strip()).replace("|", "\\|")  # a table cell cannot hold a line break
    rs, cs = sorted({r for r, _ in cells}), sorted({c for _, c in cells})
    covered = lambda r, c: (r, c) not in cells and s.anchor.get((r, c)) in cells
    if not any(covered(r, c) for r in rs for c in cs):
        lines = ["| " + " | ".join(clean(cells.get((r, c), "")) for c in cs) + " |" for r in rs]
        return [lines[0], "|" + "---|" * len(cs)] + lines[1:]  # Markdown wants a heading row: the table's first row stands there
    esc = lambda v: re.sub(r"\s*\n\s*", "<br>", re.sub(r"&lt;(/?su[pb])&gt;", r"<\1>", html.escape(str(v).strip(), quote=False)))
    out = ["<table>"]
    for r in rs:
        row = "<tr>"
        for c in cs:
            if covered(r, c):
                continue
            e = s.extent(r, c) if (r, c) in cells else (r, c, r, c)
            down, across = sum(e[0] <= x <= e[2] for x in rs), sum(e[1] <= x <= e[3] for x in cs)
            row += "<td" + (f' rowspan="{down}"' if down > 1 else "") + (f' colspan="{across}"' if across > 1 else "") + ">" + esc(cells.get((r, c), ""))
        out.append(row)
    return out + ["</table>"]


def place(page, hint, answers=None, charts_not_drawn=0, forms=None):
    s, answers = page.cells, dict(answers or {})
    text = dict(s.text)
    cols, rows = named(s.xs, COL_GAP), named(s.ys, ROW_GAP)
    nc, nr = len(s.xs) - 1, len(s.ys) - 1
    doubts, areas, applied, refusals = [], [], set(), {}
    for k, a in enumerate(hint.get("areas") or []):
        said = cell_range(a.get("range", ""))
        if said is None:
            doubts.append(dict(id=f"range-{k + 1}", what="範囲の書き方が違う（A3:N85 の形で書く）", areas=[], boxes=[], given=str(a.get("range"))))
            continue
        r1, c1, r2, c2 = said
        if r1 >= nr or c1 >= nc:  # it would hold nothing: the sheet has no such rows or columns
            doubts.append(dict(id=f"range-{k + 1}", what="範囲がシートの外にある（このシートにその行や列はない）", areas=[], boxes=[], given=str(a.get("range")),
                               sheet=range_name(0, 0, nr - 1, nc - 1)))
            continue
        c2, r2 = min(band_end(cols, c2, nc), nc - 1), min(band_end(rows, r2, nr), nr - 1)
        areas.append(Area(n=k + 1, kind=a.get("kind", ""), label=a.get("label", ""), said=said, rng=(min(r1, r2), min(c1, c2), r2, c2), omitted=bool(a.get("omit")),
                          said_as=a.get("as")))
    by_n = {a.n: a for a in areas}
    for key, v in answers.items():
        a = by_n.get(int(key[5:])) if re.fullmatch(r"kind-\d+", key) else None
        if a and v.get("choice") == "kind" and v.get("kind"):
            a.kind = v["kind"]
            applied.add(key)
        elif a and v.get("choice") == "omit":
            a.omitted = True
            applied.add(key)
    meet = lambda p, q: p[0] <= q[2] and q[0] <= p[2] and p[1] <= q[3] and q[1] <= p[3]
    for a in areas:  # an end is widened to the end of its band only where no other area was said to be
        r1, c1, r2, c2 = a.rng
        others = [b.said for b in areas if b is not a]
        if c2 > a.said[3] and any(meet((r1, a.said[3] + 1, a.said[2], c2), o) for o in others):
            c2 = a.said[3]
        if r2 > a.said[2] and any(meet((a.said[2] + 1, c1, r2, c2), o) for o in others):
            r2 = a.said[2]
        a.rng, a.box = (r1, c1, r2, c2), s.box(r1, c1, r2, c2)

    size = lambda a: (a.rng[2] - a.rng[0] + 1) * (a.rng[3] - a.rng[1] + 1)
    shared = lambda a, r1, c1, r2, c2: max(0, min(a.rng[2], r2) - max(a.rng[0], r1) + 1) * max(0, min(a.rng[3], c2) - max(a.rng[1], c1) + 1)
    centre = lambda p: (p.box[0] + p.box[2] / 2, p.box[1] + p.box[3] / 2)
    within = lambda pt, b, pad=0: b[0] - pad <= pt[0] <= b[0] + b[2] + pad and b[1] - pad <= pt[1] <= b[1] + b[3] + pad
    loose_cells, loose_parts, grown = {}, [], {}
    hidden = [k for k in text if s.extent(*k)[:2] != k]  # a merged cell shows its top left cell's text only
    for k in hidden:
        del text[k]
    for (r, c) in sorted(text):
        e = s.extent(r, c)  # a merged cell is one thing: it goes where most of it lies
        inn = [a for a in areas if shared(a, *e)]
        if not inn:
            loose_cells[(r, c)] = text[(r, c)]
            continue
        a = max(inn, key=lambda a: (shared(a, *e), -size(a)))
        a.cells[e[:2]] = text[(r, c)]
        if shared(a, *e) < (e[2] - e[0] + 1) * (e[3] - e[1] + 1):
            g = grown.get(a.n, a.rng)
            grown[a.n] = (min(g[0], e[0]), min(g[1], e[1]), max(g[2], e[2]), max(g[3], e[3]))
    for a in areas:  # an area reaches to the ends of the merged cells it got
        if a.n in grown:
            a.rng, a.box = grown[a.n], s.box(*grown[a.n])
    for p in page.shapes + page.lines:
        inn = [a for a in areas if within(centre(p), a.box)]
        (min(inn, key=size).parts if inn else loose_parts).append(p)
    loose_omitted = False
    v = answers.get("loose", {})
    if (loose_cells or loose_parts) and v.get("choice") == "into" and v.get("area") in by_n:
        a = by_n[v["area"]]
        a.cells.update({s.extent(*k)[:2]: t for k, t in loose_cells.items()})
        a.parts += loose_parts
        ends = [s.extent(*k) for k in loose_cells] + [a.rng]
        a.rng = (min(e[0] for e in ends), min(e[1] for e in ends), max(e[2] for e in ends), max(e[3] for e in ends))
        a.box = s.box(*a.rng)
        loose_cells, loose_parts = {}, []
        applied.add("loose")
    elif (loose_cells or loose_parts) and v.get("choice") == "omit":
        loose_omitted = True
        applied.add("loose")

    plain = lambda t: re.sub(r"[ \t]*\n\s*", "  \n", str(t).strip())  # outside a table, a line break stays a line break
    quote = lambda t: "\n".join("> " + ln for ln in plain(t).split("\n"))
    said = lambda p: getattr(p, "kind", "") == "shape" and p.text.strip()  # a shape with text: a note over the cells
    for a in areas:
        a.pictured = a.kind in PICTURE_KINDS or a.kind != "title" and any(getattr(p, "kind", "") == "picture" for p in a.parts)  # a title is its text
        if "picture" in ((forms or {}).get(a.kind) or []) and not a.pictured:  # said for the kind: the picture is added beside the cells
            a.pictured = a.shown_too = True
    # A shape with text floats over the cells, and is written apart from them. One that lies in an area shown as a picture stays in the picture.
    tail = []
    for a in areas:
        if a.pictured and not a.shown_too or a.omitted:
            continue
        for p in [p for p in a.parts if said(p)]:
            hosts = [b for b in areas if b.cells and within(centre(p), b.box)]
            host = min(hosts, key=size) if hosts else None
            if host and host.pictured and not host.shown_too and host is not a:  # it shows in that area's picture
                a.parts.remove(p)
                host.parts.append(p)
            else:
                tail.append(p)
    for p in [p for p in loose_parts if said(p)]:  # a note needs no area of its own
        tail.append(p)
        loose_parts.remove(p)
    by_place = lambda ps: sorted(ps, key=lambda p: (p.box[1], p.box[0]))

    # A line from a note to a cell says what the note is about. The cell is the one under the line's free end;
    # where that cell is empty, the cell to its left whose text runs over it.
    def cell_at(pt):
        c, r = bisect.bisect_right(s.xs, pt[0]) - 1, bisect.bisect_right(s.ys, pt[1]) - 1
        if not (0 <= r < nr and 0 <= c < nc):
            return None
        k = s.extent(r, c)[:2]
        while k not in text and k[1] > 0 and (k[0], k[1] - 1) not in s.anchor:
            k = (k[0], k[1] - 1)
        return k if k in text else None

    points = {}
    for ln in page.lines:
        who = [next((q for q in tail if q.id == ln.connects[k] or within(ln.ends[k], q.box, 6)), None) for k in (0, 1)]
        if (who[0] is None) == (who[1] is None):
            continue  # not a line from one note to something else
        k = 0 if who[0] is None else 1
        target = cell_at(ln.ends[k])
        if target is None:
            doubts.append(dict(id=f"pointer-{ln.id}", what="注記の線の先に文字のあるセルがない", areas=[], boxes=[ln.box, who[1 - k].box], note=re.sub(r"\s+", " ", who[1 - k].text).strip()[:30]))
        elif target not in points.setdefault(who[1 - k].id, []):
            points[who[1 - k].id].append(target)
    number = {p.id: f"{page.number}-{n + 1}" for n, p in enumerate(q for q in by_place(tail) if q.id in points)}
    for pid, targets in points.items():
        for k in targets:
            text[k] = text[k] + f"[^{number[pid]}]"
    for a in areas:
        a.cells = {k: text[k] for k in a.cells}
    loose_cells = {k: text[k] for k in loose_cells}
    note = lambda p: (f"[^{number[p.id]}]: " + plain(p.text).replace("\n", "\n    ")) if p.id in number else quote(p.text)

    parts, charts = [], [p for p in page.shapes if p.geometry == "chart"]  # parts: [(key, lines)], the document in the pieces it may be arranged by
    if charts and charts_not_drawn:
        doubts.append(dict(id="charts", what="グラフを絵にできなかった", areas=[], boxes=[p.box for p in charts], count=charts_not_drawn))
    for a in areas:
        if a.omitted or not a.cells and not a.parts:  # a blank part of a form is not a doubt; text left out of every area is reported as loose
            continue
        md = []
        parts.append((str(a.n), md))
        a.ruled = sum(s.boxed(r, c) for r, c in a.cells)
        one_a_row = len({r for r, _ in a.cells}) == len(a.cells)
        if a.kind in PICTURE_KINDS and not a.parts:
            doubts.append(dict(id=f"kind-{a.n}", what="種類と中身が合わない", areas=[a.n], boxes=[], kind=a.kind, shows="セルの上に描かれた図形も画像もありません"))
        elif a.kind == "flow":
            as_said = (parts_said(a.said_as) or []) + (parts_said((forms or {}).get("flow")) or [])  # the area's own word comes first
            a.flow, asked, used, refused = flow_of(page, a.n, a.box, next((p for p in as_said if p in ("steps", "mermaid")), None), answers,
                                                   frozenset(p.id for b in areas if b is not a for p in b.parts))
            applied |= used
            refusals.update(refused)
            doubts += asked
            if a.flow is None:
                doubts.append(dict(id=f"kind-{a.n}", what="種類と中身が合わない", areas=[a.n], boxes=[], kind=a.kind, shows="図形に結ばれた線がありません"))
        if a.kind == "table" and a.cells and not a.ruled and not one_a_row:
            doubts.append(dict(id=f"kind-{a.n}", what="種類と中身が合わない", areas=[a.n], boxes=[], kind=a.kind, shows=f"四方を罫線で囲まれたセルがありません（{len(a.cells)} 個中 0）"))
        if a.cells:
            # one cell in every row and none of them ruled: there are no columns to keep, so the rows are written as lines whatever the kind
            a.written_as = "lines" if a.kind in LINE_KINDS or (not a.ruled and one_a_row) else "table"
            if a.written_as == "lines":
                for k, r in enumerate(sorted({r for r, _ in a.cells})):
                    vs = [v for (rr, _), v in sorted(a.cells.items()) if rr == r]
                    if a.kind == "title" and k == 0:  # a title's first row is a heading
                        md += ["# " + " | ".join(plain(v).replace("  \n", " ") for v in vs), ""]
                        continue
                    md.append(("  \n".join(plain(v) for v in vs) if any("\n" in v.strip() for v in vs) else " | ".join(plain(v) for v in vs)) + "  ")
            else:
                md += _table(s, a.cells)
            md.append("")
        if a.pictured:
            md.append(f"![{a.label or '領域 ' + str(a.n)}](area_{a.n}.png)\n")
        if a.flow:
            md += a.flow.lines + [""]
            if "redraw" in as_said:
                md.append(f"![{a.label or '領域 ' + str(a.n)}（読み取った構造から描いた図）](flow_{a.n}.svg)\n")
    parts += [(f"note{k + 1}", [note(p)]) for k, p in enumerate(by_place(tail))]
    md = []
    if (loose_cells or loose_parts) and not loose_omitted:
        parts.append(("loose", md))
        doubts.append(dict(id="loose", what="橙の枠のものは、緑の枠のどの領域にも入っていません。どうしますか", areas=[], boxes=[s.box(*s.extent(*k)) for k in loose_cells] + [p.box for p in loose_parts],
                           cells=[range_name(*k, *k) for k in loose_cells][:40], count=len(loose_cells) + len(loose_parts)))
        if loose_cells:  # no heading: the doubt says they are there, and shapes without text have nothing to write
            md += ["<!-- どの領域にも入らなかったもの -->"] + _table(s, loose_cells) + [""]
    blocks = [(k, "\n".join(md).strip("\n")) for k, md in parts if "\n".join(md).strip()]
    doc = "\n\n".join(md for _, md in blocks).rstrip() + "\n"

    # nothing of the file may go missing: every cell and shape text is in the document, in a picture, or counted as left out
    bare = lambda t: re.sub(r"\s|<br>|\\|\[\^[\d-]+\]:?", "", str(t))
    flat = bare(html.unescape(re.sub(r"(?m)^> ", "", doc)))
    omitted = [v for a in areas if a.omitted for v in a.cells.values()] + (list(loose_cells.values()) if loose_omitted else [])
    written = [v for a in areas if not a.omitted for v in a.cells.values()]
    kept = written + ([] if loose_omitted else list(loose_cells.values()))
    in_pictures = [p for a in areas if a.pictured and not a.shown_too and not a.omitted for p in a.parts if said(p)]
    notes = [p for p in page.shapes if said(p)]
    gone = [p for p in notes if p not in in_pictures and bare(p.text) not in flat and not any(p in a.parts for a in areas if a.omitted)]
    lost = [(v, s.box(*s.extent(*k))) for a in areas if not a.omitted for k, v in a.cells.items() if bare(v) not in flat]
    lost += [] if loose_omitted else [(v, s.box(*s.extent(*k))) for k, v in loose_cells.items() if bare(v) not in flat]
    lost += [(p.text, p.box) for p in gone]
    if lost:
        doubts.append(dict(id="missing", what="書いたはずの文字が、文書に見つからない", areas=[], boxes=[b for _, b in lost], count=len(lost), sample=[t[:30] for t, _ in lost[:5]]))
    settled = [dd["id"] for dd in doubts if answers.get(dd["id"], {}).get("choice") == "accept"]
    doubts = [dd for dd in doubts if dd["id"] not in settled]
    settled += sorted(k for k in applied if k.startswith("flow-") and k not in settled)
    from .place import CHOICES
    for dd in doubts:
        dd["choices"] = list(CHOICES[dd["id"].split("-")[0]])
    stale = [k for k in answers if k not in applied and k not in settled]
    tally = dict(cells=len(text) + len(hidden), written=len(written), hidden_under_a_merged_cell=len(hidden), in_no_area=0 if loose_omitted else len(loose_cells), omitted=len(omitted),
                 cells_not_found_in_the_document=sum(1 for v in kept if bare(v) not in flat),
                 shape_texts=len(notes), shape_texts_only_in_a_picture=len(in_pictures), shape_texts_not_found_in_the_document=len(gone),
                 shapes_in_no_area=len(loose_parts))
    return Placement(areas=areas, doubts=doubts, markdown=doc, blocks=blocks, settled=settled, answers_not_applied=stale, text=tally, refusals=refusals)
