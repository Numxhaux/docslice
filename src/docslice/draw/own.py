"""The package's own drawing of a sheet: SVG from the file's XML, turned into a PDF by a browser, read with poppler.

Charts and EMF images are not drawn here. Where LibreOffice is present it draws them: a chart takes the place of its hole, an EMF image is
placed as a PNG. A linked picture whose saved image is not drawn is drawn as the range of cells it shows.
"""
import base64
import bisect
import html
import html.parser
import os
import re
import shutil
import subprocess
import tempfile
import zipfile

from ..formats import xlsx
from . import svg as S
from .libreoffice import cache_dir, emf_pictures, file_cache, office, pdf_picture, pdf_text_lines

BROWSERS = ["/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", "/Applications/Chromium.app/Contents/MacOS/Chromium",
            "google-chrome", "chromium", "chromium-browser", "chrome"]
HOLE = re.compile(r'<rect x="([0-9.-]+)" y="([0-9.-]+)" width="([0-9.]+)" height="([0-9.]+)" fill="#F3E8FF"[^>]*/><text[^>]*>\[未対応: chart\]</text>')
PIXELS = 30e6  # a picture is drawn with at most about this many pixels


def sheet_svg(path, page, metafile=None):
    """The sheet drawn in the page's own size, so the row and column names laid over the picture fall on the rows and columns drawn.

    A linked picture whose saved image is not drawn shows the range it is linked to, drawn here."""
    with zipfile.ZipFile(path) as z:
        drawing = S.render_xlsx(z, page.number, (0, 0, page.width, page.height), max_rows=len(page.cells.ys), max_cols=len(page.cells.xs), metafile=metafile)[0]
    return LINKED_FRAME.sub(lambda m: linked_svg(path, page, html.unescape(m[3]), float(m[1]), float(m[2]), metafile) or m[0], drawing)


LINKED_FRAME = re.compile(r'<rect x="0\.0" y="0\.0" width="([0-9.]+)" height="([0-9.]+)" fill="#F3E8FF"[^>]*/><text[^>]*>\[' + xlsx.LINKED + r': ([^<]*)\]</text>')
CELLS = re.compile(r"\$?([A-Z]*)\$?([0-9]*)")
ROWS, COLUMNS = 1048576, 16384  # the most a sheet has


def linked_svg(path, page, ref, w, h, metafile=None):
    """The range ref (素材!$5:$5, 'a b'!$A$1:$C$3, $B$2) drawn over a w x h frame placed at 0, 0; None when it names no range of a sheet here."""
    sheet, _, cells = ref.rpartition("!")
    number = xlsx.sheet_number(path, sheet[1:-1].replace("''", "'") if sheet.startswith("'") else sheet) if sheet else page.number
    ends = [CELLS.fullmatch(e) for e in cells.split(":")]
    if number is None or len(ends) > 2 or not all(ends) or any(bool(e[1]) != bool(ends[0][1]) or bool(e[2]) != bool(ends[0][2]) for e in ends):
        return None
    src = page if number == page.number else xlsx.page(path, number)
    if src.cells is None or not (ends[0][1] or ends[0][2]):
        return None
    rows = sorted(int(e[2]) - 1 for e in ends) if ends[0][2] else [0, src.cells.used[0] - 1]  # a whole column runs over the rows in use
    cols = sorted(xlsx.col_index(e[1]) for e in ends) if ends[0][1] else [0, src.cells.used[1] - 1]
    r1, r2, c1, c2 = rows[0], rows[-1], cols[0], cols[-1]
    if r2 >= ROWS or c2 >= COLUMNS:  # no sheet goes so far: only a broken file says so
        return None
    x, y, rw, rh = xlsx.range_box(src.cells, r1, c1, r2, c2)
    if rw <= 0 or rh <= 0:
        return None
    pad = _edge_rule(src.cells, r1, c1, r2, c2) / 2  # a rule on the range's edge is drawn across it: half lies outside the range
    with zipfile.ZipFile(path) as z:  # through the next row and column: a rule of theirs can lie on the range's edge
        inner = S.render_xlsx(z, number, (x - pad, y - pad, rw + 2 * pad, rh + 2 * pad), max_rows=r2 + 2, max_cols=c2 + 2, metafile=metafile)[0]
    inner = HOLE.sub(lambda m: m[0].replace("[未対応: chart]", f"[未対応: {xlsx.LINKED}の中のグラフ]"), inner)  # charts are filled by where they lie on the page, and these lie in the range
    sx, sy = w / rw, h / rh
    return re.sub(r"^<svg [^>]*?(viewBox=\"[^\"]*\")", lambda m: f'<svg x="{-pad * sx:.2f}" y="{-pad * sy:.2f}" width="{w + 2 * pad * sx:.2f}" '
                  f'height="{h + 2 * pad * sy:.2f}" preserveAspectRatio="none" {m[1]}', inner, count=1)


