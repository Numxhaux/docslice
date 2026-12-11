"""Put a page's materials into the areas an agent drew, and list what does not fit as doubts.

Nothing here judges whether the areas are right. A doubt is a countable mismatch between the areas and the materials.
"""
import types
import unicodedata
from dataclasses import dataclass, field

from . import flow as flows
from .grid import square_box
from .materials import unmarked
from .parts import parts as numbered_parts

KINDS = dict(title="タイトル", text="文章", table="表", form="帳票", figure="図", flow="フロー", image="画像", note="注記", other="その他")  # kind: what a person is shown
TEXT_KINDS = ("title", "text", "note")
PICTURE_KINDS = ("figure", "image", "flow")  # shown by a picture; their paragraphs are not written out
PARTS = ("picture", "words", "steps", "mermaid", "redraw")  # what an area can be written as, see parts_of


def parts_said(said):
    """["picture", "mermaid"] from "picture,mermaid" or from a list; None when nothing usable is said.

    picture: the file's picture of the area.  words: its paragraphs and tables.
    For a flow also  steps | mermaid: the flow in words,  redraw: the flow drawn again from what was read (flow_N.svg)."""
    got = [p for p in (said if isinstance(said, list) else str(said or "").split(",")) if p in PARTS]
    return got or None


def parts_of(area):
    """The parts the area is written as, in order: as said for the area or its kind, else by what the area holds."""
    if area.forms is not None:
        return area.forms
    if area.kind == "title":  # a title is its text, whatever is drawn beside it
        return ["words"]
    return ((["picture"] if area.kind in PICTURE_KINDS or area.links > 0 or area.pictures > 0 else []) + (["flow"] if area.kind == "flow" else [])
            + ([] if area.kind in PICTURE_KINDS else ["words"]))


def as_text(area):
    return "words" in parts_of(area)


@dataclass
class Item:
    """One thing written in an area: a paragraph or a table from the file, or drawn text no paragraph accounts for."""
    kind: str  # "paragraph" | "table" | "row"
    box: list  # where it starts on the page: the first drawn line, or the table
    text: str = ""
    level: int = 0
    marker: str = ""  # a list marker drawn before a paragraph
    rows: list | None = None
    drawn: bool = True  # False: the picture has no lines that spell it; it is placed by its frame
    source: tuple | None = None  # for a paragraph: (its frame's owner, where it stands in the file)
    seq: tuple | None = None  # for an item of a named part: where the part stands in its area, then where the item stands in the part


@dataclass
class Area:
    n: int
    hint: list
    kind: str
    label: str
    items: list = field(default_factory=list)
    boxes: list = field(default_factory=list)  # of everything that landed here
    shapes: int = 0
    pictures: int = 0
    links: int = 0
    box: list | None = None
    flow: object = None  # for a flow: the steps read from the file
    form: str | None = None  # for a flow: "steps" or "mermaid", when the agent says which
    forms: list | None = None  # the parts to write it as, when said for the area or its kind; see parts_of
    left_out: bool = False  # drawn round a page number or a layout's decoration
    omitted: bool = False  # what is here need not be written: said in areas.json ("omit": true) or by an answer
    cut: list = field(default_factory=list)  # boxes of the ranges areas.json leaves out of the area's picture ("omit": ["F2:G3"])
    members: list = field(default_factory=list)  # the shapes and pictures that landed here
    blanked: list = field(default_factory=list)  # what a cut paints out of the area's picture: for each thing, the boxes of its parts


@dataclass
class Placement:
    areas: list
    doubts: list
    loose: list  # Items in no area
    loose_parts: list  # shapes and lines in no area
    settled: list = field(default_factory=list)  # ids of doubts an answer accepted as they are
    loose_omitted: bool = False  # what lies in no area need not be written
    answers_not_applied: list = field(default_factory=list)  # answers that fit no doubt or area of this placement
    refusals: dict = field(default_factory=dict)  # doubt id -> why its answer could not be read
    text: dict = field(default_factory=dict)  # where the file's paragraphs went, and what the picture shows beyond them


