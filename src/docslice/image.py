"""A page picture that can be marked and cut, with nothing but the standard library.

Coordinates given to a Canvas are CSS pixels; `scale` is image pixels per CSS pixel.
"""
import math
import struct
import zlib

# 5 x 7 dots, enough to name grid squares and number areas
_GLYPHS = {
    "A": "01110 10001 10001 11111 10001 10001 10001", "B": "11110 10001 10001 11110 10001 10001 11110",
    "C": "01110 10001 10000 10000 10000 10001 01110", "D": "11110 10001 10001 10001 10001 10001 11110",
    "E": "11111 10000 10000 11110 10000 10000 11111", "F": "11111 10000 10000 11110 10000 10000 10000",
    "G": "01110 10001 10000 10111 10001 10001 01111", "H": "10001 10001 10001 11111 10001 10001 10001",
    "I": "01110 00100 00100 00100 00100 00100 01110", "J": "00111 00010 00010 00010 00010 10010 01100",
    "K": "10001 10010 10100 11000 10100 10010 10001", "L": "10000 10000 10000 10000 10000 10000 11111",
    "M": "10001 11011 10101 10101 10001 10001 10001", "N": "10001 11001 10101 10011 10001 10001 10001",
    "O": "01110 10001 10001 10001 10001 10001 01110", "P": "11110 10001 10001 11110 10000 10000 10000",
    "Q": "01110 10001 10001 10001 10101 10010 01101", "R": "11110 10001 10001 11110 10100 10010 10001",
    "S": "01111 10000 10000 01110 00001 00001 11110", "T": "11111 00100 00100 00100 00100 00100 00100",
    "U": "10001 10001 10001 10001 10001 10001 01110", "V": "10001 10001 10001 10001 10001 01010 00100",
    "W": "10001 10001 10001 10101 10101 11011 10001", "X": "10001 10001 01010 00100 01010 10001 10001",
    "Y": "10001 10001 01010 00100 00100 00100 00100", "Z": "11111 00001 00010 00100 01000 10000 11111",
    "0": "01110 10001 10011 10101 11001 10001 01110", "1": "00100 01100 00100 00100 00100 00100 01110",
    "2": "01110 10001 00001 00010 00100 01000 11111", "3": "11110 00001 00001 01110 00001 00001 11110",
    "4": "00010 00110 01010 10010 11111 00010 00010", "5": "11111 10000 11110 00001 00001 10001 01110",
    "6": "00110 01000 10000 11110 10001 10001 01110", "7": "11111 00001 00010 00100 01000 01000 01000",
    "8": "01110 10001 10001 01110 10001 10001 01110", "9": "01110 10001 10001 01111 00001 00010 01100",
    "?": "01110 10001 00001 00010 00100 00000 00100",
}


