// Package pages writes the three pages a person opens: the open doubts to answer (questions.html), each page with
// its areas to draw boxes over (areas.html), and each flow's picture beside the flow drawn again (flows.html).
//
// A page writes nothing itself. Its button copies what the person picked, wrote or drew as JSON, to hand to the
// agent, which gives it to `docslice answer --from -`. The fixed text of each page is a template made by
// next/checks/make_pages.py on the python branch.
package pages

import (
	_ "embed"
	"fmt"
	"strconv"
	"strings"

	"github.com/marromugi/docslice/internal/kinds"
	"github.com/marromugi/docslice/internal/marks"
	"github.com/marromugi/docslice/internal/pyjson"
)

var (
	//go:embed templates/questions.html
	questions string
	//go:embed templates/areas.html
	areas string
	//go:embed templates/flows.html
	flows string
)

func escape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#x27;").Replace(s)
}

func filled(template, title string, count int, body string) string {
	return strings.NewReplacer("@@TITLE@@", escape(title), "@@COUNT@@", strconv.Itoa(count), "@@BODY@@", body).Replace(template)
}

// says is what a person is shown for a choice that needs nothing more said.
var says = map[string]string{kinds.Accept: "このままでよい", kinds.Merge: "2 つの領域を 1 つにする", kinds.Drop: "この領域は要らない", kinds.Omit: "省く（文書に書かない）"}

// radio writes one answer to pick. reply is what picking it copies; a nil reply copies nothing.
func radio(name string, reply pyjson.Object, text, extra string) string {
	value := ""
	if reply != nil {
		value = escape(pyjson.Dump(reply))
	}
	return fmt.Sprintf(`<label><input type="radio" name="%s" value="%s"> %s%s</label>`, name, value, text, extra)
}

func shown(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case nil:
		return "None"
	}
	return pyjson.Dump(v)
}

func truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case string:
		return x != ""
	case int:
		return x != 0
	case float64:
		return x != 0
	case bool:
		return x
	case []any:
		return len(x) > 0
	case pyjson.Object:
		return len(x) > 0
	}
	return true
}

func choices(dd pyjson.Object, name string) string {
	var out []string
	if options := dd.List("options"); len(options) > 0 {
		for k, o := range options {
			said, _ := o.(pyjson.Object)
			out = append(out, radio(name, pyjson.Object{{Key: "answer", Value: strconv.Itoa(k + 1)}}, fmt.Sprintf("%d. %s", k+1, escape(said.Text("says"))), ""))
		}
	} else {
		for _, c := range dd.List("choices") {
			choice, _ := c.(string)
			switch {
			case says[choice] != "":
				out = append(out, radio(name, pyjson.Object{{Key: "answer", Value: choice}}, says[choice], ""))
			case choice == kinds.Into:
				for _, n := range dd.List("areas") {
					out = append(out, radio(name, pyjson.Object{{Key: "answer", Value: kinds.Into}, {Key: "area", Value: n}}, "領域 "+shown(n)+" に入れる", ""))
				}
			case choice == kinds.SetKind:
				for _, k := range kinds.All {
					if k.Key != dd.Lookup("kind") {
						out = append(out, radio(name, pyjson.Object{{Key: "answer", Value: kinds.SetKind}, {Key: "kind", Value: k.Key}}, "領域の種類を「"+k.Name+"」にする", ""))
					}
				}
			}
		}
	}
	out = append(out, radio(name, pyjson.Object{}, "自分で書く", `<textarea data-sets="said" placeholder="思ったことをそのまま"></textarea>`),
		`<div class="hint">書いたことは答えとしては読まれず、そのままエージェントに渡る。エージェントがそれを読んで直すまで、この所は開いたまま。</div>`,
		radio(name, nil, "分からない（そのまま残す）", ""))
	return strings.Join(out, "\n")
}

// Questions writes the open doubts as one page a person can answer: each with its picture, its sentence and its
// options. A doubt is as the work folder's doubts.json keeps it, with its page.
func Questions(doubts []pyjson.Object, title string) string {
	body, page := []string{}, any(nil)
	for k, dd := range doubts {
		if dd.Lookup("page") != page {
			page = dd.Lookup("page")
			body = append(body, "<h2>"+shown(page)+" ページ</h2>")
		}
		named := func(key, class string) string {
			var b strings.Builder
			texts, _ := dd.Lookup(key).(pyjson.Object)
			for _, m := range texts {
				fmt.Fprintf(&b, `<dt class="%s">%s</dt><dd>%s</dd>`, class, escape(m.Key), escape(shown(m.Value)))
			}
			return b.String()
		}
		marked := ""
		if truthy(dd.Lookup("options")) {
			marked = named("texts", "text")
		}
		marked += named("lines", "line")
		var facts []string
		for _, f := range [][2]string{{"count", "件"}, {"shows", ""}} {
			if v := dd.Lookup(f[0]); truthy(v) {
				facts = append(facts, escape(shown(v))+" "+f[1])
			}
		}
		what, note := escape(dd.Text("what")), ""
		if len(facts) > 0 {
			what += "（" + strings.Join(facts, "、") + "）"
		}
		if v := dd.Lookup("note"); truthy(v) {
			note = `<div class="note">前に書いたこと: ` + escape(shown(v)) + "</div>"
		}
		if marked != "" {
			marked = "<dl>" + marked + "</dl>"
		}
		body = append(body, fmt.Sprintf("<section data-page=\"%s\" data-id=\"%s\">\n<div class=\"id\">%s</div>\n<div class=\"what\">%s</div>\n<img src=\"%s\" alt=\"\" onerror=\"this.remove()\">\n%s\n%s\n%s\n</section>",
			shown(dd.Lookup("page")), escape(dd.Text("id")), escape(dd.Text("id")), what, escape(dd.Text("picture")), note, marked, choices(dd, "q"+strconv.Itoa(k))))
	}
	if len(doubts) == 0 {
		body = append(body, "<p>答える所は残っていません。</p>")
	}
	return filled(questions, title, len(doubts), strings.Join(body, "\n"))
}