# what may be answered to each kind of doubt; "grid" is answered by rewriting the areas
CHOICES = {"overlap": ("accept", "merge", "into"), "para": ("accept", "merge", "into"), "across": ("accept", "merge"), "empty": ("accept", "drop"),
           "kind": ("accept", "kind", "omit"), "loose": ("accept", "into", "omit"), "undrawn": ("accept",), "flow": ("accept", "set", "all"), "grid": (),
           "blank": ("accept",), "range": (), "pointer": ("accept",), "charts": ("accept",),
           "missing": ("accept",)}  # the last three are a sheet's


def flow_of(page, n, box, form, answers, others, hidden=frozenset()):
    """The flow of area n, read with the answers given to it: (the flow or None, its doubts, the answer keys used, key -> why an answer was refused)."""
    mine = f"flow-{n}-"
    said = lambda v: "accept" if v.get("choice") == "accept" else v.get("value", "") if v.get("choice") == "set" else ""
    given = {k[len(mine):]: said(v) for k, v in answers.items() if k.startswith(mine) and said(v)}
    whole = answers.get(mine[:-1], {}).get("choice")  # accept: what is left over stays as it is; all: every question of the flow too
    used = {mine[:-1]} if whole in ("accept", "all") else set()
    if whole == "all":
        given["*"] = "accept"
    flow = flows.build(page, box, form, given, others, hidden)
    if flow is None:
        return None, [], used, {}
    doubts = [dict(id=mine + q["key"], what=q["question"], areas=[], within=n, boxes=[q["box"]], marks=q["marks"], texts=q["texts"], lines=q["lines"], options=q["options"], write=q["write"])
              for q in flow.asks]
    if flow.other_unsettled and whole not in ("accept", "all"):
        doubts.append(dict(id=mine[:-1], what="橙の枠の所は、フロー図のどこにつながるか決めきれませんでした。どうしますか", areas=[n], boxes=flow.other_boxes, count=flow.other_unsettled))
    return flow, doubts, used | {mine + k for k in flow.applied}, {mine + k: why for k, why in flow.refused.items()}


def squash(text):
    """Text for comparing what is drawn with what the file says: no spaces, no private-use glyphs, compatibility forms folded."""
    return "".join(c for c in unicodedata.normalize("NFKC", unmarked(text)) if not c.isspace() and not "" <= c <= "")


def reading_order(boxes, key=lambda b: b):
    """Top to bottom; things at one height run left to right."""
    rows = []
    for it in sorted(boxes, key=lambda it: key(it)[1] + key(it)[3] / 2):
        b = key(it)
        cy = b[1] + b[3] / 2
        if rows and abs(rows[-1][0] - cy) <= b[3] * 0.5:
            rows[-1][1].append(it)
        else:
            rows.append([cy, [it]])
    return [it for _, row in rows for it in sorted(row, key=lambda it: key(it)[0])]


def _in_file_order(items):
    """Paragraphs of one frame keep the file's order among themselves, in the places reading order gave that frame."""
    out = list(items)
    for owner in {it.source[0] for it in items if it.source}:
        at = [k for k, it in enumerate(out) if it.source and it.source[0] == owner]
        for k, it in zip(at, sorted((out[k] for k in at), key=lambda it: it.source[1])):
            out[k] = it
    return out


BLANK_PAD = 2.0  # how far a stroke may reach past the box the file gives


def _pad(b, d):
    return [b[0] - d, b[1] - d, b[2] + 2 * d, b[3] + 2 * d]


def _centre(b):
    return b[0] + b[2] / 2, b[1] + b[3] / 2


def _union(boxes):
    x0, y0 = min(b[0] for b in boxes), min(b[1] for b in boxes)
    return [x0, y0, max(b[0] + b[2] for b in boxes) - x0, max(b[1] + b[3] for b in boxes) - y0]


def _is_marker(s):
    return 0 < len(s) <= 4 and not any(unicodedata.category(c).startswith("L") for c in s)


