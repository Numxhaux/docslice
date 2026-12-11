package steps

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/marromugi/docslice/internal/doubt"
	"github.com/marromugi/docslice/internal/draw"
	"github.com/marromugi/docslice/internal/kinds"
	"github.com/marromugi/docslice/internal/pyjson"
	"github.com/marromugi/docslice/internal/pytext"
	"github.com/marromugi/docslice/internal/read"
	"github.com/marromugi/docslice/internal/work"
)

// AnswerAsk is one answer to one doubt of a page.
type AnswerAsk struct {
	File   string
	Work   work.Folder
	Draw   string
	Page   int
	Doubt  string
	Choice string // a choice the doubt takes, the number of one of its options, or an answer written like the options
	Area   int    // for "into"; 0 when none is said
	Kind   string // for "kind"
}

// Answered is a page after an answer: the doubts left open, and the ones settled.
type Answered struct {
	Page    int
	Doubts  []string
	Settled []string
}

// openDoubts returns the doubts a page's doubts.json leaves open, in its order.
func openDoubts(out string) ([]pyjson.Object, error) {
	path := filepath.Join(out, work.ReportFile)
	if !exists(path) {
		return nil, notFound(path)
	}
	rep, err := report(out)
	if err != nil {
		return nil, err
	}
	var open []pyjson.Object
	for _, v := range rep.List("doubts") {
		if dd, ok := v.(pyjson.Object); ok {
			open = append(open, dd)
		}
	}
	return open, nil
}

// wholeNumber reads a number written in digits, full-width ones too.
func wholeNumber(s string) (int, bool) {
	s = pytext.NFKC(s)
	if s == "" || strings.Trim(s, "0123456789") != "" {
		return 0, false
	}
	n, err := strconv.Atoi(s)
	return n, err == nil
}

func isKind(kind string) bool {
	for _, k := range kinds.All {
		if k.Key == kind {
			return true
		}
	}
	return false
}

// Answer settles one doubt of a page and builds the page again. An answer that does not fit the doubt is refused and
// not kept. Answering a doubt that was answered before takes that answer back first.
func Answer(ask AnswerAsk) (*Answered, error) {
	out := ask.Work.Page(ask.Page)
	r, err := read.Open(ask.File)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	d, err := draw.New(ask.Draw, ask.File)
	if err != nil {
		return nil, err
	}
	again := func() (*Report, error) { return buildPage(r, d, ask.File, ask.Page, ask.Work) }
	open, err := openDoubts(out)
	if err != nil {
		return nil, err
	}
	answers, notes, err := work.Saved(out)
	if err != nil {
		return nil, err
	}
	find := func() pyjson.Object {
		for _, dd := range open {
			if dd.Text("id") == ask.Doubt {
				return dd
			}
		}
		return nil
	}
	if _, answered := answers.Get(ask.Doubt); find() == nil && answered { // answered before: take that answer back, then answer anew
		answers.Remove(ask.Doubt)
		if err := work.Save(out, answers, notes); err != nil {
			return nil, err
		}
		if _, err := again(); err != nil {
			return nil, err
		}
		if open, err = openDoubts(out); err != nil {
			return nil, err
		}
	}
	dd := find()
	if dd == nil {
		ids := make([]string, len(open))
		for i, o := range open {
			ids[i] = o.Text("id")
		}
		return nil, refuse("p%d has no open doubt %s; open: %s", ask.Page, pytext.Repr(ask.Doubt), orNone(ids))
	}
	kind, _, _ := strings.Cut(ask.Doubt, "-")
	allowed, _ := kinds.Choices(kind)
	takes := func(choice string) bool { return among(allowed, choice) }
	options, said := dd.List("options"), pytext.Strip(ask.Choice)
	v := doubt.Answer{Choice: said, Area: ask.Area, Kind: ask.Kind}
	if n, isNumber := wholeNumber(said); isNumber && len(options) > 0 { // one of the options the doubt lists
		if n < 1 || n > len(options) {
			return nil, refuse("%s lists options 1 to %d", ask.Doubt, len(options))
		}
		v.Choice = kinds.Accept
		if n != 1 {
			o, _ := options[n-1].(pyjson.Object)
			v.Choice, v.Value = kinds.Set, o.Text("value")
		}
	} else if strings.Contains(said, "=") && len(options) > 0 && takes(kinds.Set) { // written out, in the way the options are written
		v.Choice, v.Value = kinds.Set, said
	} else if slot, to, written := strings.Cut(said, "="); written { // written out: into=3, kind=図
		slot, to = pytext.Strip(slot), pytext.Strip(to)
		if n, isNumber := wholeNumber(to); isNumber && (slot == kinds.Into || slot == "area" || slot == "領域") {
			v.Choice, v.Area = kinds.Into, n
		} else if slot == kinds.SetKind || slot == "種類" {
			v.Choice, v.Kind = kinds.SetKind, to
		}
	}
	fits := takes(v.Choice) && (v.Choice != kinds.Set || v.Value != "") && (v.Choice != kinds.Into || v.Area != 0) && (v.Choice != kinds.SetKind || isKind(v.Kind))
	if !fits {
		var may []string
		for _, c := range allowed {
			if c != kinds.Set {
				may = append(may, c)
			}
		}
		if len(options) > 0 {
			may = append(may, "the number of an option", "an answer written like the options")
		}
		it := "no answer; rewrite areas.json"
		if len(may) > 0 {
			it = strings.Join(may, ", ")
		}
		return nil, refuse("p%d %s: %s is not an answer it takes. It takes: %s", ask.Page, ask.Doubt, pytext.Repr(said), it)
	}
	answers.Add(ask.Doubt, v)
	if err := work.Save(out, answers, notes); err != nil {
		return nil, err
	}
	rep, err := again()
	if err != nil {
		return nil, err
	}
	if among(rep.AnswersNotApplied, ask.Doubt) {
		answers.Remove(ask.Doubt) // an answer that does not fit is not kept
		if err := work.Save(out, answers, notes); err != nil {
			return nil, err
		}
		if _, err := again(); err != nil {
			return nil, err
		}
		why, said := rep.Refusals[ask.Doubt]
		if !said {
			why = "is the area one of the doubt's areas?"
		}
		return nil, refuse("%s: the answer did not fit (%s)", ask.Doubt, why)
	}
	for i, n := range notes {
		if n.Doubt == ask.Doubt { // what was written beside the doubt is settled with it
			notes = append(notes[:i:i], notes[i+1:]...)
			if err := work.Save(out, answers, notes); err != nil {
				return nil, err
			}
			if rep, err = again(); err != nil {
				return nil, err
			}
			break
		}
	}
	return &Answered{Page: ask.Page, Doubts: rep.DoubtIDs(), Settled: rep.Settled}, nil
}

