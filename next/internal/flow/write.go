package flow

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/marromugi/docslice/internal/kinds"
	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/pyjson"
	"github.com/marromugi/docslice/internal/pynum"
	"github.com/marromugi/docslice/internal/pytext"
)

const outside = "レーンの外"

// laneOf writes the lanes a box is in as 【column｜row】, each only when the page has lanes that way.
func (b *building) laneOf(n *node) string {
	c := n.box.Centre()
	var got []string
	for want := 0; want < 2; want++ {
		name, any := outside, false
		for _, l := range b.inner {
			if l.axis != want {
				continue
			}
			if any = true; l.start <= along(c, want) && along(c, want) <= l.end {
				name = l.name
				break
			}
		}
		if any {
			got = append(got, name)
		}
	}
	if len(got) == 0 {
		return ""
	}
	return "【" + strings.Join(got, "｜") + "】"
}

type held struct {
	at   float64
	name string
}

// lanesHolding returns the lanes a box is in, the outermost first, each with where it starts. With lanes both ways,
// the column and the row are one lane.
func (b *building) lanesHolding(n *node) []held {
	ways := map[int]bool{}
	for _, l := range b.bands {
		ways[l.axis] = true
	}
	if len(ways) != 1 {
		if said := b.laneOf(n); len(ways) > 0 && !strings.Contains(said, outside) {
			return []held{{0, strings.Trim(said, "【】")}}
		}
		return nil
	}
	c := along(n.box.Centre(), b.bands[0].axis)
	var in []*lane
	for _, l := range b.bands {
		if l.start <= c && c <= l.end {
			in = append(in, l)
		}
	}
	var chain []held
	for _, l := range in {
		holdsOthers := false
		for _, o := range in {
			holdsOthers = holdsOthers || o.within == l
		}
		if !holdsOthers {
			for ; l != nil; l = l.within {
				chain = append([]held{{l.start, l.name}}, chain...)
			}
			break
		}
	}
	return chain
}

// called writes a box's name with its marks; a line's end at no box as what its mark says.
func called(n *node, mark string) string {
	if n == nil {
		if mark == unsettled {
			return unsettled
		}
		return "（相手なし）"
	}
	text := n.name
	if pytext.Bare(n.shown) == n.name {
		text = n.shown
	}
	if text == "" {
		text = namelessL + "（名前のない" + n.shape + "）" + namelessR
	}
	if n.mark != "" {
		return text + n.mark
	}
	return text + mark
}

var nameless = regexp.MustCompile(namelessL + ".*?" + namelessR)

// clean takes the marks out of a text: they are counted, not written. A question shows open where it asks.
func clean(s, open string) string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, byPosition, ""), unsettled, open)
	switch {
	case open != "":
		return strings.ReplaceAll(strings.ReplaceAll(s, namelessL, ""), namelessR, "")
	case strings.Contains(s, namelessL):
		return strings.TrimRightFunc(nameless.ReplaceAllString(s, ""), func(r rune) bool { return pytext.Strip(string(r)) == "" })
	}
	return s
}

func quote(t string) string { return `"` + strings.ReplaceAll(t, `"`, "”") + `"` }

func keys(nodes []*node) map[*node]string {
	out := map[*node]string{}
	for k, n := range nodes {
		out[n] = "n" + strconv.Itoa(k+1)
	}
	return out
}

