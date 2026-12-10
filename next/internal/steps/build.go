package steps

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/marromugi/docslice/internal/canvas"
	"github.com/marromugi/docslice/internal/doubt"
	"github.com/marromugi/docslice/internal/draw"
	"github.com/marromugi/docslice/internal/flow"
	"github.com/marromugi/docslice/internal/kinds"
	"github.com/marromugi/docslice/internal/marks"
	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/place"
	"github.com/marromugi/docslice/internal/pyjson"
	"github.com/marromugi/docslice/internal/pynum"
	"github.com/marromugi/docslice/internal/pytext"
	"github.com/marromugi/docslice/internal/read"
	"github.com/marromugi/docslice/internal/redraw"
	"github.com/marromugi/docslice/internal/sheetplace"
	"github.com/marromugi/docslice/internal/work"
	"github.com/marromugi/docslice/internal/write"
)

var (
	green  = canvas.Color{5, 150, 105}
	red    = canvas.Color{220, 38, 38}
	orange = canvas.Color{217, 119, 6}
	blue   = canvas.Color{37, 99, 235}
	white  = canvas.Color{255, 255, 255}
)

// area is what building a page reads of an area, the same for a slide's and a sheet's.
type area struct {
	n        int
	kind     string
	label    string
	box      *model.Box // what it covers; nil when nothing landed in it
	hint     model.Box  // where areas.json puts it
	pictured bool
	flow     *flow.Flow
	blanked  [][]model.Box // what is painted out of its picture: for each thing, the boxes of its parts
	leftOut  bool
	omitted  bool
	facts    pyjson.Object
}

// spot returns where the area is marked: what it covers, else where areas.json puts it.
func (a area) spot() model.Box {
	if a.box != nil {
		return *a.box
	}
	return a.hint
}

// placed is a page's placement, the same for a slide's and a sheet's.
type placed struct {
	areas             []area
	doubts            []doubt.Doubt
	markdown          string
	settled           []string
	answersNotApplied []string
	refusals          map[string]string
	text              pyjson.Object
	blocks            []block
}

// block is the Markdown of one piece of a page: an area under its number, a note, or what lies in no area.
type block struct{ key, markdown string }

func slidePlaced(p *place.Placement) placed {
	out := placed{doubts: p.Doubts, markdown: write.Markdown(p), settled: p.Settled, answersNotApplied: p.AnswersNotApplied, refusals: p.Refusals}
	for _, a := range p.Areas {
		out.areas = append(out.areas, area{n: a.N, kind: a.Kind, label: a.Label, box: a.Box, hint: a.Hint, pictured: a.Has(kinds.Picture), flow: a.Flow,
			blanked: a.Blanked, leftOut: a.LeftOut, omitted: a.Omitted,
			facts: pyjson.Object{{Key: "items", Value: len(a.Items)}, {Key: "shapes", Value: a.Shapes}, {Key: "pictures", Value: a.Pictures}, {Key: "links", Value: a.Links}}})
	}
	for _, b := range write.Blocks(p) {
		out.blocks = append(out.blocks, block{b.Key, b.Markdown})
	}
	t := p.Text
	out.text = pyjson.Object{{Key: "paragraphs", Value: t.Paragraphs}, {Key: "written", Value: t.Written}, {Key: "in_figures", Value: t.InFigures},
		{Key: "in_no_area", Value: t.InNoArea}, {Key: "omitted", Value: t.Omitted}, {Key: "not_found_in_the_document", Value: t.NotFound},
		{Key: "not_matched_to_the_picture", Value: t.NotMatched}, {Key: "drawn_lines_not_in_the_file", Value: t.DrawnNotInFile},
		{Key: "written_by_answers_not_in_the_file", Value: t.WrittenByAnswers}}
	return out
}

