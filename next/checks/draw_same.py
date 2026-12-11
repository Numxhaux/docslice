"""Hold what the Go LibreOffice drawer and picture hand over against the first implementation's, for every page of the files named.

  python3 -I next/checks/draw_same.py FILE.pptx...

Per page: the picture, the picture marked every way, a cut of it, the cut with a margin, the color around a box, and the
lines of text. Pixels must be the same; numbers may differ by 1e-9 of their size. The first page's PNG is read back too.
Exits 1 when a page differs.
"""
import hashlib
import json
import os
import struct
import subprocess
import sys
import tempfile
import zlib

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(HERE, "..", "..", "src"))
sys.path.insert(0, HERE)
from docslice.draw.libreoffice import LibreOffice  # noqa: E402
from docslice.formats import reader  # noqa: E402
from read_same import differ  # noqa: E402


def summed(c):
    return dict(w=c.w, h=c.h, scale=c.scale, sha=hashlib.sha256(bytes(c.px)).hexdigest())


def marked(pic):
    c = pic.copy()
    w, h = c.w / c.scale, c.h / c.scale
    c.fill((10.3, 20.7, 50.5, 30.2), (255, 0, 0))
    c.frame((w * 0.2, h * 0.2, w * 0.3, h * 0.25), (0, 120, 255), 3, False)
    c.frame((w * 0.5, h * 0.5, w * 0.33, h * 0.21), (0, 160, 0), 2.5, True)
    c.line((-50, -20), (w + 40, h * 0.7), (200, 0, 200), 3, True)
    c.line((w * 0.1, h * 0.9), (w * 0.1, h * 0.1), (10, 10, 10), 1.5, False)
    c.arrow((w * 0.3, h * 0.8), (w * 0.77, h * 0.31), (255, 128, 0), 3, False)
    c.arrow((w * 0.9, h * 0.1), (w * 1.2, h * 0.4), (0, 0, 0), 2, True)
    c.text(w * 0.4, h * 0.1, "AB12?Z9 x", (0, 0, 0), 2.0, (255, 255, 0))
    c.text(5.5, 5.5, "Q7", (255, 255, 255), 1.0, None)
    return c, pic.around((w * 0.2, h * 0.2, w * 0.3, h * 0.25))


def pixels(png):
    """(width, height, pixels) of an 8-bit RGB PNG whose rows are not filtered."""
    assert png[:8] == b"\x89PNG\r\n\x1a\n"
    pos, data, size = 8, b"", None
    while pos < len(png):
        n, tag = struct.unpack(">I4s", png[pos:pos + 8])
        body = png[pos + 8:pos + 8 + n]
        assert struct.unpack(">I", png[pos + 8 + n:pos + 12 + n])[0] == zlib.crc32(tag + body), "a chunk's checksum is wrong"
        if tag == b"IHDR":
            size = struct.unpack(">IIBBBBB", body)
        data += body if tag == b"IDAT" else b""
        pos += 12 + n
    w, h = size[:2]
    assert size[2:] == (8, 2, 0, 0, 0)
    raw = zlib.decompress(data)
    assert len(raw) == h * (w * 3 + 1) and all(raw[y * (w * 3 + 1)] == 0 for y in range(h))
    return w, h, b"".join(raw[y * (w * 3 + 1) + 1:(y + 1) * (w * 3 + 1)] for y in range(h))


def main(files):
    drawer = LibreOffice()
    with tempfile.TemporaryDirectory() as d:
        binary, png = os.path.join(d, "drawdump"), os.path.join(d, "first.png")
        subprocess.run(["go", "build", "-o", binary, "./cmd/drawdump"], cwd=os.path.join(HERE, ".."), check=True)
        bad = pages = 0
        for path in files:
            ran = subprocess.run([binary, path, png], capture_output=True, text=True)
            if ran.returncode:
                print(f"{os.path.basename(path)}: drawdump failed: {ran.stderr.strip()}")
                bad += 1
                continue
            new, old, lines = json.loads(ran.stdout), [], []
            for n in range(1, reader(path).count(path) + 1):
                pic = drawer.picture(path, n)
                m, around = marked(pic)
                w, h = pic.w / pic.scale, pic.h / pic.scale
                cut = m.crop((w * 0.15, h * 0.15, w * 0.5, h * 0.4))
                old.append(dict(picture=summed(pic), marked=summed(m), cut=summed(cut), margin=summed(cut.margin(12.5, 20, (240, 240, 240))),
                                around=list(around), lines=json.loads(json.dumps(drawer.text_lines(path, n)))))
                if n == 1:
                    pw, ph, px = pixels(open(png, "rb").read())
                    if (pw, ph, px) != (m.w, m.h, bytes(m.px)):
                        lines.append("p1: the PNG does not read back as the marked picture")
            pages += len(old)
            lines += differ(old, new, "pages")
            print(f"{os.path.basename(path)}: pages {len(old)} | text lines {sum(len(p['lines']) for p in old)} | differences {len(lines)}")
            for line in lines[:12]:
                print("  " + line[:220])
            bad += bool(lines)
    print(f"files {len(files)} | pages {pages} | files that differ {bad}")
    raise SystemExit(1 if bad else 0)


if __name__ == "__main__":
    if len(sys.argv) < 2:
        raise SystemExit(__doc__)
    main(sys.argv[1:])
