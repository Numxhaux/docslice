"""Excel: a sheet's materials, read from its XML. The cells, and the shapes, lines, pictures and charts that lie over them."""
import datetime
import posixpath
import re
import xml.etree.ElementTree as ET
import zipfile

from ..materials import LOWERED, RAISED, STRUCK, Cells, Line, Page, Paragraph, Shape, marked
from .pptx import A, EMU, LINE_GEOMETRIES, R, _child, _ident, _local, _Map, _paragraphs, _path, _rels

X = "{http://schemas.openxmlformats.org/spreadsheetml/2006/main}"
CAMERA = "{http://schemas.microsoft.com/office/drawing/2010/main}cameraTool"  # marks a linked picture: a picture of a range of cells
LINKED = "リンクされた図"  # what Excel calls a linked picture
PT = 96 / 72
SIDES = ("left", "right", "top", "bottom")
ERA_FORMATS = (27, 28, 29, 36, 50, 51, 54, 57, 58)  # built-in formats of the Japanese locale that write the era
ERAS = [(datetime.date(2019, 5, 1), "令和"), (datetime.date(1989, 1, 8), "平成"), (datetime.date(1926, 12, 25), "昭和")]


def col_name(i):
    s = ""
    i += 1
    while i:
        i, k = divmod(i - 1, 26)
        s = chr(65 + k) + s
    return s


def col_index(ref):
    n = 0
    for ch in ref:
        if ch.isalpha():
            n = n * 26 + ord(ch.upper()) - 64
    return n - 1


def _sheets(z):
    """[(name, part, hidden, is a chart and nothing else)] in the workbook's order."""
    wb = ET.fromstring(z.read("xl/workbook.xml"))
    rels = _rels(z, "xl/workbook.xml")
    return [(s.get("name"), rels[s.get(R + "id")][1], s.get("state", "visible") != "visible", rels[s.get(R + "id")][0] == "chartsheet") for s in wb.find(X + "sheets")]


def titles(path):
    """What each sheet is called in the document."""
    with zipfile.ZipFile(path) as z:
        return [name + ("（非表示）" if hidden else "") for name, _, hidden, _ in _sheets(z)]


def count(path):
    with zipfile.ZipFile(path) as z:
        return len(_sheets(z))


def hidden(path):
    """The numbers of the sheets the workbook does not show."""
    with zipfile.ZipFile(path) as z:
        return [n for n, s in enumerate(_sheets(z), 1) if s[2]]


def _date(serial, fmt, code, base):
    """A date cell as the sheet shows it, or None when the format is not a date's. The file keeps a number and a format."""
    bare = re.sub(r'"[^"]*"|\[[^\]]*\]|\\.', "", code or "")
    if not (14 <= fmt <= 17 or 27 <= fmt <= 31 or fmt == 36 or 50 <= fmt <= 58 or (code is not None and re.search(r"[ymdge]", bare, re.I))):
        return None
    try:
        d = base + datetime.timedelta(days=int(float(serial)))
    except (ValueError, OverflowError):
        return None
    era = next(((since, name) for since, name in ERAS if d >= since), None)
    if ("g" in bare.lower() or fmt in ERA_FORMATS) and era:
        return f"{era[1]}{d.year - era[0].year + 1}年{d.month}月{d.day}日"
    return d.isoformat()


def _runs(si):
    """[(text, its run properties or None)] of a string item: its own text, or its runs."""
    return [(r.text or "", None) if _local(r) == "t" else ("".join(t.text or "" for t in r.findall(X + "t")), _child(r, "rPr"))
            for r in si if _local(r) in ("t", "r")]


def _font_marks(font):
    """The marks of `marked` a font sets: a run's rPr, or a font of styles.xml."""
    out = set()
    strike = _child(font, "strike") if font is not None else None
    if strike is not None and strike.get("val", "1") not in ("0", "false"):
        out.add(STRUCK)
    shift = _child(font, "vertAlign") if font is not None else None
    if shift is not None:
        out |= {"superscript": {RAISED}, "subscript": {LOWERED}}.get(shift.get("val"), set())
    return frozenset(out)


def _written(runs, font):
    """A cell's text with its marks: a run without properties of its own takes the cell's font."""
    return marked([(t, _font_marks(rpr) if rpr is not None else font) for t, rpr in runs])


