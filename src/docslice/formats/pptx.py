"""PowerPoint: a slide's materials, read from its XML. Nothing here interprets them."""
import math
import posixpath
import xml.etree.ElementTree as ET
import zipfile

from ..materials import LOWERED, RAISED, STRUCK, Line, Page, Paragraph, Shape, Table, marked

A = "{http://schemas.openxmlformats.org/drawingml/2006/main}"
P = "{http://schemas.openxmlformats.org/presentationml/2006/main}"
R = "{http://schemas.openxmlformats.org/officeDocument/2006/relationships}"
EMU = 9525.0  # EMU per CSS pixel
LINE_GEOMETRIES = ("line", "straightConnector1")


def _local(el):
    return el.tag.rsplit("}", 1)[-1]


def _child(el, name):
    if el is None:
        return None
    return next((c for c in el if _local(c) == name), None)


def _rels(z, part):
    folder, name = posixpath.split(part)
    path = f"{folder}/_rels/{name}.rels"
    out = {}
    if path in z.namelist():
        for r in ET.fromstring(z.read(path)):
            if r.get("TargetMode") == "External":
                continue
            t = r.get("Target")
            out[r.get("Id")] = (r.get("Type").rsplit("/", 1)[-1], t[1:] if t.startswith("/") else posixpath.normpath(posixpath.join(folder, t)))
    return out


class _Map:
    """EMU to pixels; a group nests one inside another."""

    def __init__(self, sx=1 / EMU, sy=1 / EMU, tx=0.0, ty=0.0):
        self.sx, self.sy, self.tx, self.ty = sx, sy, tx, ty

    def box(self, xfrm):
        off, ext = _child(xfrm, "off"), _child(xfrm, "ext")
        if off is None or ext is None:
            return None
        return [self.tx + int(off.get("x")) * self.sx, self.ty + int(off.get("y")) * self.sy, int(ext.get("cx")) * self.sx, int(ext.get("cy")) * self.sy]

    def inside(self, xfrm, box):
        off, ext = _child(xfrm, "chOff"), _child(xfrm, "chExt")
        if off is None or ext is None:
            return self
        sx, sy = box[2] / (int(ext.get("cx")) or 1), box[3] / (int(ext.get("cy")) or 1)
        return _Map(sx, sy, box[0] - int(off.get("x")) * sx, box[1] - int(off.get("y")) * sy)


def _slide_parts(z, number):
    pres = ET.fromstring(z.read("ppt/presentation.xml"))
    rels = _rels(z, "ppt/presentation.xml")
    ids = [s.get(R + "id") for s in _child(pres, "sldIdLst")]
    if not 1 <= number <= len(ids):
        raise SystemExit(f"no slide {number}: the file has {len(ids)}")
    slide = rels[ids[number - 1]][1]
    layout = next((t for ty, t in _rels(z, slide).values() if ty == "slideLayout"), None)
    master = next((t for ty, t in _rels(z, layout).values() if ty == "slideMaster"), None) if layout else None
    size = _child(pres, "sldSz")
    return slide, layout, master, int(size.get("cx")) / EMU, int(size.get("cy")) / EMU


def count(path):
    with zipfile.ZipFile(path) as z:
        return len(_child(ET.fromstring(z.read("ppt/presentation.xml")), "sldIdLst"))


def _paragraphs(tx):
    """[(text, level, is the page-number field)] for the paragraphs that have text. The text carries the marks of `marked`."""
    out = []
    styles = _child(tx, "lstStyle")
    for p in tx.findall(A + "p"):
        runs, number = [], False
        ppr = _child(p, "pPr")
        level = int(ppr.get("lvl", 0)) if ppr is not None else 0
        lvl = _child(styles, f"lvl{level + 1}pPr") if styles is not None else None
        base = _marks(_child(lvl, "defRPr") if lvl is not None else None, frozenset())
        for r in p:
            n = _local(r)
            if n in ("r", "fld"):
                t = _child(r, "t")
                runs.append(((t.text or "") if t is not None else "", _marks(_child(r, "rPr"), base)))
                number = number or (n == "fld" and r.get("type") == "slidenum")
            elif n == "br":
                runs.append(("\n", frozenset()))
        text = marked(runs)
        if text.strip():
            out.append((text.strip(), level, number))
    return out