func orNone(words []string) string {
	if len(words) == 0 {
		return "none"
	}
	return strings.Join(words, ", ")
}

// Noted is what a person wrote freely beside a doubt. It is not read as an answer: the doubt stays open until the
// agent acts on it.
type Noted struct {
	Page    int
	Doubt   string
	Picture string
	Said    string
}

func keepSaid(file string, folder work.Folder, drawer string, page int, id, said string) (*Noted, error) {
	out := folder.Page(page)
	open, err := openDoubts(out)
	if err != nil {
		return nil, err
	}
	ids, there := make([]string, len(open)), false
	for i, dd := range open {
		ids[i] = dd.Text("id")
		there = there || ids[i] == id
	}
	if !there {
		sort.Strings(ids)
		return nil, refuse("p%d has no open doubt %s; open: %s", page, pytext.Repr(id), orNone(ids))
	}
	answers, notes, err := work.Saved(out)
	if err != nil {
		return nil, err
	}
	at := -1
	for i, n := range notes {
		if n.Doubt == id {
			at = i
		}
	}
	if at < 0 {
		notes = append(notes, work.Note{Doubt: id, Said: said})
	} else {
		notes[at].Said = said
	}
	if err := work.Save(out, answers, notes); err != nil {
		return nil, err
	}
	r, err := read.Open(file)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	d, err := draw.New(drawer, file)
	if err != nil {
		return nil, err
	}
	if _, err := buildPage(r, d, file, page, folder); err != nil {
		return nil, err
	}
	return &Noted{page, id, filepath.Join(out, "doubt_"+id+".png"), said}, nil
}

// OnFlow is what a person wrote under a flow. It changes nothing by itself: the agent checks the flow against it.
type OnFlow struct {
	Page, Area int
	Said       string
	Picture    string
}

func keepOnFlow(folder work.Folder, page, area int, said string) (*OnFlow, error) {
	out := folder.Page(page)
	if !exists(filepath.Join(out, fmt.Sprintf("flow_%d.json", area))) {
		return nil, refuse("p%d has no flow in area %d", page, area)
	}
	if said == "" {
		return nil, refuse("nothing was written")
	}
	path := filepath.Join(string(folder), "feedback.json")
	kept, err := keptWithout(path, func(k pyjson.Object) bool {
		p, _ := k.Int("page")
		f, _ := k.Int("flow")
		return p == page && f == area
	})
	if err != nil {
		return nil, err
	}
	kept = append(kept, pyjson.Object{{Key: "page", Value: page}, {Key: "flow", Value: area}, {Key: "said", Value: said}, {Key: "picture", Value: fmt.Sprintf("p%d/area_%d.png", page, area)},
		{Key: "read", Value: fmt.Sprintf("p%d/flow_%d.json", page, area)}, {Key: "drawn", Value: fmt.Sprintf("p%d/flow_%d.svg", page, area)}})
	sort.SliceStable(kept, func(i, j int) bool {
		a, b := kept[i].(pyjson.Object), kept[j].(pyjson.Object)
		ap, _ := a.Int("page")
		bp, _ := b.Int("page")
		af, _ := a.Int("flow")
		bf, _ := b.Int("flow")
		return ap < bp || ap == bp && af < bf
	})
	return &OnFlow{page, area, said, filepath.Join(out, fmt.Sprintf("area_%d.png", area))}, work.WriteJSON(path, kept)
}

