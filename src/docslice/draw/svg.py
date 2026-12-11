"""Draws a sheet (or a slide) as SVG from the file's XML alone. Cells, borders, fills and plain shapes; a chart is left as a marked hole."""
import base64
import collections
import math
import posixpath
import re
import unicodedata
import xml.etree.ElementTree as ET
import zipfile
from xml.sax.saxutils import escape

from ..formats.xlsx import LINKED, anchors as drawing_anchors, linked_range

A = "http://schemas.openxmlformats.org/drawingml/2006/main"
P = "http://schemas.openxmlformats.org/presentationml/2006/main"
R = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
X = "http://schemas.openxmlformats.org/spreadsheetml/2006/main"
EMU = 9525.0
PT = 96 / 72
BOLD = ' font-weight="bold"'
BOXES = []  # (kind, x, y, w, h) of everything drawn, in px
FONT = "'MS PGothic','Hiragino Kaku Gothic ProN','Hiragino Sans','Noto Sans CJK JP',sans-serif"
MIME = {"png": "image/png", "jpeg": "image/jpeg", "jpg": "image/jpeg", "gif": "image/gif",
        "svg": "image/svg+xml", "bmp": "image/bmp"}


def a(t):
    return "{%s}%s" % (A, t)


def local(e):
    return e.tag.rsplit("}", 1)[-1]


def child(e, name):
    if e is None:
        return None
    for c in e:
        if local(c) == name:
            return c
    return None


def rels(z, part):
    d, f = posixpath.split(part)
    rp = f"{d}/_rels/{f}.rels"
    out = {}
    if rp in z.namelist():
        for r in ET.fromstring(z.read(rp)):
            if r.get("TargetMode") == "External":
                continue
            t = r.get("Target")
            t = t[1:] if t.startswith("/") else posixpath.normpath(posixpath.join(d, t))
            out[r.get("Id")] = (r.get("Type").rsplit("/", 1)[-1], t)
    return out


def theme_colors(z, path):
    m = {}
    cs = ET.fromstring(z.read(path)).find(f".//{a('clrScheme')}")
    for c in cs:
        v = c[0]
        m[local(c)] = v.get("val") if local(v) == "srgbClr" else v.get("lastClr")
    m.update(tx1=m["dk1"], bg1=m["lt1"], tx2=m["dk2"], bg2=m["lt2"])
    return m


def adjust(rgb, mods):
    r, g, b = [int(rgb[i:i + 2], 16) for i in (0, 2, 4)]
    for k, v in mods:
        if k in ("lumMod", "shade"):
            r, g, b = r * v, g * v, b * v
        elif k == "lumOff":
            r, g, b = r + 255 * v, g + 255 * v, b + 255 * v
        elif k == "tint":
            r, g, b = [x + (255 - x) * (1 - v) for x in (r, g, b)]
    return "#%02X%02X%02X" % tuple(max(0, min(255, round(x))) for x in (r, g, b))


def color(el, th):
    """el holds an srgbClr / schemeClr / sysClr / prstClr child."""
    if el is None:
        return None
    for c in el:
        n = local(c)
        if n == "srgbClr":
            rgb = c.get("val")
        elif n == "schemeClr":
            rgb = th.get(c.get("val"), "000000")
        elif n == "sysClr":
            rgb = c.get("lastClr", "000000")
        elif n == "prstClr":
            rgb = {"black": "000000", "white": "FFFFFF"}.get(c.get("val"), "808080")
        else:
            continue
        return adjust(rgb, [(local(m), int(m.get("val", 0)) / 100000) for m in c])
    return None


class Ctx:
    def __init__(self, z, part, th, default_sz):
        self.z, self.part, self.th, self.default_sz = z, part, th, default_sz
        self.rels = rels(z, part)
        self.stats = collections.Counter()
        self.out = []
        self.metafile = None  # metafile(part) -> the PNG bytes of an EMF image, or None: a browser draws no EMF

    def at(self, part):
        c = Ctx(self.z, part, self.th, self.default_sz)
        c.stats, c.out, c.metafile = self.stats, self.out, self.metafile
        return c


# ---------- text ----------

def cw(ch):
    return 1.0 if unicodedata.east_asian_width(ch) in "WFA" else 0.55


def wrap(text, size, avail):
    if avail <= size:
        return [text]
    lines, cur, acc = [], "", 0.0
    for ch in text:
        w = cw(ch) * size
        if cur and acc + w > avail + 0.5:
            lines.append(cur)
            cur, acc = "", 0.0
        cur += ch
        acc += w
    lines.append(cur)
    return lines


def emit_lines(out, lines, box, valign, vertical=False):
    """lines: dicts(text,size,bold,color,align). box: x,y,w,h of the text area."""
    x, y, w, h = box
    total = sum(l["size"] * 1.2 for l in lines)
    f = {"t": 0, "ctr": 0.5, "b": 1}.get(valign, 0)
    anchor = {"l": "start", "ctr": "middle", "r": "end"}
    if not vertical:
        cy = y + (h - total) * f
        for l in lines:
            s = l["size"]
            if l["text"].strip():
                tx = {"l": x, "ctr": x + w / 2, "r": x + w}.get(l["align"], x)
                out.append(
                    f'<text x="{tx:.1f}" y="{cy + s * 0.98:.1f}" font-size="{s:.2f}" fill="{l["color"]}"'
                    f' text-anchor="{anchor.get(l["align"], "start")}"'
                    f'{BOLD if l["bold"] else ""} xml:space="preserve">{escape(l["text"])}</text>')
            cy += s * 1.2
    else:
        cx = x + w - (w - total) * f
        for l in lines:
            s = l["size"]
            if l["text"].strip():
                ty = {"l": y, "ctr": y + h / 2, "r": y + h}.get(l["align"], y)
                out.append(
                    f'<text x="{cx - s * 0.6:.1f}" y="{ty:.1f}" font-size="{s:.2f}" fill="{l["color"]}"'
                    f' writing-mode="vertical-rl" text-anchor="{anchor.get(l["align"], "start")}"'
                    f'{BOLD if l["bold"] else ""} xml:space="preserve">{escape(l["text"])}</text>')
            cx -= s * 1.2


