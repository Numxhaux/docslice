# docslice

Excel（.xlsx）と PowerPoint（.pptx）の資料を、エージェントが読める文書（Markdown）と構造のデータに変える CLI。

CLI は言語モデルを呼ばない。ファイルから読み取れる事実と絵を出し、「どこがひとまとまりか」「これは表か図か」といった判断はエージェントから受け取る。判断しきれない所は隠さず「怪しい所」として出し、エージェントか人が答える。

## 入れ方

[Releases](https://github.com/marromugi/docslice/releases) から、使う機械に合う `docslice-OS-ARCH` を取ってきて、`docslice` という名前で `PATH` の通った所に置く。macOS と Linux は `chmod +x` も要る。ファイルが壊れていないかは、同じ所の `checksums.txt` で確かめられる。

Go 1.27 があれば、ソースから作ってもよい。

```bash
git clone https://github.com/marromugi/docslice.git
cd docslice/next
go build -o ~/.local/bin/docslice ./cmd/docslice
```

絵を作るのに、次の外のプログラムを使う。

| プログラム | 使う所 |
|---|---|
| LibreOffice（`soffice`） | スライドの絵、シートのグラフと EMF 画像の絵 |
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

Releases から新しい版を取ってきて、置き換える。ソースから作った時は、`git pull` のあと同じ `go build` を打つ。

## Claude Code のプラグインとして使う

プラグインは、リリースごとに `release` ブランチに作られる。入れると、CLI も一緒に入る（外のプログラムは別に要る）。

```bash
claude plugin marketplace add marromugi/docslice
claude plugin install docslice@docslice
```

Claude Code の中では `/plugin install docslice --marketplace marromugi/docslice`。手元の clone を試すなら、リリースと同じ形に組み立ててから読み込む。

```bash
next/release/assemble.sh /tmp/docslice-release
claude --plugin-dir /tmp/docslice-release/plugin
```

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

### 毎回守らせたい決まり

毎回守らせたいこと（「付箋は文書に入れない」「ロゴは除く」「見出しは体言止め」など）は、`DOCSLICE.md` に書いておく。置き場所は、Claude Code を開いているフォルダか、その上のフォルダ。いちばん近い 1 つが読まれる。

スキルと作業役は、作業の初めに `docslice rules` でこれを読み、手順と食い違う時は決まりに従う。文書の文字を書き換えないことと、作業役が動かしてよいコマンド・書いてよいファイルは、決まりでは変わらない。

### 作業の流れ

| | 手順 | 担当 |
|---|---|---|
| 1 | `/docslice:slice FILE` と打つ | Human |
| 2 | 外のプログラムがそろっているかを確かめる。無ければ伝えて止まる | Agent |
| 3 | 非表示のシートがあれば、読むかどうかを聞く | Agent |
| 4 | 読むかどうかを答える | Human |
| 5 | ページごとに、絵を見て領域を決め、文書を作る | Agent |
| 6 | 怪しい所を確かめて直す。決められないものは残す | Agent |
| 7 | 文書の順番と見出しを整える | Agent |
| 8 | できたファイルと、残った怪しい所の数、下のページを開くリンクを伝える | Agent |
| 9 | `arranged.md` を読む。違う所があれば、下のページで答えや指摘を書き、コピーして渡す | Human |
| 10 | 渡されたものを取り込み、そのページを確かめて直し、直ったものと直せなかったものを伝える | Agent |

9 で使うページは 3 つ。

| ページ | 何をするか |
|---|---|
| `questions.html` | 残った怪しい所に答える |
| `flows.html` | フロー図の絵と、読み取った構造から描き直した図を見比べて、違う所を書く |
| `areas.html` | 領域の分け方が違う所に箱を引く |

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

作業フォルダ（`WORK`）の中にできる。

| ファイル | 中身 |
|---|---|
| `document.md` | ページ順の文書 |
| `arranged.md` | 順番と見出しを整えた文書 |
| `doubts.json` | 残っている怪しい所と、文字の数の確かめ |
| `questions.html` | 怪しい所を人が答えるためのページ |
| `flows.html` | フロー図ごとに、ファイルの絵と、読み取った構造から描き直した図を並べたページ。図の下の欄に違う所を書いて、上のボタンでコピーできる。コピーしたものは `docslice answer FILE WORK --from -` で `feedback.json` に入る |
| `areas.html` | ページごとに、絵といまの領域を出したページ。分け方の違う所に箱を引いて、種類とひとことを付ける。要らない所は「除外」の箱で囲む。読む順番を変えたいページは、箱を読む順に引いて「箱の順に読む」に印を付ける。付箋をセルへの注釈にしたい、図の中の表を別に書いて参照にしたい、という時は、箱の行で関係（「付ける」「参照にする」）と相手の箱か領域を選ぶ（関係は、いまは領域の直し方の手がかりになるだけで、文書の注釈や参照にはまだならない）。上のボタンでコピーしたものは `flows.html` と同じコマンドで入る |
| `pN/page.md`、`pN/area_K.png` | ページごとの文書と、図の絵 |
| `pN/flow_K.json`、`pN/flow_K.svg` | フロー図の構造（レーンとその入れ子・箱とそのレーン・線と、それぞれの出どころ）と、そこから描き直した図 |
| `images/` | フロー図の箱に付いている絵 |

## 領域の種類と、書き方

`areas.json` の `kind` は次のどれか。

| kind | 何か | 既定の書き方 |
|---|---|---|
| `title` | 題 | 最初の段落を見出し（`#`）に。線や画像があっても絵は置かない |
| `text` `note` | 文章、注記 | ファイルの段落のまま |
| `table` `form` `other` | 表、様式、その他 | ファイルの行と列のまま |
| `figure` `image` | 図、画像 | 絵を置く。文字に起こさない |
| `flow` | フロー図（スライドでもシートでも） | 絵と、Mermaid の図（レーンは括り） |

種類ごとに、何として書くかを選べる。選んだ内容は `WORK/forms.json` に残る。

```bash
docslice build FILE WORK --flow picture,mermaid,redraw --table picture,words
```

部品は `picture`（ファイルの絵）、`words`（段落と表）、フロー図には `steps`（番号つきの手順）、`mermaid`、`redraw`（構造から描き直した図）。

## 文字の出どころ

文書に書く文字は、ファイル（XML）から読んだものを使う。絵の画素から文字を読むことはない。

| kind | スライド | シート |
|---|---|---|
| `title` `text` `note` | 図形の段落の文字と階層。順番と箇条書きの記号は、PDF にした時の行の位置から | セルの文字 |
| `table` `form` `other` | 表の行と列 | セルの文字と結合、行と列 |
| `figure` `image` | 書かない（絵の中にある） | 書かない（絵の中にある） |
| `flow` | 箱の名前は図形の文字、線は結びつきの記録、レーンは見出しの図形 | 箱と線は同じ。レーンは見出しのセル |

ファイルの記録だけでは決まらない所は、次のようにする。

- スライドで、PDF には出ているのに、読んだ段落にも表にもない行（グラフの中の文字など）は、PDF の文字を書く。同じ高さの文字を 1 行につなぐので、段落や表の形は残らない。何行あったかは `doubts.json` の `text.drawn_lines_not_in_the_file` に出る。
- フロー図で、結びつきの記録がない線の端は、図形の位置から決める。
- シートで、セルの上に置かれた図形の文字は、シートの終わりに引用として書く。図形からセルへ線が伸びていれば、そのセルの脚注にする。

## 確かめていること

- ファイルの文字が、文書に書かれたか、図の中にあるか、省かれたかのどれかになっていること。書いたはずの文字が文書に見つからなければ、怪しい所にする。
- フロー図で、ファイルに結びつきの記録がなく位置から決めた所と、決めきれなかった所を、構造のデータに残すこと。決めきれなかった所は質問にする。
- 並べ替えで、かたまりが 1 回ずつ使われ、中身が変わらないこと。

## テスト

```bash
cd next
go test ./...
```

## ライセンス

MIT。[LICENSE](LICENSE) を参照。
