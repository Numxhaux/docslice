"""The lettered grid an agent names areas with. Squares are named column then row: A1, B3, ... Z9, AA1."""
import re

BLUE = (37, 99, 235)


def col_name(i):
    return chr(65 + i) if i < 26 else "A" + chr(65 + i - 26)


def col_index(s):
    return ord(s) - 65 if len(s) == 1 else 26 + ord(s[1]) - 65


def square_box(a, b, cell):
    """The box two squares span, both included; None when a name is not a square's."""
    m = [re.fullmatch(r"(A?[A-Z])(\d+)", str(x)) for x in (a, b)]
    if not all(m):
        return None
    x0, x1 = sorted(col_index(k.group(1)) for k in m)
    y0, y1 = sorted(int(k.group(2)) - 1 for k in m)
    return [x0 * cell, y0 * cell, (x1 - x0 + 1) * cell, (y1 - y0 + 1) * cell]


def pictures(canvas, width, height, cols):
    """[(file name, Canvas)]: the page under the grid, and a tall page also in pieces so the names stay readable."""
    cell = width / cols
    rows = int(-(-height // cell))
    g = canvas.copy()
    for i in range(1, cols):
        g.fill((i * cell, 0, 1, height), BLUE)
    for j in range(1, rows):
        g.fill((0, j * cell, width, 1), BLUE)
    dot = max(1, round(cell / 70, 1))
    for i in range(cols):
        for j in range(rows):
            g.text(i * cell + 3 * dot, j * cell + 3 * dot, f"{col_name(i)}{j + 1}", BLUE, dot=dot, back=(255, 255, 255))
    out = [("grid.png", g)]
    if height > 1.4 * width:
        bands = int(-(-height // (1.2 * width)))
        step = int(-(-rows // bands)) * cell
        out += [(f"grid_{k + 1}.png", g.crop((0, k * step, width, min(step, height - k * step)))) for k in range(bands)]
    return out, rows