def draw_txbody(ctx, tx, box, default_color, default_anchor="t"):
    if tx is None:
        return
    x, y, w, h = box
    bp = child(tx, "bodyPr")
    g = lambda k, d: int(bp.get(k, d)) / EMU if bp is not None else d / EMU
    li, ti, ri, bi = g("lIns", 91440), g("tIns", 45720), g("rIns", 91440), g("bIns", 45720)
    vert = bp.get("vert", "horz") if bp is not None else "horz"
    anchor = bp.get("anchor", default_anchor) if bp is not None else default_anchor
    do_wrap = (bp.get("wrap", "square") if bp is not None else "square") != "none"
    scale = 1.0
    na = child(bp, "normAutofit")
    if na is not None and na.get("fontScale"):
        scale = int(na.get("fontScale")) / 100000
    vertical = vert in ("eaVert", "vert", "wordArtVertRtl", "mongolianVert")
    rot270 = vert == "vert270"
    if rot270:
        ctx.out.append(f'<g transform="rotate(-90 {x + w / 2:.1f} {y + h / 2:.1f})">')
        x, y, w, h = x + w / 2 - h / 2, y + h / 2 - w / 2, h, w
    ax, ay, aw, ah = x + li, y + ti, max(w - li - ri, 1), max(h - ti - bi, 1)
    lines = []
    for p in tx.findall(a("p")):
        ppr = child(p, "pPr")
        align = ppr.get("algn", "l") if ppr is not None else "l"
        segs, size, bold, col = [""], None, False, None
        for r in p:
            n = local(r)
            if n in ("r", "fld"):
                rpr = child(r, "rPr")
                if rpr is not None and size is None:
                    if rpr.get("sz"):
                        size = int(rpr.get("sz")) / 100
                    bold = rpr.get("b") == "1"
                    col = color(child(rpr, "solidFill"), ctx.th)
                t = child(r, "t")
                segs[-1] += (t.text or "") if t is not None else ""
            elif n == "br":
                segs.append("")
        if size is None:
            e = child(p, "endParaRPr")
            size = int(e.get("sz")) / 100 if e is not None and e.get("sz") else ctx.default_sz
        px = size * PT * scale
        for s in segs:
            parts = wrap(s, px, ah if vertical else aw) if do_wrap else [s]
            for t in parts:
                lines.append(dict(text=t, size=px, bold=bold, color=col or default_color, align=align))
    if any(l["text"].strip() for l in lines):
        emit_lines(ctx.out, lines, (ax, ay, aw, ah), anchor, vertical)
    if rot270:
        ctx.out.append("</g>")


# ---------- geometry ----------

OPEN = {"line", "straightConnector1", "bentConnector2", "bentConnector3", "bentConnector4", "bentConnector5",
        "curvedConnector2", "curvedConnector3", "curvedConnector4", "leftBracket", "rightBracket",
        "leftBrace", "rightBrace", "bracketPair", "bracePair", "arc"}


