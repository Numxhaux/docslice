"""A flow drawn again from its structure alone (flow.Flow.structure), as SVG, for a person to hold against the file's picture.

Every box stands where the file has it and every line runs where the file's line runs, so what was read wrongly shows as a difference.
What position settled is drawn in orange and what is not settled in red; what the file records is black.
"""
import base64
from html import escape

COLOR = dict(file="#111827", position="#B45309", unsettled="#DC2626")
LANE = "#F3F4F6"
BRACKETS = ("leftBracket", "rightBracket", "leftBrace", "rightBrace")


def _lines_of(name, width, size):
    """The name broken to the box's width: at its own breaks first, then by length (a full-width letter is one size wide)."""
    out = []
    for part in name.split(" "):
        row, used = "", 0.0
        for ch in part:
            w = size if ord(ch) > 0x2E7F else size * 0.55
            if row and used + w > width:
                out.append(row)
                row, used = "", 0.0
            row, used = row + ch, used + w
        if row:
            out.append(row)
    return out or [""]


def _text(x, y, rows, size, color, anchor="middle"):
    top = y - (len(rows) - 1) * size * 0.6
    return "".join(f'<text x="{x:.1f}" y="{top + k * size * 1.2:.1f}" font-size="{size}" fill="{color}" text-anchor="{anchor}" dominant-baseline="middle">{escape(r)}</text>'
                   for k, r in enumerate(rows))


