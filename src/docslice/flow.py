"""A flow diagram as numbered steps, from what the file records: shapes, the lines tied to them, and lane headers.

What the file does not record is filled in by position. Neither that nor what could not be settled is marked in the text: both are counted, each name, end and label
says how it was found in the record ("basis"), and what is not settled is asked about. The text holds nothing the file does not.
Lanes are used when the page has them and left out when it does not: headers in the layout, or boxes on the page (cells on a sheet) that lines part.
"""
import bisect
import itertools
import math
import re
import types
from dataclasses import dataclass, field

from .materials import cut

UNSETTLED, BY_POSITION = "\ue000", "\ue001"  # ride behind a name or a label while the flow is built, to be counted; never written
NAMELESS = "\ue002", "\ue003"  # round the words that stand for a box with no name: a question shows them, the text does not
NEAR = 8.0    # px: a loose line end this close to a shape is taken to touch it
JOIN = 4.0    # px: a loose line end this close to another line joins that line
LABEL = 40.0  # px: a free text further than this from every line stays unassigned
TOUCH = 6.0   # px: a free text this close to a nameless shape is its name
ON_LINE = 2.0  # px: a free text this close to a line lies on it
SAME = 1.0    # px: boxes that differ by no more than this are the same place
SHAPE_NAMES = {"diamond": "分岐", "flowChartDecision": "分岐", "flowChartConnector": "丸", "ellipse": "丸",
               "flowChartMagneticDisk": "データ", "can": "データ", "flowChartDocument": "書類"}


@dataclass
class Node:
    box: list
    name: str = ""
    shown: str = ""  # the name with its paragraphs kept apart; written in place of the name while the two say the same
    mark: str = ""  # how the name was found: "" from the file, BY_POSITION, UNSETTLED
    shape: str = "図形"
    ids: set = field(default_factory=set)
    told: set = field(default_factory=set)  # ids of the shapes its name was read from


@dataclass
class Lane:
    name: str
    start: float
    end: float
    axis: int  # 1: a row, the flow runs across it; 0: a column, the flow runs down it
    head: list  # the box of its header
    within: object = None  # the lane whose header spans this one's
    ids: frozenset = frozenset()  # the page's own shapes the header is made of; none for a header of the layout


@dataclass
class Flow:
    lines: list  # the Markdown lines
    steps: int
    by_position: int
    unsettled: int
    boxes: list  # where the unsettled spots are
    asks: list = field(default_factory=list)  # the unsettled spots that can be answered, one question each
    applied: list = field(default_factory=list)  # keys of the answers that were used
    refused: dict = field(default_factory=dict)  # key -> why the answer could not be read
    other_unsettled: int = 0  # unsettled spots that belong to no question
    other_boxes: list = field(default_factory=list)  # where those are, as far as their place is known
    not_in_file: int = 0  # texts an answer wrote that the file does not hold
    structure: dict = field(default_factory=dict)  # the lanes, boxes and lines every form is written from; see _structure


def _centre(b):
    return b[0] + b[2] / 2, b[1] + b[3] / 2


def _union(boxes):
    x0, y0 = min(b[0] for b in boxes), min(b[1] for b in boxes)
    return [x0, y0, max(b[0] + b[2] for b in boxes) - x0, max(b[1] + b[3] for b in boxes) - y0]


def _to_box(pt, b):
    return math.hypot(max(b[0] - pt[0], 0, pt[0] - (b[0] + b[2])), max(b[1] - pt[1], 0, pt[1] - (b[1] + b[3])))


def _between(a, b):
    return math.hypot(max(a[0] - (b[0] + b[2]), b[0] - (a[0] + a[2]), 0), max(a[1] - (b[1] + b[3]), b[1] - (a[1] + a[3]), 0))


def _to_path(pt, path):
    def seg(a, b):
        vx, vy = b[0] - a[0], b[1] - a[1]
        length = vx * vx + vy * vy
        t = 0 if length == 0 else max(0, min(1, ((pt[0] - a[0]) * vx + (pt[1] - a[1]) * vy) / length))
        return math.hypot(pt[0] - (a[0] + t * vx), pt[1] - (a[1] + t * vy))
    return min(seg(a, b) for a, b in zip(path, path[1:]))


def _box_to_path(b, path):
    """How far a box is from a line; 0 when the line crosses it."""
    best = math.inf
    for a, c in zip(path, path[1:]):
        steps = max(1, int(math.dist(a, c) / 2))
        best = min(best, min(_to_box((a[0] + (c[0] - a[0]) * t / steps, a[1] + (c[1] - a[1]) * t / steps), b) for t in range(steps + 1)))
    return best