def geom(prst, w, h, adj):
    m = min(w, h)
    A_ = lambda k, d: adj.get(k, d) / 100000
    if prst in (None, "rect", "flowChartProcess"):
        return f"M0,0H{w}V{h}H0Z"
    if prst in ("roundRect", "flowChartAlternateProcess", "flowChartTerminator"):
        r = h / 2 if prst == "flowChartTerminator" else m * A_("adj", 16667)
        r = min(r, w / 2, h / 2)
        return (f"M{r},0H{w - r}A{r},{r} 0 0 1 {w},{r}V{h - r}A{r},{r} 0 0 1 {w - r},{h}"
                f"H{r}A{r},{r} 0 0 1 0,{h - r}V{r}A{r},{r} 0 0 1 {r},0Z")
    if prst == "mathMultiply":
        t, c, d = m * A_("adj1", 23520) / 2 * 0.7071, (w / 2, h / 2), min(w, h) * 0.38
        x0, y0 = c
        pts = [(x0, y0 - 2 * t), (x0 + d - t, y0 - d - t), (x0 + d + t, y0 - d + t), (x0 + 2 * t, y0),
               (x0 + d + t, y0 + d - t), (x0 + d - t, y0 + d + t), (x0, y0 + 2 * t), (x0 - d + t, y0 + d + t),
               (x0 - d - t, y0 + d - t), (x0 - 2 * t, y0), (x0 - d - t, y0 - d + t), (x0 - d + t, y0 - d - t)]
        return "M" + "L".join(f"{px:.1f},{py:.1f}" for px, py in pts) + "Z"
    if prst == "donut":
        t = m * A_("adj", 25000)
        rx, ry = w / 2 - t, h / 2 - t
        return (f"M0,{h / 2}A{w / 2},{h / 2} 0 1 1 {w},{h / 2}A{w / 2},{h / 2} 0 1 1 0,{h / 2}Z"
                f"M{t},{h / 2}A{rx},{ry} 0 1 0 {w - t},{h / 2}A{rx},{ry} 0 1 0 {t},{h / 2}Z")
    if prst in ("ellipse", "flowChartConnector"):
        return f"M0,{h / 2}A{w / 2},{h / 2} 0 1 1 {w},{h / 2}A{w / 2},{h / 2} 0 1 1 0,{h / 2}Z"
    if prst in ("diamond", "flowChartDecision"):
        return f"M{w / 2},0L{w},{h / 2}L{w / 2},{h}L0,{h / 2}Z"
    if prst in ("triangle", "flowChartExtract"):
        return f"M{w * A_('adj', 50000)},0L{w},{h}L0,{h}Z"
    if prst == "flowChartMerge":
        return f"M0,0H{w}L{w / 2},{h}Z"
    if prst == "rtTriangle":
        return f"M0,0L{w},{h}L0,{h}Z"
    if prst in ("parallelogram", "flowChartInputOutput"):
        o = w * 0.2 if prst == "flowChartInputOutput" else min(m * A_("adj", 25000), w)
        return f"M{o},0H{w}L{w - o},{h}H0Z"
    if prst in ("trapezoid", "flowChartManualOperation"):
        o = w * 0.2
        return f"M0,0H{w}L{w - o},{h}H{o}Z" if prst == "flowChartManualOperation" else f"M{o},0H{w - o}L{w},{h}H0Z"
    if prst in ("hexagon", "flowChartPreparation"):
        o = min(m * A_("adj", 25000), w / 2) if prst == "hexagon" else w * 0.2
        return f"M{o},0H{w - o}L{w},{h / 2}L{w - o},{h}H{o}L0,{h / 2}Z"
    if prst == "homePlate":
        o = min(m * A_("adj", 50000), w)
        return f"M0,0H{w - o}L{w},{h / 2}L{w - o},{h}H0Z"
    if prst == "chevron":
        o = min(m * A_("adj", 50000), w)
        return f"M0,0H{w - o}L{w},{h / 2}L{w - o},{h}H0L{o},{h / 2}Z"
    if prst in ("flowChartMagneticDisk", "can"):
        ry = h / 6
        return (f"M0,{ry}A{w / 2},{ry} 0 0 1 {w},{ry}V{h - ry}A{w / 2},{ry} 0 0 1 0,{h - ry}Z"
                f"M0,{ry}A{w / 2},{ry} 0 0 0 {w},{ry}")
    if prst in ("flowChartDocument", "flowChartMultidocument"):
        return f"M0,0H{w}V{h * 0.85}C{w * 0.75},{h * 0.7} {w * 0.25},{h * 1.1} 0,{h * 0.9}Z"
    if prst == "flowChartPredefinedProcess":
        return f"M0,0H{w}V{h}H0ZM{w / 8},0V{h}M{w * 7 / 8},0V{h}"
    if prst == "flowChartManualInput":
        return f"M0,{h / 5}L{w},0V{h}H0Z"
    if prst == "flowChartOffpageConnector":
        return f"M0,0H{w}V{h * 0.8}L{w / 2},{h}L0,{h * 0.8}Z"
    if prst == "leftBracket":
        r = min(m * A_("adj", 8333), h / 2)
        return f"M{w},0A{w},{r} 0 0 0 0,{r}V{h - r}A{w},{r} 0 0 0 {w},{h}"
    if prst == "rightBracket":
        r = min(m * A_("adj", 8333), h / 2)
        return f"M0,0A{w},{r} 0 0 1 {w},{r}V{h - r}A{w},{r} 0 0 1 0,{h}"
    if prst == "leftBrace":
        return (f"M{w},0Q{w / 2},0 {w / 2},{h * 0.08}V{h * 0.42}Q{w / 2},{h / 2} 0,{h / 2}"
                f"Q{w / 2},{h / 2} {w / 2},{h * 0.58}V{h * 0.92}Q{w / 2},{h} {w},{h}")
    if prst == "rightBrace":
        return (f"M0,0Q{w / 2},0 {w / 2},{h * 0.08}V{h * 0.42}Q{w / 2},{h / 2} {w},{h / 2}"
                f"Q{w / 2},{h / 2} {w / 2},{h * 0.58}V{h * 0.92}Q{w / 2},{h} 0,{h}")
    if prst == "bracketPair":
        r = m * 0.17
        return (f"M{r},0Q0,0 0,{r}V{h - r}Q0,{h} {r},{h}"
                f"M{w - r},0Q{w},0 {w},{r}V{h - r}Q{w},{h} {w - r},{h}")
    if prst in ("rightArrow", "leftArrow", "downArrow", "upArrow"):
        t, hd = A_("adj1", 50000), A_("adj2", 50000)
        if prst in ("rightArrow", "leftArrow"):
            hl, y1, y2 = min(m * hd, w), h * (1 - t) / 2, h * (1 + t) / 2
            d = f"M0,{y1}H{w - hl}V0L{w},{h / 2}L{w - hl},{h}V{y2}H0Z"
            return d if prst == "rightArrow" else ("FLIPH", d)
        hl, x1, x2 = min(m * hd, h), w * (1 - t) / 2, w * (1 + t) / 2
        d = f"M{x1},0V{h - hl}H0L{w / 2},{h}L{w},{h - hl}H{x2}V0Z"
        return d if prst == "downArrow" else ("FLIPV", d)
    if prst in ("wedgeRectCallout", "wedgeRoundRectCallout", "wedgeEllipseCallout"):
        px, py = w / 2 + w * A_("adj1", -20833), h / 2 + h * A_("adj2", 62500)
        body = geom("ellipse" if prst == "wedgeEllipseCallout" else "rect", w, h, {})
        bx = min(max(px, w * 0.2), w * 0.8)
        by = 0 if py < 0 else (h if py > h else h / 2)
        return body + f"M{bx - w * 0.08},{by}L{px},{py}L{bx + w * 0.08},{by}"
    if prst in ("line", "straightConnector1"):
        return f"M0,0L{w},{h}"
    if prst == "bentConnector2":
        return f"M0,0H{w}V{h}"
    if prst == "bentConnector3":
        return f"M0,0H{w * A_('adj1', 50000)}V{h}H{w}"
    if prst == "bentConnector4":
        return f"M0,0H{w * A_('adj1', 50000)}V{h * A_('adj2', 50000)}H{w}V{h}"
    if prst == "bentConnector5":
        return f"M0,0H{w * A_('adj1', 50000)}V{h * A_('adj2', 50000)}H{w * A_('adj3', 50000)}V{h}H{w}"
    if prst == "curvedConnector2":
        return f"M0,0Q{w},0 {w},{h}"
    if prst in ("curvedConnector3", "curvedConnector4"):
        x = w * A_("adj1", 50000)
        return f"M0,0C{x},0 {x},{h} {w},{h}"
    return None