def _cells(z, name, part, hidden):
    st = ET.fromstring(z.read("xl/styles.xml"))
    fonts, borders, xfs = list(st.find(X + "fonts")), list(st.find(X + "borders")), list(st.find(X + "cellXfs"))
    custom = {int(n.get("numFmtId")): n.get("formatCode", "") for n in st.iter(X + "numFmt")}
    face = _child(fonts[0], "name")
    digit = 7 if face is not None and face.get("val", "").lower() in ("calibri", "arial", "aptos narrow") else 8  # width of a digit in the default font
    wb = ET.fromstring(z.read("xl/workbook.xml"))
    pr = wb.find(X + "workbookPr")
    base = datetime.date(1904, 1, 1) if pr is not None and pr.get("date1904") == "1" else datetime.date(1899, 12, 30)
    shared = []
    if "xl/sharedStrings.xml" in z.namelist():
        for si in ET.fromstring(z.read("xl/sharedStrings.xml")):
            shared.append(_runs(si))
    ws = ET.fromstring(z.read(part))
    fp = ws.find(X + "sheetFormatPr")
    row_h = float(fp.get("defaultRowHeight", 13.5)) * PT if fp is not None else 18
    col_w = round(float(fp.get("defaultColWidth")) * digit) if fp is not None and fp.get("defaultColWidth") else 8 * digit + 8
    widths, heights, text, border = [], {}, {}, {}
    for c in (ws.find(X + "cols") if ws.find(X + "cols") is not None else []):
        widths.append((int(c.get("min")) - 1, int(c.get("max")) - 1, 0 if c.get("hidden") == "1" else round(float(c.get("width", 8.38)) * digit)))
    last_r = last_c = 0
    for row in ws.find(X + "sheetData"):
        r = int(row.get("r")) - 1
        if row.get("hidden") == "1":
            heights[r] = 0
        elif row.get("ht"):
            heights[r] = float(row.get("ht")) * PT
        for c in row:
            ci = col_index(c.get("r"))
            v, t = c.find(X + "v"), c.get("t")
            xf = xfs[int(c.get("s", 0))]
            val = ""
            font = _font_marks(fonts[int(xf.get("fontId", 0))])
            if t == "s" and v is not None:
                val = _written(shared[int(v.text)], font)
            elif t == "inlineStr":
                val = _written(_runs(c.find(X + "is")) if c.find(X + "is") is not None else [], font)
            elif v is not None and v.text is not None:
                val = v.text
                if t in (None, "n"):
                    fmt = int(xf.get("numFmtId", 0))
                    # 2.2799999999999998 in the file is 2.28 in the sheet
                    val = _date(val, fmt, custom.get(fmt), base) or re.sub(r"^-?\d+\.\d{12,}$", lambda m: format(float(m.group(0)), ".15g"), val)
            if t not in ("s", "inlineStr"):
                val = _written([(val, None)], font)
            b = borders[int(xf.get("borderId", 0))]
            sides = {s: b.find(X + s).get("style") for s in SIDES if b.find(X + s) is not None and b.find(X + s).get("style")}
            if sides:
                border[(r, ci)] = sides
            if val.strip():
                text[(r, ci)] = val.strip()
            if val or sides:
                last_r, last_c = max(last_r, r), max(last_c, ci)
    width_of = lambda i: next((w for a, b, w in widths if a <= i <= b), col_w)
    xs, ys = [0.0], [0.0]
    for i in range(last_c + 2):
        xs.append(xs[-1] + width_of(i))
    for i in range(last_r + 2):
        ys.append(ys[-1] + heights.get(i, row_h))
    merged = {}
    for m in (ws.find(X + "mergeCells") if ws.find(X + "mergeCells") is not None else []):
        a, _, b = m.get("ref").partition(":")
        at = lambda s: (int("".join(ch for ch in s if ch.isdigit())) - 1, col_index(s))
        merged[at(a)] = at(b or a)
    cells = Cells(name=name, text=text, border=border, merged=merged, xs=xs, ys=ys, hidden=hidden)
    cells.used = (last_r + 1, last_c + 1)  # rows and columns that hold a cell with text or a border
    cells.step = (width_of, lambda i: heights.get(i, row_h), col_w, row_h)
    return cells


def _edge(cells, c, r):
    """Left of column c and top of row r, also beyond the cells in use."""
    width_of, height_of, _, _ = cells.step
    x = cells.xs[c] if c < len(cells.xs) else cells.xs[-1] + sum(width_of(i) for i in range(len(cells.xs) - 1, c))
    y = cells.ys[r] if r < len(cells.ys) else cells.ys[-1] + sum(height_of(i) for i in range(len(cells.ys) - 1, r))
    return x, y