func sheetPlaced(p *sheetplace.Placement) placed {
	out := placed{doubts: p.Doubts, markdown: p.Markdown, settled: p.Settled, answersNotApplied: p.AnswersNotApplied, refusals: p.Refusals}
	for _, a := range p.Areas {
		box, f := a.Box, a.Facts()
		var as any
		if f.WrittenAs != "" {
			as = f.WrittenAs
		}
		out.areas = append(out.areas, area{n: a.N, kind: a.Kind, label: a.Label, box: &box, hint: box, pictured: a.Pictured, flow: a.Flow, omitted: a.Omitted,
			facts: pyjson.Object{{Key: "range", Value: f.Range}, {Key: "cells", Value: f.Cells}, {Key: "written_as", Value: as}, {Key: "ruled_cells", Value: f.RuledCells},
				{Key: "shapes", Value: f.Shapes}, {Key: "pictures", Value: f.Pictures}, {Key: "lines", Value: f.Lines}}})
	}
	for _, b := range p.Blocks {
		out.blocks = append(out.blocks, block{b.Key, b.Markdown})
	}
	t := p.Text
	out.text = pyjson.Object{{Key: "cells", Value: t.Cells}, {Key: "written", Value: t.Written}, {Key: "hidden_under_a_merged_cell", Value: t.HiddenUnderMerged},
		{Key: "in_no_area", Value: t.InNoArea}, {Key: "omitted", Value: t.Omitted}, {Key: "cells_not_found_in_the_document", Value: t.CellsNotFound},
		{Key: "shape_texts", Value: t.ShapeTexts}, {Key: "shape_texts_only_in_a_picture", Value: t.ShapeTextsOnlyInPicture},
		{Key: "shape_texts_not_found_in_the_document", Value: t.ShapeTextsNotFound}, {Key: "shapes_in_no_area", Value: t.ShapesInNoArea}}
	return out
}

// Report is what building a page made of it: what doubts.json keeps.
type Report struct {
	Areas             int
	Doubts            []doubt.Doubt
	Settled           []string
	AnswersNotApplied []string
	Refusals          map[string]string
}

// DoubtIDs returns the ids of the doubts left open.
func (r *Report) DoubtIDs() []string {
	ids := make([]string, len(r.Doubts))
	for i, d := range r.Doubts {
		ids[i] = d.ID
	}
	return ids
}

func formsOf(folder work.Folder) (map[string][]string, error) {
	said, err := folder.Forms()
	forms := map[string][]string{}
	for _, f := range said {
		forms[f.Kind] = f.Parts
	}
	return forms, err
}

// kindsNamed refuses an areas.json that names a kind there is not.
func kindsNamed(number int, hint []byte) error {
	var raw struct {
		Areas []struct {
			Kind any `json:"kind"`
		} `json:"areas"`
	}
	if err := json.Unmarshal(hint, &raw); err != nil {
		return fmt.Errorf("p%d %s: %w", number, work.AreasFile, err)
	}
	unknown := map[string]bool{}
	for _, a := range raw.Areas {
		name, isString := a.Kind.(string)
		known := false
		for _, k := range kinds.All {
			known = known || isString && k.Key == name
		}
		switch {
		case known:
		case isString:
			unknown[name] = true
		case a.Kind == nil:
			unknown["None"] = true
		default:
			unknown[fmt.Sprint(a.Kind)] = true
		}
	}
	if len(unknown) == 0 {
		return nil
	}
	names, all := make([]string, 0, len(unknown)), make([]string, len(kinds.All))
	for name := range unknown {
		names = append(names, name)
	}
	sort.Strings(names)
	for i, k := range kinds.All {
		all[i] = k.Key
	}
	return refuse("p%d %s: kind %s is not one of %s", number, work.AreasFile, strings.Join(names, " "), strings.Join(all, " "))
}

var madeByBuild = regexp.MustCompile(`^((area|doubt)_.*\.png|flow_[0-9]+\.(json|svg))$`)

