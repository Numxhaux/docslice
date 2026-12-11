"""What a format reader hands over: one page's contents, each with its place on the page and what the file records of it.

Boxes are [x, y, width, height] in CSS pixels (96 per inch) from the page's top left.
Text carries the marks `marked` writes: ~~struck through~~, <sup>raised</sup>, <sub>lowered</sub>.
"""
import re
from dataclasses import dataclass, field

STRUCK, RAISED, LOWERED = "strike", "sup", "sub"
_MARK = re.compile(r"~~|</?su[pb]>")


def marked(runs):
    """The text of runs [(text, {STRUCK, RAISED, LOWERED})], each mark written around the runs it covers. Spaces stay outside a mark."""
    out = []
    for line in _lines(runs):
        text = ""
        for struck, group in _spans(line, lambda m: STRUCK in m):
            inner = ""
            for place, part in _spans(group, lambda m: RAISED if RAISED in m else LOWERED if LOWERED in m else None):
                inner += _wrap("".join(t for t, _ in part), f"<{place}>", f"</{place}>") if place else "".join(t for t, _ in part)
            text += _wrap(inner, "~~", "~~") if struck else inner
        out.append(text)
    return "\n".join(out)


def unmarked(text):
    """The text without the marks `marked` writes."""
    return _MARK.sub("", text or "")


def cut(text, n):
    """The first n characters of the text, the marks not counted, each mark left open closed at the end.
    A closing mark with nothing open for it is kept as it is; a text that fits is returned as it is."""
    if len(unmarked(text)) <= n:
        return text
    out, kept, open_ = [], 0, []
    for piece in re.split(f"({_MARK.pattern})", text):
        if kept >= n:
            break
        if _MARK.fullmatch(piece):
            closes = piece == "~~" or piece.startswith("</")
            if closes and open_ and open_[-1] == piece.replace("</", "<"):
                open_.pop()
            elif not piece.startswith("</"):
                open_.append(piece)
        else:
            piece = piece[:n - kept]
            kept += len(piece)
        out.append(piece)
    return "".join(out) + "".join("~~" if m == "~~" else m.replace("<", "</") for m in reversed(open_))


def _lines(runs):
    line, out = [], []
    for t, m in runs:
        parts = t.split("\n")
        for k, piece in enumerate(parts):
            if k:
                out.append(line)
                line = []
            if piece:
                line.append((piece, frozenset(m)))
    return out + [line]


def _spans(runs, key):
    out = []
    for t, m in runs:
        k = key(m)
        if out and out[-1][0] == k:
            out[-1][1].append((t, m))
        else:
            out.append((k, [(t, m)]))
    return out


def _wrap(text, start, end):
    core = text.strip()
    if not core:
        return text
    lead, trail = text[:len(text) - len(text.lstrip())], text[len(text.rstrip()):]
    return f"{lead}{start}{core}{end}{trail}"


@dataclass
class Paragraph:
    frame: list  # box of the text frame that holds it
    text: str
    level: int = 0
    owner: str | None = None  # id of the shape that holds it


@dataclass
class Table:
    box: list
    rows: list  # rows of cell texts, as the file has them
    id: str | None = None


@dataclass
class Shape:
    id: str
    box: list
    kind: str  # "shape" | "picture" (a picture, or a frame whose contents are not read: a chart, a diagram)
    text: str = ""
    geometry: str | None = None
    frame_only: bool = False  # holds text and draws nothing of its own
    group: str | None = None  # id of the outermost group it is in
    image: str | None = None  # for a picture: the name of the image file it shows; the same name is the same image
    shows: str | None = None  # for a linked picture: the range of cells it shows, with its sheet's page number (p2「素材」の $5:$5)
    turned: list | None = None  # the box it covers on the page once turned by its rotation; None when it is not turned


@dataclass
class Line:
    id: str
    box: list
    ends: list  # [(x, y), (x, y)], start then end
    path: list = field(default_factory=list)  # the points it runs through, start to end; empty means straight between the ends
    connects: list = field(default_factory=lambda: [None, None])  # shape ids the file ties each end to
    dashed: bool = False
    arrow: tuple = (False, False)  # (at start, at end)
    group: str | None = None


@dataclass
class Cells:
    """A worksheet's cells. Rows and columns count from 0; a merged cell is known by its top left cell."""
    name: str
    text: dict  # {(row, column): text} of the cells that have text; a date is written as the sheet shows it
    border: dict  # {(row, column): {side: style}} for the sides the cell rules
    merged: dict  # {top left: bottom right}
    xs: list  # left edge of each column, then the right edge of the last
    ys: list  # top edge of each row, then the bottom edge of the last
    hidden: bool = False

    def __post_init__(self):
        self.anchor = {(r, c): a for a, (r2, c2) in self.merged.items() for r in range(a[0], r2 + 1) for c in range(a[1], c2 + 1)}

    def has(self, r, c, side):
        """True if a border line is drawn on that side of the cell, by the cell or by its neighbour."""
        other, dr, dc = dict(left=("right", 0, -1), right=("left", 0, 1), top=("bottom", -1, 0), bottom=("top", 1, 0))[side]
        return side in self.border.get((r, c), {}) or other in self.border.get((r + dr, c + dc), {})

    def extent(self, r, c):
        """(r1, c1, r2, c2) of the merged cell that holds the cell, or of the cell itself."""
        a = self.anchor.get((r, c))
        return (*a, *self.merged[a]) if a else (r, c, r, c)

    def boxed(self, r, c):
        """True if the cell (a merged cell as a whole) is ruled on all four sides."""
        r1, c1, r2, c2 = self.extent(r, c)
        return (all(self.has(r1, k, "top") and self.has(r2, k, "bottom") for k in range(c1, c2 + 1))
                and all(self.has(k, c1, "left") and self.has(k, c2, "right") for k in range(r1, r2 + 1)))

    def box(self, r1, c1, r2, c2):
        c2, r2 = min(c2, len(self.xs) - 2), min(r2, len(self.ys) - 2)  # a merge can run past the cells in use
        c1, r1 = min(c1, c2), min(r1, r2)
        return [self.xs[c1], self.ys[r1], self.xs[c2 + 1] - self.xs[c1], self.ys[r2 + 1] - self.ys[r1]]


@dataclass
class Page:
    number: int
    width: float
    height: float
    paragraphs: list = field(default_factory=list)
    tables: list = field(default_factory=list)
    shapes: list = field(default_factory=list)
    lines: list = field(default_factory=list)
    page_number_boxes: list = field(default_factory=list)  # frames the file marks as holding the page number
    backdrop: list = field(default_factory=list)  # boxes of what comes from a layout shared by other pages
    backdrop_texts: list = field(default_factory=list)  # [(box, text)] of the text among it
    cells: Cells | None = None  # a worksheet: the shapes and lines then lie over these cells
    name: str = ""  # a sheet's name