def cust_geom(cg, w, h):
    d = []
    for path in cg.iter(a("path")):
        pw, ph = float(path.get("w") or 0), float(path.get("h") or 0)
        sx, sy = (w / pw if pw else 1 / EMU), (h / ph if ph else 1 / EMU)
        cur = (0.0, 0.0)
        for c in path:
            n = local(c)
            pts = [(float(p.get("x")) * sx, float(p.get("y")) * sy) for p in c.findall(a("pt"))]
            if n == "moveTo":
                d.append("M%.2f,%.2f" % pts[0])
            elif n == "lnTo":
                d.append("L%.2f,%.2f" % pts[0])
            elif n == "cubicBezTo":
                d.append("C" + " ".join("%.2f,%.2f" % p for p in pts))
            elif n == "quadBezTo":
                d.append("Q" + " ".join("%.2f,%.2f" % p for p in pts))
            elif n == "close":
                d.append("Z")
            elif n == "arcTo":
                wr, hr = float(c.get("wR")) * sx, float(c.get("hR")) * sy
                st, sw = math.radians(int(c.get("stAng")) / 60000), math.radians(int(c.get("swAng")) / 60000)
                cx, cy = cur[0] - wr * math.cos(st), cur[1] - hr * math.sin(st)
                pts = [(cx + wr * math.cos(st + sw), cy + hr * math.sin(st + sw))]
                d.append("A%.2f,%.2f 0 %d %d %.2f,%.2f" % (wr, hr, abs(sw) > math.pi, sw > 0, *pts[0]))
            if pts:
                cur = pts[-1]
    return "".join(d)


# ---------- shapes ----------

class T:
    """EMU -> px mapping; groups nest it."""
    def __init__(self, sx=1 / EMU, sy=1 / EMU, tx=0.0, ty=0.0):
        self.sx, self.sy, self.tx, self.ty = sx, sy, tx, ty

    def rect(self, xfrm):
        off, ext = child(xfrm, "off"), child(xfrm, "ext")
        return (self.tx + int(off.get("x")) * self.sx, self.ty + int(off.get("y")) * self.sy,
                int(ext.get("cx")) * self.sx, int(ext.get("cy")) * self.sy)


def group_T(xfrm, box):
    x, y, w, h = box
    cho, che = child(xfrm, "chOff"), child(xfrm, "chExt")
    if cho is None or che is None:
        return T(tx=x, ty=y) if False else T(1 / EMU, 1 / EMU, 0, 0)
    cw_, ch_ = int(che.get("cx")) or 1, int(che.get("cy")) or 1
    sx, sy = w / cw_, h / ch_
    return T(sx, sy, x - int(cho.get("x")) * sx, y - int(cho.get("y")) * sy)


def unturned(xfrm, box):
    """The box an anchor gives, as the outline before turning: for a turn near 90 or 270 degrees the anchor holds the turned outline."""
    if box is None or xfrm is None or round(int(xfrm.get("rot", 0)) / 60000) % 180 != 90:
        return box
    x, y, w, h = box
    return (x + w / 2 - h / 2, y + h / 2 - w / 2, h, w)


def line_style(ctx, sp_pr, style, default=None):
    ln = child(sp_pr, "ln")
    width, col, dash, ends = 0.75, default, "", ""
    ref = child(style, "lnRef")
    if ref is not None and ref.get("idx") != "0":
        col = color(ref, ctx.th) or col
    if ln is not None:
        if ln.get("w"):
            width = max(int(ln.get("w")) / 12700 * PT, 0.4)
        if child(ln, "noFill") is not None:
            col = None
        elif child(ln, "solidFill") is not None:
            col = color(child(ln, "solidFill"), ctx.th)
        pd = child(ln, "prstDash")
        if pd is not None and pd.get("val") not in (None, "solid"):
            k = 1.5 if "Dot" in pd.get("val") or pd.get("val") == "dot" else 4
            dash = f' stroke-dasharray="{k * width:.1f} {max(k * width * 0.75, 1.5):.1f}"'
        for tag, attr in (("headEnd", "marker-start"), ("tailEnd", "marker-end")):
            e = child(ln, tag)
            if e is not None and e.get("type", "none") != "none":
                ends += f' {attr}="url(#{"open" if e.get("type") == "arrow" else "tri"})"'
    if col is None:
        return 'stroke="none"'
    return f'stroke="{col}" stroke-width="{width:.2f}"{dash}{ends}'


def fill_style(ctx, sp_pr, style, is_open):
    if is_open:
        return "none"
    for c in (sp_pr if sp_pr is not None else []):
        n = local(c)
        if n == "noFill":
            return "none"
        if n == "solidFill":
            return color(c, ctx.th) or "none"
        if n == "gradFill":
            gs = c.find(f".//{a('gs')}")
            return color(gs, ctx.th) or "none"
        if n == "pattFill":
            return color(child(c, "bgClr"), ctx.th) or "none"
        if n == "blipFill":
            ctx.stats["shape image fill (drawn grey)"] += 1
            return "#DDDDDD"
    ref = child(style, "fillRef")
    if ref is not None and ref.get("idx") != "0":
        return color(ref, ctx.th) or "none"
    return "none"


def image_kind(data, name):
    """What an image file is: a key of MIME, "emf", or None. Read from its first bytes, since a file may be stored under any extension."""
    if data[:8] == b"\x89PNG\r\n\x1a\n":
        return "png"
    if data[:3] == b"\xff\xd8\xff":
        return "jpeg"
    if data[:4] == b"GIF8":
        return "gif"
    if data[:2] == b"BM" and data[6:10] == b"\x00\x00\x00\x00":
        return "bmp"
    if data[:4] == b"\x01\x00\x00\x00" and data[40:44] == b" EMF":
        return "emf"
    if name.lower().endswith(".svg") or b"<svg" in data[:1024]:
        return "svg"
    return None