def match_paragraphs(paragraphs, lines):
    """[(paragraph, its drawn lines, list marker)] for paragraphs the drawn lines spell out exactly, and the lines left over."""
    used, out = set(), []

    def attempt(para, cand):
        want = squash(para.text)
        for i in range(len(cand)):
            got, acc, marker = [], "", ""
            for b in cand[i:]:
                t = squash(b[4])
                if not got and not want.startswith(t):  # a list marker is drawn but is not in the file's text
                    k = next((k for k in range(1, 5) if len(t) > k and _is_marker(t[:k]) and want.startswith(t[k:])), None)
                    if k is None:
                        break
                    marker, t = t[:k], t[k:]
                if not t or not want.startswith(acc + t):
                    break
                acc += t
                got.append(b)
                if acc == want:
                    return got, marker
        return None

    for para in paragraphs:
        if not squash(para.text):
            continue
        f = para.frame
        free = [b for b in lines if id(b) not in used]
        near = lambda b, pad: f[0] - pad <= _centre(b)[0] <= f[0] + f[2] + pad
        inside = reading_order([b for b in free if near(b, 4) and f[1] - 4 <= _centre(b)[1] <= f[1] + f[3] + 4])
        below = reading_order([b for b in free if near(b, 16) and _centre(b)[1] >= f[1] - 16])  # drawn text may run past its frame
        hit = attempt(para, inside) or attempt(para, below)
        if not hit:
            continue
        got, marker = hit
        used.update(id(b) for b in got)
        if not marker:  # a marker drawn as a line of its own, left of the first line
            first = got[0]
            lone = [b for b in free if id(b) not in used and _is_marker(squash(b[4])) and b[0] + b[2] <= first[0] + 1
                    and abs(_centre(b)[1] - _centre(first)[1]) <= first[3] * 0.5]
            if lone:
                b = max(lone, key=lambda b: b[0])
                used.add(id(b))
                marker = squash(b[4])
                got = [b] + got
        out.append((para, got, marker))
    return out, [b for b in lines if id(b) not in used]


def _spelled_by(text, cells):
    """Whether a drawn line is cell texts run together: it splits into pieces, each a whole cell or two or more characters of one."""
    while text:
        n = next((n for n in range(len(text), 0, -1) if text[:n] in cells or n > 1 and any(text[:n] in c for c in cells)), None)
        if n is None:
            return False
        text = text[n:]
    return True


def rows_of(lines):
    """Drawn lines as (box, text) rows; lines at one height are joined left to right."""
    rows = []
    for b in reading_order(lines):
        cy = _centre(b)[1]
        if rows and abs(_centre(rows[-1][-1])[1] - cy) <= b[3] * 0.5:
            rows[-1].append(b)
        else:
            rows.append([b])
    out = []
    for row in rows:
        s = row[0][4]
        for p, q in zip(row, row[1:]):
            s += (" | " if q[0] - (p[0] + p[2]) > p[3] * 1.2 else "") + q[4]
        if s.strip():
            out.append((_union(row), s.strip()))
    return out