// mermaid writes the nodes and lines as a Mermaid flowchart. A lane is a subgraph that holds its nodes and the lanes
// within it, the lanes in the order they lie on the page; a node in no lane is in none. A line with an end at no box
// is left out of the chart: a box that stands for nothing is not in the file. It returns the lines, the labels of
// the lines left out, and the marks of their unsettled ends (for the count).
func (b *building) mermaid(drawn []*node) (out, aside, unseen []string) {
	wrap := map[string][2]string{"分岐": {"{", "}"}, "丸": {"([", "])"}, "データ": {"[(", ")]"}}
	x0, x1, y0, y1 := drawn[0].box.Centre().X, drawn[0].box.Centre().X, drawn[0].box.Centre().Y, drawn[0].box.Centre().Y
	for _, n := range drawn {
		c := n.box.Centre()
		x0, x1, y0, y1 = min(x0, c.X), max(x1, c.X), min(y0, c.Y), max(y1, c.Y)
	}
	way := "TD"
	if x1-x0 >= y1-y0 {
		way = "LR"
	}
	out = []string{"```mermaid", "flowchart " + way}
	key := keys(drawn)
	said := func(n *node) string {
		w, ok := wrap[n.shape]
		if !ok {
			w = [2]string{"[", "]"}
		}
		name := `" "` // a box with no name is drawn empty
		if n.name != "" {
			name = quote(called(n, ""))
		}
		return key[n] + w[0] + name + w[1]
	}
	type group struct {
		at    float64
		title string
		lanes []*group
		nodes []*node
	}
	top := &group{}
	for _, n := range drawn {
		in := top
		for _, h := range b.lanesHolding(n) {
			var next *group
			for _, g := range in.lanes {
				if g.title == h.name {
					next = g
				}
			}
			if next == nil {
				next = &group{at: h.at, title: h.name}
				in.lanes = append(in.lanes, next)
			}
			in = next
		}
		in.nodes = append(in.nodes, n)
	}
	count := 0
	var write func(g *group, pad string)
	write = func(g *group, pad string) {
		lanes := append([]*group(nil), g.lanes...)
		sort.SliceStable(lanes, func(i, j int) bool { return lanes[i].at < lanes[j].at })
		for _, l := range lanes {
			count++
			out = append(out, fmt.Sprintf("%ssubgraph lane%d[%s]", pad, count, quote(l.title)))
			write(l, pad+"  ")
			out = append(out, pad+"end")
		}
		for _, n := range g.nodes {
			out = append(out, pad+said(n))
		}
	}
	write(top, "  ")
	for _, e := range b.edges {
		from, to, ma, mb := e.run()
		label := e.label + e.labelMark
		if from == nil || to == nil {
			if label != "" {
				aside = append(aside, label)
			}
			if from == nil && ma == unsettled {
				unseen = append(unseen, ma)
			}
			if to == nil && mb == unsettled {
				unseen = append(unseen, mb)
			}
			continue
		}
		arrow := map[[2]bool]string{{false, true}: "-->", {true, true}: "-.->", {false, false}: "---", {true, false}: "-.-"}[[2]bool{e.line.Dashed, e.hasArrow()}]
		line := "  " + key[from] + " " + arrow
		if label != "" {
			line += "|" + quote(label) + "|"
		}
		out = append(out, line+" "+key[to])
	}
	return append(out, "```"), aside, unseen
}

func labelOf(e *edge) string {
	if e.label == "" {
		return ""
	}
	return "（" + e.label + e.labelMark + "）"
}

// write writes the flow in a form, and returns it with its counts, questions and structure.
func (b *building) write(form string) *Flow {
	if form == "" || form == kinds.Mermaid {
		return b.asMermaid()
	}
	return b.asSteps()
}

func (b *building) onStep(n *node) bool { _, ok := b.number[n]; return n != nil && ok }

// leftOver writes the file's texts that no box or line holds: the labels of the lines not written, and the free texts.
func (b *building) leftOver(aside []string) []string {
	if len(aside) == 0 && len(b.free) == 0 {
		return nil
	}
	texts := append([]string(nil), aside...)
	for _, f := range b.free {
		texts = append(texts, pytext.First(pytext.Bare(f.Text), 40))
	}
	return []string{"", strings.Join(texts, "  \n")}
}

func (b *building) asMermaid() *Flow {
	drawn := append([]*node(nil), b.order...)
	for _, n := range b.nodes {
		if !b.onStep(n) && b.reached[n] {
			drawn = append(drawn, n)
		}
	}
	drawn = append(drawn, b.unlinked...)
	md, aside, unseen := b.mermaid(drawn)
	md = append(md, b.images(drawn)...)
	md = append(md, b.leftOver(aside)...)
	return b.done(md, strings.Join(append(append([]string(nil), md...), unseen...), "\n"))
}

// images says which boxes carry the same image: the chart keeps no symbol, so one look at the image tells them all.
func (b *building) images(drawn []*node) []string {
	key, shownBy := keys(drawn), map[string][]string{}
	byID := map[string]*model.Shape{}
	for i := range b.page.Shapes {
		if s := &b.page.Shapes[i]; !b.hidden[s.ID] {
			byID[s.ID] = s
		}
	}
	for _, n := range drawn {
		images := map[string]bool{}
		for id := range n.ids {
			if s, ok := byID[id]; ok && s.Image != "" {
				images[s.Image] = true
			}
		}
		for _, image := range sorted(images) {
			shownBy[image] = append(shownBy[image], key[n])
		}
	}
	if len(shownBy) == 0 {
		return nil
	}
	var said []string
	images := map[string]bool{}
	for image := range shownBy {
		images[image] = true
	}
	for _, image := range sorted(images) {
		said = append(said, image+"（"+strings.Join(shownBy[image], " ")+"）")
	}
	return []string{"", "箱に付いている絵（同じ名前は同じ絵。絵は images フォルダにある）: " + strings.Join(said, "、")}
}