def image_uri(ctx, rid):
    if rid not in ctx.rels:
        return None, "?"
    path = ctx.rels[rid][1]
    name = posixpath.basename(path)
    if path not in ctx.z.namelist():
        return None, name
    data = ctx.z.read(path)
    kind = image_kind(data, name)
    if kind == "emf":
        data, kind = ctx.metafile(path) if ctx.metafile else None, "png"
    if not data or kind not in MIME:
        return None, name
    return f"data:{MIME[kind]};base64," + base64.b64encode(data).decode(), name


def placeholder(ctx, box, label):
    x, y, w, h = box
    ctx.out.append(f'<rect x="{x:.1f}" y="{y:.1f}" width="{w:.1f}" height="{h:.1f}" fill="#F3E8FF" '
                   f'stroke="#9333EA" stroke-dasharray="4 3"/>'
                   f'<text x="{x + 4:.1f}" y="{y + 13:.1f}" font-size="10" fill="#9333EA">{escape(label)}</text>')


def draw_table(ctx, tbl, box):
    x, y, w, h = box
    cols = [int(c.get("w")) / EMU for c in tbl.find(a("tblGrid"))]
    cy = y
    for tr in tbl.findall(a("tr")):
        rh = int(tr.get("h")) / EMU
        cx, keep = x, ctx.out
        for i, tc in enumerate(tr.findall(a("tc"))):  # a row grows to hold its tallest cell
            if not (tc.get("hMerge") or tc.get("vMerge") or int(tc.get("rowSpan", 1)) > 1):
                ctx.out = []
                draw_txbody(ctx, child(tc, "txBody"), (0, 0, sum(cols[i:i + int(tc.get("gridSpan", 1))]), rh), "#000000")
                rh = max(rh, sum(float(m) * 1.2 for m in re.findall(r'font-size="([0-9.]+)"', "".join(ctx.out))) + 8)
        ctx.out = keep
        for i, tc in enumerate(tr.findall(a("tc"))):
            if tc.get("hMerge") or tc.get("vMerge"):
                cx += cols[i] if i < len(cols) else 0
                continue
            span = int(tc.get("gridSpan", 1))
            cw_ = sum(cols[i:i + span])
            pr = child(tc, "tcPr")
            f = color(child(pr, "solidFill"), ctx.th) if pr is not None else None
            ctx.out.append(f'<rect x="{cx:.1f}" y="{cy:.1f}" width="{cw_:.1f}" height="{rh:.1f}" '
                           f'fill="{f or "none"}" stroke="#666" stroke-width="0.5"/>')
            draw_txbody(ctx, child(tc, "txBody"), (cx, cy, cw_, rh), "#000000",
                        pr.get("anchor", "t") if pr is not None else "t")
            cx += cols[i] if i < len(cols) else 0
        cy += rh


def draw_node(ctx, el, t, box=None, ph_lookup=None):
    n = local(el)
    if n == "AlternateContent":
        pick = child(el, "Fallback") or child(el, "Choice")
        for c in (pick if pick is not None else []):
            draw_node(ctx, c, t, box, ph_lookup)
        return
    if n not in ("sp", "cxnSp", "pic", "grpSp", "graphicFrame"):
        return
    nv = el[0]
    cnv = child(nv, "cNvPr")
    if cnv is not None and cnv.get("hidden") == "1":
        return
    if n == "grpSp":
        xf = child(child(el, "grpSpPr"), "xfrm")
        if xf is None:
            return
        gbox = box or t.rect(xf)
        if xf.get("rot") or xf.get("flipH") or xf.get("flipV"):
            ctx.stats["group rotation/flip ignored"] += 1
        gt = group_T(xf, gbox)
        for c in el:
            draw_node(ctx, c, gt)
        return
    if n == "graphicFrame":
        xf = child(el, "xfrm")
        fbox = box or (t.rect(xf) if xf is not None else None)
        gd = el.find(f".//{a('graphicData')}")
        if fbox is None or gd is None:
            return
        tbl = gd.find(a("tbl"))
        BOXES.append(("table" if tbl is not None else "frame", *fbox))
        if tbl is not None:
            draw_table(ctx, tbl, fbox)
        else:
            kind = gd.get("uri", "?").rsplit("/", 1)[-1]
            ctx.stats[f"unsupported frame: {kind}"] += 1
            placeholder(ctx, fbox, f"[未対応: {kind}]")
        return
    sp_pr = child(el, "spPr")
    style = child(el, "style")
    xf = child(sp_pr, "xfrm")
    if xf is None and ph_lookup:
        xf = ph_lookup(el)
    if box is None:
        if xf is None:
            ctx.stats["shape without position skipped"] += 1
            return
        box = t.rect(xf)
    else:
        box = unturned(xf, box)
    x, y, w, h = box
    rot = int(xf.get("rot", 0)) / 60000 if xf is not None else 0
    BOXES.append((n, x, y, w, h))
    fh = xf is not None and xf.get("flipH") == "1"
    fv = xf is not None and xf.get("flipV") == "1"
    tr = f'translate({x:.2f} {y:.2f})' + (f' rotate({rot:.2f} {w / 2:.2f} {h / 2:.2f})' if rot else "")
    ctx.out.append(f'<g transform="{tr}">')
    if n == "pic":
        blip = el.find(f".//{a('blip')}")
        uri, name = image_uri(ctx, blip.get(f"{{{R}}}embed")) if blip is not None else (None, "?")
        if uri:
            ctx.out.append(f'<image width="{w:.1f}" height="{h:.1f}" preserveAspectRatio="none" href="{uri}"/>')
            if el.find(f".//{a('srcRect')}") is not None:
                ctx.stats["image crop ignored"] += 1
        else:
            ctx.stats["image not drawn (emf, wmf, or no image a browser draws)"] += 1
            shows = linked_range(el)
            placeholder(ctx, (0, 0, w, h), f"[{LINKED}: {shows}]" if shows else f"[画像: {name}]")
    else:
        pg = child(sp_pr, "prstGeom")
        cg = child(sp_pr, "custGeom")
        prst = pg.get("prst") if pg is not None else None
        adj = {}
        if pg is not None:
            for gd in pg.iter(a("gd")):
                try:
                    adj[gd.get("name")] = int(gd.get("fmla").split()[1])
                except (ValueError, IndexError):
                    pass
        if cg is not None:
            d, is_open = cust_geom(cg, w, h), False
        else:
            d, is_open = geom(prst, w, h, adj), prst in OPEN
        flip = ""
        if isinstance(d, tuple):
            flip, d = (f"translate({w} 0) scale(-1 1)" if d[0] == "FLIPH" else f"translate(0 {h}) scale(1 -1)"), d[1]
        unknown = d is None
        if unknown:
            ctx.stats[f"unknown shape: {prst}"] += 1
            d = f"M0,0H{w}V{h}H0Z"
        gf = ""
        if fh or fv:
            gf = f"translate({w if fh else 0:.2f} {h if fv else 0:.2f}) scale({-1 if fh else 1} {-1 if fv else 1})"
        txbox = nv.find("{*}cNvSpPr[@txBox='1']") is not None
        default_line = "#000000" if (n == "cxnSp" or is_open) else None
        ls = line_style(ctx, sp_pr, style, default_line)
        if not is_open and cg is None:
            ls = ls.split(" marker-")[0]
        if unknown:
            ls = 'stroke="#9333EA" stroke-width="1" stroke-dasharray="4 3"'
        ctx.out.append(f'<path transform="{gf} {flip}" d="{d}" fill="{fill_style(ctx, sp_pr, style, is_open)}" '
                       f'{ls} fill-rule="evenodd"/>')
        tx = child(el, "txBody")
        ref = child(style, "fontRef")
        tcol = (color(ref, ctx.th) if ref is not None and not txbox else None) or "#000000"
        draw_txbody(ctx, tx, (0, 0, w, h), tcol)
    ctx.out.append("</g>")