def svg(structure, box, title="", images=None):
    """images: {name: bytes} of the image files the boxes are drawn with; each is drawn where the file has it."""
    xs = [box[0], box[0] + box[2]] + [v for n in structure["nodes"] for b in (n["box"], n.get("name_box")) if b for v in (b[0], b[0] + b[2])]
    ys = [box[1], box[1] + box[3]] + [v for n in structure["nodes"] for b in (n["box"], n.get("name_box")) if b for v in (b[1], b[1] + b[3])]
    xs += [x for ln in structure["lines"] for x, _ in ln["points"]]
    ys += [y for ln in structure["lines"] for _, y in ln["points"]]
    x0, y0 = min(xs) - 4, min(ys) - 4  # everything that was read is in view, also what reaches out of the area
    w, h = max(xs) + 4 - x0, max(ys) + 14 - y0
    size, foot = 8, 26
    out = [f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="{x0:.1f} {y0:.1f} {w:.1f} {h + foot:.1f}" width="{w * 2:.0f}" height="{(h + foot) * 2:.0f}" '
           f'font-family="Hiragino Sans, Noto Sans CJK JP, Yu Gothic, sans-serif">',
           '<defs>' + "".join(f'<marker id="a-{k}" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="6" markerHeight="6" orient="auto-start-reverse">'
                              f'<path d="M0,0 L10,5 L0,10 z" fill="{c}"/></marker>' for k, c in COLOR.items()) + '</defs>',
           f'<rect x="{x0:.1f}" y="{y0:.1f}" width="{w:.1f}" height="{h + foot:.1f}" fill="#ffffff"/>']
    lane = {ln["id"]: ln for ln in structure["lanes"]}
    full = lambda ln: (full(lane[ln["within"]]) + " / " if ln["within"] else "") + ln["name"]
    for ln in structure["lanes"]:
        if any(o["within"] == ln["id"] for o in structure["lanes"]):  # drawn through the lanes within it, each named with it
            continue
        a, b = ln["start"], ln["end"]
        if ln["runs"] == "across":
            out.append(f'<rect x="{x0 + 2:.1f}" y="{a:.1f}" width="{w - 4:.1f}" height="{b - a:.1f}" fill="{LANE}" stroke="#9CA3AF" stroke-width="0.6"/>')
            out.append(_text(x0 + 6, a + 8, [full(ln)], 9, "#374151", "start"))
        else:
            out.append(f'<rect x="{a:.1f}" y="{y0 + 2:.1f}" width="{b - a:.1f}" height="{h - 4:.1f}" fill="{LANE}" stroke="#9CA3AF" stroke-width="0.6"/>')
            out.append(_text((a + b) / 2, y0 + 9, [full(ln)], 9, "#374151"))
    for (ax, ay), (bx, by) in structure["lane_lines"]:
        out.append(f'<line x1="{ax:.1f}" y1="{ay:.1f}" x2="{bx:.1f}" y2="{by:.1f}" stroke="#9CA3AF" stroke-width="0.6"/>')
    by_id = {n["id"]: n for n in structure["nodes"]}

    def picture(im):
        kind = "jpeg" if im["name"].lower().endswith((".jpg", ".jpeg")) else im["name"].rsplit(".", 1)[-1].lower()
        ix, iy, iw, ih = im["box"]
        return f'<image x="{ix:.1f}" y="{iy:.1f}" width="{iw:.1f}" height="{ih:.1f}" href="data:image/{kind};base64,{base64.b64encode((images or {})[im["name"]]).decode()}"/>'

    tied = {i for ln in structure["lines"] for i in (ln["from"], ln["to"]) if i}
    for ln in structure["lines"]:
        pts = ln["points"]
        if len(pts) < 2:
            continue
        worst = "unsettled" if "unsettled" in (ln["from_basis"], ln["to_basis"]) else "position" if "position" in (ln["from_basis"], ln["to_basis"]) else "file"
        dash = ' stroke-dasharray="3 2"' if ln["dashed"] else ""
        head = f' marker-end="url(#a-{worst})"' if ln["arrow"] else ""
        out.append(f'<polyline points="{" ".join(f"{x:.1f},{y:.1f}" for x, y in pts)}" fill="none" stroke="{COLOR[worst]}" stroke-width="1"{dash}{head}/>')
        for at, basis, tie in ((pts[0], ln["from_basis"], ln["from"]), (pts[-1], ln["to_basis"], ln["to"])):
            if basis != "file":  # the end the file does not tie: a dot, and for an end that is not settled a ？
                out.append(f'<circle cx="{at[0]:.1f}" cy="{at[1]:.1f}" r="2.2" fill="{COLOR[basis]}"/>')
                if tie is None:
                    out.append(_text(at[0] + 6, at[1] - 5, ["？"], 9, COLOR["unsettled"]))
        if ln["label"]:
            k = len(pts) // 2
            mx, my = (pts[k - 1][0] + pts[k][0]) / 2, (pts[k - 1][1] + pts[k][1]) / 2
            rows = _lines_of(ln["label"], 90, 7)
            wide = max(sum(7 if ord(c) > 0x2E7F else 3.9 for c in r) for r in rows)
            out.append(f'<rect x="{mx - wide / 2 - 1:.1f}" y="{my - len(rows) * 4.4:.1f}" width="{wide + 2:.1f}" height="{len(rows) * 8.8:.1f}" fill="#ffffff" fill-opacity="0.85"/>')
            out.append(_text(mx, my, rows, 7, COLOR[ln["label_basis"] or "file"]))
    over = []  # drawn last: a mark laid on a box shows on it
    for n in structure["nodes"]:
        if not n["name"] and n["id"] not in tied:  # nothing says what it is: only its images are drawn, where the file has them
            over += [picture(im) for im in n.get("drawn_with", {}).get("images", []) if (images or {}).get(im["name"])]
            continue
        bx, by, bw, bh = n["box"]
        bw, bh = max(bw, 4), max(bh, 4)
        cx, cy, color, shape = bx + bw / 2, by + bh / 2, COLOR[n["basis"]], n["shape"]
        thin = min(n["box"][2], n["box"][3]) < 6  # a bracket or a rule: only its name is drawn
        frame = f'fill="#ffffff" stroke="{COLOR["file"]}" stroke-width="0.9"'
        with_ = n.get("drawn_with", {})
        bracket = next((g for g in with_.get("shapes", []) if g in BRACKETS), None)
        shown = [im for im in with_.get("images", []) if (images or {}).get(im["name"])]
        if thin:
            pass
        elif bracket:  # open on the side it brackets
            ax, zx = (bx + bw, bx) if bracket.startswith("left") else (bx, bx + bw)
            out.append(f'<path d="M{ax:.1f},{by:.1f} H{zx:.1f} V{by + bh:.1f} H{ax:.1f}" fill="none" stroke="{COLOR["file"]}" stroke-width="0.9"/>')
        elif shape == "絵" and len(shown) == len(with_.get("images", [])) and shown:
            pass  # its images are drawn: they are the box
        elif shape == "分岐":
            out.append(f'<polygon points="{cx:.1f},{by:.1f} {bx + bw:.1f},{cy:.1f} {cx:.1f},{by + bh:.1f} {bx:.1f},{cy:.1f}" {frame}/>')
        elif shape == "丸":
            out.append(f'<ellipse cx="{cx:.1f}" cy="{cy:.1f}" rx="{bw / 2:.1f}" ry="{bh / 2:.1f}" {frame}/>')
        elif shape == "データ":
            r = min(6, bh / 4)
            out.append(f'<path d="M{bx:.1f},{by + r:.1f} v{bh - 2 * r:.1f} a{bw / 2:.1f},{r:.1f} 0 0 0 {bw:.1f},0 v{-(bh - 2 * r):.1f} a{bw / 2:.1f},{r:.1f} 0 0 0 {-bw:.1f},0 '
                       f'a{bw / 2:.1f},{r:.1f} 0 0 0 {bw:.1f},0" {frame}/>')
        elif shape != "文字":
            out.append(f'<rect x="{bx:.1f}" y="{by:.1f}" width="{bw:.1f}" height="{bh:.1f}" rx="3" {frame}/>')
        out += [picture(im) for im in shown]
        name = n["name"] or ("" if shown or bracket or shape == "丸" else "（名前なし）")  # a round mark needs no name
        inside = shape in ("図形", "データ") and bw >= 40 and bh >= 16 and not thin or shape == "文字"
        at = n.get("name_box")
        if at and not (inside and at[0] >= bx - 2 and at[1] >= by - 2 and at[0] + at[2] <= bx + bw + 2 and at[1] + at[3] <= by + bh + 2):
            out.append(_text(at[0] + at[2] / 2, at[1] + at[3] / 2, _lines_of(name, max(at[2], 30), 7), 7, color))
        elif inside:
            out.append(_text(cx, cy + (2 if shape == "データ" else 0), _lines_of(name, max(bw - 4, 30), size), size, color))
        else:  # a small mark (a start, an end, a branch, a sheet of paper): its name goes under it
            rows = _lines_of(name, 80, 7)
            out.append(_text(cx, by + bh + 6 + (len(rows) - 1) * 4.2, rows, 7, color))
    out += over
    ly = y0 + h + foot / 2
    out.append(_text(x0 + 8, ly, [title], 8, "#374151", "start"))
    for k, (basis, says) in enumerate((("file", "ファイルに記録がある"), ("position", "位置から決めた"), ("unsettled", "決めきれていない"))):
        lx = x0 + w - 330 + k * 110
        out.append(f'<circle cx="{lx:.1f}" cy="{ly:.1f}" r="3" fill="{COLOR[basis]}"/>' + _text(lx + 7, ly, [says], 8, "#374151", "start"))
    return "\n".join(out) + "\n</svg>\n"