def place(page, drawn_lines, hint, answers=None, forms=None):
    """answers: {doubt id: {"choice": "accept" | "merge" | "into" | "drop" | "kind", "area": N, "kind": "..."}}, from a person or an agent."""
    cols = int(hint.get("cols", 12))
    cell = page.width / cols
    doubts, areas = [], []
    numbered = {p.n: p for p in numbered_parts(page)}
    home, rank = {}, {}  # id of a shape or table -> the area that names its part; -> where its part stands in that area
    for k, a in enumerate(hint.get("areas") or []):
        named = a.get("parts") or []
        known = [numbered[n] for n in named if n in numbered]
        box = square_box(a["from"], a["to"], cell) if "from" in a or "to" in a else None
        cut = [square_box(str(r).split(":")[0], str(r).split(":")[-1], cell) for r in a["omit"]] if isinstance(a.get("omit"), list) else []
        taken = [n for n in named if n in numbered and any(i in home for i in numbered[n].ids)]
        if len(known) < len(named) or taken or ("from" in a or "to" in a) and box is None or not (known or box) or None in cut:
            what = "同じ部品が 2 つの領域にある" if taken else ("部品の番号が違う" if len(known) < len(named) else "マスの書き方が違う")
            doubts.append(dict(id=f"grid-{k + 1}", what=what, areas=[k + 1], boxes=[]))
            continue
        areas.append(Area(n=k + 1, hint=_union([p.box for p in known] + ([box] if box else [])), kind=a.get("kind", ""), label=a.get("label", ""),
                          omitted=a.get("omit") is True, cut=cut))
        said = a.get("as")  # "steps" or "mermaid" alone says the flow's wording and leaves the rest as it is
        areas[-1].forms = None if said in ("steps", "mermaid") else parts_said(said) or parts_said((forms or {}).get(areas[-1].kind))
        areas[-1].form = said if said in ("steps", "mermaid") else next((p for p in areas[-1].forms or [] if p in ("steps", "mermaid")), None)
        home.update({i: k + 1 for p in known for i in p.ids})
        rank.update({i: at for at, p in enumerate(known) for i in p.ids})
    by_n = {a.n: a for a in areas}

    answers, applied, refusals, written_in = answers or {}, set(), {}, 0
    prefer, para_to, loose_to, loose_omitted = {}, {}, None, False
    for key, v in answers.items():
        kind, ns, ch = key.split("-")[0], tuple(int(x) for x in key.split("-")[1:] if x.isdigit()), v.get("choice")
        if ch not in CHOICES.get(kind, ()) or any(n not in by_n for n in ns):
            continue
        if kind == "flow":  # used, or not, when the flow is read
            continue
        if ch == "merge" and len(ns) == 2:
            p, q = by_n[ns[0]], by_n.pop(ns[1])
            p.hint = _union([p.hint, q.hint])
            areas.remove(q)
            after = 1 + max((r for i, r in rank.items() if home[i] == p.n), default=-1)
            for i in [i for i, n in home.items() if n == q.n]:
                home[i], rank[i] = p.n, rank[i] + after
        elif ch == "drop":
            areas.remove(by_n.pop(ns[0]))
            for i in [i for i, n in home.items() if n == ns[0]]:
                del home[i], rank[i]
        elif ch == "kind" and v.get("kind"):
            by_n[ns[0]].kind = v["kind"]
        elif ch == "omit" and kind == "kind":
            by_n[ns[0]].omitted = True
        elif ch == "omit":
            loose_omitted = True
        elif ch == "into" and v.get("area") in by_n and v.get("area") in (ns or by_n):
            if kind == "overlap":
                prefer[ns] = v["area"]
            elif kind == "para":
                para_to[ns] = v["area"]
            else:
                loose_to = v["area"]
        elif ch != "accept":
            continue
        applied.add(key)

    def where(pt):
        return [a for a in areas if a.hint[0] <= pt[0] <= a.hint[0] + a.hint[2] and a.hint[1] <= pt[1] <= a.hint[1] + a.hint[3]]

    def smallest(found):
        return min(found, key=lambda a: a.hint[2] * a.hint[3])

    def is_page_number(b):
        cx, cy = _centre(b)
        own = b[4].strip() == str(page.number) and (cy < page.height * 0.1 or cy > page.height * 0.9)
        return own or b[4].strip() == "‹#›" or any(q[0] <= cx <= q[0] + q[2] and q[1] <= cy <= q[1] + q[3] for q in page.page_number_boxes)

    on_page = lambda b: _centre(b)[0] <= page.width and _centre(b)[1] <= page.height
    numbers = [b for b in drawn_lines if is_page_number(b)]
    lines = [b for b in drawn_lines if not is_page_number(b) and on_page(b)]

    # a table is written from the file's rows: the drawn lines its cells account for are set aside
    cell_text = {id(t): {squash(c) for r in t.rows for c in r} - {""} for t in page.tables}
    under = lambda b, q: q[0] - 16 <= _centre(b)[0] <= q[0] + q[2] + 16 and _centre(b)[1] >= q[1] - 16  # a drawn table may run longer than the file says
    within = lambda b, q: q[0] - 4 <= _centre(b)[0] <= q[0] + q[2] + 4 and q[1] - 4 <= _centre(b)[1] <= q[1] + q[3] + 4
    lines = [b for b in lines if not any(within(b, t.box) or under(b, t.box) and _spelled_by(squash(b[4]), cell_text[id(t)]) for t in page.tables)]

    matched, stray = match_paragraphs(page.paragraphs, lines)
    loose, loose_parts, both, split = [], [], {}, {}

    def put(item, box, counts=None):
        """An item or a part, by the centre of its box."""
        found = where(_centre(box))
        if not found:
            return None
        a = smallest(found)
        key = tuple(sorted(x.n for x in found))
        if key in prefer:
            a = by_n[prefer[key]]
        elif len(found) > 1:
            both.setdefault(key, []).append(box[:4])
        a.boxes.append(box[:4])
        if item is not None:
            a.items.append(item)
        return a

    in_file = {id(p): k for k, p in enumerate(page.paragraphs)}
    for para, got, marker in matched:
        item = Item("paragraph", got[0][:4], text=para.text, level=para.level, marker=marker, source=(para.owner, in_file[id(para)]))
        if para.owner in home:  # its part was named: no guessing by position
            item.seq = (rank[para.owner], in_file[id(para)])
            by_n[home[para.owner]].items.append(item)
            by_n[home[para.owner]].boxes += [b[:4] for b in got]
            continue
        found = [where(_centre(b)) for b in got]
        ns = sorted({smallest(f).n for f in found if f})
        if not ns:
            loose.append(item)
            continue
        most = max(ns, key=lambda n: sum(1 for f in found if f and smallest(f).n == n))
        if tuple(ns) in para_to:
            most = para_to[tuple(ns)]
        elif len(ns) > 1:  # a paragraph is not divided: it goes where most of its lines are
            split.setdefault(tuple(ns), []).extend(b[:4] for b in got)
        for f, b in zip(found, got):
            if len(f) > 1 and tuple(sorted(x.n for x in f)) not in prefer:
                both.setdefault(tuple(sorted(x.n for x in f)), []).append(b[:4])
        by_n[most].items.append(item)
        by_n[most].boxes += [b[:4] for b in got]
    # a paragraph the picture does not spell out is still written, from the file, where its frame is
    spelled = {id(p) for p, _, _ in matched}
    undrawn = [p for p in page.paragraphs if id(p) not in spelled and squash(p.text)]
    said = {squash(p.text) for p in undrawn}
    close = lambda b, f: f[0] - 16 <= _centre(b)[0] <= f[0] + f[2] + 16 and f[1] - 16 <= _centre(b)[1] <= f[1] + f[3] + 16
    # their drawn pieces are not written twice: a line by such a frame that is a piece of one of them, or several run together
    stray = [b for b in stray if not (any(close(b, p.frame) for p in undrawn)
                                      and (any(squash(b[4]) in t for t in said) or _spelled_by(squash(b[4]), said)))]
    for para in undrawn:
        item = Item("paragraph", list(para.frame), text=para.text, level=para.level, drawn=False, source=(para.owner, in_file[id(para)]))
        if para.owner in home:
            item.seq = (rank[para.owner], in_file[id(para)])
            by_n[home[para.owner]].items.append(item)
            by_n[home[para.owner]].boxes.append(para.frame)
        elif put(item, para.frame) is None:
            loose.append(item)
    stray_rows = rows_of(stray)
    for box, text in stray_rows:
        item = Item("row", box, text=text)
        if put(item, box) is None:
            loose.append(item)
    for t in page.tables:
        item = Item("table", t.box, rows=t.rows)
        if t.id in home:
            item.seq = (rank[t.id], 0)
            by_n[home[t.id]].items.append(item)
            by_n[home[t.id]].boxes.append(t.box)
        elif put(item, t.box) is None:
            loose.append(item)
    for s in page.shapes:
        seen = s.turned or s.box  # where it lies on the page: an area's box is what it covers
        if s.frame_only or seen[2] * seen[3] <= 0 or not on_page(seen):
            continue
        if s.id in home:
            a = by_n[home[s.id]]
            a.boxes.append(seen)
        else:
            a = put(None, seen)
        if a is None:
            loose_parts.append(s)
            continue
        a.members.append(s)
        if s.kind == "picture":
            a.pictures += 1
        else:
            a.shapes += 1

    # a cut leaves out of the area's picture what lies in it: a group drawn as one, or a picture or shape on its own, painted over
    # where the file puts it, with room for its stroke. One that holds text, that text, a line or the outline of a shape left in
    # runs over, or that a line is tied to, stays and is asked about; the painting is left to the picture (see Canvas.around).
    inside = lambda b, pt: b[0] <= pt[0] <= b[0] + b[2] and b[1] <= pt[1] <= b[1] + b[3]
    meet = lambda b, c: b[0] < c[0] + c[2] and c[0] < b[0] + b[2] and b[1] < c[1] + c[3] and c[1] < b[1] + b[3]
    tied = {i for ln in page.lines for i in ln.connects if i}

    def crosses(b, ln):
        inner, pts = [b[0] + 1, b[1] + 1, b[2] - 2, b[3] - 2], list(ln.path or ln.ends)
        for (x0, y0), (x1, y1) in zip(pts, pts[1:]):
            steps = max(1, int(max(abs(x1 - x0), abs(y1 - y0)) // 2))
            if any(inside(inner, (x0 + (x1 - x0) * k / steps, y0 + (y1 - y0) * k / steps)) for k in range(steps + 1)):
                return True
        return False

    for a in areas:
        if not a.cut:
            continue
        units = {}
        for s in a.members:
            units.setdefault(s.group or s.id, []).append(s)
        going = [u for u in units.values() if any(inside(c, _centre(_union([m.turned or m.box for m in u]))) for c in a.cut)]
        gone = {id(m) for u in going for m in u}
        outlines = [types.SimpleNamespace(path=[(b[0], b[1]), (b[0] + b[2], b[1]), (b[0] + b[2], b[1] + b[3]), (b[0], b[1] + b[3]), (b[0], b[1])], ends=None)
                    for s in page.shapes if id(s) not in gone and not s.frame_only for b in [s.turned or s.box]]
        kept = []
        for u in going:
            boxes = [_pad(m.turned or m.box, BLANK_PAD) for m in u]
            if any(m.text or m.id in tied for m in u) or any(meet(b, t[:4]) for b in boxes for t in drawn_lines) \
                    or any(crosses(b, ln) for b in boxes for ln in list(page.lines) + outlines):
                kept.append(_union([m.turned or m.box for m in u]))
            else:
                a.blanked.append(boxes)
        if kept:
            doubts.append(dict(id=f"blank-{a.n}", what="除外の範囲にあるが、文字を持つか、文字や線にかかるので消さなかった絵がある", areas=[a.n], boxes=kept))

    across = {}
    for ln in page.lines:
        ns = [smallest(f).n if f else None for f in (where(pt) for pt in ln.ends)]
        got = [n for n in ns if n]
        if not got:
            loose_parts.append(ln)
            continue
        by_n[got[0]].links += 1
        if len(set(got)) > 1:
            across.setdefault(tuple(sorted(set(got))), []).append(ln.box)

    if loose_to:
        a = by_n[loose_to]
        a.items += loose
        a.boxes += [it.box[:4] for it in loose] + [p.box for p in loose_parts]
        a.pictures += sum(1 for p in loose_parts if getattr(p, "kind", "") == "picture")
        a.shapes += sum(1 for p in loose_parts if getattr(p, "kind", "") == "shape")
        a.links += sum(1 for p in loose_parts if hasattr(p, "ends"))
        loose, loose_parts = [], []

    touches = lambda a, b: b[0] < a.hint[0] + a.hint[2] and a.hint[0] < b[0] + b[2] and b[1] < a.hint[1] + a.hint[3] and a.hint[1] < b[1] + b[3]
    for a in areas:
        if a.boxes or a.links:
            a.box = _union(a.boxes) if a.boxes else a.hint
            # named parts in the order the area names them, each in the file's own order; the rest by where it is drawn
            a.items = sorted((it for it in a.items if it.seq), key=lambda it: it.seq) + _in_file_order(reading_order([it for it in a.items if not it.seq], key=lambda it: it.box))
            shows = None
            if a.omitted:
                continue
            if a.kind in TEXT_KINDS and (a.links or a.pictures):
                shows = f"線が {a.links} 本、画像が {a.pictures} 枚あります"
            elif a.kind == "figure" and not (a.links or a.shapes or a.pictures):
                shows = "線も図形も画像もありません"
            elif a.kind == "image" and not a.pictures:
                shows = "画像がありません"
            elif a.kind == "flow":
                a.flow, asked, used, refused = flow_of(page, a.n, _union([a.hint, a.box]), a.form, answers, frozenset(i for i, n in home.items() if n != a.n),
                                                                frozenset(s.id for s in a.members if any(_pad(s.turned or s.box, BLANK_PAD) in u for u in a.blanked)))
                applied |= used
                refusals.update(refused)
                doubts += asked
                if a.flow is None:
                    shows = "図形に結ばれた線がありません"
                else:
                    written_in += a.flow.not_in_file
            if shows:
                doubts.append(dict(id=f"kind-{a.n}", what="種類と中身が合わない", areas=[a.n], boxes=[], kind=a.kind, shows=shows))
        elif any(where(_centre(b)) and a in where(_centre(b)) for b in numbers) or any(touches(a, b) for b in page.backdrop):
            a.left_out = True
        else:
            doubts.append(dict(id=f"empty-{a.n}", what="領域に何も入らない", areas=[a.n], boxes=[a.hint]))
    if (loose or loose_parts) and not loose_omitted:
        texts = [it.text for it in loose if it.kind != "table"]
        doubts.append(dict(id="loose", what="橙の枠のものは、緑の枠のどの領域にも入っていません。どうしますか", areas=[], boxes=[it.box for it in loose] + [p.box for p in loose_parts],
                           texts=len(loose), parts=len(loose_parts), sample=texts[:5]))
    for key, bs in both.items():
        doubts.append(dict(id="overlap-" + "-".join(map(str, key)), what="2 つの領域に重なる所に、ものがある", areas=list(key), boxes=bs, count=len(bs),
                           now=smallest([by_n[n] for n in key]).n))
    for key, bs in split.items():
        doubts.append(dict(id="para-" + "-".join(map(str, key)), what="1 つの段落が 2 つの領域に分かれている", areas=list(key), boxes=bs, count=len(bs)))
    for key, bs in across.items():
        doubts.append(dict(id="across-" + "-".join(map(str, key)), what="線が 2 つの領域をつないでいる", areas=list(key), boxes=bs, count=len(bs)))
    # in a figure the paragraph is shown by the picture either way; elsewhere its place and order rest on the frame alone
    blind = ([it for a in areas if as_text(a) and not a.omitted for it in a.items if not it.drawn]
             + [it for it in loose if not it.drawn and not loose_omitted])
    if blind:
        doubts.append(dict(id="undrawn", what="絵の行と合わなかった段落がある（ファイルの文字で、枠の位置に書いた）", areas=[], boxes=[it.box for it in blind],
                           count=len(blind), sample=[it.text[:30] for it in blind[:5]]))
    from .write import markdown, not_found  # the written page is read back: nothing the areas took in may be missing from it
    draft = Placement(areas=areas, doubts=[], loose=loose, loose_parts=loose_parts, loose_omitted=loose_omitted)
    gone = not_found(draft, markdown(draft))
    if gone:
        doubts.append(dict(id="missing", what="書いたはずの文字が、文書に見つからない", areas=[], boxes=[b for _, b in gone], count=len(gone), sample=[t[:30] for t, _ in gone[:5]]))
    settled = [dd["id"] for dd in doubts if answers.get(dd["id"], {}).get("choice") == "accept"]
    doubts = [dd for dd in doubts if dd["id"] not in settled]
    settled += sorted(k for k in applied if k.startswith("flow-") and k not in settled)
    for dd in doubts:
        dd["choices"] = list(CHOICES[dd["id"].split("-")[0]])
    stale = [k for k in answers if k not in applied or answers[k].get("choice") == "accept" and k not in settled]
    paras = lambda a: [it for it in a.items if it.kind == "paragraph"]
    shown = [a for a in areas if not as_text(a) and not a.omitted]
    in_no_area = sum(1 for it in loose if it.kind == "paragraph")
    tally = dict(paragraphs=len(matched) + len(undrawn),
                 written=sum(len(paras(a)) for a in areas if a not in shown and not a.omitted),
                 in_figures=sum(len(paras(a)) for a in shown),
                 in_no_area=0 if loose_omitted else in_no_area,
                 omitted=sum(len(paras(a)) for a in areas if a.omitted) + (in_no_area if loose_omitted else 0),
                 not_found_in_the_document=len(gone),
                 not_matched_to_the_picture=len(undrawn),
                 drawn_lines_not_in_the_file=len(stray_rows),
                 written_by_answers_not_in_the_file=written_in)
    return Placement(areas=areas, doubts=doubts, loose=reading_order(loose, key=lambda it: it.box), loose_parts=loose_parts, text=tally,
                     settled=settled, answers_not_applied=stale, refusals=refusals, loose_omitted=loose_omitted)