def _edge_rule(cells, r1, c1, r2, c2):
    """The width of the widest rule drawn along the outside of the range, 0 when none is."""
    edge = ([((r1, c), "top", (r1 - 1, c), "bottom") for c in range(c1, c2 + 1)] + [((r2, c), "bottom", (r2 + 1, c), "top") for c in range(c1, c2 + 1)]
            + [((r, c1), "left", (r, c1 - 1), "right") for r in range(r1, r2 + 1)] + [((r, c2), "right", (r, c2 + 1), "left") for r in range(r1, r2 + 1)])
    styles = [cells.border.get(cell, {}).get(side) or cells.border.get(next_to, {}).get(its_side) for cell, side, next_to, its_side in edge]
    return max((S.BORDER_W.get(s, 1) for s in styles if s), default=0)


class _Pictures(html.parser.HTMLParser):
    """The pictures in the web page LibreOffice makes of a workbook: (table, row, column, file, size), tables in sheet order."""

    def __init__(self):
        super().__init__()
        self.table, self.row, self.col, self.at, self.taken, self.found = 0, -1, 0, (0, 0), set(), []

    def handle_starttag(self, tag, attrs):
        a = dict(attrs)
        if tag == "table":
            self.table, self.row, self.taken = self.table + 1, -1, set()
        elif tag == "tr":
            self.row, self.col = self.row + 1, 0
        elif tag in ("td", "th"):
            while (self.row, self.col) in self.taken:
                self.col += 1
            self.at = (self.row, self.col)
            for r in range(int(a.get("rowspan", 1))):
                for c in range(int(a.get("colspan", 1))):
                    self.taken.add((self.row + r, self.col + c))
        elif tag == "img":
            self.found.append((self.table, *self.at, a.get("src"), int(a.get("width", 0)) * int(a.get("height", 0))))