// steps is the flow while it is written as steps.
type steps struct {
	md     []string
	aside  []string       // labels of the lines not written
	unseen []string       // what those lines would have said, for the count
	apart  []*edge        // lines between boxes that are not steps
	under  map[*edge]bool // of those, the ones written under a step
}

// line writes a line of the steps; one that would name a box the file does not have is kept out of the text.
func (w *steps) line(other *node, e *edge, line string) {
	if other == nil {
		w.unseen = append(w.unseen, line)
		if e.label != "" {
			w.aside = append(w.aside, e.label)
		}
	} else {
		w.md = append(w.md, line)
	}
}

// beyond writes the lines that go on from a box that is not a step, under the step that reaches it.
func (w *steps) beyond(x *node, depth int, seen []*edge) {
	for _, e := range w.apart {
		from, to, ma, mb := e.run()
		if slices.Contains(seen, e) || !(from == x || to == x) {
			continue
		}
		w.under[e] = true
		other, mark, k := to, mb, 0
		if from != x {
			other, mark, k = from, ma, 1
		}
		w.line(other, e, strings.Repeat("  ", depth)+"   - "+e.sign()[k]+" "+called(other, mark)+labelOf(e))
		if other != nil {
			w.beyond(other, depth+1, append(append([]*edge(nil), seen...), e))
		}
	}
}

func (b *building) asSteps() *Flow {
	inSeq := func(e *edge) bool {
		return !e.line.Dashed && e.hasArrow() && e.ends[0].n != nil && e.ends[1].n != nil
	}
	w := &steps{under: map[*edge]bool{}}
	var rest []*edge
	for _, e := range b.edges {
		if !inSeq(e) {
			rest = append(rest, e)
			if from, to, _, _ := e.run(); !b.onStep(from) && !b.onStep(to) {
				w.apart = append(w.apart, e)
			}
		}
	}
	for _, n := range b.order {
		w.md = append(w.md, strconv.Itoa(b.number[n])+". "+b.laneOf(n)+called(n, ""))
		nexts := b.outOf[n]
		plain := false
		if len(nexts) == 1 && nexts[0].label == "" {
			_, to, _, mb := nexts[0].run()
			plain = b.number[to] == b.number[n]+1 && mb == ""
		}
		if !plain {
			for _, e := range nexts {
				_, to, _, mb := e.run()
				label := ""
				if e.label != "" {
					label = e.label + e.labelMark + " "
				}
				w.md = append(w.md, "   - "+label+"→ "+strconv.Itoa(b.number[to])+" へ"+mb)
			}
		}
		for _, e := range rest {
			from, to, ma, mb := e.run()
			var other *node
			switch {
			case from == n:
				w.line(to, e, "   - "+e.sign()[0]+" "+called(to, mb)+labelOf(e)+ma)
				other = to
			case to == n:
				w.line(from, e, "   - "+e.sign()[1]+" "+called(from, ma)+labelOf(e)+mb)
				other = from
			}
			if other != nil && !b.onStep(other) {
				w.beyond(other, 1, []*edge{e})
			}
		}
	}
	whole := func(e *edge) string {
		from, to, ma, mb := e.run()
		return "- " + called(from, ma) + " " + e.sign()[0] + " " + called(to, mb) + labelOf(e)
	}
	var joined []*edge
	for _, e := range w.apart {
		if w.under[e] {
			continue
		}
		if e.ends[0].n == nil || e.ends[1].n == nil {
			w.line(nil, e, whole(e))
		} else {
			joined = append(joined, e)
		}
	}
	if len(joined) > 0 {
		w.md = append(w.md, "", "手順につながらない線:")
		for _, e := range joined {
			w.md = append(w.md, whole(e))
		}
	}
	if len(b.unlinked) > 0 {
		var names []string
		for _, n := range b.unlinked {
			names = append(names, b.laneOf(n)+called(n, ""))
		}
		w.md = append(w.md, "", "線につながっていない箱: "+strings.Join(names, "、"))
	}
	md := append(w.md, b.leftOver(w.aside)...)
	body := strings.Join(append(append([]string(nil), md...), w.unseen...), "\n")
	md = append(md, "", "→ ← は実線の矢印、⇢ ⇠ は点線の矢印の向き、… は矢印のない線。")
	return b.done(md, body)
}

