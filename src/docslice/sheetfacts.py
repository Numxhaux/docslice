"""What an agent decides a sheet's areas from: the sheet under its column letters and row numbers, the file's facts in
words, and two ways to check a fact (look at a range, find a text). Facts only: whether a block of cells is a table is not decided here."""
import bisect
import re

from .formats.xlsx import LINKED, col_index, col_name
from .materials import cut, unmarked

LEFT, TOP = 44, 22  # room for the row numbers and the column letters
COL_GAP, ROW_GAP = 30, 15  # a name is written only this far from the one before it
BAND = 1500  # a taller sheet is also shown in pieces of about this height
BLUE, PALE, ROOM = (37, 99, 235), (176, 200, 250), (239, 244, 255)
THINGS = {"chart": "グラフ", "picture": "画像", "shape": "図形", "line": "線"}


def named(edges, gap):
    """Indexes that carry a name: the first, then each one at least `gap` after the last named one. Zero-size ones never."""
    out, last = [], None
    for i in range(len(edges) - 1):
        if edges[i + 1] - edges[i] <= 0:
            continue
        if last is None or edges[i] - last >= gap:
            out.append(i)
            last = edges[i]
    return out


def band_end(names, i, count):
    """Last index of the band that the named index i (or the band holding i) stands for."""
    later = [n for n in names if n > i]
    return (later[0] - 1) if later else count - 1


def cell_range(text):
    """(r1, c1, r2, c2) of "A3" or "A3:N85", or None."""
    m = re.fullmatch(r"([A-Z]+)(\d+)(?::([A-Z]+)(\d+))?", str(text).replace("$", "").strip().upper())
    if not m:
        return None
    r1, c1 = int(m.group(2)) - 1, col_index(m.group(1))
    r2, c2 = (int(m.group(4)) - 1, col_index(m.group(3))) if m.group(3) else (r1, c1)
    return min(r1, r2), min(c1, c2), max(r1, r2), max(c1, c2)


def range_name(r1, c1, r2, c2):
    return f"{col_name(c1)}{r1 + 1}" + ("" if (r1, c1) == (r2, c2) else f":{col_name(c2)}{r2 + 1}")


def pictures(canvas, cells, piece=None):
    """[(file name, Canvas)]: the sheet with its column letters above and row numbers at the left; a tall sheet also in pieces."""
    w, h = cells.xs[-1], cells.ys[-1]
    cols, rows = named(cells.xs, COL_GAP), named(cells.ys, ROW_GAP)
    g = canvas.copy()
    for i in cols:
        g.fill((cells.xs[i], 0, 1, h), PALE)
    for i in rows:
        g.fill((0, cells.ys[i], w, 1), PALE)
    dot = max(1.5, 2 / g.scale)

    def framed(y0, y1, x0=0, x1=w):
        c = g.crop((x0, y0, x1 - x0, y1 - y0)).margin(LEFT, TOP, ROOM)
        for i in cols:
            if x0 <= cells.xs[i] < x1 - 8:
                c.text(LEFT + cells.xs[i] - x0 + 2, 5, col_name(i), BLUE, dot=dot)
        for i in rows:
            if y0 <= cells.ys[i] < y1 - 8:
                c.text(2, TOP + cells.ys[i] - y0 + 2, str(i + 1), BLUE, dot=dot)
        return c

    if piece:  # one range of cells, with the names of the columns and rows around it
        r1, c1, r2, c2 = piece
        x0, x1 = cells.xs[max(c for c in cols if c <= min(c1, cols[-1]))], cells.xs[min(c2 + 1, len(cells.xs) - 1)]
        y0, y1 = cells.ys[max(r for r in rows if r <= min(r1, rows[-1]))], cells.ys[min(r2 + 1, len(cells.ys) - 1)]
        return framed(max(0, y0 - 20), min(h, y1 + 20), max(0, x0 - 20), min(w, x1 + 20))
    out, cuts = [("grid.png", framed(0, h))], [0]
    for i in rows:  # pieces are cut at named rows
        if cells.ys[i] - cuts[-1] >= BAND and h - cells.ys[i] > BAND / 3:
            cuts.append(cells.ys[i])
    cuts.append(h)
    if len(cuts) > 2:
        out += [(f"grid_{k + 1}.png", framed(cuts[k], cuts[k + 1])) for k in range(len(cuts) - 1)]
    return out


def _over(page):
    """[(what, (r1, c1, r2, c2), text)] for the things lying over the cells."""
    cells = page.cells
    at = lambda v, edges: max(0, min(len(edges) - 2, bisect.bisect_right(edges, v) - 1))
    span = lambda b: (at(b[1] + 1, cells.ys), at(b[0] + 1, cells.xs), at(b[1] + b[3] - 1, cells.ys), at(b[0] + b[2] - 1, cells.xs))
    out = [(THINGS["chart" if s.geometry == "chart" else s.kind] + (f"（{LINKED}: {s.shows} を映した絵。この番地はそのシートのもの）" if s.shows else ""), span(s.box), s.text) for s in page.shapes]
    return out + [(THINGS["line"], span(ln.box), "") for ln in page.lines]


_flat = lambda v, n: cut(re.sub(r"\s+", " ", str(v)).strip(), n)


