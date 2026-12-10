"""How areas and a person's boxes are marked on a page's picture: one color for each kind, the same in areas.png,
drawn.png and areas.html. An area is a thin frame with its number in the kind's color, and "?" after the number when a
doubt is left on it. A person's box is a thick frame with its letter in white on the kind's color; a box the person left
without a kind is dashed, and a box over what is not to be written is gray. A box that is a note on another box or area
has a solid arrow to it in its own color; one to be written apart and referred to from it, a dashed arrow."""
from .place import KINDS

UNSURE = "?"  # a box whose kind the person left open
OMIT = "omit"  # a box over what need not be written at all
COLORS = dict(title="#DC2626", text="#2563EB", table="#059669", form="#0891B2", figure="#9333EA", flow="#EA580C",
              image="#DB2777", note="#CA8A04", other="#4B5563")
COLORS[OMIT] = "#94A3B8"
COLORS[UNSURE] = "#111827"
NAMES = dict(KINDS, **{OMIT: "除外", UNSURE: "わからない"})
WHITE = (255, 255, 255)


def rgb(kind):
    h = COLORS.get(kind, COLORS["other"])
    return tuple(int(h[i:i + 2], 16) for i in (1, 3, 5))


def area(c, box, n, kind, doubtful=False, hint=False):
    """box: the area's box padded as it is to be framed; hint: only where areas.json named it, nothing was found there."""
    color = rgb(kind)
    c.frame(box, color, width=3, dashed=hint)
    c.text(box[0] + 3, box[1] + 3, f"{n}?" if doubtful else str(n), color, dot=2, back=WHITE)


def person(c, box, letter, kind):
    color = rgb(kind)
    c.frame(box, color, width=6, dashed=kind == UNSURE)
    c.text(box[0] + 4, box[1] + 4, letter, WHITE, dot=3, back=color)


def link(c, start, end, kind, rel):
    """An arrow from a person's box to the box or area it is a note on (solid) or is referred to from (dashed)."""
    c.arrow(start, end, rgb(kind), width=4, dashed=rel == "refer")