// placePage places a page in the areas of its areas.json, with the answers kept for it. charts says how many of a
// sheet's charts its picture lacks.
func placePage(r read.Reader, d draw.Drawer, file string, number int, folder work.Folder, charts func() (int, error)) (*model.Page, placed, []work.Note, error) {
	out := folder.Page(number)
	page, err := r.Page(number)
	if err != nil {
		return nil, placed{}, nil, err
	}
	hint, err := os.ReadFile(filepath.Join(out, work.AreasFile))
	if err != nil {
		return nil, placed{}, nil, err
	}
	answers, notes, err := work.Saved(out)
	if err != nil {
		return nil, placed{}, nil, err
	}
	if err := kindsNamed(number, hint); err != nil {
		return nil, placed{}, nil, err
	}
	forms, err := formsOf(folder)
	if err != nil {
		return nil, placed{}, nil, err
	}
	if page.Cells != nil {
		var areas sheetplace.Hint
		if err := json.Unmarshal(hint, &areas); err != nil {
			return nil, placed{}, nil, err
		}
		undrawn, err := charts()
		if err != nil {
			return nil, placed{}, nil, err
		}
		return page, sheetPlaced(sheetplace.Place(page, areas, answers, undrawn, forms)), notes, nil
	}
	var areas place.Hint
	if err := json.Unmarshal(hint, &areas); err != nil {
		return nil, placed{}, nil, err
	}
	lines, err := d.TextLines(file, number)
	if err != nil {
		return nil, placed{}, nil, err
	}
	put := place.Put(page, lines, areas, answers, forms)
	put.Close(write.NotFound(put, write.Markdown(put)))
	return page, slidePlaced(put), notes, nil
}

// buildPage places a page in the areas of its areas.json and writes what the page's folder keeps of it: page.md,
// doubts.json, areas.png, a picture for each area shown as one and for each doubt, and for a flow what was read of
// it and the flow drawn again.
func buildPage(r read.Reader, d draw.Drawer, file string, number int, folder work.Folder) (*Report, error) {
	out := folder.Page(number)
	page, p, notes, err := placePage(r, d, file, number, folder, func() (int, error) { return d.Undrawn(file, number) })
	if err != nil {
		return nil, err
	}
	pic, err := d.Picture(file, number)
	if err != nil {
		return nil, err
	}
	old, err := os.ReadDir(out)
	if err != nil {
		return nil, err
	}
	for _, f := range old {
		if madeByBuild.MatchString(f.Name()) {
			if err := os.Remove(filepath.Join(out, f.Name())); err != nil {
				return nil, err
			}
		}
	}
	if err := os.WriteFile(filepath.Join(out, work.PageFile), []byte(p.markdown), 0o644); err != nil {
		return nil, err
	}
	for _, a := range p.areas {
		if err := areaFiles(r, pic, a, folder, out); err != nil {
			return nil, err
		}
	}
	for _, dd := range p.doubts {
		if c := doubtPicture(pic, page, p.areas, dd); c != nil {
			if err := c.Save(filepath.Join(out, "doubt_"+dd.ID+".png")); err != nil {
				return nil, err
			}
		}
	}
	doubtful := map[int]bool{}
	for _, dd := range p.doubts {
		for _, n := range dd.Areas {
			doubtful[n] = true
		}
	}
	c := pic.Copy()
	for _, a := range p.areas {
		if a.box != nil {
			marks.Area(c, a.box.Grow(3), a.n, a.kind, doubtful[a.n])
		}
	}
	if err := c.Save(filepath.Join(out, work.AreasPicture)); err != nil {
		return nil, err
	}
	if err := work.WriteJSON(filepath.Join(out, work.ReportFile), written(p, notes, pic)); err != nil {
		return nil, err
	}
	return &Report{Areas: len(p.areas), Doubts: p.doubts, Settled: p.settled, AnswersNotApplied: p.answersNotApplied, Refusals: p.refusals}, nil
}

