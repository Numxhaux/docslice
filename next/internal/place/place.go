package place

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/marromugi/docslice/internal/doubt"
	"github.com/marromugi/docslice/internal/draw"
	"github.com/marromugi/docslice/internal/kinds"
	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/pyjson"
	"github.com/marromugi/docslice/internal/pytext"
	"github.com/marromugi/docslice/internal/slidefacts"
)

// grouped keeps boxes under the areas they lie between, in the order the groups were first met.
type grouped struct {
	keys  [][]int
	boxes map[string][]model.Box
}

func name(ns []int) string {
	parts := make([]string, len(ns))
	for i, n := range ns {
		parts[i] = strconv.Itoa(n)
	}
	return strings.Join(parts, "-")
}

func (g *grouped) add(ns []int, boxes ...model.Box) {
	if g.boxes == nil {
		g.boxes = map[string][]model.Box{}
	}
	if _, ok := g.boxes[name(ns)]; !ok {
		g.keys = append(g.keys, ns)
	}
	g.boxes[name(ns)] = append(g.boxes[name(ns)], boxes...)
}

// placing is a placement while it is made.
type placing struct {
	page   *model.Page
	areas  []*Area
	byN    map[int]*Area
	home   map[string]int // id of a shape or table -> the area that names its part
	rank   map[string]int // -> where its part stands in that area
	prefer map[string]int // areas a thing lies between -> the area an answer puts it in
	both   grouped
}

func (p *placing) where(pt model.Point) []*Area {
	var found []*Area
	for _, a := range p.areas {
		if holds(a.Hint, pt) {
			found = append(found, a)
		}
	}
	return found
}

func smallest(found []*Area) *Area {
	best := found[0]
	for _, a := range found[1:] {
		if a.Hint.W*a.Hint.H < best.Hint.W*best.Hint.H {
			best = a
		}
	}
	return best
}

func numbers(found []*Area) []int {
	ns := make([]int, len(found))
	for i, a := range found {
		ns[i] = a.N
	}
	sort.Ints(ns)
	return ns
}

// put places an item or a part by the centre of its box, and returns the area it went to.
func (p *placing) put(item *Item, box model.Box) *Area {
	found := p.where(centre(box))
	if len(found) == 0 {
		return nil
	}
	a, key := smallest(found), numbers(found)
	if n, ok := p.prefer[name(key)]; ok {
		a = p.byN[n]
	} else if len(found) > 1 {
		p.both.add(key, box)
	}
	a.Boxes = append(a.Boxes, box)
	if item != nil {
		a.Items = append(a.Items, item)
	}
	return a
}

func (p *placing) remove(a *Area) {
	for i, o := range p.areas {
		if o == a {
			p.areas = append(p.areas[:i:i], p.areas[i+1:]...)
			return
		}
	}
}

