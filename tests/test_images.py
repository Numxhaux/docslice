import base64
import os
import shutil
import struct
import sys
import tempfile
import unittest
import zipfile
import zlib
from unittest import mock

sys.path.insert(0, os.path.join(os.path.dirname(__file__), "..", "src"))

from docslice.draw import libreoffice, own
from docslice.draw import svg as S
from docslice.formats import xlsx

NS = 'xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"'
REL = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
PNG = base64.b64decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==")
DRAWS = shutil.which("soffice") and shutil.which("pdftoppm")


def emf(width, height):
    """An EMF of width x height mm, black all over."""
    bounds = (0, 0, width * 10 - 1, height * 10 - 1)  # 10 device units to the mm
    records = struct.pack("<3I", 37, 12, 0x80000004) + struct.pack("<2I4i", 43, 24, *bounds) + struct.pack("<5I", 14, 20, 0, 0, 20)
    return struct.pack("<2I4i4i4I2H3I4i", 1, 88, *bounds, 0, 0, width * 100, height * 100, 0x464D4520, 0x10000, 88 + len(records), 4, 1, 0, 0, 0, 0,
                       10000, 10000, 1000, 1000) + records


def pixels(path):
    """(width, height, rows of RGB bytes) of an 8-bit RGB PNG file."""
    with open(path, "rb") as f:
        data = f.read()
    at, packed = 8, b""
    while at < len(data):
        n, tag = struct.unpack_from(">I4s", data, at)
        if tag == b"IHDR":
            w, h, depth, colour = struct.unpack_from(">IIBB", data, at + 8)
            assert (depth, colour) == (8, 2), (depth, colour)
        if tag == b"IDAT":
            packed += data[at + 8:at + 8 + n]
        at += 12 + n
    raw, rows, before = zlib.decompress(packed), [], bytes(w * 3)
    for y in range(h):
        kind, line = raw[y * (w * 3 + 1)], bytearray(raw[y * (w * 3 + 1) + 1:(y + 1) * (w * 3 + 1)])
        for i in range(len(line)):
            a, b, c = line[i - 3] if i >= 3 else 0, before[i], before[i - 3] if i >= 3 else 0
            paeth = min((a, b, c), key=lambda v: abs(a + b - c - v))
            line[i] = (line[i] + (0, a, b, (a + b) // 2, paeth)[kind]) & 255
        rows.append(bytes(line))
        before = line
    return w, h, rows


def book(d, name, body):
    """A workbook with one picture over A1, its image file stored under `name`."""
    rels = lambda inner: f'<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">{inner}</Relationships>'
    xdr, a = "http://schemas.openxmlformats.org/drawingml/2006/spreadsheetDrawing", "http://schemas.openxmlformats.org/drawingml/2006/main"
    parts = {
        "xl/workbook.xml": f'<workbook {NS}><sheets><sheet name="図" sheetId="1" r:id="rId1"/></sheets></workbook>',
        "xl/_rels/workbook.xml.rels": rels(f'<Relationship Id="rId1" Type="{REL}/worksheet" Target="worksheets/sheet1.xml"/>'),
        "xl/worksheets/sheet1.xml": f'<worksheet {NS}><sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>図</t></is></c></row></sheetData></worksheet>',
        "xl/worksheets/_rels/sheet1.xml.rels": rels(f'<Relationship Id="rId1" Type="{REL}/drawing" Target="../drawings/drawing1.xml"/>'),
        "xl/drawings/_rels/drawing1.xml.rels": rels(f'<Relationship Id="rId7" Type="{REL}/image" Target="../media/{name}"/>'),
        "xl/drawings/drawing1.xml": f'<xdr:wsDr xmlns:xdr="{xdr}" xmlns:a="{a}" xmlns:r="{REL}"><xdr:oneCellAnchor><xdr:from><xdr:col>0</xdr:col><xdr:colOff>0</xdr:colOff><xdr:row>0</xdr:row><xdr:rowOff>0</xdr:rowOff></xdr:from>'
                                    '<xdr:ext cx="95250" cy="95250"/><xdr:pic><xdr:nvPicPr><xdr:cNvPr id="5" name="p"/></xdr:nvPicPr><xdr:blipFill><a:blip r:embed="rId7"/></xdr:blipFill><xdr:spPr/></xdr:pic></xdr:oneCellAnchor></xdr:wsDr>',
        f"xl/media/{name}": body,
        "xl/styles.xml": f'<styleSheet {NS}><fonts><font><name val="ＭＳ Ｐゴシック"/></font></fonts><fills><fill/></fills><borders><border/></borders><cellXfs><xf numFmtId="0" borderId="0"/></cellXfs></styleSheet>',
    }
    path = os.path.join(d, "t.xlsx")
    with zipfile.ZipFile(path, "w") as z:
        for part, content in parts.items():
            z.writestr(part, content)
    return path


def drawn(name, body, metafile=None):
    with tempfile.TemporaryDirectory() as d:
        path = book(d, name, body)
        return own.sheet_svg(path, xlsx.page(path, 1), metafile)


def placed(data):
    return f'href="data:image/png;base64,{base64.b64encode(data).decode()}"'


class Kinds(unittest.TestCase):
    def test_an_image_is_known_by_its_first_bytes(self):
        for data, kind in ((PNG, "png"), (b"\xff\xd8\xff\xe0 jfif", "jpeg"), (b"GIF89a..", "gif"), (b"BM....", "bmp"), (emf(10, 10), "emf"),
                           (b'<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg"/>', "svg"), (b"\x00\x01what", None), (b"", None)):
            self.assertEqual(S.image_kind(data, "image1.tmp"), kind, data[:12])

    def test_a_file_named_svg_is_one(self):
        self.assertEqual(S.image_kind(b"<!-- a long comment first -->" + b" " * 2000 + b"<svg/>", "image1.SVG"), "svg")

    def test_a_png_under_another_extension_is_drawn(self):
        got = drawn("image1.tmp", PNG)
        self.assertIn(placed(PNG), got)
        self.assertNotIn("[画像:", got)

    def test_bytes_that_are_no_image_leave_the_name_in_a_frame(self):
        self.assertIn("[画像: image1.png]", drawn("image1.png", b"not a png"))


class Metafiles(unittest.TestCase):
    def test_an_emf_is_placed_as_the_png_it_is_given(self):
        asked = []
        got = drawn("image1.emf", emf(10, 10), lambda part: asked.append(part) or b"picture of it")
        self.assertEqual(asked, ["xl/media/image1.emf"])
        self.assertIn(placed(b"picture of it"), got)
        self.assertNotIn("[画像:", got)

    def test_an_emf_nobody_draws_leaves_its_name_in_a_frame(self):
        for metafile in (None, lambda part: None):
            got = drawn("image1.emf", emf(10, 10), metafile)
            self.assertIn("[画像: image1.emf]", got)
            self.assertNotIn("<image", got)

    def test_a_png_is_not_asked_of_the_metafile_drawer(self):
        self.assertIn(placed(PNG), drawn("image1.png", PNG, lambda part: self.fail(part)))

    def test_the_size_of_an_emf_is_its_frame(self):
        self.assertEqual(libreoffice.emf_frame(emf(50, 20)), (50, 20))
        flat = bytearray(emf(50, 20))
        struct.pack_into("<4i", flat, 24, 0, 0, 5000, 0)
        self.assertIsNone(libreoffice.emf_frame(bytes(flat)))

    @unittest.skipUnless(DRAWS, "needs LibreOffice and poppler")
    def test_libreoffice_cuts_each_emf_out_at_its_own_size(self):
        flat = bytearray(emf(50, 20))
        struct.pack_into("<4i", flat, 24, 0, 0, 0, 0)
        with tempfile.TemporaryDirectory() as d, mock.patch.dict(os.environ, DOCSLICE_CACHE=os.path.join(d, "cache")):
            found = libreoffice.emf_pictures({"small": emf(50, 20), "wide": emf(400, 50), "long": emf(100, 1000), "flat": bytes(flat)}, os.path.join(d, "out"))
            self.assertEqual(sorted(found), ["long", "small", "wide"])
            self.assertEqual(sorted(os.listdir(os.path.join(d, "out"))), ["long.png", "small.png", "wide.png"])
            for name, size in (("small", (378, 151)), ("wide", (3024, 378)), ("long", (400, 4000))):  # 192 dots to the inch, 4000 at most
                w, h, rows = pixels(found[name])
                self.assertEqual((w, h), size, name)
                # black from corner to corner: the picture fills the PNG, and nothing of the page around it is in it
                for x, y in ((2, 2), (w // 2, h // 2), (w - 3, 2), (2, h - 3), (w - 3, h - 3)):
                    self.assertEqual(rows[y][x * 3:x * 3 + 3], b"\0\0\0", (name, x, y))

    @unittest.skipUnless(DRAWS, "needs LibreOffice and poppler")
    def test_the_emf_of_a_workbook_is_drawn_once_and_kept(self):
        with tempfile.TemporaryDirectory() as d, mock.patch.dict(os.environ, DOCSLICE_CACHE=os.path.join(d, "cache")):
            path = book(d, "image1.emf", emf(50, 20))
            drawer = own.Own.__new__(own.Own)
            first = drawer._metafile(path, "xl/media/image1.emf")
            self.assertEqual(first[:8], b"\x89PNG\r\n\x1a\n")
            self.assertIsNone(drawer._metafile(path, "xl/media/image2.emf"))
            with mock.patch.object(own, "emf_pictures", side_effect=AssertionError("drawn twice")):
                self.assertEqual(drawer._metafile(path, "xl/media/image1.emf"), first)

    def test_without_libreoffice_an_emf_is_not_drawn_and_nothing_is_kept(self):
        with tempfile.TemporaryDirectory() as d, mock.patch.dict(os.environ, DOCSLICE_CACHE=os.path.join(d, "cache")):
            path = book(d, "image1.emf", emf(50, 20))
            with mock.patch.object(own.shutil, "which", return_value=None):
                self.assertIsNone(own.Own.__new__(own.Own)._metafile(path, "xl/media/image1.emf"))
            self.assertFalse(os.path.exists(os.path.join(libreoffice.file_cache(path), "metafiles")))


if __name__ == "__main__":
    unittest.main()