def anchors(drawing):
    """The anchors of a sheet's drawing, also those an mc:AlternateContent holds: its first choice that holds any, else its fallback."""
    out = []
    for an in drawing:
        if _local(an) == "AlternateContent":
            pick = next((c for c in an if _local(c) == "Choice" and len(c)), None)
            pick = pick if pick is not None else next((c for c in an if _local(c) == "Fallback"), None)
            out += anchors(pick) if pick is not None else []
        else:
            out.append(an)
    return out


def linked_range(pic):
    """The range of cells a linked picture shows, as the file writes it; None for any other picture."""
    camera = pic.find(".//" + CAMERA)
    return camera.get("cellRange") if camera is not None else None


def _linked_label(sheets, ref):
    """A linked picture's range with its sheet's page number: p2「素材」の $5:$5. A sheet not in the workbook is left as the file writes it."""
    sheet, _, cells = ref.rpartition("!")
    if not sheet:
        return f"このシートの {cells}"
    name = sheet[1:-1].replace("''", "'") if sheet.startswith("'") else sheet
    number = next((i for i, s in enumerate(sheets, 1) if s[0] == name), None)
    return f"p{number}「{name}」の {cells}" if number else ref


def sheet_number(path, name):
    """The number of the sheet called name, or None."""
    with zipfile.ZipFile(path) as z:
        return next((i for i, s in enumerate(_sheets(z), 1) if s[0] == name), None)


def range_box(cells, r1, c1, r2, c2):
    """[x, y, width, height] of the cells r1..r2, c1..c2, also beyond the cells in use."""
    x0, y0 = _edge(cells, c1, r1)
    x1, y1 = _edge(cells, c2 + 1, r2 + 1)
    return [x0, y0, x1 - x0, y1 - y0]


def image(path, name):
    """The bytes of an image file of the workbook, by the name Shape.image gives; None when there is none."""
    with zipfile.ZipFile(path) as z:
        full = "xl/media/" + posixpath.basename(name)
        return z.read(full) if full in z.namelist() else None