func (b *building) done(md []string, body string) *Flow {
	open := strings.Count(body, unsettled)
	f := &Flow{Steps: len(b.order), ByPosition: strings.Count(body, byPosition), Unsettled: open, Applied: b.applied, Refused: b.refused,
		OtherUnsettled: max(0, open-b.asked), NotInFile: b.written, Structure: b.structure(), Asks: b.questions()}
	for _, line := range md {
		f.Lines = append(f.Lines, clean(line, ""))
	}
	for _, s := range b.spots {
		f.Boxes = append(f.Boxes, s.box)
		if !s.asked {
			f.OtherBoxes = append(f.OtherBoxes, s.box)
		}
	}
	return f
}

func around(p model.Point) model.Box { return model.Box{X: p.X - 6, Y: p.Y - 6, W: 12, H: 12} }

// questions words each unsettled spot that can be answered.
func (b *building) questions() []Question {
	var out []Question
	for _, q := range b.asks {
		if q.isEnd {
			out = append(out, b.endQuestion(q))
		} else {
			out = append(out, textQuestion(q))
		}
	}
	return out
}

// asked takes the marks out of a question's words, showing where it asks.
func asked(s string) string { return clean(s, "？") }

// endQuestion asks what a line end that reaches nothing is at.
func (b *building) endQuestion(q ask) Question {
	far := b.byLine[q.line].ends[1-q.end]
	from := called(far.n, far.mark)
	out := Question{Key: q.key, Question: asked("「" + from + "」から出ている線 A の、青い A の付いた端は、どれにつながっていますか。"),
		Write:   "合うものがなければ、同じ書き方で書く。例: A=2。どれにもつながっていなければ A=- とする。",
		Options: []Option{{"いまのまま（どれにもつながっていない）", "A=-"}},
		Lines:   pyjson.Object{{Key: "A", Value: asked("もう片方の端は " + from)}}}
	boxes := []model.Box{}
	for k, t := range q.things {
		name := ""
		if t.n != nil {
			name = called(t.n, "")
		} else {
			name = pytext.Bare(t.text.Text)
		}
		number, box := strconv.Itoa(k+1), t.box()
		boxes = append(boxes, box)
		out.Options = append(out.Options, Option{asked("線 A の端 = " + number + "「" + name + "」"), "A=" + number})
		out.Texts = append(out.Texts, pyjson.Member{Key: number, Value: asked(name)})
		out.Marks = append(out.Marks, Mark{Name: number, Box: &box})
	}
	path := pathOf(q.line)
	if q.end != 0 {
		path = reversed(path)
	}
	at := alongPath(path, 14)
	out.Marks = append(out.Marks, Mark{Name: "A", Point: &at})
	out.Box = model.Union(append(boxes, around(q.point)))
	return out
}

