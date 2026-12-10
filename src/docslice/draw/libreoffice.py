"""LibreOffice turns the file into a PDF once; pictures and text positions are read from that PDF with poppler."""
import base64
import html
import os
import re
import shutil
import struct
import subprocess
import xml.etree.ElementTree as ET

from ..image import Canvas

DPI = 192
FONT_DIRS = ["/System/Library/Fonts", "/System/Library/Fonts/Supplemental", "/Library/Fonts", os.path.expanduser("~/Library/Fonts"),
             "/usr/share/fonts", "/usr/local/share/fonts"]
# fonts a Japanese office file names that a machine may lack -> one to draw with instead
STAND_INS = {"メイリオ": "Hiragino Sans", "Meiryo": "Hiragino Sans", "Meiryo UI": "Hiragino Sans", "ＭＳ Ｐゴシック": "Hiragino Sans",
             "MS PGothic": "Hiragino Sans", "ＭＳ ゴシック": "Hiragino Sans", "MS Gothic": "Hiragino Sans", "游ゴシック": "Hiragino Sans",
             "Yu Gothic": "Hiragino Sans", "ＭＳ Ｐ明朝": "Hiragino Mincho ProN", "ＭＳ 明朝": "Hiragino Mincho ProN", "MS Mincho": "Hiragino Mincho ProN"}


def cache_dir():
    return os.path.abspath(os.environ.get("DOCSLICE_CACHE") or os.path.join(".docslice", "cache"))


def fonts_conf(cache):
    # headless LibreOffice does not look in the system's font folders by itself; without this, Japanese text is not drawn
    path = os.path.join(cache, "fonts.conf")
    dirs = "".join(f"<dir>{d}</dir>" for d in FONT_DIRS if os.path.isdir(d))
    also = {"Hiragino Sans": "Noto Sans CJK JP", "Hiragino Mincho ProN": "Noto Serif CJK JP"}  # where the first is not installed
    alias = "".join(f"<alias><family>{html.escape(a)}</family><prefer><family>{b}</family><family>{also[b]}</family></prefer></alias>" for a, b in STAND_INS.items())
    with open(path, "w", encoding="utf-8") as f:
        f.write(f'<?xml version="1.0"?><!DOCTYPE fontconfig SYSTEM "fonts.dtd"><fontconfig>{dirs}'
                f'<cachedir>{os.path.join(cache, "fontconfig")}</cachedir>{alias}</fontconfig>')
    return path


def file_cache(path):
    """A folder for what is made from this file as it is now."""
    st = os.stat(path)
    folder = os.path.join(cache_dir(), f"{os.path.splitext(os.path.basename(path))[0]}-{int(st.st_mtime)}-{st.st_size}")
    os.makedirs(folder, exist_ok=True)
    return folder


def pdf_picture(pdf, number, dpi=DPI):
    ppm = subprocess.run(["pdftoppm", "-f", str(number), "-l", str(number), "-r", str(dpi), pdf], capture_output=True, check=True).stdout
    return Canvas.from_ppm(ppm, scale=dpi / 96)


def pdf_text_lines(pdf, number):
    o = subprocess.run(["pdftotext", "-bbox-layout", "-f", str(number), "-l", str(number), pdf, "-"],
                       capture_output=True, check=True).stdout.decode("utf-8", "replace")
    root = ET.fromstring(re.sub(r'\sxmlns="[^"]+"', "", o, count=1))
    k, out = 96 / 72, []
    for ln in root.iter("line"):
        s = ""
        for _, t in sorted((float(x.get("xMin")), x.text or "") for x in ln.iter("word")):
            s += (" " if s and s[-1].isascii() and t[:1].isascii() else "") + t  # Japanese is written without spaces
        s = "".join(c for c in s if not "\ue000" <= c <= "\uf8ff").strip()  # bullet glyphs of symbol fonts are not text
        b = [float(ln.get(a)) * k for a in ("xMin", "yMin", "xMax", "yMax")]
        if s and b[2] > b[0] and b[3] > b[1]:
            out.append([b[0], b[1], b[2] - b[0], b[3] - b[1], s])
    return out