def _marks(rpr, base):
    """The marks a run's properties set, over those it inherits."""
    if rpr is None:
        return base
    out = set(base)
    strike = rpr.get("strike")
    if strike is not None:
        out.discard(STRUCK)
        if strike != "noStrike":
            out.add(STRUCK)
    shift = rpr.get("baseline")
    if shift is not None:
        out -= {RAISED, LOWERED}
        if int(shift) > 0:
            out.add(RAISED)
        elif int(shift) < 0:
            out.add(LOWERED)
    return frozenset(out)


def _placeholder(el):
    return el.find(f"{P}nvSpPr/{P}nvPr/{P}ph") if _local(el) == "sp" else None


def _ident(el):
    c = _child(el[0], "cNvPr") if len(el) else None
    return c.get("id") if c is not None else None


def _path(box, xfrm, geometry, adjust):
    """The points a line runs through, start to end, after its flips and rotation."""
    x, y, w, h = box
    a = lambda k: adjust.get(k, 0.5)
    bends = {"bentConnector2": [(0, 0), (w, 0), (w, h)],
             "bentConnector3": [(0, 0), (a("adj1") * w, 0), (a("adj1") * w, h), (w, h)],
             "bentConnector4": [(0, 0), (a("adj1") * w, 0), (a("adj1") * w, a("adj2") * h), (w, a("adj2") * h), (w, h)]}
    rad = math.radians(int(xfrm.get("rot", 0)) / 60000)
    out = []
    for px, py in bends.get(geometry, [(0, 0), (w, h)]):
        if xfrm.get("flipH") == "1":
            px = w - px
        if xfrm.get("flipV") == "1":
            py = h - py
        dx, dy = px - w / 2, py - h / 2
        out.append((x + w / 2 + dx * math.cos(rad) - dy * math.sin(rad), y + h / 2 + dx * math.sin(rad) + dy * math.cos(rad)))
    return out


def _turned(box, xfrm):
    """The box a shape covers once turned by its rotation, about its centre; None when the turn leaves the box as it is."""
    rad = math.radians(int(xfrm.get("rot", 0)) / 60000) if xfrm is not None else 0
    if not rad or math.sin(rad) == 0:
        return None
    c, s = abs(math.cos(rad)), abs(math.sin(rad))
    w, h = box[2] * c + box[3] * s, box[2] * s + box[3] * c
    cx, cy = box[0] + box[2] / 2, box[1] + box[3] / 2
    return [cx - w / 2, cy - h / 2, w, h]


def image(path, name):
    """The bytes of an image file of the presentation, by the name Shape.image gives; None when there is none."""
    with zipfile.ZipFile(path) as z:
        full = "ppt/media/" + posixpath.basename(name)
        return z.read(full) if full in z.namelist() else None