// textQuestion asks which texts beside a nameless box are its name and which label its lines, or which line a text
// between lines labels.
func textQuestion(q ask) Question {
	n, texts, at := q.node, q.texts, q.lines
	number := func(f *model.Shape) int { return slices.Index(texts, f) + 1 }
	letter := func(e *edge) int { return slices.Index(at, e) }
	var boxes []model.Box
	for _, f := range texts {
		boxes = append(boxes, f.Box)
	}
	points := make([]model.Point, len(at))
	for i, e := range at {
		switch {
		case n == nil:
			points[i] = nearestOn(pathOf(e.line), texts[0].Box.Centre())
		case e.at(n): // where the line leaves the node
			path := pathOf(e.line)
			if e.ends[0].n != n {
				path = reversed(path)
			}
			points[i] = alongPath(path, 14)
		default: // a line that only passes by, where it is nearest the texts
			points[i] = nearestOn(pathOf(e.line), model.Union(boxes).Centre())
		}
	}
	says := func(f *model.Shape) string { return strconv.Itoa(number(f)) + "「" + pytext.Bare(f.Text) + "」" }
	out := Question{Key: q.key}
	for _, w := range q.ways {
		var value, told []string
		if w.named != nil {
			value, told = append(value, "name="+strconv.Itoa(number(w.named))), append(told, "箱の名前 = "+says(w.named))
		}
		labels := append([]labelled(nil), w.labels...)
		sort.SliceStable(labels, func(i, j int) bool { return letter(labels[i].line) < letter(labels[j].line) })
		for _, l := range labels {
			name := letters[letter(l.line) : letter(l.line)+1]
			value, told = append(value, name+"="+strconv.Itoa(number(l.text))), append(told, "線 "+name+" のラベル = "+says(l.text))
		}
		o := Option{strings.Join(told, "、"), strings.Join(value, " ")}
		if o.Says == "" {
			o.Says = "どれも使わない"
		}
		out.Options = append(out.Options, o)
	}
	out.Options[0].Says = "いまのまま（" + out.Options[0].Says + "）"
	if n != nil {
		where := ""
		for _, e := range at {
			if from, to, _, _ := e.run(); to == n && from != n {
				where = "「" + called(from, "") + "」の次の"
				break
			}
		}
		out.Question = fmt.Sprintf("%s名前のない%sのそばに文字が %d つあります。どれが箱の名前で、どれが線のラベルですか。", where, n.shape, len(texts))
		out.Write = "合うものがなければ、同じ書き方で書く。例: name=1 A=2。番号は絵の文字、英字は絵の線。使わないものは書かないか A=- とする。絵にあってファイルにない文字は name=その文字 と書く。"
	} else {
		var by *node
		for _, e := range at {
			from, to, _, _ := e.run()
			for _, m := range []*node{from, to} {
				if m != nil && m.name != "" && (by == nil || between(m.box, texts[0].Box) < between(by.box, texts[0].Box)) {
					by = m
				}
			}
		}
		out.Question = "「" + pytext.Bare(texts[0].Text) + "」"
		if by != nil {
			out.Question += "（「" + called(by, "") + "」のそば）"
		}
		out.Question += "は、どの線のラベルですか。"
		out.Write = "合うものがなければ、同じ書き方で書く。例: B=1。どの線のものでもなければ A=- とする。"
	}
	all := boxes
	if n != nil {
		all = append([]model.Box{n.box}, boxes...)
	}
	for k, f := range texts {
		box := f.Box
		out.Texts = append(out.Texts, pyjson.Member{Key: strconv.Itoa(k + 1), Value: asked(pytext.Bare(f.Text))})
		out.Marks = append(out.Marks, Mark{Name: strconv.Itoa(k + 1), Box: &box})
	}
	for k, e := range at {
		from, to, _, _ := e.run()
		at := points[k]
		all = append(all, around(at))
		out.Lines = append(out.Lines, pyjson.Member{Key: letters[k : k+1], Value: asked(called(from, "") + " " + e.sign()[0] + " " + called(to, ""))})
		out.Marks = append(out.Marks, Mark{Name: letters[k : k+1], Point: &at})
	}
	out.Box, out.Question = model.Union(all), asked(out.Question)
	for i := range out.Options {
		out.Options[i].Says = asked(out.Options[i].Says)
	}
	return out
}

func r1(v float64) float64 { return pynum.Round(v, 1) }

func rounded(b model.Box) []any { return []any{r1(b.X), r1(b.Y), r1(b.W), r1(b.H)} }

func basis(mark string) string {
	switch mark {
	case byPosition:
		return "position"
	case unsettled:
		return "unsettled"
	}
	return "file"
}

