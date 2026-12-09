"""The open doubts as one page a person can answer: each with its picture, its sentence and its options.

The page writes nothing itself. It copies the picked answers as JSON, to paste to the agent, which gives them to `docslice answer --from -`.
What is written in words is saved as "said": the CLI does not read it as an answer, it hands it to the agent.
"""
import html
import json

from .place import KINDS
SAYS = {"accept": "このままでよい", "merge": "2 つの領域を 1 つにする", "drop": "この領域は要らない", "omit": "省く（文書に書かない）"}

STYLE = """
body { font-family: -apple-system, "Hiragino Sans", "Yu Gothic", sans-serif; margin: 0; color: #1f2937; background: #f3f4f6; }
header { position: sticky; top: 0; background: #fff; border-bottom: 1px solid #d1d5db; padding: 10px 20px; display: flex; gap: 16px; align-items: center; z-index: 1; }
header h1 { font-size: 16px; margin: 0; flex: 1; }
button { font-size: 14px; padding: 6px 14px; border: 1px solid #2563eb; background: #2563eb; color: #fff; border-radius: 6px; cursor: pointer; }
main { max-width: 980px; margin: 0 auto; padding: 16px 20px 80px; }
h2 { font-size: 15px; margin: 28px 0 8px; }
section { background: #fff; border: 1px solid #d1d5db; border-radius: 8px; padding: 14px 16px; margin: 10px 0; }
section.done { border-color: #059669; }
.id { color: #6b7280; font-size: 12px; }
.what { font-weight: 600; margin: 4px 0 10px; }
img { max-width: 100%; border: 1px solid #e5e7eb; display: block; margin: 8px 0; }
dl { display: grid; grid-template-columns: max-content 1fr; gap: 2px 10px; margin: 8px 0; font-size: 13px; }
dt.text { color: #dc2626; font-weight: 600; } dt.line { color: #2563eb; font-weight: 600; } dd { margin: 0; }
label { display: block; padding: 4px 0; font-size: 14px; }
textarea { display: block; width: 90%; min-height: 3em; font: inherit; font-size: 14px; padding: 4px 6px; margin: 4px 0 0 22px; }
.note { background: #fef3c7; padding: 4px 8px; font-size: 13px; margin: 6px 0; }
.hint { color: #6b7280; font-size: 12px; margin: 2px 0 0 22px; }
"""

SCRIPT = """
const count = () => {
  let n = 0;
  document.querySelectorAll('section').forEach(s => {
    const on = !!s.querySelector('input[type=radio]:checked') && s.querySelector('input[type=radio]:checked').value !== '';
    s.classList.toggle('done', on); n += on;
  });
  document.getElementById('count').textContent = n + ' / ' + document.querySelectorAll('section').length + ' 件に答えた';
};
document.addEventListener('change', count);
document.addEventListener('input', e => { if (e.target.tagName === 'TEXTAREA' || e.target.tagName === 'SELECT') { e.target.closest('label').querySelector('input[type=radio]').checked = true; count(); } });
window.collect = () => {
  const replies = [];
  document.querySelectorAll('section').forEach(s => {
    const picked = s.querySelector('input[type=radio]:checked');
    if (!picked || picked.value === '') return;
    const reply = Object.assign({page: Number(s.dataset.page), id: s.dataset.id}, JSON.parse(picked.value));
    const more = picked.closest('label').querySelector('textarea, select');
    if (more) { if (!more.value.trim()) return; reply[more.dataset.sets] = more.dataset.sets === 'area' ? Number(more.value) : more.value.trim(); }
    replies.push(reply);
  });
  return replies;
};
document.getElementById('save').addEventListener('click', () => {
  const text = JSON.stringify(window.collect(), null, 1);
  const box = document.getElementById('copied');
  box.value = text; box.hidden = false; box.select();
  const said = ok => { document.getElementById('save').textContent = ok ? 'コピーした' : '下の枠を選んでコピー'; };
  (navigator.clipboard ? navigator.clipboard.writeText(text).then(() => said(true), () => said(document.execCommand('copy'))) : Promise.resolve(said(document.execCommand('copy'))));
});
count();
"""


def _radio(name, reply, says, extra=""):
    value = html.escape(json.dumps(reply, ensure_ascii=False), quote=True) if reply is not None else ""
    return f'<label><input type="radio" name="{name}" value="{value}"> {says}{extra}</label>'


def _choices(dd, name):
    e = html.escape
    out = []
    if dd.get("options"):
        for k, o in enumerate(dd["options"]):
            out.append(_radio(name, dict(answer=str(k + 1)), f"{k + 1}. {e(o['says'])}"))
    else:
        for choice in dd.get("choices", []):
            if choice in SAYS:
                out.append(_radio(name, dict(answer=choice), SAYS[choice]))
            elif choice == "into":
                out += [_radio(name, dict(answer="into", area=n), f"領域 {n} に入れる") for n in dd.get("areas", [])]
            elif choice == "kind":
                out += [_radio(name, dict(answer="kind", kind=k), f"領域の種類を「{KINDS[k]}」にする") for k in KINDS if k != dd.get("kind")]
    out.append(_radio(name, dict(), "自分で書く", '<textarea data-sets="said" placeholder="思ったことをそのまま"></textarea>'))
    out.append('<div class="hint">書いたことは答えとしては読まれず、そのままエージェントに渡る。エージェントがそれを読んで直すまで、この所は開いたまま。</div>')
    out.append(_radio(name, None, "分からない（そのまま残す）"))
    return "\n".join(out)


def html_page(doubts, title):
    e = html.escape
    body, page = [], None
    for k, dd in enumerate(doubts):
        if dd["page"] != page:
            page = dd["page"]
            body.append(f"<h2>{page} ページ</h2>")
        marks = "".join(f'<dt class="text">{e(n)}</dt><dd>{e(t)}</dd>' for n, t in dd.get("texts", {}).items()) if dd.get("options") else ""
        marks += "".join(f'<dt class="line">{e(n)}</dt><dd>{e(t)}</dd>' for n, t in dd.get("lines", {}).items())
        facts = "、".join(f"{e(str(dd[key]))} {unit}" for key, unit in (("count", "件"), ("shows", "")) if dd.get(key))
        body.append(f'''<section data-page="{dd["page"]}" data-id="{e(dd["id"], quote=True)}">
<div class="id">{e(dd["id"])}</div>
<div class="what">{e(dd["what"])}{"（" + facts + "）" if facts else ""}</div>
<img src="{e(dd["picture"], quote=True)}" alt="" onerror="this.remove()">
{'<div class="note">前に書いたこと: ' + e(dd["note"]) + "</div>" if dd.get("note") else ""}
{"<dl>" + marks + "</dl>" if marks else ""}
{_choices(dd, f"q{k}")}
</section>''')
    if not doubts:
        body.append("<p>答える所は残っていません。</p>")
    return f'''<!DOCTYPE html>
<html lang="ja"><head><meta charset="utf-8"><title>質問: {e(title)}</title><style>{STYLE}</style></head>
<body><header><h1>質問: {e(title)}</h1><span id="count"></span><button id="save">答えをコピー</button></header>
<textarea id="copied" hidden readonly style="width: 100%; height: 8em; margin: 0; font-family: monospace;"></textarea>
<main>
<p>絵の赤い枠と数字は文字、青い英字は線です。答えを選んで「答えをコピー」を押し、エージェントに貼り付けてください。</p>
{chr(10).join(body)}
</main><script>{SCRIPT}</script></body></html>
'''