// areasSaid makes the areas areas.json names, and a doubt for each it names wrongly.
func (p *placing) areasSaid(hint Hint, forms map[string][]string) (doubts []doubt.Doubt) {
	cell := p.page.Width / float64(hint.Cols)
	numbered := map[int]model.Part{}
	for _, part := range model.Parts(p.page) {
		numbered[part.N] = part
	}
	for k, a := range hint.Areas {
		var known []model.Part
		taken := false
		for _, n := range a.Parts {
			if part, ok := numbered[n]; ok {
				known = append(known, part)
				if _, ok := p.home[part.ID]; ok {
					taken = true
				}
			}
		}
		box, boxed := model.Box{}, false
		if a.Ranged {
			box, boxed = slidefacts.SquareBox(a.From, a.To, cell)
		}
		var cut []model.Box
		badCut := false
		for _, r := range a.Cut {
			first, last := r, r
			if i := strings.Index(r, ":"); i >= 0 {
				first, last = r[:i], r[strings.LastIndex(r, ":")+1:]
			}
			c, ok := slidefacts.SquareBox(first, last, cell)
			cut, badCut = append(cut, c), badCut || !ok
		}
		if len(known) < len(a.Parts) || taken || a.Ranged && !boxed || len(known) == 0 && !boxed || badCut {
			what := "マスの書き方が違う"
			if taken {
				what = "同じ部品が 2 つの領域にある"
			} else if len(known) < len(a.Parts) {
				what = "部品の番号が違う"
			}
			doubts = append(doubts, doubt.Doubt{ID: fmt.Sprintf("grid-%d", k+1), What: what, Areas: []int{k + 1}})
			continue
		}
		var boxes []model.Box
		for _, part := range known {
			boxes = append(boxes, part.Box)
		}
		if boxed {
			boxes = append(boxes, box)
		}
		area := &Area{N: k + 1, Hint: Union(boxes), Kind: a.Kind, Label: a.Label, Omitted: a.Omit, Cut: cut}
		// "steps" or "mermaid" alone says the flow's wording and leaves the rest as it is
		if a.AsWord == kinds.Steps || a.AsWord == kinds.Mermaid {
			area.Form = a.AsWord
		} else {
			if area.Forms = kinds.PartsSaid(a.As); area.Forms == nil {
				area.Forms = kinds.PartsSaid(forms[area.Kind])
			}
			for _, part := range area.Forms {
				if part == kinds.Steps || part == kinds.Mermaid {
					area.Form = part
					break
				}
			}
		}
		p.areas, p.byN[area.N] = append(p.areas, area), area
		for at, part := range known {
			p.home[part.ID], p.rank[part.ID] = area.N, at
		}
	}
	return doubts
}

// answered changes the areas as the answers say. It returns the answers it used and where they send what the
// areas do not settle.
type answered struct {
	applied      map[string]bool
	paraTo       map[string]int
	looseTo      int
	looseOmitted bool
}

func (p *placing) answer(answers doubt.Answers) answered {
	out := answered{applied: map[string]bool{}, paraTo: map[string]int{}}
	for _, key := range answers.Keys {
		v, _ := answers.Get(key)
		words := strings.Split(key, "-")
		kind := words[0]
		var ns []int
		known := true
		for _, w := range words[1:] {
			if n, err := strconv.Atoi(w); err == nil && !strings.ContainsAny(w, "+-") {
				ns = append(ns, n)
				_, ok := p.byN[n]
				known = known && ok
			}
		}
		allowed := false
		choices, _ := kinds.Choices(kind)
		for _, c := range choices {
			allowed = allowed || c == v.Choice
		}
		if !allowed || !known || kind == "flow" { // an answer to a flow is used, or not, when the flow is read
			continue
		}
		into, inKey := p.byN[v.Area], len(ns) == 0
		for _, n := range ns {
			inKey = inKey || n == v.Area
		}
		switch {
		case v.Choice == kinds.Merge && len(ns) == 2:
			a, b := p.byN[ns[0]], p.byN[ns[1]]
			delete(p.byN, ns[1])
			a.Hint = Union([]model.Box{a.Hint, b.Hint})
			p.remove(b)
			after := 0
			for id, n := range p.home {
				if n == a.N {
					after = max(after, p.rank[id]+1)
				}
			}
			for id, n := range p.home {
				if n == b.N {
					p.home[id], p.rank[id] = a.N, p.rank[id]+after
				}
			}
		case v.Choice == kinds.Drop && len(ns) > 0:
			p.remove(p.byN[ns[0]])
			delete(p.byN, ns[0])
			for id, n := range p.home {
				if n == ns[0] {
					delete(p.home, id)
					delete(p.rank, id)
				}
			}
		case v.Choice == kinds.SetKind && v.Kind != "":
			p.byN[ns[0]].Kind = v.Kind
		case v.Choice == kinds.Omit && kind == "kind":
			p.byN[ns[0]].Omitted = true
		case v.Choice == kinds.Omit:
			out.looseOmitted = true
		case v.Choice == kinds.Into && into != nil && inKey:
			switch kind {
			case "overlap":
				p.prefer[name(ns)] = v.Area
			case "para":
				out.paraTo[name(ns)] = v.Area
			default:
				out.looseTo = v.Area
			}
		case v.Choice != kinds.Accept:
			continue
		}
		out.applied[key] = true
	}
	return out
}