// structure is the flow as data. "basis" says how a name or an end was found: "file", "position" (one candidate was
// near) or "unsettled". "texts" are the texts tied to no box and no line. A lane is found by where its header is;
// "within" is the lane whose header spans it. "lanes" of a box are the innermost lanes its centre is in.
func (b *building) structure() pyjson.Object {
	key, lid := keys(b.nodes), map[*lane]string{}
	for k, l := range b.bands {
		lid[l] = "l" + strconv.Itoa(k+1)
	}
	depth := func(l *lane) (d int) {
		for ; l.within != nil; l = l.within {
			d++
		}
		return d
	}
	strip := func(s string) string { return strings.ReplaceAll(strings.ReplaceAll(s, byPosition, ""), unsettled, "") }
	where := map[string]*model.Shape{}
	for i := range b.page.Shapes {
		if s := &b.page.Shapes[i]; !b.hidden[s.ID] {
			where[s.ID] = s
		}
	}
	lanes, laneLines, nodes, lines, texts := []any{}, []any{}, []any{}, []any{}, []any{}
	for _, l := range b.bands {
		var within any
		if l.within != nil {
			within = lid[l.within]
		}
		runs := "down"
		if l.axis == 1 {
			runs = "across"
		}
		lanes = append(lanes, pyjson.Object{{Key: "id", Value: lid[l]}, {Key: "name", Value: l.name}, {Key: "within", Value: within}, {Key: "start", Value: r1(l.start)},
			{Key: "end", Value: r1(l.end)}, {Key: "runs", Value: runs}, {Key: "header", Value: rounded(l.head)}})
	}
	for _, ln := range b.parting {
		laneLines = append(laneLines, []any{[]any{r1(ln.Ends[0].X), r1(ln.Ends[0].Y)}, []any{r1(ln.Ends[1].X), r1(ln.Ends[1].Y)}})
	}
	for _, n := range b.nodes {
		name := ""
		if n.name != "" {
			name = strip(called(n, ""))
		}
		c, in := n.box.Centre(), []any{}
		for axis := 0; axis < 2; axis++ {
			var at *lane
			for _, l := range b.bands {
				if l.axis == axis && l.start <= along(c, axis) && along(c, axis) <= l.end && (at == nil || depth(l) > depth(at)) {
					at = l
				}
			}
			if at != nil {
				in = append(in, lid[at])
			}
		}
		shapes, images := map[string]bool{}, []any{}
		for _, id := range sorted(n.ids) {
			if s, ok := where[id]; ok {
				if s.Kind == model.KindShape && s.Geometry != "" {
					shapes[s.Geometry] = true
				}
				if s.Image != "" {
					images = append(images, pyjson.Object{{Key: "name", Value: s.Image}, {Key: "box", Value: rounded(s.Box)}})
				}
			}
		}
		geometries := []any{}
		for _, g := range sorted(shapes) {
			geometries = append(geometries, g)
		}
		d := pyjson.Object{{Key: "id", Value: key[n]}, {Key: "name", Value: name}, {Key: "shape", Value: n.shape}, {Key: "lane", Value: strings.Trim(b.laneOf(n), "【】")},
			{Key: "lanes", Value: in}, {Key: "box", Value: rounded(n.box)}, {Key: "basis", Value: basis(n.mark)},
			// what the file draws the box with: the preset shapes' names and the image files, for telling one symbol from another
			{Key: "drawn_with", Value: pyjson.Object{{Key: "shapes", Value: geometries}, {Key: "images", Value: images}}}}
		var said []model.Box
		for id := range n.told {
			if s, ok := where[id]; ok {
				said = append(said, s.Box)
			}
		}
		if len(said) > 0 && n.name != "" { // where the file writes the name, when that is not the box itself
			d = append(d, pyjson.Member{Key: "name_box", Value: rounded(model.Union(said))})
		}
		nodes = append(nodes, d)
	}
	for _, e := range b.edges {
		from, to, ma, mb := e.run()
		pts := pathOf(e.line)
		if e.line.Arrow[0] && !e.line.Arrow[1] { // run turned it round: the points run the way the arrow points
			pts = reversed(pts)
		}
		points := []any{}
		for _, p := range pts {
			points = append(points, []any{r1(p.X), r1(p.Y)})
		}
		id := func(n *node) any {
			if n == nil {
				return nil
			}
			return key[n]
		}
		labelBasis := ""
		if e.label != "" {
			labelBasis = basis(e.labelMark)
		}
		// an end at no box, and no doubt about it: "file"
		lines = append(lines, pyjson.Object{{Key: "from", Value: id(from)}, {Key: "to", Value: id(to)}, {Key: "from_basis", Value: basis(ma)}, {Key: "to_basis", Value: basis(mb)},
			{Key: "label", Value: e.label}, {Key: "label_basis", Value: labelBasis}, {Key: "dashed", Value: e.line.Dashed}, {Key: "arrow", Value: e.hasArrow()}, {Key: "points", Value: points}})
	}
	for _, f := range b.free {
		texts = append(texts, pyjson.Object{{Key: "text", Value: pytext.Bare(f.Text)}, {Key: "box", Value: rounded(f.Box)}})
	}
	return pyjson.Object{{Key: "lanes", Value: lanes}, {Key: "lane_lines", Value: laneLines}, {Key: "nodes", Value: nodes}, {Key: "lines", Value: lines}, {Key: "texts", Value: texts}}
}