def _over(z, part, pg, place):
    """The drawing of a sheet: each anchored thing, with the box its anchor gives (place(anchor) -> box or None)."""
    dr = next((t for ty, t in _rels(z, part).values() if ty == "drawing"), None)
    if not dr:
        return
    images = {rid: posixpath.basename(target) for rid, (kind, target) in _rels(z, dr).items() if kind == "image"}

    def walk(el, m, top, box):
        n = _local(el)
        cnv = _child(el[0], "cNvPr") if n in ("grpSp", "sp", "cxnSp", "pic", "graphicFrame") and len(el) else None
        if cnv is not None and cnv.get("hidden") == "1":  # not drawn either
            return
        if n == "grpSp":
            xf = _child(_child(el, "grpSpPr"), "xfrm")
            if box is None:
                box = m.box(xf) if xf is not None else None
            elif xf is not None and round(int(xf.get("rot", 0)) / 60000) % 180 == 90:  # the anchor holds the turned outline
                box = [box[0] + box[2] / 2 - box[3] / 2, box[1] + box[3] / 2 - box[2] / 2, box[3], box[2]]
            if xf is None or box is None:
                return
            for c in el:
                walk(c, m.inside(xf, box), top or _ident(el), None)
            return
        if n not in ("sp", "cxnSp", "pic", "graphicFrame"):
            return
        ident = f"{_ident(el)}"
        sp = _child(el, "spPr")
        xf = _child(sp, "xfrm") if sp is not None else _child(el, "xfrm")
        if box is None:
            box = m.box(xf) if xf is not None else None
        elif xf is not None and round(int(xf.get("rot", 0)) / 60000) % 180 == 90:
            box = [box[0] + box[2] / 2 - box[3] / 2, box[1] + box[3] / 2 - box[2] / 2, box[3], box[2]]
        if box is None:
            return
        if n == "graphicFrame":
            pg.shapes.append(Shape(id=ident, box=box, kind="picture", group=top, geometry="chart" if el.find(".//{http://schemas.openxmlformats.org/drawingml/2006/chart}chart") is not None else None))
            return
        if n == "pic":
            blip = el.find(f".//{A}blip")
            pg.shapes.append(Shape(id=ident, box=box, kind="picture", group=top, image=images.get(blip.get(R + "embed")) if blip is not None else None,
                                   shows=linked_range(el) and _linked_label(_sheets(z), linked_range(el))))
            return
        geom = _child(sp, "prstGeom")
        geometry = geom.get("prst") if geom is not None else ("custom" if _child(sp, "custGeom") is not None else None)
        if n == "cxnSp" or geometry in LINE_GEOMETRIES:
            ln = _child(sp, "ln")
            dash = _child(ln, "prstDash")
            tip = lambda k: _child(ln, k) is not None and _child(ln, k).get("type", "none") != "none"
            st, en = el.find(f".//{A}stCxn"), el.find(f".//{A}endCxn")
            adjust = {gd.get("name"): int(gd.get("fmla").split()[1]) / 100000 for gd in geom.iter(A + "gd")} if geom is not None else {}
            path = _path(box, xf if xf is not None else {}, geometry, adjust)
            pg.lines.append(Line(id=ident, box=box, ends=[path[0], path[-1]], path=path, group=top,
                                 connects=[st.get("id") if st is not None else None, en.get("id") if en is not None else None],
                                 dashed=dash is not None and dash.get("val") != "solid", arrow=(tip("headEnd"), tip("tailEnd"))))
            return
        tx = _child(el, "txBody")
        paras = _paragraphs(tx) if tx is not None else []
        text = "\n".join(t for t, _, _ in paras)
        style = _child(el, "style")
        ref = lambda k: _child(style, k) is not None and _child(style, k).get("idx", "0") != "0"
        paint = lambda holder: any(_child(holder, k) is not None for k in ("solidFill", "gradFill", "blipFill", "pattFill"))
        ln = _child(sp, "ln")
        filled = paint(sp) or _child(sp, "noFill") is None and ref("fillRef")
        outlined = paint(ln) or _child(ln, "noFill") is None and ref("lnRef")
        pg.shapes.append(Shape(id=ident, box=box, kind="shape", text=text, geometry=geometry, group=top, frame_only=bool(text) and not filled and not outlined))
        pg.paragraphs += [Paragraph(frame=box, text=t, level=lvl, owner=ident) for t, lvl, _ in paras]

    for an in anchors(ET.fromstring(z.read(dr))):
        box = place(an)
        if box is not None:
            for el in an:
                walk(el, _Map(), None, box)


def page(path, number):
    with zipfile.ZipFile(path) as z:
        sheets = _sheets(z)
        if not 1 <= number <= len(sheets):
            raise SystemExit(f"no sheet {number}: the file has {len(sheets)}")
        name, part, hidden, chart_only = sheets[number - 1]
        if chart_only:  # no cells: the chart fills the sheet
            pg = Page(number=number, width=960, height=600, name=name)
            _over(z, part, pg, lambda an: [0, 0, 960, 600])
            return pg
        cells = _cells(z, name, part, hidden)
        pg = Page(number=number, width=0, height=0, name=name, cells=cells)

        def place(an):
            def at(e):
                x, y = _edge(cells, int(_child(e, "col").text), int(_child(e, "row").text))
                return x + int(_child(e, "colOff").text) / EMU, y + int(_child(e, "rowOff").text) / EMU
            if _local(an) == "twoCellAnchor":
                (ax, ay), (bx, by) = at(_child(an, "from")), at(_child(an, "to"))
                return [ax, ay, bx - ax, by - ay]
            if _local(an) == "oneCellAnchor":
                ax, ay = at(_child(an, "from"))
                return [ax, ay, int(_child(an, "ext").get("cx")) / EMU, int(_child(an, "ext").get("cy")) / EMU]
            return None

        _over(z, part, pg, place)
    width_of, height_of, _, _ = cells.step
    right = max([cells.xs[-1]] + [s.box[0] + s.box[2] for s in pg.shapes + pg.lines])
    bottom = max([cells.ys[-1]] + [s.box[1] + s.box[3] for s in pg.shapes + pg.lines])
    while cells.xs[-1] < right:  # things may lie beyond the cells in use
        cells.xs.append(cells.xs[-1] + (width_of(len(cells.xs) - 1) or 1))
    while cells.ys[-1] < bottom:
        cells.ys.append(cells.ys[-1] + (height_of(len(cells.ys) - 1) or 1))
    pg.width, pg.height = cells.xs[-1], cells.ys[-1]
    return pg