// areaFiles writes an area's picture, when it is shown as one or is a flow, and a flow's structure, the image files
// its boxes carry and the flow drawn again.
func areaFiles(r read.Reader, pic *canvas.Canvas, a area, folder work.Folder, out string) error {
	if a.omitted || a.box == nil {
		return nil
	}
	if a.pictured || a.flow != nil {
		shown := pic
		if len(a.blanked) > 0 { // what areas.json leaves out, painted over where the file puts it, in what lies behind it
			shown = pic.Copy()
			for _, boxes := range a.blanked {
				behind := pic.Around(model.Union(boxes))
				for _, b := range boxes {
					shown.Fill(b, behind)
				}
			}
		}
		if err := shown.Crop(a.box.Grow(6)).Save(filepath.Join(out, fmt.Sprintf("area_%d.png", a.n))); err != nil {
			return err
		}
	}
	if a.flow == nil {
		return nil
	}
	kept := pyjson.Indent(a.flow.Structure, 1)
	if err := os.WriteFile(filepath.Join(out, fmt.Sprintf("flow_%d.json", a.n)), []byte(kept), 0o644); err != nil {
		return err
	}
	structure, err := redraw.Read([]byte(kept))
	if err != nil {
		return err
	}
	images := map[string][]byte{}
	for _, n := range structure.Nodes {
		for _, im := range n.DrawnWith.Images {
			if _, done := images[im.Name]; done {
				continue
			}
			data, ok, err := r.Image(im.Name)
			if err != nil {
				return err
			}
			if ok && len(data) > 0 {
				images[im.Name] = data
			}
		}
	}
	dir := filepath.Join(string(folder), "images") // the image files the boxes carry, for a look at what each symbol is
	for name, data := range images {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		if _, err := os.Stat(filepath.Join(dir, name)); errors.Is(err, os.ErrNotExist) {
			if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
				return err
			}
		}
	}
	// always: flows.html shows it, also when the page does not
	svg := redraw.SVG(structure, a.box.Grow(6), pytext.First(a.label, 60), images)
	return os.WriteFile(filepath.Join(out, fmt.Sprintf("flow_%d.svg", a.n)), []byte(svg), 0o644)
}

// doubtPicture draws where a doubt is: its areas framed, its boxes in orange, and for a question of a flow the
// numbers of its texts and the letters of its lines. nil when the doubt is nowhere.
func doubtPicture(pic *canvas.Canvas, page *model.Page, areas []area, dd doubt.Doubt) *canvas.Canvas {
	var involved []area
	boxes := append([]model.Box(nil), dd.Boxes...)
	for _, n := range dd.Areas {
		for _, a := range areas {
			if a.n == n {
				involved, boxes = append(involved, a), append(boxes, a.spot())
				break
			}
		}
	}
	if len(boxes) == 0 {
		return nil
	}
	var asked []flow.Mark
	if dd.Ask != nil {
		asked = dd.Ask.Marks
	}
	c, frame := pic.Copy(), red
	var view model.Box
	if dd.ID == "loose" {
		involved, frame, view = nil, green, model.Box{W: page.Width, H: page.Height}
		for _, a := range areas {
			if a.box != nil {
				involved = append(involved, a)
			}
		}
	} else {
		all := model.Union(boxes)
		wide, high := 700.0, 400.0
		if len(asked) > 0 {
			wide, high = 260, 170
		}
		px, py := max(30, (wide-all.W)/2), max(30, (high-all.H)/2) // a small spot is shown with what is around it
		view = model.Box{X: all.X - px, Y: all.Y - py, W: all.W + 2*px, H: all.H + 2*py}
	}
	for _, a := range involved {
		at := a.spot()
		c.Frame(at.Grow(3), frame, 4, a.box == nil)
		c.Text(at.X+3, at.Y+3, fmt.Sprint(a.n), frame, 2, &white)
	}
	if !strings.HasPrefix(dd.ID, "empty") && len(asked) == 0 {
		for _, b := range dd.Boxes {
			c.Frame(b.Grow(3), orange, 3, false)
		}
	}
	for _, m := range asked { // what the question's options call each text (a number) and line (a letter)
		if m.Box != nil { // a text: its frame, with the number at the frame's left
			c.Frame(*m.Box, red, 1, false)
			c.Text(m.Box.X-11, m.Box.Y+1, m.Name, red, 1.5, &white)
		} else { // a line: the letter on it
			c.Text(m.Point.X-5, m.Point.Y-6, m.Name, blue, 1.5, &white)
		}
	}
	return c.Crop(view)
}