// Taken is what taking a file of replies made.
type Taken struct {
	Document *Document
	Replies  int
	Answers  int      // answers taken
	LeftOpen int      // replies that leave their doubt open
	Refused  []string // the replies that were refused, each with why
	Noted    []Noted
	OnFlows  []OnFlow
	OnAreas  []Drawn
}

// whole reads a reply's member as a whole number, written as a number or in digits.
func whole(r pyjson.Object, key string) (int, error) {
	switch v := r.Lookup(key).(type) {
	case int:
		return v, nil
	case float64:
		return int(v), nil
	case string:
		if n, err := strconv.Atoi(pytext.Strip(v)); err == nil {
			return n, nil
		}
	}
	if _, has := r.Get(key); !has {
		return 0, refuse("%s", pytext.Repr(key))
	}
	return 0, refuse("%s is not a number", shownValue(r.Lookup(key)))
}

func textOf(r pyjson.Object, key string) string {
	if _, has := r.Get(key); !has {
		return ""
	}
	return pytext.Strip(shown(r.Lookup(key)))
}

// TakeReplies takes every reply of a list: an answer to a doubt, what a person wrote freely beside one, what a
// person wrote under a flow, and what a person drew over a page's areas. Then it joins the pages again.
func TakeReplies(file string, folder work.Folder, drawer string, data []byte) (*Taken, error) {
	parsed, err := pyjson.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("the replies are not JSON: %w", err)
	}
	replies, _ := parsed.([]any)
	out := &Taken{Replies: len(replies)}
	for _, v := range replies {
		r, _ := v.(pyjson.Object)
		at := "p" + shownOr(r, "page")
		refused := func(what string, err error) { out.Refused = append(out.Refused, at+what+": "+err.Error()) }
		page, errPage := whole(r, "page")
		if boxes, drawn := r.Get("boxes"); drawn { // what a person drew over a page in areas.html
			if errPage != nil {
				refused(" boxes", errPage)
				continue
			}
			list, _ := boxes.([]any)
			one, err := keepBoxes(file, folder, drawer, page, list, textOf(r, "said"), truthyValue(r.Lookup("ordered")))
			if err != nil {
				refused(" boxes", err)
				continue
			}
			out.OnAreas = append(out.OnAreas, *one)
			continue
		}
		if _, onFlow := r.Get("flow"); onFlow { // what a person wrote under a flow in flows.html
			what := " flow " + shownOr(r, "flow")
			area, errArea := whole(r, "flow")
			if errPage != nil || errArea != nil {
				return nil, fmt.Errorf("a reply on a flow needs its page and flow as numbers")
			}
			one, err := keepOnFlow(folder, page, area, textOf(r, "said"))
			if err != nil {
				refused(what, err)
				continue
			}
			out.OnFlows = append(out.OnFlows, *one)
			continue
		}
		id := " " + shownOr(r, "id")
		if errPage != nil {
			return nil, fmt.Errorf("a reply needs its page as a number")
		}
		if said := textOf(r, "said"); said != "" {
			one, err := keepSaid(file, folder, drawer, page, r.Text("id"), said)
			if err != nil {
				refused(id, err)
				continue
			}
			out.Noted = append(out.Noted, *one)
			continue
		}
		said := textOf(r, "answer")
		if said == "" || said == "?" || said == "？" { // left open by whoever answered
			out.LeftOpen++
			continue
		}
		area, _ := r.Int("area")
		if _, err := Answer(AnswerAsk{File: file, Work: folder, Draw: drawer, Page: page, Doubt: r.Text("id"), Choice: said, Area: area, Kind: r.Text("kind")}); err != nil {
			if _, isRefusal := err.(Refusal); !isRefusal {
				return nil, err
			}
			refused(id, err)
			continue
		}
		out.Answers++
	}
	out.Document, err = MakeDocument(file, folder, "")
	return out, err
}

func shownOr(r pyjson.Object, key string) string { return shown(r.Lookup(key)) }

func truthyValue(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case int:
		return x != 0
	case float64:
		return x != 0
	case string:
		return x != ""
	case []any:
		return len(x) > 0
	case pyjson.Object:
		return len(x) > 0
	}
	return true
}

// ReadReplies reads the replies a file holds; "-" is standard input.
func ReadReplies(path string) ([]byte, error) {
	if path == "-" {
		return io.ReadAll(os.Stdin)
	}
	return os.ReadFile(path)
}