def _box_to_path(box, path):
    """How far a box lies from a line: 0 where the line touches or crosses it."""
    def to_box(pt):
        return math.hypot(max(box[0] - pt[0], pt[0] - (box[0] + box[2]), 0), max(box[1] - pt[1], pt[1] - (box[1] + box[3]), 0))
    best = math.inf
    for a, c in zip(path, path[1:]):
        steps = max(1, int(math.dist(a, c) // 2))
        best = min(best, *(to_box((a[0] + (c[0] - a[0]) * k / steps, a[1] + (c[1] - a[1]) * k / steps)) for k in range(steps + 1)))
    return best


def _close(best, second):
    """Whether the runner-up is too near the winner to call it."""
    return second <= max(best * 1.5, best + 6)


def _along(path, d):
    """The point d px along a line from its first point, or its middle when it is shorter than 2d."""
    total = sum(math.dist(a, c) for a, c in zip(path, path[1:]))
    d = min(d, total / 2)
    for a, c in zip(path, path[1:]):
        step = math.dist(a, c)
        if d <= step and step:
            return (a[0] + (c[0] - a[0]) * d / step, a[1] + (c[1] - a[1]) * d / step)
        d -= step
    return path[-1]


def _nearest_on(path, pt):
    best = None
    for a, c in zip(path, path[1:]):
        steps = max(1, int(math.dist(a, c) / 2))
        for t in range(steps + 1):
            q = (a[0] + (c[0] - a[0]) * t / steps, a[1] + (c[1] - a[1]) * t / steps)
            if best is None or math.dist(q, pt) < math.dist(best, pt):
                best = q
    return best


LETTERS = "ABCDEFGH"
OPEN = object()  # a line end nothing has settled yet


def read_answer(value, texts, lines, with_name):
    """An answer written as `name=3 A=2 B=1`: numbers are the question's texts, letters its lines, `-` is nothing.
    Anything else after `=` is taken as the text itself. Returns (name, {line index: label}, numbers used, texts not in the file), or a reason."""
    name, labels, used, new = None, {}, [], 0
    for token in value.split():
        slot, eq, v = token.partition("=")
        if not eq or not v:
            return f"{token!r} is not slot=value"
        if slot in ("name", "名前"):
            if not with_name:
                return "this question has no name to give"
        elif len(slot) != 1 or slot.upper() not in LETTERS[:len(lines)]:
            return f"no line {slot!r} in this question"
        if v == "-":
            said = ""
        elif all(part.isdigit() for part in v.split("+")):
            picked = [int(part) for part in v.split("+")]
            if any(k < 1 or k > len(texts) or k in used for k in picked):
                return f"{v!r}: a number is not one of the texts, or is used twice"
            used += picked
            said = " ".join(_text(texts[k - 1].text) for k in picked)
        else:
            said = _text(v)
            same = [k + 1 for k, f in enumerate(texts) if _text(f.text) == said and k + 1 not in used]
            if len(same) > 1:
                return f"{v!r} is the text of more than one of the numbered things: say which by its number"
            if same:
                used.append(same[0])
            else:
                new += 1
        if slot in ("name", "名前"):
            name = said
        else:
            labels[LETTERS.index(slot.upper())] = said
    return name, labels, used, new


def _text(s):
    return "".join((s or "").split())


def _shown(s):
    """A text as it is written: its paragraphs kept apart by a space. (A name is compared without them.)"""
    return " ".join(t for t in (_text(p) for p in (s or "").split("\n")) if t)


def _structure(bands, parting, nodes, edges, run, lane, name, where, free=()):
    """The flow as data. "basis" says how a name or an end was found: "file", "position" (one candidate was near) or "unsettled".
    "texts" are the texts tied to no box and no line. A lane is found by where its header is; "within" is the lane whose header spans it. "lanes" of a box are the innermost lanes its centre is in."""
    basis = lambda mark: {BY_POSITION: "position", UNSETTLED: "unsettled"}.get(mark, "file")
    key = {id(n): f"n{k + 1}" for k, n in enumerate(nodes)}
    bare = lambda t: t.replace(BY_POSITION, "").replace(UNSETTLED, "")
    lid = {id(l): f"l{k + 1}" for k, l in enumerate(bands)}
    depth = lambda l: 0 if l.within is None else 1 + depth(l.within)
    out = dict(lanes=[dict(id=lid[id(l)], name=l.name, within=lid[id(l.within)] if l.within else None, start=round(l.start, 1), end=round(l.end, 1),
                           runs="across" if l.axis == 1 else "down", header=[round(v, 1) for v in l.head]) for l in bands],
               lane_lines=[[[round(x, 1), round(y, 1)] for x, y in ln.ends] for ln in parting], nodes=[], lines=[])

    def lanes_of(n):
        c = _centre(n.box)
        at = [max((l for l in bands if l.axis == axis and l.start <= c[axis] <= l.end), key=depth, default=None) for axis in (0, 1)]
        return [lid[id(l)] for l in at if l]
    for n in nodes:
        out["nodes"].append(dict(id=key[id(n)], name=bare(name(n)) if n.name else "", shape=n.shape, lane=lane(n).strip("【】"), lanes=lanes_of(n),
                                 box=[round(v, 1) for v in n.box], basis=basis(n.mark)))
        mine = [where[i] for i in sorted(n.ids) if i in where]
        # what the file draws the box with: the preset shapes' names and the image files, for telling one symbol from another
        out["nodes"][-1]["drawn_with"] = dict(shapes=sorted({s.geometry for s in mine if s.kind == "shape" and s.geometry}),
                                              images=[dict(name=s.image, box=[round(v, 1) for v in s.box]) for s in mine if s.image])
        said = [where[i].box for i in n.told if i in where]
        if said and n.name:  # where the file writes the name, when that is not the box itself
            x, y = min(b[0] for b in said), min(b[1] for b in said)
            out["nodes"][-1]["name_box"] = [round(v, 1) for v in (x, y, max(b[0] + b[2] for b in said) - x, max(b[1] + b[3] for b in said) - y)]
    for e in edges:
        a, b, ma, mb = run(e)
        ln = e["line"]
        pts = list(ln.path) or list(ln.ends)
        if ln.arrow[0] and not ln.arrow[1]:  # run() turned it round: the points run the way the arrow points
            pts = pts[::-1]
        out["lines"].append({"from": key.get(id(a)), "to": key.get(id(b)), "from_basis": basis(ma),  # an end at no box, and no doubt about it: "file"
                             "to_basis": basis(mb), "label": e["label"], "label_basis": basis(e["label_mark"]) if e["label"] else "",
                             "dashed": ln.dashed, "arrow": any(ln.arrow), "points": [[round(x, 1), round(y, 1)] for x, y in pts]})
    out["texts"] = [dict(text=_text(f.text), box=[round(v, 1) for v in f.box]) for f in free]
    return out


def lanes(heads, left, top, heads_a_lane=lambda h, axis: True):
    """Lanes from header texts [(box, text, shape ids, ...)]: two or more stacked left of `left` (rows, axis 1),
    and two or more side by side above `top` (columns, axis 0). There may be either, both, or none.
    A header that spans others, further from the shapes, is the lane those are within; it comes before them."""
    out, used = [], []
    for axis in (1, 0):
        edge = left if axis == 1 else top
        at = [h for h in heads if h[0][1 - axis] + h[0][3 - axis] <= edge and not any(h is u for u in used) and heads_a_lane(h, axis)]
        span = lambda b: (b[axis], b[axis] + b[2 + axis])
        spans = lambda b, o: o is not b and o[1 - axis] > b[1 - axis] and span(b)[0] - 1 <= span(o)[0] and span(o)[1] <= span(b)[1] + 1
        leaf = sorted((h for h in at if not any(spans(h[0], o[0]) for o in at)), key=lambda h: span(h[0])[0])
        apart = all(span(p[0])[1] <= span(q[0])[0] + 1 for p, q in zip(leaf, leaf[1:]))
        if len(leaf) < 2 or not apart:
            continue
        made = {}

        def lane_of(h):
            if id(h) not in made:
                over = max((p for p in at if spans(p[0], h[0])), key=lambda p: p[0][1 - axis], default=None)
                within = lane_of(over) if over else None  # made first, so that it is listed first
                made[id(h)] = Lane(name=_text(h[1]), start=span(h[0])[0], end=span(h[0])[1], axis=axis, head=list(h[0]), within=within, ids=frozenset(h[2]))
            return made[id(h)]

        for h in leaf:
            lane_of(h)
        out += made.values()
        used += at
    return out


def _page_heads(shapes, tied):
    """[(box, text, shape ids)] of what may head a lane on the page itself: a box with text that no line is tied to,
    and a bare text laid over such a box that has no text of its own."""
    loose = [s for s in shapes if s.kind == "shape" and not s.group and s.id not in tied]
    heads = [(s.box, s.text, {s.id}) for s in loose if s.text and not s.frame_only]
    holds = lambda b, pt: b[0] <= pt[0] <= b[0] + b[2] and b[1] <= pt[1] <= b[1] + b[3]
    for s in loose:
        if s.text and s.frame_only:
            under = min((o for o in loose if not o.text and holds(o.box, _centre(s.box))), key=lambda o: o.box[2] * o.box[3], default=None)
            if under is not None:
                heads.append((under.box, s.text, {s.id, under.id}))
    return heads


def _cell_heads(cells, inside):
    """[(box, text, (), (r1, c1, r2, c2))] of a sheet's cells that may head a lane: a cell with text, ruled on all four sides."""
    heads = []
    for at, text in (cells.text.items() if cells else ()):
        r1, c1, r2, c2 = cells.extent(*at)
        r2, c2 = min(r2, len(cells.ys) - 2), min(c2, len(cells.xs) - 2)
        ruled = all(cells.has(r1, c, "top") and cells.has(r2, c, "bottom") for c in range(c1, c2 + 1)) and all(cells.has(r, c1, "left") and cells.has(r, c2, "right") for r in range(r1, r2 + 1))
        if ruled and inside(_centre(cells.box(r1, c1, r2, c2))):
            heads.append((cells.box(r1, c1, r2, c2), text, (), (r1, c1, r2, c2)))
    return heads


def _ruled_on(cells, extent, axis, at):
    """Whether a rule runs on from the header cell along an edge of its lane, unbroken, as far as `at` px, among the flow's shapes."""
    r1, c1, r2, c2 = extent
    k = bisect.bisect_right(cells.ys if axis == 0 else cells.xs, at) - 1
    if axis == 0:
        return k > r2 and any(all(cells.has(r, c, side) for r in range(r2 + 1, k + 1)) for c, side in ((c1, "left"), (c2, "right")))
    return k > c2 and any(all(cells.has(r, c, side) for c in range(c2 + 1, k + 1)) for r, side in ((r1, "top"), (r2, "bottom")))


def _parts_lanes(ln, bands):
    """Whether a line draws the lanes: straight, with no arrow, tied to nothing, and either along the edge of a lane or across all of them."""
    if any(ln.arrow) or any(ln.connects) or len(ln.path or ln.ends) != 2:
        return False
    a, b = ln.ends
    for axis in {l.axis for l in bands}:
        mine = [l for l in bands if l.axis == axis]
        if abs(a[axis] - b[axis]) <= SAME and any(abs(a[axis] - v) <= NEAR for l in mine for v in (l.start, l.end)):
            return True
        lo, hi = min(l.start for l in mine), max(l.end for l in mine)
        if abs(a[1 - axis] - b[1 - axis]) <= SAME and min(a[axis], b[axis]) <= lo + NEAR and max(a[axis], b[axis]) >= hi - NEAR:
            return True
    return False


def _mermaid(nodes_in_order, edges, run, has_arrow, name, lanes_of=lambda n: []):
    """The same nodes and lines as a Mermaid flowchart.

    A lane is a subgraph that holds its nodes and the lanes within it, the lanes in the order they lie on the page; a node in no lane is in none.
    A line with an end at no box is left out of the chart: a box that stands for nothing is not in the file. It stays in the picture and the record.
    Returns the lines, the labels of the lines left out, and the marks of their unsettled ends (for the count)."""
    quote = lambda t: '"' + t.replace('"', "”") + '"'
    wrap = {"分岐": "{%s}", "丸": "([%s])", "データ": "[(%s)]"}
    xs, ys = [_centre(n.box)[0] for n in nodes_in_order], [_centre(n.box)[1] for n in nodes_in_order]
    out = ["```mermaid", "flowchart " + ("LR" if max(xs) - min(xs) >= max(ys) - min(ys) else "TD")]
    key = {id(n): f"n{k + 1}" for k, n in enumerate(nodes_in_order)}
    said = lambda n: f"{key[id(n)]}" + wrap.get(n.shape, "[%s]") % (quote(name(n)) if n.name else '" "')  # a box with no name is drawn empty
    top = dict(at=0, lanes={}, nodes=[])
    for n in nodes_in_order:
        held = top
        for at, title in lanes_of(n):
            held = held["lanes"].setdefault(title, dict(at=at, lanes={}, nodes=[]))
        held["nodes"].append(n)
    count = [0]

    def write(held, pad):
        for title, lane in sorted(held["lanes"].items(), key=lambda kv: kv[1]["at"]):
            count[0] += 1
            out.append(f"{pad}subgraph lane{count[0]}[{quote(title)}]")
            write(lane, pad + "  ")
            out.append(f"{pad}end")
        out.extend(f"{pad}{said(n)}" for n in held["nodes"])

    write(top, "  ")
    aside, unseen = [], []
    for e in edges:
        a, b, ma, mb = run(e)
        label = e["label"] + e["label_mark"]
        if a is None or b is None:
            aside += [label] if label else []
            unseen += [m for n, m in ((a, ma), (b, mb)) if n is None and m == UNSETTLED]
            continue
        arrow = {(False, True): "-->", (True, True): "-.->", (False, False): "---", (True, False): "-.-"}[(e["line"].dashed, has_arrow(e))]
        out.append(f"  {key[id(a)]} {arrow}" + (f"|{quote(label)}|" if label else "") + f" {key[id(b)]}")
    return out + ["```"], aside, unseen


def build(page, box, form=None, answers=None, others=frozenset(), hidden=frozenset()):
    """The flow inside `box`, or None when no line there is tied to a shape.
    form: "mermaid" (a flowchart, each lane a group; also when left out) or "steps" (numbered steps, each led by its lane).
    answers: {question key: "accept" or an answer for read_answer}; the key "*" answers every question.
    others: ids of shapes another area names; one that nothing in this flow reaches is not listed as left over here.
    hidden: ids of pictures left out of the area's picture; no box is said to carry them."""
    answers = answers or {}
    asks, applied, refused, aside, counts, asked_spots = [], [], {}, [], dict(asked=0, new=0), []

    def answer_to(key, texts, lines, with_name):
        """None when the question is open; else (name, {line index: label}, numbers used) from the answer, or "accept"."""
        given = answers.get(key, answers.get("*"))
        if not given or given == "accept":
            if given and key in answers:
                applied.append(key)
            return given
        read = read_answer(given, texts, lines, with_name)
        if isinstance(read, str):
            refused[key] = read
            return None
        applied.append(key)
        counts["new"] += read[3]
        return read[:3]

    inside = lambda pt: box[0] <= pt[0] <= box[0] + box[2] and box[1] <= pt[1] <= box[1] + box[3]
    links = [ln for ln in page.lines if any(inside(pt) for pt in ln.ends)]
    tied = {i for ln in links for i in ln.connects if i}
    shapes = [s for s in page.shapes if inside(_centre(s.box))]
    if not tied:
        return None
    path = lambda ln: ln.path or ln.ends

    # lanes drawn on the page itself: their headers are not boxes of the flow, and the lines that part them are not lines of it
    drawn = [_centre(s.box) for s in shapes if s.id in tied]
    past = (min(c[1] for c in drawn), min(c[0] for c in drawn)) if drawn else (0, 0)  # by axis: where the flow's own shapes begin

    def parted(h, axis):
        """A box heads a lane only when a line along an edge of the lane runs on among the flow's shapes: a line of the page, or a rule of the sheet's cells."""
        if len(h) > 3:
            return _ruled_on(page.cells, h[3], axis, past[axis])
        edges = (h[0][axis], h[0][axis] + h[0][2 + axis])
        return any(not any(ln.arrow) and not any(ln.connects) and len(path(ln)) == 2 and abs(ln.ends[0][axis] - ln.ends[1][axis]) <= SAME
                   and min(abs(ln.ends[0][axis] - v) for v in edges) <= NEAR and max(ln.ends[0][1 - axis], ln.ends[1][1 - axis]) > past[axis] for ln in links)

    own = lanes(_page_heads(shapes, tied) + _cell_heads(page.cells, inside), past[1], past[0], parted) if drawn else []
    heading = {i for l in own for i in l.ids}
    shapes = [s for s in shapes if s.id not in heading]
    parting = [ln for ln in links if own and _parts_lanes(ln, own)]
    for l in own:  # a lane runs from line to line where the page draws them along its edges; its header names it
        drawn_at = [ln.ends[0][l.axis] for ln in parting if abs(ln.ends[0][l.axis] - ln.ends[1][l.axis]) <= SAME]
        l.start, l.end = (min((v for v in drawn_at if abs(v - edge) <= NEAR), key=lambda v: abs(v - edge), default=edge) for edge in (l.start, l.end))
    links = [ln for ln in links if not any(ln is p for p in parting)]

    # a group, or a shape on its own, is one node; a bare text no line is tied to is a free text until a line end lands on it
    # a group that holds several shapes lines are tied to is a drawing of many nodes, not one node
    in_group = {}
    for s in shapes:
        if s.group:
            in_group.setdefault(s.group, []).append(s)
    # (shapes of one group that lie over each other are one drawing, however many of them lines are tied to)
    apart = lambda members: any(_between(a.box, b.box) > 0 for a in members for b in members)
    many = {g for g, members in in_group.items() if apart([m for m in members if m.id in tied])}
    alone = lambda s: not s.group or s.group in many
    free = []
    for s in shapes:
        if alone(s) and s.kind == "shape" and s.frame_only and s.text and s.id not in tied:
            # the same text laid exactly over itself is one text
            if not any(_text(f.text) == _text(s.text) and all(abs(u - v) <= SAME for u, v in zip(f.box, s.box)) for f in free):
                free.append(s)
    twice = [s for s in shapes if alone(s) and s.kind == "shape" and s.frame_only and s.text and s.id not in tied and not any(s is f for f in free)]
    grouped = {}
    for s in shapes:
        if not any(s is f for f in free + twice):
            grouped.setdefault(s.id if alone(s) else s.group, []).append(s)
    # shapes laid exactly over each other are one node
    stacks = []
    for members in grouped.values():
        b = _union([m.box for m in members])
        same = next((st for st in stacks if all(abs(u - v) <= SAME for u, v in zip(st[0], b))), None)
        if same:
            same[1].extend(members)
        else:
            stacks.append((b, list(members)))
    nodes, node_of = [], {}
    for _, members in stacks:
        words = sorted((m for m in members if m.text), key=lambda m: (m.box[1], m.box[0]))
        shape = next((SHAPE_NAMES[m.geometry] for m in members if m.geometry in SHAPE_NAMES), "絵" if all(m.kind == "picture" for m in members) else "図形")
        n = Node(box=_union([m.box for m in members]), name="".join(_text(m.text) for m in words), shown=" ".join(_shown(m.text) for m in words), shape=shape, ids={m.id for m in members}, told={m.id for m in words})
        nodes.append(n)
        node_of.update({m.id: n for m in members})
    # a nameless thing no free text is written over, lying inside a named box, is drawn as part of that box (the smallest such box),
    # and a line tied to it is tied to that box; a line tied to a branch, a store of data or the like marks a step of its own
    within = lambda pt, b: b[0] <= pt[0] <= b[0] + b[2] and b[1] <= pt[1] <= b[1] + b[3]
    for n in list(nodes):
        if n.name or (n.ids & tied and n.shape in SHAPE_NAMES.values()) or any(within(_centre(f.box), n.box) for f in free + twice):
            continue
        hosts = [h for h in nodes if h is not n and h.name and within(_centre(n.box), h.box)]
        if hosts:
            host = min(hosts, key=lambda h: h.box[2] * h.box[3])
            host.ids |= n.ids
            node_of.update({i: host for i in n.ids})
            nodes.remove(n)

    spots = []  # boxes of what could not be settled

    def end(ln, k):
        if ln.connects[k] in node_of:
            return node_of[ln.connects[k]], ""
        pt = ln.ends[k]
        near = [n for n in nodes if _to_box(pt, n.box) <= NEAR]
        if len(near) == 1:
            return near[0], BY_POSITION
        if not near:
            texts = [f for f in free if _to_box(pt, f.box) <= NEAR]
            if len(texts) == 1:  # the line points at a bare text: that text is a node
                f = texts[0]
                free.remove(f)
                n = Node(box=f.box, name=_text(f.text), shown=_shown(f.text), shape="文字", ids={f.id}, told={f.id})
                nodes.append(n)
                node_of[f.id] = n
                return n, BY_POSITION
            joined = min((o for o in links if o is not ln), key=lambda o: _to_path(pt, path(o)), default=None)
            if joined is not None and _to_path(pt, path(joined)) <= JOIN:
                return ("joins", joined, k), BY_POSITION
        return OPEN, ""

    def open_end(ln, k, far):
        """Nothing settles this end: ask, with the nearest things as the candidates (not what the line's other end is at)."""
        pt = ln.ends[k]
        # a text laid over a shape stands with that shape, not beside it as a candidate of its own
        apart = [f for f in free if not any(_between(f.box, n.box) == 0 for n in nodes)]
        things = [t for _, _, t in sorted([(_to_box(pt, t.box), j, t) for j, t in enumerate(nodes + apart) if t is not far], key=lambda d: d[:2])[:3]]
        key = f"e{ln.id}{'ab'[k]}"
        shown = [types.SimpleNamespace(text=t.name if isinstance(t, Node) else t.text) for t in things]
        given = answer_to(key, shown, [ln], False)
        if given == "accept" or given and not given[1].get(0):
            return None, ""  # it is tied to nothing, and that is settled
        if given and given[2]:
            t = things[given[2][0] - 1]
            if not isinstance(t, Node):
                free.remove(t)
                t = Node(box=t.box, name=_text(t.text), shown=_shown(t.text), shape="文字", ids={t.id})
                nodes.append(t)
                node_of.update({i: t for i in t.ids})
            return t, ""
        if given:  # words that name none of the candidates
            applied.remove(key)
            counts["new"] -= 1
            refused[key] = "the answer names none of the numbered candidates"
        spot = [pt[0] - 8, pt[1] - 8, 16, 16]
        spots.append(spot)
        asked_spots.append(spot)
        counts["asked"] += 1
        asks.append(dict(key=key, end=k, line=ln, point=pt, things=things))
        return None, UNSETTLED

    edges, pending = [], []
    for ln in links:
        ends = [end(ln, 0), end(ln, 1)]
        for k in (0, 1):
            if ends[k][0] is OPEN:  # asked about once the shapes have their names, so a shape and its name are one candidate
                ends[k] = (None, UNSETTLED)
                pending.append((ln, k))
        edges.append(dict(line=ln, ends=ends, label="", label_mark=""))
    by_line = {id(e["line"]): e for e in edges}
    for e in edges:  # a line that runs into another line goes where that line goes
        for k, (n, mark) in enumerate(e["ends"]):
            if isinstance(n, tuple):
                other = by_line[id(n[1])]["ends"][k][0]
                e["ends"][k] = (other, BY_POSITION) if isinstance(other, Node) else (None, UNSETTLED)
                if not isinstance(other, Node):
                    pt = e["line"].ends[k]
                    spots.append([pt[0] - 8, pt[1] - 8, 16, 16])

    # free texts: one written over a nameless shape, or beside it and on no line, is that shape's name; the others label the nearest line
    def off_line(f):
        c = _centre(f.box)
        return [max(_to_path(c, path(e["line"])) - min(f.box[2], f.box[3]) / 2, 0) for e in edges]

    on_a_line = {id(f) for f in free if min(off_line(f), default=LABEL) <= ON_LINE}

    def together(n, texts):
        """Several texts beside one nameless shape, settled as a whole: each line at the shape takes at most one as its label,
        and at most one is the shape's name. The cheapest way to share them out wins; a close second leaves it open."""
        at = [e for e in edges if any(m is n for m, _ in e["ends"])][:len(LETTERS)]
        if not at or len(texts) > len(at) + 1 or len(texts) > 5:
            return False
        texts = sorted(texts, key=lambda f: (f.box[1], f.box[0]))
        to_line = {(id(f), id(e)): _box_to_path(f.box, path(e["line"])) for f in texts for e in at}
        ways = []
        for named in [None] + texts:
            others = [f for f in texts if f is not named]
            if len(others) > len(at):
                continue
            for picked in itertools.permutations(at, len(others)):
                cost = (_between(named.box, n.box) if named else 0) + sum(to_line[id(f), id(e)] for f, e in zip(others, picked))
                ways.append((cost, named, list(zip(others, picked))))
        ways.sort(key=lambda w: w[0])
        cost, named, labels = ways[0]
        same = lambda w, v: w[1] is v[1] and [id(e) for _, e in w[2]] == [id(e) for _, e in v[2]]
        other = next((w[0] for w in ways[1:] if not same(w, ways[0])), math.inf)
        # sure only when every text also lands, on its own, where the whole put it
        own = lambda f: min([(to_line[id(f), id(e)], id(e)) for e in at] + [(_between(f.box, n.box), None)], key=lambda t: t[0])[1]
        agree = all(own(f) == id(e) for f, e in labels) and (named is None or own(named) is None)
        mark = BY_POSITION if agree and not _close(cost, other) else UNSETTLED
        key = "n" + sorted(n.ids)[0]
        name_is, label_is, unused = _text(named.text) if named else None, {at.index(e): _text(f.text) for f, e in labels}, []
        near = [e for e in edges if not any(e is a for a in at) and min(_box_to_path(f.box, path(e["line"])) for f in texts) <= LABEL]
        asked = at + sorted(near, key=lambda e: min(_box_to_path(f.box, path(e["line"])) for f in texts))[:len(LETTERS) - len(at)]
        if mark == UNSETTLED:
            given = answer_to(key, texts, asked, True)
            if given == "accept":
                mark = ""
            elif given:
                name_is, label_is, mark = given[0], given[1], ""
                unused = [f for k, f in enumerate(texts) if k + 1 not in given[2]]
        if name_is:
            n.name, n.mark = name_is, mark
            n.told = {f.id for f in texts if _text(f.text) in name_is.split()}
        for k, said in label_is.items():
            asked[k]["label"] = " ".join(t for t in (asked[k]["label"], said) if t)
            asked[k]["label_mark"] = mark or asked[k]["label_mark"]
        for f in texts:
            free.remove(f)
        aside.extend(unused)
        if mark == UNSETTLED:
            spots.append(n.box)
            asked_spots.append(n.box)
            counts["asked"] += bool(name_is) + sum(1 for said in label_is.values() if said)
            different = [w for k, w in enumerate(ways) if not any(same(w, v) for v in ways[:k])]
            asks.append(dict(key=key, node=n, texts=texts, lines=asked, ways=[(w[1], w[2]) for w in different[:3]]))
        return True

    for n in [n for n in nodes if not n.name]:
        over = lambda f: n.box[0] <= _centre(f.box)[0] <= n.box[0] + n.box[2] and n.box[1] <= _centre(f.box)[1] <= n.box[1] + n.box[3]
        near_it = [f for f in free if _between(f.box, n.box) <= TOUCH]
        over_shape = lambda fs: len(fs) == len(near_it) or all(_between(f.box, n.box) == 0 and f.box[2] * f.box[3] <= n.box[2] * n.box[3] for f in fs)
        # texts written over the shape and on no line are its name, all of them; failing that, one over it or beside it and on no line
        # (a line that ends at the shape runs under the frame of a text written over it: that text is still the shape's, not the line's)
        leaves = lambda f: all(any(m is n for m, _ in e["ends"]) for e, d in zip(edges, off_line(f)) if d <= ON_LINE)
        written = sorted((f for f in near_it if over(f) and (id(f) not in on_a_line or leaves(f))), key=lambda f: (f.box[1], f.box[0]))
        if written:
            n.shown = " ".join(_shown(f.text) for f in written)
            n.name, n.mark = "".join(_text(f.text) for f in written), BY_POSITION if over_shape(written) else UNSETTLED
            n.told = {f.id for f in written}
            for f in written:
                free.remove(f)
            continue
        if len(near_it) > 1 and together(n, near_it):
            continue
        touching = [f for f in near_it if over(f)] or [f for f in near_it if id(f) not in on_a_line]
        touching.sort(key=lambda f: math.dist(_centre(f.box), _centre(n.box)))
        if touching:
            n.shown = _shown(touching[0].text)
            n.name, n.mark = _text(touching[0].text), UNSETTLED if len(near_it) > 1 else BY_POSITION  # any other text near the shape leaves the name open
            n.told = {touching[0].id}
            if n.mark == UNSETTLED:
                spots.append(n.box)
            free.remove(touching[0])
    for ln, k in pending:
        far = by_line[id(ln)]["ends"][1 - k][0]
        by_line[id(ln)]["ends"][k] = open_end(ln, k, far if isinstance(far, Node) else None)
    # a text written wholly inside a named box that holds no other box is part of that box's name
    inside = lambda b, c: c[0] <= b[0] and c[1] <= b[1] and b[0] + b[2] <= c[0] + c[2] and b[1] + b[3] <= c[1] + c[3]
    leaves = [n for n in nodes if n.name and not any(m is not n and inside(m.box, n.box) for m in nodes)]
    for f in list(free):
        host = min((n for n in leaves if inside(f.box, n.box)), key=lambda n: n.box[2] * n.box[3], default=None)
        if host:
            host.name, host.shown = f"{host.name} {_text(f.text)}", f"{host.shown or host.name}\n{_shown(f.text)}"
            host.told.add(f.id)
            free.remove(f)
    # a label goes to the line its nearest edge is nearest, so that one written beside a line counts from the line however long it is;
    # lines it is about as near to go by its middle, and it is asked about only when that does not settle it either
    for f in list(free):
        by_edge, by_middle = [_box_to_path(f.box, path(e["line"])) for e in edges], off_line(f)
        near = sorted(zip(by_edge, by_middle, range(len(edges))))
        tied_ = [x for x in near if near and _close(near[0][0], x[0])]
        near = [(m, k) for _, m, k in sorted(tied_, key=lambda x: x[1])] + [(d, k) for d, _, k in near[len(tied_):]]
        if near and min(by_edge) <= LABEL:
            open_ = len(tied_) > 1 and _close(near[0][0], near[1][0])
            among, said, to = [edges[k] for _, k in near[:3]], _text(f.text), edges[near[0][1]]
            free.remove(f)
            if open_:
                given = answer_to("t" + f.id, [f], among, False)
                if given and given != "accept":
                    picked = [(among[k], label) for k, label in given[1].items() if label]
                    if not picked:
                        aside.append(f)
                        continue
                    to, said = picked[0]
                open_ = not given
            to["label"] = " ".join(t for t in (to["label"], said) if t)
            if open_:
                to["label_mark"] = UNSETTLED
                spots.append(f.box)
                asked_spots.append(f.box)
                counts["asked"] += 1
                asks.append(dict(key="t" + f.id, node=None, texts=[f], lines=among, ways=[(None, [(f, e)]) for e in among]))
    free += aside
    free = [f for f in free if f.id not in others]

    def run(e):
        """(from, to, marks) in the direction the arrow points."""
        (a, ma), (b, mb) = e["ends"]
        head, tail = e["line"].arrow
        return (b, a, mb, ma) if head and not tail else (a, b, ma, mb)

    has_arrow = lambda e: any(e["line"].arrow)
    sign = lambda e: "……" if not has_arrow(e) else "⇢⇠" if e["line"].dashed else "→←"  # (leaving, arriving)
    seq = [e for e in edges if not e["line"].dashed and has_arrow(e) and all(n for n, _ in e["ends"])]
    rest = [e for e in edges if e not in seq]
    steps = []
    for e in seq:
        for n in run(e)[:2]:
            if not any(n is s for s in steps):
                steps.append(n)
    pos = lambda n: (n.box[0], n.box[1])
    out_of = {id(n): sorted([e for e in seq if run(e)[0] is n], key=lambda e: pos(run(e)[1])) for n in steps}
    order = []

    def walk(n):
        if not any(n is o for o in order):
            order.append(n)
            for e in out_of[id(n)]:
                walk(run(e)[1])

    for n in sorted([n for n in steps if not any(run(e)[1] is n for e in seq)], key=pos) + sorted(steps, key=pos):
        walk(n)
    no = {id(n): k + 1 for k, n in enumerate(order)}
    laid = [(b, t, ()) for b, t in page.backdrop_texts] if nodes else []
    bands = lanes(laid, min((_centre(n.box)[0] for n in nodes), default=0), min((_centre(n.box)[1] for n in nodes), default=0)) + own
    inner = [l for l in bands if not any(o.within is l for o in bands)]  # a lane that others are within is said through them

    def lane(n):
        """【column｜row】, each only when the page has lanes that way."""
        c = _centre(n.box)
        got = [next((l.name for l in inner if l.axis == want and l.start <= c[want] <= l.end), "レーンの外") for want in (0, 1) if any(l.axis == want for l in inner)]
        return f"【{'｜'.join(got)}】" if got else ""

    def lanes_of(n):
        """[(where it starts, name)] of the lanes a node is in, the outermost first. With lanes both ways, the column and the row as one lane."""
        ways = {l.axis for l in bands}
        if len(ways) != 1:
            return [] if not ways or "レーンの外" in lane(n) else [(0, lane(n).strip("【】"))]
        c = _centre(n.box)[ways.pop()]
        held = [l for l in bands if l.start <= c <= l.end]
        l, chain = next((l for l in held if not any(o.within is l for o in held)), None), []
        while l is not None:
            chain, l = [(l.start, l.name)] + chain, l.within
        return chain

    def name(n, mark=""):
        if n is None:
            return UNSETTLED if mark == UNSETTLED else "（相手なし）"
        text = (n.shown if _text(n.shown) == n.name else n.name) or f"{NAMELESS[0]}（名前のない{n.shape}）{NAMELESS[1]}"
        return text + (n.mark or mark)

    on_step = lambda n: any(n is o for o in order)
    reached = [n for e in edges for n, _ in e["ends"] if isinstance(n, Node)]
    unlinked = sorted((n for n in nodes if n.name and not any(n is r for r in reached) and not (n.told and n.told <= others)), key=lambda n: (n.box[1], n.box[0]))
    def questions():
        out = []
        for q in asks:
            if "end" in q:  # a line end that reaches nothing
                things, pt, e = q["things"], q["point"], by_line[id(q["line"])]
                called = lambda t: name(t) if isinstance(t, Node) else _text(t.text)
                far = e["ends"][1 - q["end"]]
                out.append(dict(key=q["key"], question=f"「{name(*far)}」から出ている線 A の、青い A の付いた端は、どれにつながっていますか。", box=_union([t.box for t in things] + [[pt[0] - 6, pt[1] - 6, 12, 12]]),
                                write="合うものがなければ、同じ書き方で書く。例: A=2。どれにもつながっていなければ A=- とする。",
                                options=[dict(says="いまのまま（どれにもつながっていない）", value="A=-")] + [dict(says=f"線 A の端 = {k + 1}「{called(t)}」", value=f"A={k + 1}") for k, t in enumerate(things)],
                                texts={str(k + 1): called(t) for k, t in enumerate(things)},
                                lines={"A": f"もう片方の端は {name(*far)}"},
                                marks=[(str(k + 1), list(t.box)) for k, t in enumerate(things)] + [("A", list(_along(path(q["line"])[::1 if q["end"] == 0 else -1], 14)))]))
                continue
            n, texts, at = q["node"], q["texts"], q["lines"]
            ends = [next((k for k in (0, 1) if e["ends"][k][0] is n), 0) for e in at]
            if n is not None:  # where the line leaves the node; a line that only passes by, where it is nearest the texts
                c = _centre(_union([f.box for f in texts]))
                points = [_along(path(e["line"]) if k == 0 else path(e["line"])[::-1], 14) if any(m is n for m, _ in e["ends"]) else _nearest_on(path(e["line"]), c)
                          for e, k in zip(at, ends)]
            else:
                points = [_nearest_on(path(e["line"]), _centre(texts[0].box)) for e in at]
            says = lambda f: f"{texts.index(f) + 1}「{_text(f.text)}」"

            def way(w):
                named, labels = w
                value = ([f"name={texts.index(named) + 1}"] if named else []) + [f"{LETTERS[at.index(e)]}={texts.index(f) + 1}" for f, e in sorted(labels, key=lambda l: at.index(l[1]))]
                told = ([f"箱の名前 = {says(named)}"] if named else []) + [f"線 {LETTERS[at.index(e)]} のラベル = {says(f)}" for f, e in sorted(labels, key=lambda l: at.index(l[1]))]
                return dict(says="、".join(told) or "どれも使わない", value=" ".join(value))

            options = [way(w) for w in q["ways"]]
            options[0]["says"] = "いまのまま（" + options[0]["says"] + "）"
            if n is not None:
                before = [name(run(e)[0]) for e in at if run(e)[1] is n and run(e)[0] is not n]
                where = f"「{before[0]}」の次の" if before else ""
                ask = f"{where}名前のない{n.shape}のそばに文字が {len(texts)} つあります。どれが箱の名前で、どれが線のラベルですか。"
                write = "合うものがなければ、同じ書き方で書く。例: name=1 A=2。番号は絵の文字、英字は絵の線。使わないものは書かないか A=- とする。絵にあってファイルにない文字は name=その文字 と書く。"
            else:
                near = [m for e in at for m in run(e) if isinstance(m, Node) and m.name]
                by = min(near, key=lambda m: _between(m.box, texts[0].box), default=None)
                ask = f"「{_text(texts[0].text)}」" + (f"（「{name(by)}」のそば）" if by else "") + "は、どの線のラベルですか。"
                write = "合うものがなければ、同じ書き方で書く。例: B=1。どの線のものでもなければ A=- とする。"
            boxes = ([n.box] if n is not None else []) + [f.box for f in texts] + [[pt[0] - 6, pt[1] - 6, 12, 12] for pt in points]
            out.append(dict(key=q["key"], question=ask, box=_union(boxes), write=write, options=options,
                            texts={str(k + 1): _text(f.text) for k, f in enumerate(texts)},
                            lines={LETTERS[k]: f"{name(run(e)[0])} {sign(e)[0]} {name(run(e)[1])}" for k, e in enumerate(at)},
                            marks=[(str(k + 1), list(f.box)) for k, f in enumerate(texts)] + [(LETTERS[k], list(pt)) for k, pt in enumerate(points)]))
        return out

    def done(md, body):
        unsettled = body.count(UNSETTLED)
        def clean(v, open_=""):  # the marks are counted, not written; a question shows ？ where it asks
            if isinstance(v, str):
                v = v.replace(BY_POSITION, "").replace(UNSETTLED, open_)
                return v.replace(NAMELESS[0], "").replace(NAMELESS[1], "") if open_ else re.sub(f"{NAMELESS[0]}.*?{NAMELESS[1]}", "", v).rstrip() if NAMELESS[0] in v else v
            if isinstance(v, dict):
                return {k: clean(x, open_) for k, x in v.items()}
            return [clean(x, open_) for x in v] if isinstance(v, list) else v
        return Flow(structure=_structure(bands, parting, nodes, edges, run, lane, name, {s.id: s for s in page.shapes if s.id not in hidden}, free), lines=clean(md), steps=len(order), by_position=body.count(BY_POSITION), unsettled=unsettled, boxes=spots, asks=clean(questions(), "？"), applied=applied,
                    refused=refused, other_unsettled=max(0, unsettled - counts["asked"]), not_in_file=counts["new"],
                    other_boxes=[b for b in spots if not any(b is a for a in asked_spots)])

    md, aside, unseen = [], [], []  # aside: labels of the lines not written; unseen: what those lines would have said, for the count
    loose = lambda: ["", "  \n".join(aside + [cut(_text(f.text), 40) for f in free])] if aside or free else []  # the file's texts that no box or line holds
    if (form or "mermaid") == "mermaid":
        drawn = order + [n for n in nodes if not on_step(n) and any(n is r for r in reached)] + unlinked
        chart, aside, unseen = _mermaid(drawn, edges, run, has_arrow, name, lanes_of)
        md += chart
        key, shown_by = {id(n): f"n{k + 1}" for k, n in enumerate(drawn)}, {}
        by_id = {s.id: s for s in page.shapes if s.id not in hidden}
        for n in drawn:  # the chart keeps no symbol: say which boxes carry the same image, so that one look at the image tells them all
            for name_ in sorted({by_id[i].image for i in n.ids if i in by_id and by_id[i].image}):
                shown_by.setdefault(name_, []).append(key[id(n)])
        if shown_by:
            md += ["", "箱に付いている絵（同じ名前は同じ絵。絵は images フォルダにある）: " + "、".join(f"{k}（{' '.join(v)}）" for k, v in sorted(shown_by.items()))]
        md += loose()
        return done(md, "\n".join(md + unseen))
    apart, under = [e for e in rest if not on_step(run(e)[0]) and not on_step(run(e)[1])], []

    def write(other, e, line):
        """A line of the steps; one that would name a box the file does not have is kept out of the text."""
        if other is None:
            unseen.append(line)
            aside.extend([e["label"]] if e["label"] else [])
        else:
            md.append(line)

    def beyond(x, depth, seen):
        """The lines that go on from a box that is not a step, written under the step that reaches it."""
        for e in apart:
            a, b, ma, mb = run(e)
            if any(e is s for s in seen) or not (a is x or b is x):
                continue
            under.append(e)
            other, mark, k = (b, mb, 0) if a is x else (a, ma, 1)
            write(other, e, f"{'  ' * depth}   - {sign(e)[k]} {name(other, mark)}" + (f"（{e['label']}{e['label_mark']}）" if e["label"] else ""))
            if isinstance(other, Node):
                beyond(other, depth + 1, seen + [e])

    for n in order:
        md.append(f"{no[id(n)]}. {lane(n)}{name(n)}")
        nexts = out_of[id(n)]
        plain = len(nexts) == 1 and not nexts[0]["label"] and no[id(run(nexts[0])[1])] == no[id(n)] + 1 and not run(nexts[0])[3]
        if not plain:
            for e in nexts:
                label = e["label"] + e["label_mark"] + " " if e["label"] else ""
                md.append(f"   - {label}→ {no[id(run(e)[1])]} へ{run(e)[3]}")
        for e in rest:
            a, b, ma, mb = run(e)
            label = f"（{e['label']}{e['label_mark']}）" if e["label"] else ""
            if a is n:
                write(b, e, f"   - {sign(e)[0]} {name(b, mb)}{label}{ma}")
            elif b is n:
                write(a, e, f"   - {sign(e)[1]} {name(a, ma)}{label}{mb}")
            other = b if a is n else a if b is n else None
            if isinstance(other, Node) and not on_step(other):
                beyond(other, 1, [e])
    apart = [e for e in apart if not any(e is u for u in under)]
    for e in [e for e in apart if None in run(e)[:2]]:
        write(None, e, f"- {name(run(e)[0], run(e)[2])} {sign(e)[0]} {name(run(e)[1], run(e)[3])}" + (f"（{e['label']}{e['label_mark']}）" if e["label"] else ""))
    apart = [e for e in apart if None not in run(e)[:2]]
    if apart:
        md += ["", "手順につながらない線:"]
        md += [f"- {name(run(e)[0], run(e)[2])} {sign(e)[0]} {name(run(e)[1], run(e)[3])}" + (f"（{e['label']}{e['label_mark']}）" if e["label"] else "") for e in apart]
    if unlinked:
        md += ["", "線につながっていない箱: " + "、".join(lane(n) + name(n) for n in unlinked)]
    md += loose()
    md += ["", "→ ← は実線の矢印、⇢ ⇠ は点線の矢印の向き、… は矢印のない線。"]
    return done(md, "\n".join(md[:-1] + unseen))