def page(path, number):
    with zipfile.ZipFile(path) as z:
        slide, layout, master, width, height = _slide_parts(z, number)
        tree = ET.fromstring(z.read(slide)).find(f".//{P}spTree")
        images = {rid: posixpath.basename(target) for rid, (kind, target) in _rels(z, slide).items() if kind == "image"}
        above = [ET.fromstring(z.read(p)).find(f".//{P}spTree") for p in (layout, master) if p]
    pg = Page(number=number, width=width, height=height)

    def inherited(ph):
        """A placeholder with no position of its own takes the layout's, then the master's."""
        for t in above:
            for cand in t:
                cp = _placeholder(cand)
                if cp is None:
                    continue
                if (ph.get("idx") and cp.get("idx") == ph.get("idx")) or cp.get("type", "body") == ph.get("type", "body"):
                    xf = _child(_child(cand, "spPr"), "xfrm")
                    box = _Map().box(xf) if xf is not None else None
                    if box:
                        return box
        return None

    def walk(el, m, top):
        n = _local(el)
        if n == "grpSp":
            xf = _child(_child(el, "grpSpPr"), "xfrm")
            box = m.box(xf) if xf is not None else None
            if box is None:
                return
            inner = m.inside(xf, box)
            for c in el:
                walk(c, inner, top or _ident(el))
            return
        if n not in ("sp", "cxnSp", "pic", "graphicFrame"):
            return
        ident = _ident(el)
        if n == "graphicFrame":
            xf = _child(el, "xfrm")
            box = m.box(xf) if xf is not None else None
            if box is None:
                return
            tbl = el.find(f".//{A}tbl")
            if tbl is not None:
                rows = [[" ".join(t for t, _, _ in _paragraphs(_child(tc, "txBody"))) if _child(tc, "txBody") is not None else ""
                         for tc in tr.findall(A + "tc")] for tr in tbl.findall(A + "tr")]
                pg.tables.append(Table(box=box, rows=rows, id=ident))
            else:
                pg.shapes.append(Shape(id=ident, box=box, kind="picture", group=top))
            return
        sp = _child(el, "spPr")
        xf = _child(sp, "xfrm")
        ph = _placeholder(el)
        box = m.box(xf) if xf is not None else (inherited(ph) if ph is not None else None)
        if box is None:
            return
        geom = _child(sp, "prstGeom")
        geometry = geom.get("prst") if geom is not None else ("custom" if _child(sp, "custGeom") is not None else None)
        if n == "pic":
            blip = el.find(f".//{A}blip")
            pg.shapes.append(Shape(id=ident, box=box, turned=_turned(box, xf), kind="picture", group=top, image=images.get(blip.get(R + "embed")) if blip is not None else None))
            return
        if xf is not None and (n == "cxnSp" or geometry in LINE_GEOMETRIES):
            ln = _child(sp, "ln")
            dash = _child(ln, "prstDash")
            tip = lambda k: _child(ln, k) is not None and _child(ln, k).get("type", "none") != "none"
            st, en = el.find(f".//{A}stCxn"), el.find(f".//{A}endCxn")
            adjust = {gd.get("name"): int(gd.get("fmla").split()[1]) / 100000 for gd in geom.iter(A + "gd")} if geom is not None else {}
            path = _path(box, xf, geometry, adjust)
            pg.lines.append(Line(id=ident, box=box, ends=[path[0], path[-1]], path=path, group=top,
                                 connects=[st.get("id") if st is not None else None, en.get("id") if en is not None else None],
                                 dashed=dash is not None and dash.get("val") != "solid", arrow=(tip("headEnd"), tip("tailEnd"))))
            return
        tx = _child(el, "txBody")
        paras = _paragraphs(tx) if tx is not None else []
        text = "\n".join(t for t, _, _ in paras)
        number_frame = (ph is not None and ph.get("type") == "sldNum") or (bool(paras) and all(num for _, _, num in paras))
        if number_frame:
            pg.page_number_boxes.append(box)
            return
        if ph is not None and not paras:
            return  # an empty placeholder draws nothing
        style = _child(el, "style")
        ref = lambda k: _child(style, k) is not None and _child(style, k).get("idx", "0") != "0"
        paint = lambda holder: any(_child(holder, k) is not None for k in ("solidFill", "gradFill", "blipFill", "pattFill"))
        ln = _child(sp, "ln")
        filled = paint(sp) or _child(sp, "noFill") is None and ref("fillRef")
        outlined = paint(ln) or _child(ln, "noFill") is None and ref("lnRef")
        pg.shapes.append(Shape(id=ident, box=box, turned=_turned(box, xf), kind="shape", text=text, geometry=geometry, group=top,
                               frame_only=bool(text) and (not filled and not outlined or ph is not None and geometry is None)))
        pg.paragraphs += [Paragraph(frame=box, text=t, level=lvl, owner=ident) for t, lvl, _ in paras]

    for el in tree:
        walk(el, _Map(), None)
    def backdrop_text(el, m):
        if _local(el) == "grpSp":
            xf = _child(_child(el, "grpSpPr"), "xfrm")
            box = m.box(xf) if xf is not None else None
            if box:
                for c in el:
                    backdrop_text(c, m.inside(xf, box))
        elif _local(el) == "sp" and _placeholder(el) is None:
            xf = _child(_child(el, "spPr"), "xfrm")
            box = m.box(xf) if xf is not None else None
            tx = _child(el, "txBody")
            text = "".join(t for t, _, _ in _paragraphs(tx)) if tx is not None else ""
            if box and text:
                pg.backdrop_texts.append((box, text))

    for t in above:
        for el in t:
            backdrop_text(el, _Map())
    for t in above:
        for el in t:
            if _local(el) not in ("sp", "cxnSp", "pic", "grpSp", "graphicFrame") or _placeholder(el) is not None:
                continue
            xf = el.find(f".//{A}xfrm")
            box = _Map().box(xf) if xf is not None else None
            if box:
                pg.backdrop.append([box[0], box[1], max(box[2], 1), max(box[3], 1)])
    return pg
