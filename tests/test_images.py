import base64
import os
import re
import shutil
import struct
import subprocess
import sys
import tempfile
import unittest
import xml.etree.ElementTree as ET
import zipfile
import zlib
from unittest import mock

sys.path.insert(0, os.path.join(os.path.dirname(__file__), "..", "src"))

from docslice import sheetfacts
from docslice.draw import libreoffice, own
from docslice.draw import svg as S
from docslice.formats import xlsx
from docslice.materials import Cells

NS = 'xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"'
REL = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
PNG = base64.b64decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==")
DRAWS = shutil.which("soffice") and shutil.which("pdftoppm")


def emf(width, height, left=0, top=0):
    """An EMF of width x height mm whose frame starts at (left, top) mm: its left half black, its right half not painted."""
    x, y = left * 10, top * 10  # 10 device units to the mm
    bounds = (x, y, x + width * 10 - 1, y + height * 10 - 1)
    records = (struct.pack("<3I", 37, 12, 0x80000004) + struct.pack("<2I4i", 43, 24, x, y, x + width * 5, y + height * 10 - 1)
               + struct.pack("<5I", 14, 20, 0, 0, 20))
    return struct.pack("<2I4i4i4I2H3I4i", 1, 88, *bounds, left * 100, top * 100, (left + width) * 100, (top + height) * 100, 0x464D4520, 0x10000,
                       88 + len(records), 4, 1, 0, 0, 0, 0, 10000, 10000, 1000, 1000) + records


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


