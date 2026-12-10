"""LibreOffice turns the file into a PDF once; pictures and text positions are read from that PDF with poppler."""
import html
import os
import re
import shutil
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