_SCRIPT = """
const key = document.body.dataset.key;
const boxes = [...document.querySelectorAll('textarea.said')];
const count = () => {
  const n = boxes.filter(b => b.value.trim()).length;
  document.getElementById('count').textContent = n ? `書いたもの ${n} 件` : 'まだ何も書かれていない';
  document.getElementById('save').disabled = !n;
};
boxes.forEach(b => {
  const k = `${key}|${b.dataset.page}|${b.dataset.flow}`;
  try { b.value = localStorage.getItem(k) || ''; } catch (e) {}
  b.addEventListener('input', () => { try { localStorage.setItem(k, b.value); } catch (e) {} document.getElementById('save').textContent = 'フィードバックをコピー'; count(); });
});
document.getElementById('save').addEventListener('click', () => {
  const replies = boxes.filter(b => b.value.trim()).map(b => ({page: Number(b.dataset.page), flow: Number(b.dataset.flow), said: b.value.trim()}));
  const text = JSON.stringify(replies, null, 1);
  const box = document.getElementById('copied');
  box.value = text; box.hidden = false; box.select();
  const said = ok => { document.getElementById('save').textContent = ok ? 'コピーした' : '上の枠を選んでコピー'; if (!ok) window.scrollTo(0, 0); };
  (navigator.clipboard ? navigator.clipboard.writeText(text).then(() => said(true), () => said(document.execCommand('copy'))) : Promise.resolve(said(document.execCommand('copy'))));
});
count();
"""