func first(s string, n int) string { return pytext.First(s, n) }

// Put places a page's materials in the areas of its areas.json. lines is what the page's picture shows as text;
// forms says what the areas of a kind are written as. The placement is not done until Close is called on it.
func Put(page *model.Page, drawn []draw.TextLine, hint Hint, answers doubt.Answers, forms map[string][]string) *Placement {
	p := &placing{page: page, byN: map[int]*Area{}, home: map[string]int{}, rank: map[string]int{}, prefer: map[string]int{}}
	doubts := p.areasSaid(hint, forms)
	said := p.answer(answers)
	applied, refusals, writtenIn := said.applied, map[string]string{}, 0

	isPageNumber := func(b draw.TextLine) bool {
		c, text := centre(b.Box), pytext.Strip(b.Text)
		if text == strconv.Itoa(page.Number) && (c.Y < page.Height*0.1 || c.Y > page.Height*0.9) || text == "‹#›" {
			return true
		}
		for _, q := range page.PageNumberBoxes {
			if holds(q, c) {
				return true
			}
		}
		return false
	}
	onPage := func(b model.Box) bool { c := centre(b); return c.X <= page.Width && c.Y <= page.Height }
	var pageNumbers []model.Box
	var lines []line
	// a table is written from the file's rows: the drawn lines its cells account for are set aside
	cellText := make([]map[string]bool, len(page.Tables))
	for i, t := range page.Tables {
		cellText[i] = map[string]bool{}
		for _, r := range t.Rows {
			for _, c := range r {
				if s := pytext.Squash(c); s != "" {
					cellText[i][s] = true
				}
			}
		}
	}
	for at, b := range drawn {
		if isPageNumber(b) {
			pageNumbers = append(pageNumbers, b.Box)
			continue
		}
		if !onPage(b.Box) {
			continue
		}
		c, ofTable := centre(b.Box), false
		for i, t := range page.Tables {
			q := t.Box
			within := q.X-4 <= c.X && c.X <= q.X+q.W+4 && q.Y-4 <= c.Y && c.Y <= q.Y+q.H+4
			under := q.X-16 <= c.X && c.X <= q.X+q.W+16 && c.Y >= q.Y-16 // a drawn table may run longer than the file says
			if within || under && spelledBy(pytext.Squash(b.Text), cellText[i]) {
				ofTable = true
				break
			}
		}
		if !ofTable {
			lines = append(lines, line{at, b})
		}
	}

	matched, stray := matchParagraphs(page.Paragraphs, lines)
	var loose []*Item
	var looseParts []Loose
	var split grouped
	spelled := map[int]bool{}
	for _, m := range matched {
		para := page.Paragraphs[m.para]
		spelled[m.para] = true
		item := &Item{Kind: Paragraph, Box: m.lines[0].Box, Text: para.Text, Level: para.Level, Marker: m.marker, Drawn: true, Source: &Source{para.Owner, m.para}}
		var boxes []model.Box
		for _, b := range m.lines {
			boxes = append(boxes, b.Box)
		}
		if n, ok := p.home[para.Owner]; ok { // its part was named: no guessing by position
			item.Seq = &[2]int{p.rank[para.Owner], m.para}
			p.byN[n].Items, p.byN[n].Boxes = append(p.byN[n].Items, item), append(p.byN[n].Boxes, boxes...)
			continue
		}
		found := make([][]*Area, len(m.lines))
		count := map[int]int{}
		for i, b := range m.lines {
			if found[i] = p.where(centre(b.Box)); len(found[i]) > 0 {
				count[smallest(found[i]).N]++
			}
		}
		if len(count) == 0 {
			loose = append(loose, item)
			continue
		}
		var ns []int
		for n := range count {
			ns = append(ns, n)
		}
		sort.Ints(ns)
		most := ns[0]
		for _, n := range ns {
			if count[n] > count[most] {
				most = n
			}
		}
		if n, ok := said.paraTo[name(ns)]; ok {
			most = n
		} else if len(ns) > 1 { // a paragraph is not divided: it goes where most of its lines are
			split.add(ns, boxes...)
		}
		for i, f := range found {
			if _, ok := p.prefer[name(numbers(f))]; len(f) > 1 && !ok {
				p.both.add(numbers(f), m.lines[i].Box)
			}
		}
		p.byN[most].Items, p.byN[most].Boxes = append(p.byN[most].Items, item), append(p.byN[most].Boxes, boxes...)
	}
	// a paragraph the picture does not spell out is still written, from the file, where its frame is
	var undrawn []int
	saidTexts := map[string]bool{}
	for k, para := range page.Paragraphs {
		if s := pytext.Squash(para.Text); !spelled[k] && s != "" {
			undrawn, saidTexts[s] = append(undrawn, k), true
		}
	}
	// their drawn pieces are not written twice: a line by such a frame that is a piece of one of them, or several run together
	var kept []line
	for _, b := range stray {
		c, close := centre(b.Box), false
		for _, k := range undrawn {
			f := page.Paragraphs[k].Frame
			close = close || f.X-16 <= c.X && c.X <= f.X+f.W+16 && f.Y-16 <= c.Y && c.Y <= f.Y+f.H+16
		}
		piece, s := false, pytext.Squash(b.Text)
		for t := range saidTexts {
			piece = piece || strings.Contains(t, s)
		}
		if !(close && (piece || spelledBy(s, saidTexts))) {
			kept = append(kept, b)
		}
	}
	stray = kept
	for _, k := range undrawn {
		para := page.Paragraphs[k]
		item := &Item{Kind: Paragraph, Box: para.Frame, Text: para.Text, Level: para.Level, Source: &Source{para.Owner, k}}
		if n, ok := p.home[para.Owner]; ok {
			item.Seq = &[2]int{p.rank[para.Owner], k}
			p.byN[n].Items, p.byN[n].Boxes = append(p.byN[n].Items, item), append(p.byN[n].Boxes, para.Frame)
		} else if p.put(item, para.Frame) == nil {
			loose = append(loose, item)
		}
	}
	strayRows := rowsOf(stray)
	for _, r := range strayRows {
		item := &Item{Kind: Row, Box: r.box, Text: r.text, Drawn: true}
		if p.put(item, r.box) == nil {
			loose = append(loose, item)
		}
	}
	for _, t := range page.Tables {
		item := &Item{Kind: Table, Box: t.Box, Rows: t.Rows, Drawn: true}
		if n, ok := p.home[t.ID]; ok {
			item.Seq = &[2]int{p.rank[t.ID], 0}
			p.byN[n].Items, p.byN[n].Boxes = append(p.byN[n].Items, item), append(p.byN[n].Boxes, t.Box)
		} else if p.put(item, t.Box) == nil {
			loose = append(loose, item)
		}
	}
	seen := func(s *model.Shape) model.Box { // where it lies on the page: an area's box is what it covers
		if s.Turned != nil {
			return *s.Turned
		}
		return s.Box
	}
	for i := range page.Shapes {
		s := &page.Shapes[i]
		box := seen(s)
		if s.FrameOnly || box.W*box.H <= 0 || !onPage(box) {
			continue
		}
		var a *Area
		if n, ok := p.home[s.ID]; ok {
			a = p.byN[n]
			a.Boxes = append(a.Boxes, box)
		} else {
			a = p.put(nil, box)
		}
		if a == nil {
			looseParts = append(looseParts, Loose{Box: s.Box, Shape: s})
			continue
		}
		a.Members = append(a.Members, s)
		if s.Kind == model.KindPicture {
			a.Pictures++
		} else {
			a.Shapes++
		}
	}

	// A cut leaves out of the area's picture what lies in it: a group drawn as one, or a picture or shape on its own,
	// painted over where the file puts it, with room for its stroke. One that holds text, that text, a line or the
	// outline of a shape left in runs over, or that a line is tied to, stays and is asked about.
	tied := map[string]bool{}
	for _, ln := range page.Lines {
		for _, id := range ln.Connects {
			if id != "" {
				tied[id] = true
			}
		}
	}
	for _, a := range p.areas {
		if len(a.Cut) == 0 {
			continue
		}
		var order []string
		units := map[string][]*model.Shape{}
		for _, s := range a.Members {
			key := s.Group
			if key == "" {
				key = s.ID
			}
			if _, ok := units[key]; !ok {
				order = append(order, key)
			}
			units[key] = append(units[key], s)
		}
		var going [][]*model.Shape
		gone := map[*model.Shape]bool{}
		for _, key := range order {
			var boxes []model.Box
			for _, m := range units[key] {
				boxes = append(boxes, seen(m))
			}
			for _, c := range a.Cut {
				if holds(c, centre(Union(boxes))) {
					going = append(going, units[key])
					for _, m := range units[key] {
						gone[m] = true
					}
					break
				}
			}
		}
		var paths [][]model.Point
		for i := range page.Lines {
			ln := &page.Lines[i]
			if len(ln.Path) > 0 {
				paths = append(paths, ln.Path)
			} else {
				paths = append(paths, ln.Ends[:])
			}
		}
		for i := range page.Shapes {
			if s := &page.Shapes[i]; !gone[s] && !s.FrameOnly {
				b := seen(s)
				paths = append(paths, []model.Point{{X: b.X, Y: b.Y}, {X: b.X + b.W, Y: b.Y}, {X: b.X + b.W, Y: b.Y + b.H}, {X: b.X, Y: b.Y + b.H}, {X: b.X, Y: b.Y}})
			}
		}
		var stay []model.Box
		for _, u := range going {
			var boxes, bare []model.Box
			keep := false
			for _, m := range u {
				boxes, bare = append(boxes, pad(seen(m), blankPad)), append(bare, seen(m))
				keep = keep || m.Text != "" || tied[m.ID]
			}
			for _, b := range boxes {
				for _, t := range drawn {
					keep = keep || meet(b, t.Box)
				}
				for _, path := range paths {
					keep = keep || crosses(b, path)
				}
			}
			if keep {
				stay = append(stay, Union(bare))
			} else {
				a.Blanked = append(a.Blanked, boxes)
			}
		}
		if len(stay) > 0 {
			doubts = append(doubts, doubt.Doubt{ID: fmt.Sprintf("blank-%d", a.N), What: "除外の範囲にあるが、文字を持つか、文字や線にかかるので消さなかった絵がある", Areas: []int{a.N}, Boxes: stay})
		}
	}

	var across grouped
	for i := range page.Lines {
		ln := &page.Lines[i]
		var got []int
		for _, pt := range ln.Ends {
			if f := p.where(pt); len(f) > 0 {
				got = append(got, smallest(f).N)
			}
		}
		if len(got) == 0 {
			looseParts = append(looseParts, Loose{Box: ln.Box, Line: ln})
			continue
		}
		p.byN[got[0]].Links++
		if len(got) == 2 && got[0] != got[1] {
			across.add([]int{min(got[0], got[1]), max(got[0], got[1])}, ln.Box)
		}
	}

	if a := p.byN[said.looseTo]; a != nil {
		a.Items = append(a.Items, loose...)
		for _, it := range loose {
			a.Boxes = append(a.Boxes, it.Box)
		}
		for _, part := range looseParts {
			a.Boxes = append(a.Boxes, part.Box)
			switch {
			case part.Line != nil:
				a.Links++
			case part.Shape.Kind == model.KindPicture:
				a.Pictures++
			default:
				a.Shapes++
			}
		}
		loose, looseParts = nil, nil
	}

	for _, a := range p.areas {
		if len(a.Boxes) == 0 && a.Links == 0 {
			leftOut := false
			for _, b := range pageNumbers {
				for _, o := range p.where(centre(b)) {
					leftOut = leftOut || o == a
				}
			}
			for _, b := range page.Backdrop {
				leftOut = leftOut || meet(b, a.Hint)
			}
			if leftOut {
				a.LeftOut = true
			} else {
				doubts = append(doubts, doubt.Doubt{ID: fmt.Sprintf("empty-%d", a.N), What: "領域に何も入らない", Areas: []int{a.N}, Boxes: []model.Box{a.Hint}})
			}
			continue
		}
		box := a.Hint
		if len(a.Boxes) > 0 {
			box = Union(a.Boxes)
		}
		a.Box = &box
		a.Items = inOrder(a.Items)
		if a.Omitted {
			continue
		}
		shows := ""
		switch {
		case kinds.IsText(a.Kind) && (a.Links > 0 || a.Pictures > 0):
			shows = fmt.Sprintf("線が %d 本、画像が %d 枚あります", a.Links, a.Pictures)
		case a.Kind == kinds.Figure && a.Links == 0 && a.Shapes == 0 && a.Pictures == 0:
			shows = "線も図形も画像もありません"
		case a.Kind == kinds.Image && a.Pictures == 0:
			shows = "画像がありません"
		case a.Kind == kinds.Flow:
			asked, used, refused := p.readFlow(a, answers)
			for _, k := range used {
				applied[k] = true
			}
			for k, why := range refused {
				refusals[k] = why
			}
			doubts = append(doubts, asked...)
			if a.Flow == nil {
				shows = "図形に結ばれた線がありません"
			} else {
				writtenIn += a.Flow.NotInFile
			}
		}
		if shows != "" {
			doubts = append(doubts, doubt.Doubt{ID: fmt.Sprintf("kind-%d", a.N), What: "種類と中身が合わない", Areas: []int{a.N},
				More: pyjson.Object{{Key: "kind", Value: a.Kind}, {Key: "shows", Value: shows}}})
		}
	}
	if (len(loose) > 0 || len(looseParts) > 0) && !said.looseOmitted {
		var boxes []model.Box
		sample := []string{}
		for _, it := range loose {
			boxes = append(boxes, it.Box)
			if it.Kind != Table && len(sample) < 5 {
				sample = append(sample, it.Text)
			}
		}
		for _, part := range looseParts {
			boxes = append(boxes, part.Box)
		}
		doubts = append(doubts, doubt.Doubt{ID: "loose", What: "橙の枠のものは、緑の枠のどの領域にも入っていません。どうしますか", Boxes: boxes,
			More: pyjson.Object{{Key: "texts", Value: len(loose)}, {Key: "parts", Value: len(looseParts)}, {Key: "sample", Value: sample}}})
	}
	between := func(id, what string, g grouped, now bool) {
		for _, key := range g.keys {
			boxes := g.boxes[name(key)]
			more := pyjson.Object{{Key: "count", Value: len(boxes)}}
			if now {
				var found []*Area
				for _, n := range key {
					found = append(found, p.byN[n])
				}
				more = append(more, pyjson.Member{Key: "now", Value: smallest(found).N})
			}
			doubts = append(doubts, doubt.Doubt{ID: id + "-" + name(key), What: what, Areas: key, Boxes: boxes, More: more})
		}
	}
	between("overlap", "2 つの領域に重なる所に、ものがある", p.both, true)
	between("para", "1 つの段落が 2 つの領域に分かれている", split, false)
	between("across", "線が 2 つの領域をつないでいる", across, false)
	// in a figure the paragraph is shown by the picture either way; elsewhere its place and order rest on the frame alone
	var blind []*Item
	for _, a := range p.areas {
		if a.AsText() && !a.Omitted {
			for _, it := range a.Items {
				if !it.Drawn {
					blind = append(blind, it)
				}
			}
		}
	}
	for _, it := range loose {
		if !it.Drawn && !said.looseOmitted {
			blind = append(blind, it)
		}
	}
	if len(blind) > 0 {
		var boxes []model.Box
		sample := []string{}
		for i, it := range blind {
			boxes = append(boxes, it.Box)
			if i < 5 {
				sample = append(sample, first(it.Text, 30))
			}
		}
		doubts = append(doubts, doubt.Doubt{ID: "undrawn", What: "絵の行と合わなかった段落がある（ファイルの文字で、枠の位置に書いた）", Boxes: boxes,
			More: pyjson.Object{{Key: "count", Value: len(blind)}, {Key: "sample", Value: sample}}})
	}
	return &Placement{Areas: p.areas, Doubts: doubts, Loose: loose, LooseParts: looseParts, LooseOmitted: said.looseOmitted, Refusals: refusals,
		answers: answers, applied: applied, matched: len(matched), undrawn: len(undrawn), strays: len(strayRows), written: writtenIn}
}