class Own:
    def __init__(self):
        self.browser = os.environ.get("DOCSLICE_BROWSER") or next((b for b in BROWSERS if os.path.exists(b) or shutil.which(b)), None)
        if not self.browser:
            raise SystemExit("the own drawer needs a Chromium browser (set DOCSLICE_BROWSER to its program)")
        for tool in ("pdftoppm", "pdftotext"):
            if not shutil.which(tool):
                raise SystemExit(f"the own drawer needs `{tool}` on PATH (poppler)")
        self.undrawn = {}  # {(path, number): charts left as holes}

    def _charts(self, path):
        """{sheet number: [(row, column, picture file)]}: LibreOffice writes each thing lying over the cells as a picture of its own."""
        with zipfile.ZipFile(path) as z:
            if not any(n.startswith("xl/charts/") for n in z.namelist()) or not shutil.which("soffice"):
                return {}
        folder = os.path.join(file_cache(path), "charts")
        page = os.path.join(folder, os.path.splitext(os.path.basename(path))[0] + ".html")
        if not os.path.exists(page):
            os.makedirs(folder, exist_ok=True)
            office(cache_dir(), "--convert-to", "html", "--outdir", folder, os.path.abspath(path))
        if not os.path.exists(page):
            return {}
        p = _Pictures()
        with open(page, encoding="utf-8", errors="ignore") as f:
            p.feed(f.read())
        found = {}
        for table, row, col, src, size in p.found:
            if size >= 10000:  # the small ones are the arrows and labels
                found.setdefault(table, []).append((row, col, os.path.join(folder, src)))
        return found

    def _metafile(self, path, part):
        """The PNG bytes of LibreOffice's picture of an EMF image of the workbook, or None.

        The pictures of a workbook are made in a folder of their own and kept only once all are made, so a failed making is made again."""
        kept = file_cache(path)
        folder = os.path.join(kept, "metafiles")
        if not os.path.isdir(folder):
            if not shutil.which("soffice"):
                return None
            with zipfile.ZipFile(path) as z:
                media = {n: z.read(n) for n in z.namelist() if n.startswith("xl/media/")}
            making = tempfile.mkdtemp(dir=kept, prefix="making-metafiles-")
            try:
                emf_pictures({n.replace("/", "_"): d for n, d in media.items() if S.image_kind(d, n) == "emf"}, making)
                try:
                    os.rename(making, folder)
                except OSError:
                    if not os.path.isdir(folder):  # else another run kept its pictures first, and those are used
                        raise
            finally:
                shutil.rmtree(making, ignore_errors=True)
        try:
            with open(os.path.join(folder, part.replace("/", "_") + ".png"), "rb") as f:
                return f.read()
        except FileNotFoundError:
            return None

    def chart_picture(self, path, number):
        """The file of LibreOffice's picture of a sheet that is a chart and nothing else, or None."""
        found = self._charts(path).get(number, [])
        return found[0][2] if found else None

    def pdf(self, path, number):
        if not path.lower().endswith((".xlsx", ".xlsm")):
            raise SystemExit("the own drawer handles Excel sheets only")
        out = os.path.join(file_cache(path), f"sheet{number}.pdf")
        left = out + ".holes"
        if not os.path.exists(out):
            page = xlsx.page(path, number)
            drawing = sheet_svg(path, page, lambda part: self._metafile(path, part))
            drawn = self._charts(path).get(number, []) if HOLE.search(drawing) else []
            holes = [0]

            def fill(m):  # the hole takes LibreOffice's picture of the chart anchored at the same cell
                x, y, w, h = (float(v) for v in m.groups())
                if not drawn:
                    holes[0] += 1
                    return m.group(0)
                r, c = bisect.bisect_right(page.cells.ys, y + 0.5) - 1, bisect.bisect_right(page.cells.xs, x + 0.5) - 1
                with open(min(drawn, key=lambda d: abs(d[0] - r) + abs(d[1] - c))[2], "rb") as f:
                    data = base64.b64encode(f.read()).decode()
                return (f'<rect x="{x}" y="{y}" width="{w}" height="{h}" fill="#FFFFFF"/>'
                        f'<image x="{x}" y="{y}" width="{w}" height="{h}" preserveAspectRatio="none" href="data:image/png;base64,{data}"/>')

            drawing = HOLE.sub(fill, drawing)
            w, h = int(-(-page.width // 1)), int(-(-page.height // 1))
            web = out[:-4] + ".html"
            with open(web, "w", encoding="utf-8") as f:
                f.write(f'<!doctype html><meta charset="utf-8"><style>@page{{size:{w}px {h}px;margin:0}}html,body{{margin:0}}svg{{display:block}}</style>{drawing}')
            subprocess.run([self.browser, "--headless", "--disable-gpu", "--no-pdf-header-footer", *os.environ.get("DOCSLICE_BROWSER_ARGS", "").split(),
                            f"--print-to-pdf={out}", "file://" + web],
                           stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, timeout=300, check=True)
            os.remove(web)
            with open(left, "w") as f:
                f.write(str(holes[0]))
        with open(left) as f:
            self.undrawn[(path, number)] = int(f.read())
        return out

    def picture(self, path, number):
        pdf = self.pdf(path, number)
        page = xlsx.page(path, number)
        scale = max(0.5, min(2.0, (PIXELS / max(page.width * page.height, 1)) ** 0.5))
        return pdf_picture(pdf, 1, dpi=round(96 * scale))

    def text_lines(self, path, number):
        return pdf_text_lines(self.pdf(path, number), 1)