def book(d, name, body, more=None):
    """A workbook with one picture over A1, its image file stored under `name`; `body` None stores no such file. `more` is other parts."""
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
        **({f"xl/media/{name}": body} if body is not None else {}), **(more or {}),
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
        other_start, other_mark = bytearray(emf(10, 10)), bytearray(emf(10, 10))
        other_start[0], other_mark[40] = 2, 0
        for data, kind in ((PNG, "png"), (PNG + b"<svg", "png"), (b"\xff\xd8\xff\xe0 jfif", "jpeg"), (b"\xff\xd8\x00", None), (b"GIF89a..", "gif"), (b"GIFT", None),
                           (b"BM\x46\x00\x00\x00\x00\x00\x00\x00\x36", "bmp"), (b"BM is how this note begins", None),
                           (emf(10, 10), "emf"), (bytes(other_start), None), (bytes(other_mark), None),
                           (b'<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg"/>', "svg"), (b" " * 2000 + b"<svg/>", None),
                           (b"\x00\x01what", None), (b"", None)):
            self.assertEqual(S.image_kind(data, "image1.tmp"), kind, data[:12])

    def test_a_file_named_svg_is_one(self):
        self.assertEqual(S.image_kind(b"<!-- a long comment first -->" + b" " * 2000 + b"<svg/>", "image1.SVG"), "svg")

    def test_a_png_under_another_extension_is_drawn(self):
        got = drawn("image1.tmp", PNG)
        self.assertIn(placed(PNG), got)
        self.assertNotIn("[画像:", got)

    def test_an_image_is_placed_as_the_kind_it_is(self):
        jpeg = b"\xff\xd8\xff\xe0 jfif"
        self.assertIn(f'href="data:image/jpeg;base64,{base64.b64encode(jpeg).decode()}"', drawn("image1.png", jpeg))

    def test_bytes_that_are_no_image_leave_the_name_in_a_frame(self):
        self.assertIn("[画像: image1.png]", drawn("image1.png", b"not a png"))

    def test_an_image_file_the_workbook_lacks_leaves_its_name_in_a_frame(self):
        got = drawn("image1.png", None)
        self.assertIn("[画像: image1.png]", got)
        self.assertNotIn("<image", got)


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
        flat, speck = bytearray(emf(50, 20)), bytearray(emf(50, 20))
        struct.pack_into("<4i", flat, 24, 0, 0, 0, 0)
        struct.pack_into("<4i", speck, 24, 0, 0, 5000, 6)  # 0.06 mm high: less than a pixel
        with tempfile.TemporaryDirectory() as d, mock.patch.dict(os.environ, DOCSLICE_CACHE=os.path.join(d, "cache")):
            found = libreoffice.emf_pictures({"small": emf(50, 20), "wide": emf(400, 50), "long": emf(100, 1000), "moved": emf(50, 20, left=30, top=40),
                                              "flat": bytes(flat), "speck": bytes(speck)}, os.path.join(d, "out"))
            self.assertEqual(sorted(found), ["long", "moved", "small", "wide"])
            self.assertEqual(sorted(os.listdir(os.path.join(d, "out"))), ["long.png", "moved.png", "small.png", "wide.png"])
            for name, size in (("small", (378, 151)), ("wide", (3024, 378)), ("long", (400, 4000)), ("moved", (378, 151))):  # 192 dots to the inch, 4000 at most
                w, h, rows = pixels(found[name])
                self.assertEqual((w, h), size, name)
                # the left half black from top to bottom, the right half white: the picture fills the PNG, and nothing of the page around it is in it
                for x, y, colour in ((2, 2, 0), (2, h - 3, 0), (w // 4, h // 2, 0), (w * 3 // 4, h // 2, 255), (w - 3, 2, 255), (w - 3, h - 3, 255)):
                    self.assertEqual(rows[y][x * 3:x * 3 + 3], bytes([colour] * 3), (name, x, y))

    def test_nothing_is_run_for_no_emf(self):
        with tempfile.TemporaryDirectory() as d, mock.patch.object(libreoffice, "office", side_effect=AssertionError("run")):
            self.assertEqual(libreoffice.emf_pictures({}, os.path.join(d, "out")), {})

    def test_an_emf_libreoffice_makes_no_pdf_of_is_left_out(self):
        with tempfile.TemporaryDirectory() as d, mock.patch.dict(os.environ, DOCSLICE_CACHE=os.path.join(d, "cache")), \
                mock.patch.object(libreoffice, "office") as office:
            self.assertEqual(libreoffice.emf_pictures({"a": emf(50, 20)}, os.path.join(d, "out")), {})
            self.assertEqual(os.listdir(os.path.join(d, "out")), [])
            self.assertEqual(office.call_args.kwargs, {"check": True})

    @unittest.skipUnless(DRAWS, "needs LibreOffice and poppler")
    def test_the_emf_of_a_workbook_is_drawn_once_and_kept(self):
        with tempfile.TemporaryDirectory() as d, mock.patch.dict(os.environ, DOCSLICE_CACHE=os.path.join(d, "cache")):
            path = book(d, "image1.emf", emf(50, 20), {"xl/media/image2.tmp": PNG, "xl/embeddings/old.emf": emf(10, 10)})
            drawer = own.Own.__new__(own.Own)
            with mock.patch.object(own, "emf_pictures", wraps=own.emf_pictures) as made:
                first = drawer._metafile(path, "xl/media/image1.emf")
            self.assertEqual(sorted(made.call_args.args[0]), ["xl_media_image1.emf"])
            self.assertEqual(first[:8], b"\x89PNG\r\n\x1a\n")
            self.assertEqual(os.listdir(libreoffice.file_cache(path)), ["metafiles"])
            self.assertEqual(os.listdir(os.path.join(libreoffice.file_cache(path), "metafiles")), ["xl_media_image1.emf.png"])
            self.assertIsNone(drawer._metafile(path, "xl/media/image2.emf"))
            # what is kept is used without LibreOffice
            with mock.patch.object(own, "emf_pictures", side_effect=AssertionError("drawn twice")), mock.patch.object(own.shutil, "which", return_value=None):
                self.assertEqual(drawer._metafile(path, "xl/media/image1.emf"), first)

    def test_pictures_whose_making_failed_are_not_kept(self):
        def made(emfs, folder):
            with open(os.path.join(folder, "xl_media_image1.emf.png"), "wb") as f:
                f.write(b"picture")

        def half_made(emfs, folder):
            made(emfs, folder)
            raise subprocess.TimeoutExpired("soffice", 600)

        with tempfile.TemporaryDirectory() as d, mock.patch.dict(os.environ, DOCSLICE_CACHE=os.path.join(d, "cache")), \
                mock.patch.object(own.shutil, "which", return_value="/somewhere/soffice"):
            path = book(d, "image1.emf", emf(50, 20))
            drawer = own.Own.__new__(own.Own)
            with mock.patch.object(own, "emf_pictures", side_effect=half_made), self.assertRaises(subprocess.TimeoutExpired):
                drawer._metafile(path, "xl/media/image1.emf")
            self.assertEqual(os.listdir(libreoffice.file_cache(path)), [])
            with mock.patch.object(own, "emf_pictures", side_effect=made):
                self.assertEqual(drawer._metafile(path, "xl/media/image1.emf"), b"picture")

    def test_pictures_another_run_kept_first_are_used(self):
        def late(emfs, folder):  # while these were being made, another run kept its own
            kept = os.path.join(os.path.dirname(folder), "metafiles")
            os.makedirs(kept)
            with open(os.path.join(kept, "xl_media_image1.emf.png"), "wb") as f:
                f.write(b"theirs")
            with open(os.path.join(folder, "xl_media_image1.emf.png"), "wb") as f:
                f.write(b"mine")

        with tempfile.TemporaryDirectory() as d, mock.patch.dict(os.environ, DOCSLICE_CACHE=os.path.join(d, "cache")), \
                mock.patch.object(own.shutil, "which", return_value="/somewhere/soffice"), mock.patch.object(own, "emf_pictures", side_effect=late):
            path = book(d, "image1.emf", emf(50, 20))
            self.assertEqual(own.Own.__new__(own.Own)._metafile(path, "xl/media/image1.emf"), b"theirs")
            self.assertEqual(os.listdir(libreoffice.file_cache(path)), ["metafiles"])

    def test_without_libreoffice_an_emf_is_not_drawn_and_nothing_is_kept(self):
        with tempfile.TemporaryDirectory() as d, mock.patch.dict(os.environ, DOCSLICE_CACHE=os.path.join(d, "cache")):
            path = book(d, "image1.emf", emf(50, 20))
            with mock.patch.object(own.shutil, "which", side_effect=lambda tool: None if tool == "soffice" else "/somewhere/" + tool), \
                    mock.patch.object(own, "emf_pictures", side_effect=AssertionError("drawn")):
                self.assertIsNone(own.Own.__new__(own.Own)._metafile(path, "xl/media/image1.emf"))
            self.assertEqual(os.listdir(libreoffice.file_cache(path)), [])

    def test_a_sheet_is_drawn_with_the_emf_pictures_of_its_workbook(self):
        class Drawn(Exception):
            pass

        def stop(path, page, metafile):
            raise Drawn(metafile)

        with tempfile.TemporaryDirectory() as d, mock.patch.dict(os.environ, DOCSLICE_CACHE=os.path.join(d, "cache")):
            path = book(d, "image1.emf", emf(50, 20))
            drawer = own.Own.__new__(own.Own)
            with mock.patch.object(own, "sheet_svg", side_effect=stop), self.assertRaises(Drawn) as raised:
                drawer.pdf(path, 1)
            with mock.patch.object(drawer, "_metafile", side_effect=lambda *asked: asked):
                self.assertEqual(raised.exception.args[0]("xl/media/image1.emf"), (path, "xl/media/image1.emf"))


def linked_book(d, ref, saved=None, source="素材", wrapped=False):
    """A workbook whose sheet 1 has a linked picture of ref over B3:F6, and whose hidden sheet `source` holds a ruled row 5 between rows 4 and 6.
    `saved` is the picture's saved image (bytes of a PNG), or None for none. `wrapped` puts the anchor in an mc:AlternateContent, as the spec allows."""
    rels = lambda inner: f'<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">{inner}</Relationships>'
    xdr, a = "http://schemas.openxmlformats.org/drawingml/2006/spreadsheetDrawing", "http://schemas.openxmlformats.org/drawingml/2006/main"
    cell = lambda t, c, r: f"<xdr:{t}><xdr:col>{c}</xdr:col><xdr:colOff>0</xdr:colOff><xdr:row>{r}</xdr:row><xdr:rowOff>0</xdr:rowOff></xdr:{t}>"
    row = lambda r, s, *texts: f'<row r="{r}">' + "".join(f'<c r="{"ABCD"[i]}{r}" s="{s}" t="inlineStr"><is><t>{t}</t></is></c>' for i, t in enumerate(texts)) + "</row>"
    parts = {
        "xl/workbook.xml": f'<workbook {NS}><sheets><sheet name="本文" sheetId="1" r:id="rId1"/><sheet name="{source.replace("&", "&amp;")}" sheetId="2" state="hidden" r:id="rId2"/></sheets></workbook>',
        "xl/_rels/workbook.xml.rels": rels(f'<Relationship Id="rId1" Type="{REL}/worksheet" Target="worksheets/sheet1.xml"/><Relationship Id="rId2" Type="{REL}/worksheet" Target="worksheets/sheet2.xml"/>'),
        "xl/worksheets/sheet1.xml": f'<worksheet {NS}><sheetData>{row(1, 0, "本文")}</sheetData><drawing r:id="rId1"/></worksheet>',
        "xl/worksheets/_rels/sheet1.xml.rels": rels(f'<Relationship Id="rId1" Type="{REL}/drawing" Target="../drawings/drawing1.xml"/>'),
        "xl/drawings/_rels/drawing1.xml.rels": rels(f'<Relationship Id="rId7" Type="{REL}/image" Target="../media/image1.png"/>' if saved else ""),
        "xl/drawings/drawing1.xml": f'<xdr:wsDr xmlns:xdr="{xdr}" xmlns:a="{a}" xmlns:r="{REL}" xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006">'
                                    + ('<mc:AlternateContent><mc:Choice xmlns:a14="http://schemas.microsoft.com/office/drawing/2010/main" Requires="a14">' if wrapped else "")
                                    + f'<xdr:twoCellAnchor>{cell("from", 1, 2)}{cell("to", 6, 6)}'
                                    '<xdr:pic><xdr:nvPicPr><xdr:cNvPr id="5" name="p"/><xdr:cNvPicPr><a:extLst><a:ext uri="{84589F7E-364E-4c9e-8A38-B11213B215E9}">'
                                    f'<a14:cameraTool xmlns:a14="http://schemas.microsoft.com/office/drawing/2010/main" cellRange="{ref.replace("&", "&amp;")}" spid="_x0000_s1025"/>'
                                    '</a:ext></a:extLst></xdr:cNvPicPr></xdr:nvPicPr>'
                                    f'<xdr:blipFill>{"<a:blip r:embed=\"rId7\"/>" if saved else "<a:blip/>"}</xdr:blipFill><xdr:spPr/></xdr:pic><xdr:clientData/></xdr:twoCellAnchor>'
                                    + ('</mc:Choice><mc:Fallback/></mc:AlternateContent>' if wrapped else "") + '</xdr:wsDr>',
        "xl/worksheets/sheet2.xml": f'<worksheet {NS}><sheetData>{row(4, 0, "上の行")}{row(5, 1, "品目", "数量", "備考")}{row(6, 0, "下の行")}</sheetData></worksheet>',
        **({"xl/media/image1.png": saved} if saved else {}),
        "xl/styles.xml": f'<styleSheet {NS}><fonts><font><name val="ＭＳ Ｐゴシック"/></font></fonts><fills><fill/></fills>'
                         '<borders><border/><border><left style="thick"/><right style="thin"/><top style="thin"/><bottom style="thin"/></border></borders>'
                         '<cellXfs><xf numFmtId="0" borderId="0"/><xf numFmtId="0" borderId="1"/></cellXfs></styleSheet>',
    }
    path = os.path.join(d, "linked.xlsx")
    with zipfile.ZipFile(path, "w") as z:
        for part, content in parts.items():
            z.writestr(part, content)
    return path


def linked(ref, saved=None, source="素材", wrapped=False):
    """The drawing of sheet 1 of linked_book, and its page."""
    with tempfile.TemporaryDirectory() as d:
        path = linked_book(d, ref, saved, source, wrapped)
        page = xlsx.page(path, 1)
        return own.sheet_svg(path, page), page


class LinkedPictures(unittest.TestCase):
    def test_a_linked_picture_says_the_range_it_shows(self):
        _, page = linked("素材!$5:$5")
        self.assertEqual([s.shows for s in page.shapes], ["p2「素材」の $5:$5"])

    def test_the_facts_of_a_linked_picture_name_the_range(self):
        _, page = linked("素材!$5:$5")
        self.assertIn("- 画像（リンクされた図: p2「素材」の $5:$5 を映した絵。この番地はそのシートのもの） B3:F6", sheetfacts.facts(page))

    def test_without_a_saved_image_the_range_of_a_hidden_sheet_is_drawn_in_the_frame(self):
        drawing, _ = linked("素材!$5:$5")
        self.assertNotIn("[リンクされた図", drawing)
        frame = re.search(r'<svg x="[^"]*" y="[^"]*" width="([^"]*)" height="([^"]*)" preserveAspectRatio="none" viewBox="([^"]*)"', drawing)
        self.assertIsNotNone(frame)
        inner = drawing[frame.start():]
        for text in ("品目", "数量", "備考"):
            self.assertIn(text, inner)

    @unittest.skipUnless(own.Own().browser and shutil.which("pdftotext"), "needs a browser and poppler")
    def test_the_drawn_page_holds_the_text_of_the_range_and_of_no_other_row(self):
        with tempfile.TemporaryDirectory() as d, mock.patch.dict(os.environ, DOCSLICE_CACHE=os.path.join(d, "cache")):
            path = linked_book(d, "素材!$5:$5")
            text = " ".join(line[4] for line in own.Own().text_lines(path, 1))
        self.assertIn("品目", text)
        self.assertNotIn("上の行", text)
        self.assertNotIn("下の行", text)

    def test_the_frame_takes_the_range_whole_with_the_rules_on_its_edge(self):
        drawing, _ = linked("素材!$A$5:$C$5")
        x, y, w, h = map(float, re.search(r'preserveAspectRatio="none" viewBox="([^"]*)"', drawing)[1].split())
        with tempfile.TemporaryDirectory() as d:
            cells = xlsx.page(linked_book(d, "素材!$A$5:$C$5"), 2).cells
        rx, ry, rw, rh = xlsx.range_box(cells, 4, 0, 4, 2)
        pad = 1.5  # half the thick rule on the left of A5
        self.assertEqual((x, y, w, h), (rx - pad, ry - pad, rw + 2 * pad, rh + 2 * pad))

    def test_the_frame_holds_the_range_stretched_to_it_with_the_margin_stretched_alike(self):
        drawing, page = linked("素材!$A$5:$C$5")
        fx, fy, fw, fh = page.shapes[0].box
        with tempfile.TemporaryDirectory() as d:
            rw, rh = xlsx.range_box(xlsx.page(linked_book(d, "素材!$A$5:$C$5"), 2).cells, 4, 0, 4, 2)[2:]
        sx, sy, pad = fw / rw, fh / rh, 1.5
        got = re.search(r'<svg x="([^"]*)" y="([^"]*)" width="([^"]*)" height="([^"]*)" preserveAspectRatio="none"', drawing).groups()
        self.assertEqual(got, tuple(f"{v:.2f}" for v in (-pad * sx, -pad * sy, fw + 2 * pad * sx, fh + 2 * pad * sy)))
        self.assertIn(f'<g transform="translate({fx:.2f} {fy:.2f})">', drawing)

    def test_a_reversed_range_is_the_same_range(self):
        box = lambda ref: re.search(r'preserveAspectRatio="none" viewBox="([^"]*)"', linked(ref)[0])[1]
        self.assertEqual(box("素材!$C$5:$A$5"), box("素材!$A$5:$C$5"))
        self.assertEqual(box("素材!$6:$5"), box("素材!$5:$6"))

    def test_a_whole_column_runs_over_the_rows_in_use_and_no_further(self):
        drawing, _ = linked("素材!$A:$A")
        with tempfile.TemporaryDirectory() as d:
            cells = xlsx.page(linked_book(d, "素材!$A:$A"), 2).cells
        x, y, w, h = map(float, re.search(r'preserveAspectRatio="none" viewBox="([^"]*)"', drawing)[1].split())
        self.assertEqual(h - 3, xlsx.range_box(cells, 0, 0, cells.used[0] - 1, 0)[3])  # 3: the thick rule on the left of A5, half on each side

    def test_a_range_of_the_sheet_the_picture_is_on_is_read_there(self):
        drawing, page = linked("$A$1")
        x, y, w, h = map(float, re.search(r'preserveAspectRatio="none" viewBox="([^"]*)"', drawing)[1].split())
        self.assertEqual([x, y, w, h], xlsx.range_box(page.cells, 0, 0, 0, 0))
        self.assertEqual(page.shapes[0].shows, "このシートの $A$1")

    def test_the_range_is_drawn_through_the_row_and_column_after_it(self):
        with tempfile.TemporaryDirectory() as d:
            path = linked_book(d, "素材!$B$5:$C$5")
            with mock.patch.object(own.S, "render_xlsx", wraps=own.S.render_xlsx) as drawn:
                own.sheet_svg(path, xlsx.page(path, 1))
        self.assertEqual((drawn.call_args.kwargs["max_rows"], drawn.call_args.kwargs["max_cols"]), (6, 4))

    def test_a_range_of_no_size_is_left_as_a_frame(self):
        with tempfile.TemporaryDirectory() as d:
            path = linked_book(d, "素材!$5:$5")
            with mock.patch.object(own.xlsx, "range_box", return_value=[0, 0, 0, 18]):
                self.assertIsNone(own.linked_svg(path, xlsx.page(path, 1), "素材!$5:$5", 9, 9))

    def test_each_side_takes_the_rule_of_the_cell_next_to_it(self):
        xs, ys = [0, 10, 20, 30], [0, 10, 20, 30]
        for border in ({(0, 1): {"bottom": "medium"}}, {(1, 0): {"right": "medium"}}, {(1, 2): {"left": "medium"}}, {(2, 1): {"top": "medium"}},
                       {(1, 1): {"top": "medium"}}, {(1, 1): {"right": "medium"}}):
            self.assertEqual(own._edge_rule(Cells("s", {}, border, {}, xs, ys), 1, 1, 1, 1), 2, border)
        self.assertEqual(own._edge_rule(Cells("s", {}, {(0, 2): {"bottom": "medium"}}, {}, xs, ys), 1, 1, 1, 2), 2)  # the last column of the top row

    def test_no_rule_on_the_edge_takes_nothing_around_the_range(self):
        self.assertEqual(own._edge_rule(Cells("s", {}, {}, {}, [0, 10, 20], [0, 10, 20]), 0, 0, 1, 1), 0)

    def test_a_rule_of_the_cell_next_to_the_range_counts_as_its_edge(self):
        cells = Cells("s", {}, {(2, 0): {"top": "medium"}}, {}, [0, 10, 20], [0, 10, 20, 30])
        self.assertEqual(own._edge_rule(cells, 0, 0, 1, 0), 2)

    def test_a_range_of_cells_and_a_whole_column_are_drawn(self):
        for ref in ("素材!$B$5:$C$5", "素材!B5", "素材!$B:$B"):
            drawing, _ = linked(ref)
            self.assertNotIn("[リンクされた図", drawing, ref)
            self.assertIn("数量", drawing, ref)

    def test_a_linked_picture_in_an_alternate_content_is_read_and_drawn(self):
        drawing, page = linked("素材!$5:$5", wrapped=True)
        self.assertEqual([s.shows for s in page.shapes], ["p2「素材」の $5:$5"])
        self.assertIn("品目", drawing)

    def test_a_whole_row_runs_over_the_columns_in_use_and_no_further(self):
        drawing, _ = linked("素材!$5:$5")
        with tempfile.TemporaryDirectory() as d:
            cells = xlsx.page(linked_book(d, "素材!$5:$5"), 2).cells
        x, y, w, h = map(float, re.search(r'preserveAspectRatio="none" viewBox="([^"]*)"', drawing)[1].split())
        self.assertEqual(x + w - 1.5, xlsx.range_box(cells, 4, 0, 4, 2)[2])  # A..C hold text; 1.5 is half the thick rule on the left of A5

    def test_the_range_is_drawn_with_the_emf_pictures_of_its_workbook(self):
        with tempfile.TemporaryDirectory() as d:
            path = linked_book(d, "素材!$5:$5")
            given = lambda part: None
            with mock.patch.object(own.S, "render_xlsx", wraps=own.S.render_xlsx) as drawn:
                own.sheet_svg(path, xlsx.page(path, 1), given)
        self.assertTrue(all(c.kwargs.get("metafile") is given for c in drawn.call_args_list))

    def test_a_chart_in_the_range_is_not_taken_for_a_chart_of_the_sheet(self):
        hole = '<rect x="0.0" y="0.0" width="9.0" height="9.0" fill="#F3E8FF" stroke="#9333EA"/><text x="4" y="13">[未対応: chart]</text>'
        with tempfile.TemporaryDirectory() as d:
            path = linked_book(d, "素材!$5:$5")
            with mock.patch.object(own.S, "render_xlsx", return_value=(f'<svg viewBox="0 0 9 9">{hole}</svg>', {})):
                inner = own.linked_svg(path, xlsx.page(path, 1), "素材!$5:$5", 9, 9)
        self.assertIsNone(own.HOLE.search(inner))

    def test_an_alternate_content_gives_its_choice_else_its_fallback(self):
        mc = 'xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006"'
        root = ET.fromstring(f'<wsDr {mc}><a/><mc:AlternateContent><mc:Choice><b/></mc:Choice><mc:Fallback><c/></mc:Fallback></mc:AlternateContent>'
                             '<mc:AlternateContent><mc:Choice/><mc:Fallback><d/></mc:Fallback></mc:AlternateContent><mc:AlternateContent><mc:Choice/></mc:AlternateContent>'
                             '<mc:AlternateContent><mc:Choice><mc:AlternateContent><mc:Choice><e/></mc:Choice></mc:AlternateContent></mc:Choice></mc:AlternateContent></wsDr>')
        self.assertEqual([e.tag for e in xlsx.anchors(root)], ["a", "b", "d", "e"])

    def test_a_hidden_shape_is_not_in_the_facts(self):
        with tempfile.TemporaryDirectory() as d:
            path = linked_book(d, "素材!$5:$5")
            with zipfile.ZipFile(path) as z:
                parts = {n: z.read(n) for n in z.namelist()}
            parts["xl/drawings/drawing1.xml"] = parts["xl/drawings/drawing1.xml"].replace(b'name="p"/>', b'name="p" hidden="1"/>')
            with zipfile.ZipFile(path, "w") as z:
                for n, c in parts.items():
                    z.writestr(n, c)
            self.assertEqual(xlsx.page(path, 1).shapes, [])

    def test_the_shapes_of_a_hidden_group_are_not_in_the_facts(self):
        with tempfile.TemporaryDirectory() as d:
            path = linked_book(d, "素材!$5:$5")
            with zipfile.ZipFile(path) as z:
                parts = {n: z.read(n) for n in z.namelist()}
            group = (b'<xdr:grpSp><xdr:nvGrpSpPr><xdr:cNvPr id="4" name="g" hidden="1"/><xdr:cNvGrpSpPr/></xdr:nvGrpSpPr>'
                     b'<xdr:grpSpPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="1" cy="1"/><a:chOff x="0" y="0"/><a:chExt cx="1" cy="1"/></a:xfrm></xdr:grpSpPr>')
            parts["xl/drawings/drawing1.xml"] = parts["xl/drawings/drawing1.xml"].replace(b"<xdr:pic>", group + b"<xdr:pic>").replace(b"<xdr:spPr/></xdr:pic>", b'<xdr:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="1" cy="1"/></a:xfrm></xdr:spPr></xdr:pic></xdr:grpSp>')
            with zipfile.ZipFile(path, "w") as z:
                for n, c in parts.items():
                    z.writestr(n, c)
            self.assertEqual(xlsx.page(path, 1).shapes, [])
            parts["xl/drawings/drawing1.xml"] = parts["xl/drawings/drawing1.xml"].replace(b' hidden="1"', b"")
            with zipfile.ZipFile(path, "w") as z:
                for n, c in parts.items():
                    z.writestr(n, c)
            self.assertEqual(len(xlsx.page(path, 1).shapes), 1)  # the same group, shown

    def test_a_range_on_no_sheet_of_the_workbook_is_named_as_the_file_writes_it(self):
        _, page = linked("ない!$5:$5")
        self.assertEqual(page.shapes[0].shows, "ない!$5:$5")

    def test_a_sheet_name_in_quotes_is_read(self):
        for ref, name in (("'素 材''s'!$5:$5", "素 材's"), ("'素!材'!$5:$5", "素!材"), ("'A&B'!$5:$5", "A&B")):
            drawing, page = linked(ref, source=name)
            self.assertNotIn("[リンクされた図", drawing, ref)
            self.assertIn("品目", drawing, ref)
            self.assertEqual(page.shapes[0].shows, f"p2「{name}」の $5:$5")

    def test_a_saved_image_that_is_drawn_is_used_and_the_range_is_not(self):
        drawing, _ = linked("素材!$5:$5", saved=PNG)
        self.assertIn(placed(PNG), drawing)
        self.assertNotIn("品目", drawing)

    def test_a_range_that_names_no_sheet_here_leaves_the_frame(self):
        for ref in ("ない!$5:$5", "[1]素材!$5:$5", "名前つき範囲", "素材!$A5:$5", "素材!A1:B2:C3", "素材!$A:$B5", "素材!", "素材!$A$1:$A$99999999999", "素材!$XFE$1", "素材!$A$1048577"):
            drawing, _ = linked(ref)
            self.assertIn(f"[リンクされた図: {ref.replace('&', '&amp;')}]", drawing, ref)


class Running(unittest.TestCase):
    def test_libreoffice_runs_headless_with_its_own_profile_and_the_fonts(self):
        with tempfile.TemporaryDirectory() as d, mock.patch.object(libreoffice.subprocess, "run") as run:
            cache = os.path.join(d, "cache")
            libreoffice.office(cache, "--convert-to", "pdf", "a.pptx", check=True)
            (command,), more = run.call_args
            self.assertEqual(command, ["soffice", f"-env:UserInstallation=file://{cache}/profile", "--headless", "--convert-to", "pdf", "a.pptx"])
            self.assertEqual(more["env"]["FONTCONFIG_FILE"], os.path.join(cache, "fonts.conf"))
            self.assertTrue(os.path.exists(more["env"]["FONTCONFIG_FILE"]))
            self.assertEqual((more["stdout"], more["stderr"], more["check"]), (subprocess.DEVNULL, subprocess.DEVNULL, True))

    def test_a_presentation_is_turned_into_a_pdf_and_a_failure_is_an_error(self):
        with tempfile.TemporaryDirectory() as d, mock.patch.dict(os.environ, DOCSLICE_CACHE=os.path.join(d, "cache")), \
                mock.patch.object(libreoffice, "office") as office:
            path = os.path.join(d, "a.pptx")
            open(path, "w").close()
            pdf = libreoffice.LibreOffice.__new__(libreoffice.LibreOffice).pdf(os.path.relpath(path))
            folder = libreoffice.file_cache(path)
            self.assertEqual(pdf, os.path.join(folder, "a.pdf"))
            self.assertEqual(office.call_args, mock.call(os.path.join(d, "cache"), "--convert-to", "pdf", "--outdir", folder, path, check=True))

    def test_the_charts_of_a_workbook_come_from_its_web_page(self):
        with tempfile.TemporaryDirectory() as d, mock.patch.dict(os.environ, DOCSLICE_CACHE=os.path.join(d, "cache")), \
                mock.patch.object(own, "office") as office, mock.patch.object(own.shutil, "which", return_value="/somewhere/soffice"):
            path = book(d, "image1.png", PNG, {"xl/charts/chart1.xml": "<c/>"})
            self.assertEqual(own.Own.__new__(own.Own)._charts(os.path.relpath(path)), {})
            folder = os.path.join(libreoffice.file_cache(path), "charts")
            self.assertEqual(office.call_args, mock.call(os.path.join(d, "cache"), "--convert-to", "html", "--outdir", folder, path))


if __name__ == "__main__":
    unittest.main()