// inOrder puts an area's items in the order they are written: named parts in the order the area names them, each in
// the file's own order; the rest by where it is drawn, paragraphs of one frame keeping the file's order among themselves.
func inOrder(items []*Item) []*Item {
	var named, rest []*Item
	for _, it := range items {
		if it.Seq != nil {
			named = append(named, it)
		} else {
			rest = append(rest, it)
		}
	}
	sort.SliceStable(named, func(i, j int) bool {
		a, b := named[i].Seq, named[j].Seq
		return a[0] < b[0] || a[0] == b[0] && a[1] < b[1]
	})
	rest = ReadingOrder(rest, func(it *Item) model.Box { return it.Box })
	at := map[string][]int{}
	for k, it := range rest {
		if it.Source != nil {
			at[it.Source.Owner] = append(at[it.Source.Owner], k)
		}
	}
	for _, places := range at {
		own := make([]*Item, len(places))
		for i, k := range places {
			own[i] = rest[k]
		}
		sort.SliceStable(own, func(i, j int) bool { return own[i].Source.At < own[j].Source.At })
		for i, k := range places {
			rest[k] = own[i]
		}
	}
	return append(named, rest...)
}

// Missing is text that should be in the written page and is not.
type Missing struct {
	Text string
	Box  model.Box
}