def office(cache, *args, **more):
    """Run LibreOffice with its own profile, so a conversion never touches the user's LibreOffice settings."""
    os.makedirs(cache, exist_ok=True)
    return subprocess.run(["soffice", f"-env:UserInstallation=file://{os.path.join(cache, 'profile')}", "--headless", *args],
                          env=dict(os.environ, FONTCONFIG_FILE=fonts_conf(cache)), stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, timeout=600, **more)


PAGE = (200, 280)  # mm: LibreOffice draws a drawing on an A4 page whatever size the file asks for
LONGEST = 4000  # a picture of an EMF has at most this many pixels on a side
FODG = ('<?xml version="1.0" encoding="UTF-8"?><office:document xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" '
        'xmlns:draw="urn:oasis:names:tc:opendocument:xmlns:drawing:1.0" xmlns:svg="urn:oasis:names:tc:opendocument:xmlns:svg-compatible:1.0" '
        'office:version="1.3" office:mimetype="application/vnd.oasis.opendocument.graphics"><office:body><office:drawing><draw:page draw:name="p">'
        '<draw:frame svg:x="0mm" svg:y="0mm" svg:width="{w}mm" svg:height="{h}mm"><draw:image><office:binary-data>{data}</office:binary-data></draw:image>'
        '</draw:frame></draw:page></office:drawing></office:body></office:document>')


def emf_frame(data):
    """(width, height) of an EMF in mm, as its header says; None when it has no size."""
    left, top, right, bottom = struct.unpack_from("<4i", data, 24)  # in 0.01 mm
    return ((right - left) / 100, (bottom - top) / 100) if right > left and bottom > top else None


def emf_pictures(emfs, folder, dpi=DPI):
    """{name: PNG file} for {name: the bytes of an EMF}. Each is laid at the corner of a page, shrunk to fit it, and cut out of the PDF of that page.

    One without a size, smaller than a pixel, or that LibreOffice makes no PDF of, is left out. LibreOffice or poppler failing is an error."""
    os.makedirs(folder, exist_ok=True)
    cache, laid = cache_dir(), {}
    for k, (name, data) in enumerate(sorted(emfs.items())):
        size = emf_frame(data)
        if not size:
            continue
        per_inch = min(dpi, LONGEST * 25.4 / max(size))
        pixels = [round(v / 25.4 * per_inch) for v in size]
        if min(pixels) < 1:
            continue
        fit = min(1, PAGE[0] / size[0], PAGE[1] / size[1])
        doc = os.path.join(folder, f"{k}.fodg")
        with open(doc, "w", encoding="utf-8") as f:
            f.write(FODG.format(w=size[0] * fit, h=size[1] * fit, data=base64.b64encode(data).decode()))
        laid[name] = (doc, pixels, per_inch / fit)  # the page holds the picture shrunk by `fit`
    if laid:
        office(cache, "--convert-to", "pdf", "--outdir", folder, *(doc for doc, _, _ in laid.values()), check=True)
    found = {}
    for name, (doc, pixels, r) in laid.items():
        pdf, out = doc[:-5] + ".pdf", os.path.join(folder, name)
        if os.path.exists(pdf):
            subprocess.run(["pdftoppm", "-r", f"{r:.2f}", "-x", "0", "-y", "0", "-W", str(pixels[0]), "-H", str(pixels[1]), "-png", "-singlefile", pdf, out],
                           capture_output=True, check=True)
            found[name] = out + ".png"
            os.remove(pdf)
        os.remove(doc)
    return found


class LibreOffice:
    def __init__(self):
        for tool in ("soffice", "pdftoppm", "pdftotext", "pdfinfo"):
            if not shutil.which(tool):
                raise SystemExit(f"the libreoffice drawer needs `{tool}` on PATH (LibreOffice and poppler)")

    def pdf(self, path):
        if not path.lower().endswith(".pptx"):
            raise SystemExit("the libreoffice drawer handles .pptx only: a sheet's pages in the PDF do not map to sheets")
        cache, folder = cache_dir(), file_cache(path)
        out = os.path.join(folder, os.path.splitext(os.path.basename(path))[0] + ".pdf")
        if not os.path.exists(out):
            office(cache, "--convert-to", "pdf", "--outdir", folder, os.path.abspath(path), check=True)
        return out

    def picture(self, path, number):
        return pdf_picture(self.pdf(path), number)

    def text_lines(self, path, number):
        return pdf_text_lines(self.pdf(path), number)