func round1(v float64) float64 { return pynum.Round(v, 1) }

// written is a page's report as doubts.json keeps it.
func written(p placed, notes []work.Note, pic *canvas.Canvas) pyjson.Object {
	doubts, areas := []any{}, []any{}
	for _, dd := range p.doubts {
		ns := dd.Areas
		if ns == nil {
			ns = []int{}
		}
		one := pyjson.Object{{Key: "id", Value: dd.ID}, {Key: "what", Value: dd.What}, {Key: "areas", Value: ns}}
		if q := dd.Ask; q != nil {
			options := []any{}
			for _, o := range q.Options {
				options = append(options, pyjson.Object{{Key: "says", Value: o.Says}, {Key: "value", Value: o.Value}})
			}
			texts, lines := q.Texts, q.Lines
			if texts == nil {
				texts = pyjson.Object{}
			}
			if lines == nil {
				lines = pyjson.Object{}
			}
			one = append(one, pyjson.Member{Key: "within", Value: dd.Within}, pyjson.Member{Key: "texts", Value: texts}, pyjson.Member{Key: "lines", Value: lines},
				pyjson.Member{Key: "options", Value: options}, pyjson.Member{Key: "write", Value: q.Write})
		}
		one = append(one, dd.More...)
		one = append(one, pyjson.Member{Key: "choices", Value: dd.Choices()}, pyjson.Member{Key: "picture", Value: "doubt_" + dd.ID + ".png"})
		for _, n := range notes {
			if n.Doubt == dd.ID {
				one = one.Set("note", n.Said)
			}
		}
		doubts = append(doubts, one)
	}
	for _, a := range p.areas {
		var box any
		if a.box != nil {
			box = []any{round1(a.box.X), round1(a.box.Y), round1(a.box.W), round1(a.box.H)}
		}
		areas = append(areas, pyjson.Object{{Key: "n", Value: a.n}, {Key: "kind", Value: a.kind}, {Key: "label", Value: a.label}, {Key: "box", Value: box},
			{Key: "left_out", Value: a.leftOut}, {Key: "omitted", Value: a.omitted}, {Key: "facts", Value: a.facts}})
	}
	refusals := pyjson.Object{}
	why := make([]string, 0, len(p.refusals))
	for k := range p.refusals {
		why = append(why, k)
	}
	sort.Strings(why)
	for _, k := range why {
		refusals = append(refusals, pyjson.Member{Key: k, Value: p.refusals[k]})
	}
	list := func(s []string) []string {
		if s == nil {
			return []string{}
		}
		return s
	}
	w, h := pic.Size()
	return pyjson.Object{{Key: "text", Value: p.text}, {Key: "settled", Value: list(p.settled)}, {Key: "answers_not_applied", Value: list(p.answersNotApplied)},
		{Key: "refusals", Value: refusals}, {Key: "doubts", Value: doubts}, {Key: "areas", Value: areas},
		{Key: "size", Value: []any{round1(w), round1(h)}}} // areas.png in page units
}

// BuildAsk is what build is asked for.
type BuildAsk struct {
	File   string
	Work   work.Folder
	Pages  string // "3,5-8"; "" for every page
	Hidden string // work.HiddenInclude, work.HiddenSkip, or "" for what was last said
	Draw   string
	Forms  []work.Form // what was said of a kind's areas now, as words joined by commas in Parts[0]; no word clears the kind
}