def facts(page):
    """The sheet in words: blocks of ruled cells, text outside them, things lying over the cells."""
    s = page.cells
    ruled = {s.extent(*k)[:2] for k in set(s.text) | set(s.border) | set(s.anchor)}
    ruled = {a for a in ruled if s.boxed(*a)}
    owner = {}
    for a in ruled:
        r1, c1, r2, c2 = s.extent(*a)
        owner.update({(r, c): a for r in range(r1, r2 + 1) for c in range(c1, c2 + 1)})
    blocks, seen = [], set()
    for a in sorted(ruled):  # ruled cells that touch make one block
        if a in seen:
            continue
        todo, block = [a], []
        seen.add(a)
        while todo:
            cur = todo.pop()
            block.append(cur)
            r1, c1, r2, c2 = s.extent(*cur)
            around = [(r, c1 - 1) for r in range(r1, r2 + 1)] + [(r, c2 + 1) for r in range(r1, r2 + 1)] + [(r1 - 1, c) for c in range(c1, c2 + 1)] + [(r2 + 1, c) for c in range(c1, c2 + 1)]
            for n in {owner[x] for x in around if x in owner} - seen:
                seen.add(n)
                todo.append(n)
        ext = [s.extent(*b) for b in block]
        blocks.append((min(e[0] for e in ext), min(e[1] for e in ext), max(e[2] for e in ext), max(e[3] for e in ext), len(block), sum(1 for b in block if b in s.text)))
    md = [f"# シート {page.number}「{page.name}」の中身（ファイルから読んだ事実）", "", f"セルがあるのは {range_name(0, 0, len(s.ys) - 2, len(s.xs) - 2)} まで。", "", "## 罫線で四方を囲まれたセルのかたまり", ""]
    md += [f"- {range_name(*b[:4])}（セル {b[4]} 個、うち文字あり {b[5]} 個）" for b in sorted(blocks) if b[4] >= 2][:60] or ["- なし"]
    outside = sorted(k for k in s.text if k not in ruled)
    md += ["", f"## かたまりの外にある、文字のあるセル（{len(outside)} 個）", ""]
    md += [f"- {range_name(*s.extent(*k))} 「{_flat(s.text[k], 14)}」" for k in outside[:80]] + ([f"- ほか {len(outside) - 80} 個"] if len(outside) > 80 else []) or ["- なし"]
    over = _over(page)
    md += ["", "## セルの上に置かれたもの（セルの並びには入っていない）", ""]
    md += [f"- {what} {range_name(*span)}" + (f" 「{_flat(text, 14)}」" if text.strip() else "") for what, span, text in over if what != THINGS["line"]][:60]
    lines = sum(1 for what, _, _ in over if what == THINGS["line"])
    md += ([f"- 線 {lines} 本"] if lines else []) or ([] if over else ["- なし"])
    return "\n".join(md) + "\n"


def look(page, where):
    """What the file holds in a range of cells: each cell with text or a border (its merge, the ruled sides, its text), and the things over them."""
    s, rng = page.cells, cell_range(where)
    if rng is None:
        raise SystemExit("a range is written A3 or A3:N85")
    r1, c1, r2, c2 = rng
    out, seen, run = [f"# {where} の中身"], set(), None  # run: empty cells side by side with the same ruled sides, written as one line
    for r in range(r1, min(r2, len(s.ys) - 2) + 1):
        for c in range(c1, min(c2, len(s.xs) - 2) + 1):
            e = s.extent(r, c)
            if e in seen:
                continue
            seen.add(e)
            sides = "".join(n for n, side, at in (("上", "top", [(e[0], k) for k in range(e[1], e[3] + 1)]), ("下", "bottom", [(e[2], k) for k in range(e[1], e[3] + 1)]),
                                                 ("左", "left", [(k, e[1]) for k in range(e[0], e[2] + 1)]), ("右", "right", [(k, e[3]) for k in range(e[0], e[2] + 1)]))
                            if all(s.has(a, b, side) for a, b in at))
            v = _flat(s.text.get(e[:2], ""), 40)
            lone = not v and sides and e[:2] == e[2:]
            if lone and run and run[0] == r and run[2] == c - 1 and run[3] == sides:
                run[2] = c
                out[-1] = f"- {col_name(run[1])}{r + 1}:{col_name(c)}{r + 1} 罫線[{sides}] 空のセル {c - run[1] + 1} 個"
                continue
            run = [r, c, c, sides] if lone else None
            if v or sides:
                out.append(f"- {range_name(*e)}" + ("（結合）" if e[:2] != e[2:] else "") + f" 罫線[{sides or 'なし'}]" + (f" 「{v}」" if v else " 空"))
    if len(out) > 201:
        out = out[:201] + [f"- ほか {len(out) - 201} 個（範囲を狭めて見る）"]
    if len(out) == 1:
        out.append("- 文字も罫線もない")
    hit = [(what, o, text) for what, o, text in _over(page) if o[0] <= r2 and o[2] >= r1 and o[1] <= c2 and o[3] >= c1]
    out += ["", "## この範囲に重なる、セルの上に置かれたもの"] + ([f"- {what} {range_name(*o)}" + (f" 「{_flat(text, 40)}」" if text.strip() else "") for what, o, text in hit[:60]] or ["- なし"])
    return "\n".join(out) + "\n"


def find(page, word):
    """Where a text is: the cells and the things over the cells that hold it."""
    s, bare = page.cells, lambda v: re.sub(r"\s+", "", unmarked(str(v)))
    hits = [f"- セル {range_name(*s.extent(*k))} 「{_flat(v, 40)}」" for k, v in sorted(s.text.items()) if bare(word) in bare(v)]
    hits += [f"- {what} {range_name(*o)} 「{_flat(text, 40)}」" for what, o, text in _over(page) if text.strip() and bare(word) in bare(text)]
    return "\n".join(hits[:80] or ["- 見つからない"]) + "\n"