DEFS = ('<defs>'
        '<marker id="tri" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" '
        'markerUnits="userSpaceOnUse" orient="auto-start-reverse"><path d="M0,0L10,5L0,10Z" fill="context-stroke"/></marker>'
        '<marker id="open" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" '
        'markerUnits="userSpaceOnUse" orient="auto-start-reverse"><path d="M0,0L10,5L0,10" fill="none" '
        'stroke="context-stroke" stroke-width="1.5"/></marker></defs>')


def svg(out, w, h, area, bg="#FFFFFF"):
    vx, vy, vw, vh = area or (0, 0, w, h)
    return (f'<svg xmlns="http://www.w3.org/2000/svg" width="{vw:.0f}" height="{vh:.0f}" '
            f'viewBox="{vx} {vy} {vw} {vh}" font-family="{FONT}">{DEFS}'
            f'<rect x="{vx}" y="{vy}" width="{vw}" height="{vh}" fill="{bg}"/>' + "\n".join(out) + "</svg>")


# ---------- pptx ----------

def render_pptx(z, index, area):
    pres = ET.fromstring(z.read("ppt/presentation.xml"))
    prels = rels(z, "ppt/presentation.xml")
    sz = child(pres, "sldSz")
    w, h = int(sz.get("cx")) / EMU, int(sz.get("cy")) / EMU
    ids = [s.get(f"{{{R}}}id") for s in child(pres, "sldIdLst")]
    part = prels[ids[index - 1]][1]
    srels = rels(z, part)
    layout = next(t for ty, t in srels.values() if ty == "slideLayout")
    master = next(t for ty, t in rels(z, layout).values() if ty == "slideMaster")
    theme = next(t for ty, t in rels(z, master).values() if ty == "theme")
    th = theme_colors(z, theme)
    cmap = ET.fromstring(z.read(master)).find(f"{{{P}}}clrMap")
    if cmap is not None:  # the master says which theme colour each of bg1/tx1/bg2/tx2/... stands for
        th.update({k: th[v] for k, v in cmap.attrib.items() if v in th})
    ctx = Ctx(z, part, th, 18)
    trees = {p: ET.fromstring(z.read(p)).find(f".//{{{P}}}spTree") for p in (master, layout, part)}

    def ph_of(el):
        return el.find(f"{{{P}}}nvSpPr/{{{P}}}nvPr/{{{P}}}ph")

    def ph_lookup(el):
        ph = ph_of(el)
        if ph is None:
            return None
        for p in (layout, master):
            for cand in trees[p]:
                cp = ph_of(cand) if local(cand) == "sp" else None
                if cp is None:
                    continue
                if (ph.get("idx") and cp.get("idx") == ph.get("idx")) or cp.get("type", "body") == ph.get("type", "body"):
                    xf = child(child(cand, "spPr"), "xfrm")
                    if xf is not None:
                        return xf
        return None

    for p in (master, layout):
        c2 = ctx.at(p)
        for el in trees[p]:
            if local(el) == "sp" and ph_of(el) is not None:
                continue
            if el.find(f".//{{{P}}}ph") is not None:
                continue
            draw_node(c2, el, T())
    for el in trees[part]:
        draw_node(ctx, el, T(), ph_lookup=ph_lookup)
    return svg(ctx.out, w, h, area), ctx.stats


# ---------- xlsx ----------