// Area is an area as areas.html lists and frames it.
type Area struct {
	N        int
	Kind     string
	Label    string
	Doubtful bool        // a doubt is left on it
	At       *[4]float64 // its box in parts of the picture's width and height; nil when it is not known
}

// Page is a page of areas.html.
type Page struct {
	Number  int
	Picture string // as the page will reach it
	Areas   []Area
}

func kindName(kind string) string {
	switch kind {
	case marks.Omit:
		return "除外"
	case marks.Unsure:
		return "わからない"
	}
	for _, k := range kinds.All {
		if k.Key == kind {
			return k.Name
		}
	}
	return kind
}

// Areas writes one page for a person: each page's picture with its areas, to draw boxes over, a kind and a comment
// for each box, and a comment for the page.
func Areas(pages []Page, title string) string {
	var body strings.Builder
	for _, p := range pages {
		var listed strings.Builder
		spots := []any{}
		for _, a := range p.Areas {
			color, ok := marks.Colors[a.Kind]
			if !ok {
				color = marks.Colors["other"]
			}
			doubt := ""
			if a.Doubtful {
				doubt = "?"
			}
			fmt.Fprintf(&listed, `<li style="--c:%s"><b>%d%s</b> %s %s</li>`, color, a.N, doubt, escape(kindName(a.Kind)), escape(a.Label))
			var at any
			if a.At != nil {
				at = a.At[:]
			}
			spots = append(spots, pyjson.Object{{Key: "n", Value: a.N}, {Key: "at", Value: at}})
		}
		n := p.Number
		fmt.Fprintf(&body, "\n<section data-page=\"%d\" data-areas=\"%s\"><h2>ページ %d</h2><ul class=\"areas\">%s</ul>", n, escape(pyjson.Dump(spots)), n, listed.String())
		fmt.Fprintf(&body, "\n<div class=\"sheet\"><img src=\"%s\" alt=\"ページ %d の絵と、いまの領域\"></div>", escape(p.Picture), n)
		body.WriteString("\n<label class=\"order\"><input type=\"checkbox\" class=\"ordered\"> 箱の順（A, B, C…）に読む</label><div class=\"rows\"></div>")
		fmt.Fprintf(&body, "\n<label for=\"said-%d\">ページ %d の分け方について</label><textarea class=\"said\" id=\"said-%d\"></textarea></section>", n, n, n)
	}
	return filled(areas, title, len(pages), body.String())
}

// Flow is a flow as flows.html shows it.
type Flow struct {
	Page, Area                        int
	Label                             string
	Picture, Drawn                    string // the file's picture and the flow drawn again, as the page will reach them
	Nodes, Lines, Position, Unsettled int    // named boxes, lines, and how many names, ends and labels position settled or nothing did
}

// Flows writes one page for a person: each flow's picture from the file beside the flow drawn again from what was
// read, and under each a box to write what is wrong in.
func Flows(all []Flow, title string) string {
	var body strings.Builder
	for _, f := range all {
		fmt.Fprintf(&body, "\n<h2>ページ %d</h2>", f.Page)
		fmt.Fprintf(&body, "\n<p>%s<br>箱 %d 個、線 %d 本。位置から決めたもの <b class=\"p\">%d</b>、決めきれていないもの <b class=\"u\">%d</b></p>", escape(f.Label), f.Nodes, f.Lines, f.Position, f.Unsettled)
		fmt.Fprintf(&body, "\n<div class=\"pair\"><figure><a href=\"%s\"><img src=\"%s\" alt=\"ファイルの絵\"></a><figcaption>ファイルの絵</figcaption></figure>", escape(f.Picture), escape(f.Picture))
		fmt.Fprintf(&body, "<figure><a href=\"%s\"><img src=\"%s\" alt=\"描き直した図\"></a><figcaption>読み取った構造から描き直した図</figcaption></figure></div>", escape(f.Drawn), escape(f.Drawn))
		fmt.Fprintf(&body, "\n<label for=\"said-%d-%d\">ページ %d のこの図について、違っている所・直してほしい所</label>", f.Page, f.Area, f.Page)
		fmt.Fprintf(&body, "<textarea class=\"said\" id=\"said-%d-%d\" data-page=\"%d\" data-flow=\"%d\"></textarea>", f.Page, f.Area, f.Page, f.Area)
	}
	return filled(flows, title, len(all), body.String())
}