def compare_page(flows, title):
    """One page for a person: each flow's picture from the file beside the flow drawn again from what was read,
    and under each a box to write what is wrong in. The button copies what was written, for `answer --from`.
    flows: [(page number, area number, label, picture path, drawn-again path, counts by basis)], the paths as the page will reach them."""
    css = ("body{font:14px/1.6 -apple-system,'Hiragino Sans','Yu Gothic',sans-serif;margin:24px;color:#111827}h1{font-size:18px}h2{font-size:15px;margin:28px 0 4px}"
           "p{margin:2px 0 8px;color:#4B5563;font-size:13px}.pair{display:grid;grid-template-columns:1fr 1fr;gap:12px}figure{margin:0}"
           "figcaption{font-size:12px;color:#6B7280}img{width:100%;border:1px solid #E5E7EB;background:#fff}b.p{color:#B45309}b.u{color:#DC2626}"
           "header{position:sticky;top:0;z-index:1;display:flex;align-items:center;gap:12px;margin:0 -24px 8px;padding:10px 24px;background:#fff;border-bottom:1px solid #E5E7EB}"
           "header h1{margin:0;flex:1}#count{font-size:13px;color:#6B7280}button{font:inherit;padding:6px 14px;border:1px solid #1D4ED8;border-radius:6px;background:#1D4ED8;color:#fff;cursor:pointer}"
           "button:disabled{border-color:#D1D5DB;background:#F3F4F6;color:#9CA3AF;cursor:default}label{display:block;margin:10px 0 2px;font-size:13px;color:#374151}"
           "textarea{box-sizing:border-box;width:100%;font:inherit;padding:8px;border:1px solid #D1D5DB;border-radius:6px}textarea.said{min-height:64px;resize:vertical}#copied{height:120px;margin-bottom:8px}")
    out = [f'<!doctype html><html lang="ja"><meta charset="utf-8"><title>{escape(title)} のフロー図</title><style>{css}</style><body data-key="{escape(title)}">',
           f'<header><h1>{escape(title)} のフロー図（{len(flows)} 枚）</h1><span id="count"></span><button id="save" type="button" disabled>フィードバックをコピー</button></header>',
           '<textarea id="copied" hidden readonly aria-label="コピーした内容"></textarea>',
           '<p>左はファイルを描いた絵、右は読み取った箱と線だけで描き直した図。黒はファイルに記録があるもの、<b class="p">橙は位置から決めたもの</b>、'
           '<b class="u">赤は決めきれていないもの</b>。左右で違う所が、読み違えた所。'
           "違う所を見つけたら、その図の下の欄に書き、上のボタンでコピーして、エージェントに渡す。</p>"]
    for number, area, label, picture, drawn, counts in flows:
        out += [f"<h2>ページ {number}</h2>", f"<p>{escape(label)}<br>箱 {counts['nodes']} 個、線 {counts['lines']} 本。"
                f'位置から決めたもの <b class="p">{counts["position"]}</b>、決めきれていないもの <b class="u">{counts["unsettled"]}</b></p>',
                f'<div class="pair"><figure><a href="{escape(picture)}"><img src="{escape(picture)}" alt="ファイルの絵"></a><figcaption>ファイルの絵</figcaption></figure>'
                f'<figure><a href="{escape(drawn)}"><img src="{escape(drawn)}" alt="描き直した図"></a><figcaption>読み取った構造から描き直した図</figcaption></figure></div>',
                f'<label for="said-{number}-{area}">ページ {number} のこの図について、違っている所・直してほしい所</label>'
                f'<textarea class="said" id="said-{number}-{area}" data-page="{number}" data-flow="{area}"></textarea>']
    return "\n".join(out) + f"\n<script>{_SCRIPT}</script>\n</body></html>\n"