INDEXED = {0: "000000", 1: "FFFFFF", 2: "FF0000", 3: "00FF00", 4: "0000FF", 5: "FFFF00", 6: "FF00FF", 7: "00FFFF",
           8: "000000", 9: "FFFFFF", 10: "FF0000", 11: "00FF00", 12: "0000FF", 13: "FFFF00", 14: "FF00FF",
           15: "00FFFF", 22: "C0C0C0", 23: "808080", 26: "FFFFCC", 27: "CCFFFF", 31: "CCCCFF", 41: "CCFFFF",
           42: "CCFFCC", 43: "FFFF99", 44: "99CCFF", 45: "FF99CC", 46: "CC99FF", 47: "FFCC99", 55: "969696",
           64: "000000", 65: "FFFFFF"}
THEME_ORDER = ["lt1", "dk1", "lt2", "dk2", "accent1", "accent2", "accent3", "accent4", "accent5", "accent6",
               "hlink", "folHlink"]
BORDER_W = {"thin": 1, "hair": 0.5, "dotted": 1, "dashed": 1, "dashDot": 1, "medium": 2, "mediumDashed": 2,
            "thick": 3, "double": 3}


def x(t):
    return "{%s}%s" % (X, t)


def xcolor(el, th):
    if el is None:
        return None
    if el.get("rgb"):
        return "#" + el.get("rgb")[-6:]
    if el.get("theme"):
        i = int(el.get("theme"))
        base = th.get(THEME_ORDER[i], "000000") if i < len(THEME_ORDER) else "000000"
        tint = float(el.get("tint", 0))
        return adjust(base, [("tint", 1 - tint)] if tint > 0 else [("shade", 1 + tint)] if tint < 0 else [])
    if el.get("indexed"):
        return "#" + INDEXED.get(int(el.get("indexed")), "000000")
    return None


def col_index(ref):
    n = 0
    for ch in ref:
        if ch.isalpha():
            n = n * 26 + ord(ch.upper()) - 64
    return n - 1