// Close ends the placement, given what the page written from it lacks: nothing the areas took in may be missing.
func (p *Placement) Close(gone []Missing) {
	if len(gone) > 0 {
		var boxes []model.Box
		sample := []string{}
		for i, g := range gone {
			boxes = append(boxes, g.Box)
			if i < 5 {
				sample = append(sample, first(g.Text, 30))
			}
		}
		p.Doubts = append(p.Doubts, doubt.Doubt{ID: "missing", What: "書いたはずの文字が、文書に見つからない", Boxes: boxes,
			More: pyjson.Object{{Key: "count", Value: len(gone)}, {Key: "sample", Value: sample}}})
	}
	settled := map[string]bool{}
	var open []doubt.Doubt
	for _, d := range p.Doubts {
		if p.answers.Accepted(d.ID) {
			p.Settled, settled[d.ID] = append(p.Settled, d.ID), true
		} else {
			open = append(open, d)
		}
	}
	p.Doubts = open
	var flows []string
	for k := range p.applied {
		if strings.HasPrefix(k, "flow-") && !settled[k] {
			flows = append(flows, k)
		}
	}
	sort.Strings(flows)
	for _, k := range flows {
		p.Settled, settled[k] = append(p.Settled, k), true
	}
	for _, k := range p.answers.Keys {
		if !p.applied[k] || p.answers.Accepted(k) && !settled[k] {
			p.AnswersNotApplied = append(p.AnswersNotApplied, k)
		}
	}
	paragraphs := func(items []*Item) (n int) {
		for _, it := range items {
			if it.Kind == Paragraph {
				n++
			}
		}
		return n
	}
	t := Tally{Paragraphs: p.matched + p.undrawn, NotFound: len(gone), NotMatched: p.undrawn, DrawnNotInFile: p.strays, WrittenByAnswers: p.written}
	for _, a := range p.Areas {
		switch n := paragraphs(a.Items); {
		case a.Omitted:
			t.Omitted += n
		case a.AsText():
			t.Written += n
		default:
			t.InFigures += n
		}
	}
	if n := paragraphs(p.Loose); p.LooseOmitted {
		t.Omitted += n
	} else {
		t.InNoArea = n
	}
	p.Text = t
	p.Loose = ReadingOrder(p.Loose, func(it *Item) model.Box { return it.Box })
}