// BuiltPage is what build made of one page.
type BuiltPage struct {
	Number     int
	ChartOnly  bool // a sheet that is a chart and nothing else
	ChartDrawn bool
	NoAreas    bool // no areas.json: nothing was built
	Report     *Report
}

// sayForms keeps what was said of the kinds' areas with what was said before.
func sayForms(folder work.Folder, said []work.Form) error {
	if len(said) == 0 {
		return nil
	}
	forms, err := folder.Forms()
	if err != nil {
		return err
	}
	for _, s := range said {
		words := s.Parts[0]
		parts := strings.Split(words, ",")
		if words != "" && strings.Join(kinds.PartsSaid(parts), ",") != words {
			return refuse("--%s %s: the parts are %s, joined by commas", s.Kind, words, strings.Join(kinds.Parts, " "))
		}
		at := -1
		for i, f := range forms {
			if f.Kind == s.Kind {
				at = i
			}
		}
		switch {
		case words == "" && at >= 0:
			forms = append(forms[:at], forms[at+1:]...)
		case words == "":
		case at >= 0:
			forms[at].Parts = parts
		default:
			forms = append(forms, work.Form{Kind: s.Kind, Parts: parts})
		}
	}
	return folder.SayForms(forms)
}

// Build builds each page asked for that has an areas.json. chosen is told the pages before the first is built, and
// made each page as it is done.
func Build(ask BuildAsk, chosen func(Chosen), made func(BuiltPage)) error {
	if ask.Hidden != "" {
		if err := ask.Work.SayHidden(ask.Hidden); err != nil {
			return err
		}
	}
	r, err := read.Open(ask.File)
	if err != nil {
		return err
	}
	defer r.Close()
	d, err := draw.New(ask.Draw, ask.File)
	if err != nil {
		return err
	}
	if err := sayForms(ask.Work, ask.Forms); err != nil {
		return err
	}
	pages, err := choose(r, ask.Work, ask.Pages)
	if err != nil {
		return err
	}
	chosen(pages)
	for _, n := range pages.Pages {
		out := ask.Work.Page(n)
		page, err := r.Page(n)
		if err != nil {
			return err
		}
		one := BuiltPage{Number: n}
		switch _, noAreas := os.Stat(filepath.Join(out, work.AreasFile)); {
		case page.Cells == nil && isWorkbook(ask.File):
			one.ChartOnly = true
			if one.ChartDrawn, err = chartPage(d, ask.File, n, out); err != nil {
				return err
			}
		case noAreas != nil:
			one.NoAreas = true
		default:
			if one.Report, err = buildPage(r, d, ask.File, n, ask.Work); err != nil {
				return err
			}
		}
		made(one)
	}
	return nil
}

// chartPage writes the folder of a sheet that is a chart and nothing else, and says whether the chart was drawn.
func chartPage(d draw.Drawer, file string, number int, out string) (bool, error) {
	if err := os.MkdirAll(out, 0o755); err != nil {
		return false, err
	}
	found, err := d.ChartPicture(file, number)
	if err != nil {
		return false, err
	}
	text, doubts := "（グラフだけのシート。絵にできなかった）\n", []any{pyjson.Object{{Key: "id", Value: "charts"}, {Key: "what", Value: "グラフを絵にできなかった"},
		{Key: "areas", Value: []any{}}, {Key: "choices", Value: []any{kinds.Accept}}}}
	if found != "" {
		data, err := os.ReadFile(found)
		if err != nil {
			return false, err
		}
		if err := os.WriteFile(filepath.Join(out, "chart.png"), data, 0o644); err != nil {
			return false, err
		}
		text, doubts = "![グラフ](chart.png)\n", []any{}
	}
	if err := os.WriteFile(filepath.Join(out, work.PageFile), []byte(text), 0o644); err != nil {
		return false, err
	}
	return found != "", work.WriteJSON(filepath.Join(out, work.ReportFile), pyjson.Object{{Key: "doubts", Value: doubts}})
}