def render_xlsx(z, index, area, max_rows=400, max_cols=400, metafile=None):
    wb = ET.fromstring(z.read("xl/workbook.xml"))
    wrels = rels(z, "xl/workbook.xml")
    sheets = [(s.get("name"), wrels[s.get(f"{{{R}}}id")][1]) for s in wb.find(x("sheets"))]
    name, part = sheets[index - 1]
    theme = next((t for ty, t in wrels.values() if ty == "theme"), None)
    th = theme_colors(z, theme) if theme else {}
    ctx = Ctx(z, part, th, 11)
    ctx.metafile = metafile
    ctx.stats[f"sheet: {name}"] = 1
    st = ET.fromstring(z.read("xl/styles.xml"))
    fonts = list(st.find(x("fonts")))
    fills = list(st.find(x("fills")))
    borders = list(st.find(x("borders")))
    xfs = list(st.find(x("cellXfs")))
    fname = child(fonts[0], "name")
    mdw = 7 if fname is not None and fname.get("val", "").lower() in ("calibri", "arial", "aptos narrow") else 8
    sst = []
    if "xl/sharedStrings.xml" in z.namelist():
        for si in ET.fromstring(z.read("xl/sharedStrings.xml")):
            sst.append("".join(t.text or "" for r in si if local(r) in ("t", "r")
                               for t in ([r] if local(r) == "t" else r.findall(x("t")))))
    ws = ET.fromstring(z.read(part))
    fp = ws.find(x("sheetFormatPr"))
    def_h = float(fp.get("defaultRowHeight", 13.5)) * PT if fp is not None else 18
    def_w = (round(float(fp.get("defaultColWidth")) * mdw) if fp is not None and fp.get("defaultColWidth")
             else 8 * mdw + 8)
    colw = {}
    cols = ws.find(x("cols"))
    for c in (cols if cols is not None else []):
        for i in range(int(c.get("min")) - 1, min(int(c.get("max")), max_cols)):
            colw[i] = 0 if c.get("hidden") == "1" else round(float(c.get("width", 8.38)) * mdw)
    rowh, cells, maxr, maxc = {}, [], 0, 0
    for row in ws.find(x("sheetData")):
        r = int(row.get("r")) - 1
        if r >= max_rows:
            ctx.stats["rows beyond limit not drawn"] += 1
            continue
        if row.get("hidden") == "1":
            rowh[r] = 0
        elif row.get("ht"):
            rowh[r] = float(row.get("ht")) * PT
        for c in row:
            ci = col_index(c.get("r"))
            if ci >= max_cols:
                continue
            v, t = c.find(x("v")), c.get("t")
            val = ""
            if t == "s" and v is not None:
                val = sst[int(v.text)]
            elif t == "inlineStr":
                val = "".join(tt.text or "" for tt in c.iter(x("t")))
            elif v is not None and v.text is not None:
                val = v.text
                if t in (None, "n"):
                    try:
                        val = "%.10g" % float(val)
                    except ValueError:
                        pass
            cells.append((r, ci, int(c.get("s", 0)), val, t))
            if val or c.get("s"):
                maxr, maxc = max(maxr, r), max(maxc, ci)
    drawing = next((t for ty, t in ctx.rels.values() if ty == "drawing"), None)
    anchors = []
    if drawing:
        for an in drawing_anchors(ET.fromstring(z.read(drawing))):
            anchors.append(an)
            for tag in ("from", "to"):
                e = child(an, tag)
                if e is not None:
                    maxc = max(maxc, min(int(child(e, "col").text), max_cols - 1))
                    maxr = max(maxr, min(int(child(e, "row").text), max_rows - 1))
    xs, ys = [0.0], [0.0]
    for i in range(maxc + 2):
        xs.append(xs[-1] + colw.get(i, def_w))
    for i in range(maxr + 2):
        ys.append(ys[-1] + rowh.get(i, def_h))
    W, H = xs[maxc + 1], ys[maxr + 1]
    out = ctx.out
    merged, covered = {}, set()
    mc = ws.find(x("mergeCells"))
    for m in (mc if mc is not None else []):
        a_, _, b_ = m.get("ref").partition(":")
        r1, c1 = int("".join(ch for ch in a_ if ch.isdigit())) - 1, col_index(a_)
        r2, c2 = int("".join(ch for ch in (b_ or a_) if ch.isdigit())) - 1, col_index(b_ or a_)
        merged[(r1, c1)] = (r2, c2)
        covered.update((r, c) for r in range(r1, r2 + 1) for c in range(c1, c2 + 1) if (r, c) != (r1, c1))
    grid = [f'<path d="{"".join(f"M{xv:.1f},0V{H:.1f}" for xv in xs[:maxc + 2])}'
            f'{"".join(f"M0,{yv:.1f}H{W:.1f}" for yv in ys[:maxr + 2])}" stroke="#E2E2E2" stroke-width="0.5" fill="none"/>']
    fills_o, borders_o, texts = [], [], []
    for r, ci, s, val, t in cells:
        if r > maxr or ci > maxc:
            continue
        xf = xfs[s] if s < len(xfs) else xfs[0]
        x0, y0, x1, y1 = xs[ci], ys[r], xs[ci + 1], ys[r + 1]
        fill = fills[int(xf.get("fillId", 0))].find(x("patternFill"))
        if fill is not None and fill.get("patternType") not in (None, "none"):
            fc = xcolor(fill.find(x("fgColor")), th) if fill.get("patternType") == "solid" else "#D9D9D9"
            if fc:
                fills_o.append(f'<rect x="{x0:.1f}" y="{y0:.1f}" width="{x1 - x0:.1f}" height="{y1 - y0:.1f}" fill="{fc}"/>')
        b = borders[int(xf.get("borderId", 0))]
        if any(b.find(x(sd)) is not None and b.find(x(sd)).get("style") for sd in ("left", "right", "top", "bottom")):
            BOXES.append(("border", x0, y0, x1 - x0, y1 - y0))
        for side, (ax, ay, bx, by) in (("left", (x0, y0, x0, y1)), ("right", (x1, y0, x1, y1)),
                                       ("top", (x0, y0, x1, y0)), ("bottom", (x0, y1, x1, y1))):
            e = b.find(x(side))
            if e is not None and e.get("style"):
                stl = e.get("style")
                dash = ' stroke-dasharray="1.5 1.5"' if stl in ("hair", "dotted") else (
                    ' stroke-dasharray="4 2"' if "ash" in stl else "")
                borders_o.append(f'<line x1="{ax:.1f}" y1="{ay:.1f}" x2="{bx:.1f}" y2="{by:.1f}" '
                                 f'stroke="{xcolor(e.find(x("color")), th) or "#000"}" '
                                 f'stroke-width="{BORDER_W.get(stl, 1)}"{dash}/>')
        if not val or (r, ci) in covered:
            continue
        if (r, ci) in merged:
            r2, c2 = merged[(r, ci)]
            x1, y1 = xs[min(c2, maxc) + 1], ys[min(r2, maxr) + 1]
        BOXES.append(("text", x0, y0, x1 - x0, y1 - y0))
        font = fonts[int(xf.get("fontId", 0))]
        fs = child(font, "sz")
        size = float(fs.get("val")) * PT if fs is not None else 11 * PT
        al = xf.find(x("alignment"))
        ha = al.get("horizontal") if al is not None else None
        va = al.get("vertical", "bottom") if al is not None else "bottom"
        rot = al.get("textRotation") if al is not None else None
        is_num = t in (None, "n")
        align = {"center": "ctr", "centerContinuous": "ctr", "distributed": "ctr", "right": "r", "left": "l"}.get(
            ha, "r" if is_num else "l")
        vertical = rot == "255"
        wrapt = al is not None and al.get("wrapText") == "1"
        lines = []
        for seg in val.split("\n"):
            avail = (y1 - y0 - 4) if vertical else (x1 - x0 - 6)
            for piece in (wrap(seg, size, avail) if wrapt or vertical else [seg]):
                lines.append(dict(text=piece, size=size, bold=child(font, "b") is not None,
                                  color=xcolor(child(font, "color"), th) or "#000000", align=align))
        tmp = []
        emit_lines(tmp, lines, (x0 + 3, y0 + 1, x1 - x0 - 6, y1 - y0 - 2),
                   {"top": "t", "center": "ctr", "bottom": "b"}.get(va, "ctr"), vertical)
        if rot and rot not in ("0", "255"):
            deg = -int(rot) if int(rot) <= 90 else int(rot) - 90
            tmp = [f'<g transform="rotate({deg} {(x0 + x1) / 2:.1f} {(y0 + y1) / 2:.1f})">'] + tmp + ["</g>"]
        texts += tmp
    out += fills_o + grid + borders_o + texts

    def pos(e):
        c, r = int(child(e, "col").text), int(child(e, "row").text)
        cx = xs[c] if c < len(xs) else xs[-1] + (c - len(xs) + 1) * def_w
        ry = ys[r] if r < len(ys) else ys[-1] + (r - len(ys) + 1) * def_h
        return cx + int(child(e, "colOff").text) / EMU, ry + int(child(e, "rowOff").text) / EMU

    if drawing:
        dctx = ctx.at(drawing)
        for an in anchors:
            kind = local(an)
            box = None
            if kind == "twoCellAnchor":
                (ax, ay), (bx, by) = pos(child(an, "from")), pos(child(an, "to"))
                box = (ax, ay, bx - ax, by - ay)
            elif kind == "oneCellAnchor":
                ax, ay = pos(child(an, "from"))
                e = child(an, "ext")
                box = (ax, ay, int(e.get("cx")) / EMU, int(e.get("cy")) / EMU)
            for el in an:
                draw_node(dctx, el, T(), box)
    return svg(out, W, H, area), ctx.stats