class Canvas:
    def __init__(self, width, height, rgb, scale=1.0):
        self.w, self.h, self.px, self.scale = width, height, bytearray(rgb), scale

    @classmethod
    def from_ppm(cls, data, scale=1.0):
        """A binary PPM (P6, 8 bits a channel), as pdftoppm writes."""
        fields, pos = [], 0
        while len(fields) < 4:
            while data[pos:pos + 1].isspace():
                pos += 1
            if data[pos:pos + 1] == b"#":
                pos = data.index(b"\n", pos) + 1
                continue
            end = pos
            while not data[end:end + 1].isspace():
                end += 1
            fields.append(data[pos:end])
            pos = end
        if fields[0] != b"P6" or fields[3] != b"255":
            raise ValueError("not an 8-bit binary PPM")
        w, h = int(fields[1]), int(fields[2])
        return cls(w, h, data[pos + 1:pos + 1 + w * h * 3], scale)

    def copy(self):
        return Canvas(self.w, self.h, self.px, self.scale)

    def _i(self, v):
        return int(round(v * self.scale))

    def around(self, box):
        """The color met most often just outside a box (in CSS pixels): what lies behind what the box holds."""
        x0, y0, x1, y1 = self._i(box[0]) - 1, self._i(box[1]) - 1, self._i(box[0] + box[2]), self._i(box[1] + box[3])
        ring = [(x, y) for x in range(x0, x1 + 1) for y in (y0, y1)] + [(x, y) for y in range(y0, y1 + 1) for x in (x0, x1)]
        seen = {}
        for x, y in ring:
            if 0 <= x < self.w and 0 <= y < self.h:
                i = (y * self.w + x) * 3
                c = tuple(self.px[i:i + 3])
                seen[c] = seen.get(c, 0) + 1
        return max(seen, key=seen.get) if seen else (255, 255, 255)

    def fill(self, box, color):
        """A filled rectangle; box in CSS pixels."""
        x0, y0 = max(0, self._i(box[0])), max(0, self._i(box[1]))
        x1, y1 = min(self.w, self._i(box[0] + box[2])), min(self.h, self._i(box[1] + box[3]))
        if x1 <= x0:
            return
        row = bytes(color) * (x1 - x0)
        for y in range(y0, y1):
            o = (y * self.w + x0) * 3
            self.px[o:o + len(row)] = row

    def frame(self, box, color, width=3, dashed=False):
        """The outline of a rectangle, drawn inside-out from the box's edge."""
        x, y, w, h = box
        for k, (bx, by, bw, bh) in enumerate(((x - width, y - width, w + 2 * width, width), (x - width, y + h, w + 2 * width, width),
                                              (x - width, y, width, h), (x + w, y, width, h))):
            if not dashed:
                self.fill((bx, by, bw, bh), color)
                continue
            n, horiz = 0, k < 2
            while n < (bw if horiz else bh):
                self.fill((bx + n, by, min(10, bw - n), bh) if horiz else (bx, by + n, bw, min(10, bh - n)), color)
                n += 16

    def line(self, a, b, color, width=3, dashed=False):
        """A straight line from point a to point b (CSS pixels). Only the part on the picture is stepped along."""
        dx, dy = b[0] - a[0], b[1] - a[1]
        n = max(1, int(math.hypot(dx, dy)))
        lo, hi = 0.0, 1.0  # the part of the line, from a (0) to b (1), within the picture and a width around it
        for d, p, edge in ((dx, a[0], -width), (-dx, -a[0], -(self.w / self.scale + width)), (dy, a[1], -width), (-dy, -a[1], -(self.h / self.scale + width))):
            if d == 0:
                if p < edge:
                    return
            elif d > 0:
                lo = max(lo, (edge - p) / d)
            else:
                hi = min(hi, (edge - p) / d)
        for k in range(math.floor(lo * n), math.ceil(hi * n) + 1):
            if dashed and k % 16 >= 10:
                continue
            self.fill((a[0] + dx * k / n - width / 2, a[1] + dy * k / n - width / 2, width, width), color)

    def arrow(self, a, b, color, width=3, dashed=False):
        """A line from a to b with a head at b."""
        self.line(a, b, color, width, dashed)
        angle, size = math.atan2(b[1] - a[1], b[0] - a[0]), 6 * width
        for turn in (2.6, -2.6):
            self.line(b, (b[0] + size * math.cos(angle + turn), b[1] + size * math.sin(angle + turn)), color, width)

    def text(self, x, y, s, color, dot=1.0, back=None):
        """Capital letters and digits, top left at (x, y); each dot is `dot` CSS pixels."""
        if back is not None:
            self.fill((x - dot, y - dot, (len(s) * 6 + 1) * dot, 9 * dot), back)
        for n, ch in enumerate(s):
            for r, row in enumerate(_GLYPHS.get(ch, "").split()):
                for c, on in enumerate(row):
                    if on == "1":
                        self.fill((x + (n * 6 + c) * dot, y + r * dot, dot, dot), color)

    def crop(self, box):
        x0, y0 = max(0, self._i(box[0])), max(0, self._i(box[1]))
        x1, y1 = min(self.w, self._i(box[0] + box[2])), min(self.h, self._i(box[1] + box[3]))
        x1, y1 = max(x1, x0 + 1), max(y1, y0 + 1)
        out = bytearray()
        for y in range(y0, y1):
            o = (y * self.w + x0) * 3
            out += self.px[o:o + (x1 - x0) * 3]
        return Canvas(x1 - x0, y1 - y0, out, self.scale)

    def margin(self, left, top, color):
        """The picture with room added at its left and top (CSS pixels)."""
        dl, dt = self._i(left), self._i(top)
        w, stride = self.w + dl, self.w * 3
        out = bytearray(bytes(color) * (w * dt))
        for y in range(self.h):
            out += bytes(color) * dl + self.px[y * stride:(y + 1) * stride]
        return Canvas(w, self.h + dt, out, self.scale)

    def png(self):
        raw = bytearray()
        stride = self.w * 3
        for y in range(self.h):
            raw += b"\0" + self.px[y * stride:(y + 1) * stride]

        def chunk(tag, body):
            return struct.pack(">I", len(body)) + tag + body + struct.pack(">I", zlib.crc32(tag + body))

        return (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", self.w, self.h, 8, 2, 0, 0, 0))
                + chunk(b"IDAT", zlib.compress(bytes(raw), 6)) + chunk(b"IEND", b""))

    def save(self, path):
        with open(path, "wb") as f:
            f.write(self.png())
