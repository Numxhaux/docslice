"""Boxes a person draws over a page's areas, to say how the page should be cut: WORK/areas.html, where they are drawn,
and what `answer` keeps of them for the agent. A box is a hint for the agent to check, never an area by itself."""
import bisect
import json
from html import escape

from . import grid as G
from . import marks
from .marks import COLORS, NAMES, UNSURE
from .parts import parts
from .sheetfacts import range_name


def letter(i):
    return G.col_name(i)


def where(page, box, cols, areas):
    """What a box (page units) covers: the range areas.json would name it by, the numbered parts whose centre is in it
    (a slide), and the areas built now that it overlaps."""
    x, y, w, h = box
    if page.cells is not None:
        cells = page.cells
        at = lambda v, edges: max(0, min(len(edges) - 2, bisect.bisect_right(edges, v) - 1))
        rng = range_name(at(y, cells.ys), at(x, cells.xs), at(y + h - 0.01, cells.ys), at(x + w - 0.01, cells.xs))
        named = []
    else:
        cell = page.width / cols
        last_row = int(-(-page.height // cell)) - 1
        sq = lambda px, py: f"{G.col_name(min(cols - 1, int(max(0, px) // cell)))}{min(last_row, int(max(0, py) // cell)) + 1}"
        a, b = sq(x, y), sq(x + w - 0.01, y + h - 0.01)
        rng = a if a == b else f"{a}:{b}"
        named = [p.n for p in parts(page) if x <= p.box[0] + p.box[2] / 2 <= x + w and y <= p.box[1] + p.box[3] / 2 <= y + h]
    over = [a["n"] for a in areas if a.get("box") and a["box"][0] < x + w and x < a["box"][0] + a["box"][2]
            and a["box"][1] < y + h and y < a["box"][1] + a["box"][3]]
    return rng, named, over


def spot(box, size):
    """A box in page units as parts of the picture's width and height, or None without the box or the picture's size."""
    if not box or not size:
        return None
    return [round(box[0] / size[0], 4), round(box[1] / size[1], 4), round(box[2] / size[0], 4), round(box[3] / size[1], 4)]


RELATIONS = dict(on="付ける", refer="参照にする")  # what a box is to another box or area: a note on it; written apart, referred to from it


def relation(page, cols, areas, boxes, letter, rel, to):
    """{} for a box that says nothing of another, else {"as", "to", "to_range"}: to is a box's letter or an area's number."""
    if not rel and to is None:
        return {}
    if not isinstance(rel, str) or rel not in RELATIONS:
        raise ValueError(f"box {letter}: as is {rel!r}, not one of {', '.join(RELATIONS)}")
    if isinstance(to, str):
        there = next((b for b in boxes if b["letter"] == to and to != letter), None)
        if there is None:
            raise ValueError(f"box {letter}: no other box {to!r} on this page")
        return {"as": rel, "to": to, "to_range": there["range"]}
    there = next((a for a in areas if isinstance(to, int) and not isinstance(to, bool) and a["n"] == to), None)
    if there is None:
        raise ValueError(f"box {letter}: no area {to!r} on this page")
    return {"as": rel, "to": to, "to_range": where(page, there["box"], cols, [])[0] if there.get("box") else None}


def drawn(canvas, areas, boxes):
    """The page with the areas built now and the person's boxes over them, marked as marks says, and an arrow from each box
    that says what it is to another box or area."""
    c = canvas.copy()
    for a in areas:
        if a.get("box"):
            marks.area(c, [a["box"][0] - 3, a["box"][1] - 3, a["box"][2] + 6, a["box"][3] + 6], a["n"], a["kind"], a["doubtful"])
    for b in boxes:
        marks.person(c, b["box"], b["letter"], b["kind"])
    centre = lambda box: (box[0] + box[2] / 2, box[1] + box[3] / 2)
    for b in boxes:
        if not b.get("as"):
            continue
        there = next((o["box"] for o in boxes if o["letter"] == b["to"]), None) if isinstance(b["to"], str) else \
            next((a.get("box") for a in areas if a["n"] == b["to"]), None)
        if there:
            marks.link(c, centre(b["box"]), centre(there), b["kind"], b["as"])
    return c


def html_page(pages, title):
    """One page for a person: each page's picture with its areas, to draw boxes over, a kind and a comment for each box,
    and a comment for the page. The button copies them, for `answer --from`.
    pages: [(page number, picture path as the page will reach it, [(area number, kind, label, a doubt is left on it,
    its box in parts of the picture's width and height, or None)])]."""
    css = ("body{font:14px/1.6 -apple-system,'Hiragino Sans','Yu Gothic',sans-serif;margin:24px;color:#111827;background:#fff}h1{font-size:18px}"
           "h2{font-size:15px;margin:32px 0 4px}p{margin:2px 0 8px;color:#4B5563;font-size:13px}"
           "header{position:sticky;top:0;z-index:3;display:flex;flex-wrap:wrap;align-items:center;gap:8px 12px;margin:0 -24px 8px;padding:10px 24px;background:#fff;border-bottom:1px solid #E5E7EB}"
           "header h1{margin:0;flex:1 1 200px}#count{font-size:13px;color:#6B7280}"
           "button{font:inherit;padding:6px 14px;border:1px solid #1D4ED8;border-radius:6px;background:#1D4ED8;color:#fff;cursor:pointer}"
           "button:disabled{border-color:#D1D5DB;background:#F3F4F6;color:#9CA3AF;cursor:default}"
           "#kinds{display:flex;flex-wrap:wrap;gap:6px;width:100%}#kinds button{background:#fff;color:#111827;border:2px solid var(--c);padding:3px 10px}"
           "#kinds button[aria-pressed=true]{background:var(--c);color:#fff}"
           ".sheet{position:relative;display:inline-block;max-width:100%;user-select:none;touch-action:none;cursor:crosshair;border:1px solid #E5E7EB}"
           ".sheet img{display:block;max-width:100%;pointer-events:none}.sheet svg.links{position:absolute;left:0;top:0;width:100%;height:100%;pointer-events:none;z-index:2}"
           ".box{position:absolute;border:5px solid var(--c);background:color-mix(in srgb,var(--c) 12%,transparent);box-sizing:border-box}"
           ".box{pointer-events:none}.box.unsure{border-style:dashed}"
           ".box.omit{background:repeating-linear-gradient(45deg,color-mix(in srgb,var(--c) 35%,transparent) 0 6px,transparent 6px 12px)}"
           ".box b{position:absolute;left:0;top:0;background:var(--c);color:#fff;font-size:12px;padding:0 5px;pointer-events:auto;cursor:move}"
           ".box i.h{position:absolute;width:12px;height:12px;background:#fff;border:2px solid var(--c);box-sizing:border-box;pointer-events:auto}"
           ".h.nw{left:-8px;top:-8px;cursor:nwse-resize}.h.se{right:-8px;bottom:-8px;cursor:nwse-resize}"
           ".h.ne{right:-8px;top:-8px;cursor:nesw-resize}.h.sw{left:-8px;bottom:-8px;cursor:nesw-resize}"
           "ul.areas{margin:0 0 8px;padding:0;list-style:none;font-size:12px;color:#4B5563}ul.areas b{display:inline-block;min-width:22px;margin-right:4px;color:var(--c);border:2px solid var(--c);text-align:center;font-size:11px}"
           ".row{display:flex;gap:8px;align-items:center;margin:6px 0}.row b{display:inline-block;min-width:22px;text-align:center;color:#fff;background:var(--c);border-radius:4px}"
           ".row select{font:inherit}.row select.wanting{outline:2px solid #DC2626}.row input{flex:1;font:inherit;padding:4px 8px;border:1px solid #D1D5DB;border-radius:6px;min-width:0}"
           ".row button{background:#fff;color:#B91C1C;border-color:#FCA5A5;padding:2px 10px}.row button.move{color:#374151;border-color:#D1D5DB;padding:2px 8px}"
           ".row button:disabled{color:#D1D5DB;border-color:#E5E7EB;background:#fff}label.order{display:flex;gap:6px;align-items:center;margin:8px 0 0}"
           "label{display:block;margin:10px 0 2px;font-size:13px;color:#374151}"
           "textarea{box-sizing:border-box;width:100%;font:inherit;padding:8px;border:1px solid #D1D5DB;border-radius:6px}textarea.said{min-height:56px;resize:vertical}#copied{height:120px;margin-bottom:8px}"
           "@media (max-width:600px){body{margin:16px}header{margin:0 -16px 8px;padding:10px 16px}}")
    kinds = "".join(f'<button type="button" data-kind="{k}" style="--c:{c}" aria-pressed="{str(k == UNSURE).lower()}">{escape(NAMES[k])}</button>'
                    for k, c in COLORS.items())
    out = [f'<!doctype html><html lang="ja"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">'
           f'<title>{escape(title)} の領域</title><style>{css}</style>',
           f'<body data-key="{escape(title)}|areas" data-kinds="{escape(json.dumps(COLORS))}" data-names="{escape(json.dumps(NAMES, ensure_ascii=False))}" data-relations="{escape(json.dumps(RELATIONS, ensure_ascii=False))}">',
           f'<header><h1>{escape(title)} の領域（{len(pages)} ページ）</h1><span id="count"></span><button id="save" type="button" disabled>フィードバックをコピー</button>'
           f'<div id="kinds" role="group" aria-label="これから引く箱の種類">{kinds}</div></header>',
           '<textarea id="copied" hidden readonly aria-label="コピーした内容"></textarea>',
           "<p>絵の上の細い枠と番号が、いまの領域。枠の色は種類で、上のボタンの色と同じ。番号の横の ? は、怪しい所が残っている領域。分け方が違う所は、上で種類を選んでから、絵の上をドラッグして箱を引く。"
           "引いた箱は、左上の文字をドラッグすると動き、角をドラッグすると大きさが変わる。文書に要らない所（ページ番号など）は「除外」で囲む。読む順番を変えたいページは、読む順に箱を引いて（↑↓ で入れ替えられる）、「箱の順に読む」に印を付ける。分け方を変えず順番だけ変えたい時は、いまの領域をそのまま囲めばよい。箱ごとに種類を変えたり、ひとことを書いたりできる。付箋をあるセルへの注釈にしたい時は、付箋とセルをそれぞれ箱で囲み、付箋の箱の行で「付ける」と相手の箱を選ぶ。図の中の表などを、図とは別に書いて図からは参照だけにしたい時は、表の箱の行で「参照にする」と相手（いまの領域の番号でもよい）を選ぶ。絵に矢印が出る。ページ全体については、下の欄に書く。"
           "書き終えたら、上のボタンでコピーして、エージェントに渡す。箱は、エージェントが絵を見て確かめる手がかりになる。</p>"]
    for number, picture, areas in pages:
        listed = "".join(f'<li style="--c:{COLORS.get(kind, COLORS["other"])}"><b>{n}{"?" if doubtful else ""}</b> {escape(NAMES.get(kind, kind))} {escape(label)}</li>'
                         for n, kind, label, doubtful, _ in areas)
        spots = json.dumps([dict(n=n, at=at) for n, _, _, _, at in areas])
        out += [f'<section data-page="{number}" data-areas="{escape(spots)}"><h2>ページ {number}</h2><ul class="areas">{listed}</ul>',
                f'<div class="sheet"><img src="{escape(picture)}" alt="ページ {number} の絵と、いまの領域"></div>',
                f'<label class="order"><input type="checkbox" class="ordered"> 箱の順（A, B, C…）に読む</label><div class="rows"></div>',
                f'<label for="said-{number}">ページ {number} の分け方について</label><textarea class="said" id="said-{number}"></textarea></section>']
    return "\n".join(out) + f"\n<script>{_SCRIPT}</script>\n</body></html>\n"


_SCRIPT = """
const key = document.body.dataset.key;
const COLORS = JSON.parse(document.body.dataset.kinds), NAMES = JSON.parse(document.body.dataset.names);
const RELATIONS = JSON.parse(document.body.dataset.relations);
const boxClass = k => 'box' + (k === '?' ? ' unsure' : '') + (k === 'omit' ? ' omit' : '');
const letter = i => i < 26 ? String.fromCharCode(65 + i) : 'A' + String.fromCharCode(65 + i - 26);
const CORNERS = ['nw', 'ne', 'sw', 'se'];
const clamp = (v, lo = 0, hi = 1) => Math.min(hi, Math.max(lo, v));
const round = v => Math.round(v * 10000) / 10000;
const place = (e, s) => Object.assign(e.style, {left: s[0] * 100 + '%', top: s[1] * 100 + '%', width: s[2] * 100 + '%', height: s[3] * 100 + '%'});
let kind = '?';
document.querySelectorAll('#kinds button').forEach(b => b.addEventListener('click', () => {
  kind = b.dataset.kind;
  document.querySelectorAll('#kinds button').forEach(o => o.setAttribute('aria-pressed', String(o === b)));
}));
const load = k => { try { return JSON.parse(localStorage.getItem(k)) || null; } catch (e) { return null; } };
const keep = (k, v) => { try { localStorage.setItem(k, JSON.stringify(v)); } catch (e) {} };
const sections = [...document.querySelectorAll('section[data-page]')].map(sec => {
  const page = Number(sec.dataset.page), k = `${key}|${page}`;
  const st = Object.assign({boxes: [], said: '', ordered: false, next: 0}, load(k));
  st.boxes.forEach(b => { if (b.id === undefined) b.id = ++st.next; });  // a box keeps its id when boxes are moved up or down; its letter does not
  const spots = JSON.parse(sec.dataset.areas);
  const exists = to => to.startsWith('b:') ? st.boxes.some(o => 'b:' + o.id === to) : spots.some(a => 'a:' + a.n === to);
  st.boxes.forEach(b => { if (b.to && !exists(b.to)) delete b.to; });  // saved before the page was built again, to what is gone
  const sheet = sec.querySelector('.sheet'), rows = sec.querySelector('.rows'), said = sec.querySelector('textarea.said');
  said.value = st.said;
  const ordered = sec.querySelector('input.ordered');
  ordered.checked = st.ordered;
  ordered.addEventListener('change', () => { st.ordered = ordered.checked; save(); });
  const save = () => { keep(k, st); document.getElementById('save').textContent = 'フィードバックをコピー'; count(); };
  const img = sheet.querySelector('img');
  const links = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
  links.setAttribute('class', 'links'); links.setAttribute('preserveAspectRatio', 'none'); links.setAttribute('aria-hidden', 'true');
  sheet.appendChild(links);
  const target = b => b.to && b.to.startsWith('b:') ? st.boxes.find(o => 'b:' + o.id === b.to)?.at : spots.find(a => 'a:' + a.n === b.to)?.at;
  const arrows = () => {
    const w = img.naturalWidth || 1000, h = img.naturalHeight || 1000, mid = at => [(at[0] + at[2] / 2) * w, (at[1] + at[3] / 2) * h];
    links.setAttribute('viewBox', `0 0 ${w} ${h}`);
    links.textContent = '';
    const stroke = Math.max(3, w / 250);
    st.boxes.forEach(b => {
      const there = b.as && target(b);
      if (!there) return;
      const [x0, y0] = mid(b.at), [x1, y1] = mid(there), angle = Math.atan2(y1 - y0, x1 - x0), size = stroke * 6;
      const head = [2.6, -2.6].map(t => `${x1 + size * Math.cos(angle + t)},${y1 + size * Math.sin(angle + t)}`);
      const g = document.createElementNS('http://www.w3.org/2000/svg', 'g');
      g.innerHTML = `<line x1="${x0}" y1="${y0}" x2="${x1}" y2="${y1}"${b.as === 'refer' ? ` stroke-dasharray="${stroke * 3} ${stroke * 2}"` : ''}/>`
        + `<polygon points="${x1},${y1} ${head.join(' ')}"/>`;
      g.setAttribute('stroke', COLORS[b.kind]); g.setAttribute('fill', COLORS[b.kind]); g.setAttribute('stroke-width', stroke);
      links.appendChild(g);
    });
  };
  img.addEventListener('load', arrows);
  const draw = () => {
    sheet.querySelectorAll('.box').forEach(e => e.remove());
    rows.textContent = '';
    st.boxes.forEach((b, i) => {
      const e = document.createElement('div');
      e.className = boxClass(b.kind);
      e.dataset.i = i;
      e.style.setProperty('--c', COLORS[b.kind]);
      place(e, b.at);
      e.innerHTML = `<b title="ドラッグで動かす">${letter(i)}</b>` + CORNERS.map(c => `<i class="h ${c}" data-c="${c}" title="ドラッグで大きさを変える"></i>`).join('');
      sheet.appendChild(e);
      const r = document.createElement('div');
      r.className = 'row'; r.style.setProperty('--c', COLORS[b.kind]);
      const tag = document.createElement('b'); tag.textContent = letter(i);
      const sel = document.createElement('select'); sel.setAttribute('aria-label', `箱 ${letter(i)} の種類`);
      Object.keys(COLORS).forEach(kk => { const o = new Option(NAMES[kk], kk, false, kk === b.kind); sel.add(o); });
      sel.addEventListener('change', () => { b.kind = sel.value; save(); draw(); });
      const inp = document.createElement('input'); inp.value = b.said || ''; inp.placeholder = 'この箱について（なくてもよい）';
      inp.setAttribute('aria-label', `箱 ${letter(i)} について`);
      inp.addEventListener('input', () => { b.said = inp.value; save(); });
      const rel = document.createElement('select'); rel.setAttribute('aria-label', `箱 ${letter(i)} と、ほかの箱や領域との関係`);
      rel.add(new Option('関係なし', '', false, !b.as));
      Object.entries(RELATIONS).forEach(([v, name]) => rel.add(new Option(name, v, false, b.as === v)));
      const to = document.createElement('select'); to.setAttribute('aria-label', `箱 ${letter(i)} の関係の相手`);
      to.add(new Option('相手を選ぶ', '', false, !b.to));
      st.boxes.forEach((o, j) => { if (o !== b) to.add(new Option(`箱 ${letter(j)}`, 'b:' + o.id, false, b.to === 'b:' + o.id)); });
      spots.forEach(a => to.add(new Option(`領域 ${a.n}`, 'a:' + a.n, false, b.to === 'a:' + a.n)));
      to.disabled = !b.as;
      if (b.as && !b.to) { to.classList.add('wanting'); to.title = '相手を選ばないと、この関係はコピーされない'; }
      rel.addEventListener('change', () => { if (rel.value) b.as = rel.value; else { delete b.as; delete b.to; } save(); draw(); });
      to.addEventListener('change', () => { if (to.value) b.to = to.value; else delete b.to; save(); draw(); });
      const swap = (j, text, name) => {
        const m = document.createElement('button'); m.type = 'button'; m.className = 'move'; m.textContent = text;
        m.setAttribute('aria-label', `箱 ${letter(i)} を${name}`); m.disabled = j < 0 || j >= st.boxes.length;
        m.addEventListener('click', () => { [st.boxes[i], st.boxes[j]] = [st.boxes[j], st.boxes[i]]; save(); draw(); });
        return m;
      };
      const del = document.createElement('button'); del.type = 'button'; del.textContent = '消す';
      del.addEventListener('click', () => {
        st.boxes.splice(i, 1);
        st.boxes.forEach(o => { if (o.to === 'b:' + b.id) { delete o.as; delete o.to; } });
        save(); draw();
      });
      r.append(tag, sel, inp, rel, to, swap(i - 1, '↑', '前へ'), swap(i + 1, '↓', '後ろへ'), del); rows.appendChild(r);
    });
    arrows();
  };
  said.addEventListener('input', () => { st.said = said.value; save(); });
  // drag: a new box (mode 'new'), a box moved by its letter ('move'), or a box resized by a corner ('nw' 'ne' 'sw' 'se')
  let drag = null;
  const at = ev => { const r = sheet.getBoundingClientRect(); return [clamp((ev.clientX - r.left) / r.width), clamp((ev.clientY - r.top) / r.height)]; };
  const span = (a, b) => [Math.min(a[0], b[0]), Math.min(a[1], b[1]), Math.abs(a[0] - b[0]), Math.abs(a[1] - b[1])];
  const reshape = (was, mode, dx, dy) => {
    if (mode === 'move') return [clamp(was[0] + dx, 0, 1 - was[2]), clamp(was[1] + dy, 0, 1 - was[3]), was[2], was[3]];
    let [x0, y0, x1, y1] = [was[0], was[1], was[0] + was[2], was[1] + was[3]];
    if (mode.includes('n')) y0 = clamp(y0 + dy); else y1 = clamp(y1 + dy);
    if (mode.includes('w')) x0 = clamp(x0 + dx); else x1 = clamp(x1 + dx);
    return span([x0, y0], [x1, y1]);
  };
  sheet.addEventListener('pointerdown', ev => {
    if (ev.button !== 0) return;
    const p = at(ev), hit = ev.target.closest('.box[data-i]');
    sheet.setPointerCapture(ev.pointerId);
    ev.preventDefault();
    if (hit) {
      const b = st.boxes[Number(hit.dataset.i)];
      drag = {mode: ev.target.dataset.c || 'move', from: p, el: hit, b, was: [...b.at]};
      return;
    }
    const ghost = document.createElement('div'); ghost.className = boxClass(kind); ghost.style.setProperty('--c', COLORS[kind]);
    sheet.appendChild(ghost);
    drag = {mode: 'new', from: p, el: ghost};
  });
  sheet.addEventListener('pointermove', ev => {
    if (!drag) return;
    const p = at(ev);
    drag.now = drag.mode === 'new' ? span(drag.from, p) : reshape(drag.was, drag.mode, p[0] - drag.from[0], p[1] - drag.from[1]);
    place(drag.el, drag.now);
  });
  sheet.addEventListener('pointerup', () => {
    if (!drag) return;
    const d = drag, r = sheet.getBoundingClientRect();
    drag = null;
    const big = d.now && d.now[2] * r.width >= 8 && d.now[3] * r.height >= 8;
    if (d.mode === 'new') {
      d.el.remove();
      if (big) { st.boxes.push({id: ++st.next, kind, at: d.now.map(round), said: ''}); save(); }
    } else if (big) { d.b.at = d.now.map(round); save(); }
    draw();
  });
  sheet.addEventListener('pointercancel', () => { if (drag && drag.mode === 'new') drag.el.remove(); drag = null; draw(); });
  draw();
  return {page, st, spots};
});
const filled = () => sections.filter(s => s.st.boxes.length || s.st.said.trim());
const count = () => {
  const n = filled().length;
  document.getElementById('count').textContent = n ? `書いたページ ${n}` : 'まだ何も書かれていない';
  document.getElementById('save').disabled = !n;
};
count();
document.getElementById('save').addEventListener('click', () => {
  const other = (s, b) => b.to.startsWith('b:') ? letter(s.st.boxes.findIndex(o => 'b:' + o.id === b.to)) : Number(b.to.slice(2));
  const replies = filled().map(s => ({page: s.page, boxes: s.st.boxes.map(b => ({kind: b.kind, at: b.at, said: (b.said || '').trim(),
    ...(b.as && b.to ? {as: b.as, to: other(s, b)} : {})})), said: s.st.said.trim(), ...(s.st.ordered && s.st.boxes.length > 1 ? {ordered: true} : {})}));
  const text = JSON.stringify(replies, null, 1);
  const box = document.getElementById('copied');
  box.value = text; box.hidden = false; box.select();
  const said = ok => { document.getElementById('save').textContent = ok ? 'コピーした' : '上の枠を選んでコピー'; if (!ok) window.scrollTo(0, 0); };
  (navigator.clipboard ? navigator.clipboard.writeText(text).then(() => said(true), () => said(document.execCommand('copy'))) : Promise.resolve(said(document.execCommand('copy'))));
});
"""
