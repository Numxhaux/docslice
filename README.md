# docslice

Excel（.xlsx）と PowerPoint（.pptx）の資料を、エージェントが読める文書（Markdown）と構造のデータに変える CLI。

CLI は言語モデルを呼ばない。ファイルから読み取れる事実と絵を出し、「どこがひとまとまりか」「これは表か図か」といった判断はエージェントから受け取る。判断しきれない所は隠さず「怪しい所」として出し、エージェントか人が答える。

## 入れ方

```bash
git clone https://github.com/marromugi/docslice.git
cd docslice
pipx install .
```

`uv tool install .` や `pip install -e .` でもよい。入れずに使うなら `python3 -I bin/docslice ...`。Python 3.11 以上。Python のライブラリはほかに要らない。

絵を作るのに、次の外のプログラムを使う。

| プログラム | 使う所 |
|---|---|
| LibreOffice（`soffice`） | スライドの絵、シートのグラフの絵 |
| poppler（`pdftoppm`、`pdftotext`、`pdfinfo`） | すべての絵、絵の中の文字の位置 |
| Chrome か Chromium | シートの絵。別の場所にある時は `DOCSLICE_BROWSER` にプログラムを指す |

そろっているかは `docslice doctor` で分かる。

### 通信を切ったコンテナで動かす

資料を開くソフト（LibreOffice、Chromium）を、外と通信できないコンテナの中だけで動かせる。イメージには、これらと日本語のフォントが入る。

```bash
docker build -t docslice .
export DOCSLICE_IMAGE=docslice
```

`DOCSLICE_IMAGE` を立てておくと、`docslice` のどのコマンドも `--network none` のコンテナを起こして、その中で動く。資料のフォルダ（読み取り専用）、作業フォルダ、キャッシュは、外と同じパスで中に見える。コマンドの書き方も、プラグインのスキルも変わらない。podman を使う時は `DOCSLICE_CONTAINER=podman`。

コンテナに入るのは CLI だけで、エージェントは外で動く。エージェントが読む絵や文字が、エージェントの使う言語モデルに渡ることは、これでは変わらない。

### 新しくする

clone したフォルダで、新しい中身を取ってきて、入れ直す。

```bash
git pull
pipx install --force .
```

`uv tool install .` で入れた時は `uv tool install --force .`。`pip install -e .` や `python3 -I bin/docslice` で使っている時は、`git pull` だけで足りる。入っている版は `pipx list` で分かる。

## Claude Code のプラグインとして使う

このリポジトリは、そのまま Claude Code のプラグインになっている。入れると、CLI も一緒に入る（外のプログラムは別に要る）。

```bash
claude plugin marketplace add marromugi/docslice
claude plugin install docslice@docslice
```

Claude Code の中では `/plugin install docslice --marketplace marromugi/docslice`。手元の clone を試すなら `claude --plugin-dir .`。

新しくする時は、次の 2 つを順に打ち、Claude Code を開き直す（または `/reload-plugins`）。プラグインの中の CLI も一緒に新しくなる。

```bash
claude plugin marketplace update docslice
claude plugin update docslice@docslice
```

| 入るもの | 何か |
|---|---|
| スキル `docslice:slice` | 資料を文書にする一周の進め方。`/docslice:slice FILE` と打った時だけ動く（Claude が自分から始めることはない） |
| サブエージェント `docslice:worker` | 絵を見て決める作業（領域、怪しい所、並べ方）をすべて受け持つ作業役。既定は安いモデル（Haiku） |

作業役への指示は [skills/slice/](skills/slice/) にある。CLI を自分のエージェントから使う時も、そのまま手順として使える。

## 流れ

`WORK` は作業フォルダ。ページ（シート）ごとに `WORK/pN/` ができる。

```bash
docslice grid FILE WORK          # 1. 絵と事実を出す
#    エージェントが WORK/pN/areas.json を書く（領域の範囲・種類・短い説明）
docslice build FILE WORK         # 2. ページごとの文書と、怪しい所
docslice document FILE WORK      # 3. 全体をつなぐ
docslice answer FILE WORK ...    # 4. 怪しい所に答える（答えるたびに作り直す）
docslice arrange list FILE WORK  # 5. 文書をかたまりの一覧にする
#    エージェントが WORK/outline.json を書く（順番と見出し）
docslice arrange apply FILE WORK #    並べた文書
```

Excel の非表示のシートを読むかどうかは `--hidden include|skip`（`grid`、`build`、`document`）で決める。何も言わなければ読む。答えは `WORK/hidden.json` に残る。`docslice pages FILE` が、非表示のシートを `hidden p2 名前` の形で出す。

領域を決める時と、怪しい所を確かめる時は、ファイルの中身を直接見られる。

```bash
docslice look FILE PAGE RANGE       # その範囲に何があるか
docslice find FILE PAGE TEXT        # その文字がどこにあるか
docslice crop FILE WORK PAGE RANGE  # その範囲だけの絵
```

コマンドと `areas.json` の書き方の詳しい説明は `docslice --help`。

## できるもの

| ファイル | 中身 |
|---|---|
| `WORK/document.md` | ページ順の文書 |
| `WORK/arranged.md` | 順番と見出しを整えた文書 |
| `WORK/doubts.json` | 残っている怪しい所と、文字の数の確かめ |
| `WORK/questions.html` | 怪しい所を人が答えるためのページ |
| `WORK/flows.html` | フロー図ごとに、ファイルの絵と、読み取った構造から描き直した図を並べたページ。図の下の欄に違う所を書いて、上のボタンでコピーできる。コピーしたものは `docslice answer FILE WORK --from -` で `WORK/feedback.json` に入る |
| `WORK/pN/page.md`、`area_K.png` | ページごとの文書と、図の絵 |
| `WORK/pN/flow_K.json`、`flow_K.svg` | フロー図の構造（レーンとその入れ子・箱とそのレーン・線と、それぞれの出どころ）と、そこから描き直した図 |
| `WORK/images/` | フロー図の箱に付いている絵 |

## 領域の種類と、書き方

`areas.json` の `kind` は次のどれか。

| kind | 何か | 既定の書き方 |
|---|---|---|
| `title` `text` `note` | 題、文章、注記 | ファイルの段落のまま |
| `table` `form` `other` | 表、様式、その他 | ファイルの行と列のまま |
| `figure` `image` | 図、画像 | 絵を置く。文字に起こさない |
| `flow` | フロー図（スライドでもシートでも） | 絵と、Mermaid の図（レーンは括り） |

種類ごとに、何として書くかを選べる。選んだ内容は `WORK/forms.json` に残る。

```bash
docslice build FILE WORK --flow picture,mermaid,redraw --table picture,words
```

部品は `picture`（ファイルの絵）、`words`（段落と表）、フロー図には `steps`（番号つきの手順）、`mermaid`、`redraw`（構造から描き直した図）。

## 確かめていること

- ファイルの文字が、文書に書かれたか、図の中にあるか、省かれたかのどれかになっていること。書いたはずの文字が文書に見つからなければ、怪しい所にする。
- フロー図で、ファイルに結びつきの記録がなく位置から決めた所と、決めきれなかった所を、構造のデータに残すこと。決めきれなかった所は質問にする。
- 並べ替えで、かたまりが 1 回ずつ使われ、中身が変わらないこと。

## テスト

```bash
python3 -I tests/test_place.py
python3 -I tests/test_sheet.py
```

## ライセンス

MIT。[LICENSE](LICENSE) を参照。
