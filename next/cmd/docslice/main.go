// Command docslice turns an office file into Markdown and structure data for an agent. It reads the arguments,
// has a step do the work, and prints what the step returns.
package main

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/marromugi/docslice/internal/draw"
	"github.com/marromugi/docslice/internal/kinds"
	"github.com/marromugi/docslice/internal/pyjson"
	"github.com/marromugi/docslice/internal/steps"
	"github.com/marromugi/docslice/internal/work"
)

// command is a command's arguments: the names of the ones given by place, and the options it takes with a value.
type command struct {
	places  []string
	options []string
	maybe   int // how many of the last places may be left out
	run     func(a args) error
}

var commands = map[string]command{
	"pages":    {[]string{"file"}, nil, 0, pages},
	"grid":     {[]string{"file", "work"}, []string{"hidden", "pages", "cols"}, 0, grid},
	"document": {[]string{"file", "work"}, []string{"hidden"}, 0, document},
	"arrange":  {[]string{"what", "file", "work"}, nil, 0, arrange},
	"answer":   {[]string{"file", "work", "page", "doubt", "choice"}, []string{"from", "area", "kind"}, 3, answer},
	"rules":    {nil, nil, 0, rules},
	"doctor":   {nil, nil, 0, doctor},
	"build":    {[]string{"file", "work"}, append([]string{"hidden", "pages"}, kindNames()...), 0, build},
	"crop":     {[]string{"file", "work", "page", "what"}, []string{"cols"}, 0, crop},
	"look":     {[]string{"file", "page", "what"}, []string{"cols"}, 0, look},
	"find":     {[]string{"file", "page", "what"}, []string{"cols"}, 0, look},
}

// args is what a command line said: the command, and each argument by its name.
type args struct {
	command string
	said    map[string]string
}

// usage is a command line that cannot be read.
type usage struct{ why string }

func (u usage) Error() string { return u.why }

func (a args) number(name string, def int) (int, error) {
	v, ok := a.said[name]
	if !ok {
		return def, nil
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil {
		return 0, usage{fmt.Sprintf("argument %s: invalid int value: '%s'", name, v)}
	}
	return n, nil
}

func parse(argv []string) (args, error) {
	a := args{said: map[string]string{}}
	var cmd command
	places := 0
	option := func(name string, allowed []string) bool {
		for _, o := range allowed {
			if o == name {
				return true
			}
		}
		return false
	}
	for i := 0; i < len(argv); i++ {
		arg := argv[i]
		if strings.HasPrefix(arg, "--") && len(arg) > 2 {
			name, value, given := strings.Cut(arg[2:], "=")
			if !(name == "draw" && a.command == "") && !option(name, cmd.options) {
				return a, usage{"unrecognized arguments: " + arg}
			}
			if !given {
				if i++; i >= len(argv) {
					return a, usage{"argument --" + name + ": expected one argument"}
				}
				value = argv[i]
			}
			a.said[name] = value
			continue
		}
		if a.command == "" {
			var ok bool
			if cmd, ok = commands[arg]; !ok {
				return a, usage{"argument command: invalid choice: '" + arg + "'"}
			}
			a.command = arg
			continue
		}
		if places >= len(cmd.places) {
			return a, usage{"unrecognized arguments: " + arg}
		}
		a.said[cmd.places[places]] = arg
		places++
	}
	if a.command == "" {
		return a, usage{"the following arguments are required: command"}
	}
	if places < len(cmd.places)-cmd.maybe {
		return a, usage{"the following arguments are required: " + strings.Join(cmd.places[places:], ", ")}
	}
	if d, ok := a.said["draw"]; ok && !option(d, draw.Names) {
		return a, usage{"argument --draw: invalid choice: '" + d + "'"}
	}
	if h, ok := a.said["hidden"]; ok && h != work.HiddenInclude && h != work.HiddenSkip {
		return a, usage{"argument --hidden: invalid choice: '" + h + "'"}
	}
	return a, nil
}

func pages(a args) error {
	count, hidden, err := steps.Pages(a.said["file"])
	if err != nil {
		return err
	}
	fmt.Println(count)
	for _, h := range hidden {
		fmt.Printf("hidden p%d %s\n", h.Number, h.Name)
	}
	return nil
}

func grid(a args) error {
	cols, err := a.number("cols", 12)
	if err != nil {
		return err
	}
	ask := steps.GridAsk{File: a.said["file"], Work: work.Folder(a.said["work"]), Pages: a.said["pages"], Cols: cols, Hidden: a.said["hidden"], Draw: a.said["draw"]}
	return steps.Grid(ask, leftOut, func(p steps.GridPage) {
		switch {
		case p.ChartOnly:
			fmt.Printf("p%d a chart and nothing else\n", p.Number)
		case p.Sheet:
			hidden := ""
			if p.Hidden {
				hidden = "(hidden)"
			}
			fmt.Printf("p%d %s | %s %s\n", p.Number, strings.Join(p.Files, " "), p.Name, hidden)
		default:
			fmt.Printf("p%d %s\n", p.Number, strings.Join(p.Files, " "))
		}
	})
}

func kindNames() []string {
	names := make([]string, len(kinds.All))
	for i, k := range kinds.All {
		names[i] = k.Key
	}
	return names
}

// leftOut says which hidden sheets a command leaves out.
func leftOut(c steps.Chosen) {
	if len(c.LeftOut) > 0 {
		names := make([]string, len(c.LeftOut))
		for i, n := range c.LeftOut {
			names[i] = "p" + strconv.Itoa(n)
		}
		fmt.Println("hidden sheets left out:", strings.Join(names, " "))
	}
}

// orZero writes words joined by spaces, and 0 for none.
func orZero(words []string) string {
	if len(words) == 0 {
		return "0"
	}
	return strings.Join(words, " ")
}

func build(a args) error {
	ask := steps.BuildAsk{File: a.said["file"], Work: work.Folder(a.said["work"]), Pages: a.said["pages"], Hidden: a.said["hidden"], Draw: a.said["draw"]}
	for _, kind := range kindNames() {
		if words, ok := a.said[kind]; ok {
			ask.Forms = append(ask.Forms, work.Form{Kind: kind, Parts: []string{words}})
		}
	}
	return steps.Build(ask, leftOut, func(p steps.BuiltPage) {
		switch {
		case p.ChartOnly && p.ChartDrawn:
			fmt.Printf("p%d a chart and nothing else \n", p.Number)
		case p.ChartOnly:
			fmt.Printf("p%d a chart and nothing else (not drawn)\n", p.Number)
		case p.NoAreas:
			fmt.Printf("p%d no areas.json\n", p.Number)
		default:
			fmt.Printf("p%d areas %d doubts %s\n", p.Number, p.Report.Areas, orZero(p.Report.DoubtIDs()))
		}
	})
}

// said prints what joining the built pages made.
func said(d *steps.Document) {
	line := fmt.Sprintf("pages %d | not built %d", d.Pages, len(d.NotBuilt))
	if len(d.LeftOut) > 0 {
		line += fmt.Sprintf(" | hidden sheets left out %d", len(d.LeftOut))
	}
	line += fmt.Sprintf(" | doubts %d on %d pages", d.Doubts, d.DoubtPages)
	if d.Flows > 0 {
		line += fmt.Sprintf(" | flows %d -> flows.html", d.Flows)
	}
	if d.Areas {
		line += " | areas -> areas.html"
	}
	fmt.Println(line)
	counts := make([]string, len(d.Text))
	for i, c := range d.Text {
		counts[i] = strings.ReplaceAll(c.What, "_", " ") + " " + strconv.Itoa(c.N)
	}
	fmt.Println("text " + strings.Join(counts, " | "))
	for _, o := range d.Open { // for a person to open: the pages with something to answer or to look over
		fmt.Println("open", o.Name, o.URI)
	}
}

func document(a args) error {
	d, err := steps.MakeDocument(a.said["file"], work.Folder(a.said["work"]), a.said["hidden"])
	if err != nil {
		return err
	}
	said(d)
	return nil
}

func arrange(a args) error {
	folder := work.Folder(a.said["work"])
	switch a.said["what"] {
	case "list":
		l, err := steps.ListPieces(a.said["file"], folder)
		if err != nil {
			return err
		}
		fmt.Printf("pieces %d on %d pages -> %s\n", l.Pieces, l.Pages, l.Path)
	case "apply":
		r, err := steps.Arrange(a.said["file"], folder)
		if err != nil {
			return err
		}
		fmt.Printf("pieces %d | placed %d | omitted %d | not in the outline %d | headings added %d | headings from pieces %d | pieces changed %d | problems %d | moved %d\n",
			r.Pieces, r.Placed, len(r.Omitted), len(r.NotInTheOutline), r.HeadingsAdded, r.HeadingsFromPieces, len(r.PiecesChanged), len(r.Problems), r.Moved)
		for i, p := range r.Problems {
			if i < 20 {
				fmt.Println("  " + p)
			}
		}
	default:
		return usage{"argument what: invalid choice: '" + a.said["what"] + "' (choose from 'list', 'apply')"}
	}
	return nil
}

func numbers(ns []int) string {
	words := make([]string, len(ns))
	for i, n := range ns {
		words[i] = strconv.Itoa(n)
	}
	return strings.Join(words, ",")
}

func answer(a args) error {
	file, folder := a.said["file"], work.Folder(a.said["work"])
	from, many := a.said["from"]
	if !many || from == "" {
		if a.said["page"] == "" || a.said["doubt"] == "" || a.said["choice"] == "" {
			return steps.Refusal{Why: "answer needs PAGE DOUBT CHOICE, or --from FILE"}
		}
		page, err := a.number("page", 0)
		if err != nil {
			return err
		}
		area, err := a.number("area", 0)
		if err != nil {
			return err
		}
		done, err := steps.Answer(steps.AnswerAsk{File: file, Work: folder, Draw: a.said["draw"], Page: page, Doubt: a.said["doubt"], Choice: a.said["choice"], Area: area, Kind: a.said["kind"]})
		if err != nil {
			return err
		}
		fmt.Printf("p%d doubts %s | settled %s\n", done.Page, orZero(done.Doubts), orZero(done.Settled))
		return nil
	}
	data, err := steps.ReadReplies(from)
	if err != nil {
		return err
	}
	t, err := steps.TakeReplies(file, folder, a.said["draw"], data)
	if err != nil {
		return err
	}
	said(t.Document)
	fmt.Printf("answers %d | taken %d | written freely %d | on flows %d | on areas %d | left open %d | refused %d\n",
		t.Replies, t.Answers, len(t.Noted), len(t.OnFlows), len(t.OnAreas), t.LeftOpen, len(t.Refused))
	for _, line := range t.Refused {
		fmt.Println("  " + line)
	}
	if len(t.OnFlows) > 0 {
		fmt.Println("written under a flow, for the agent to check the flow against (kept in WORK/feedback.json; nothing was changed):")
		for _, f := range t.OnFlows {
			fmt.Printf("  p%d flow %d (%s, flow_%d.json): %s\n", f.Page, f.Area, f.Picture, f.Area, pyjson.Dump(f.Said))
		}
	}
	if len(t.OnAreas) > 0 {
		fmt.Println("drawn over the areas, for the agent to check the areas against (kept in WORK/area_feedback.json; nothing was changed):")
		for _, k := range t.OnAreas {
			line := fmt.Sprintf("  p%d (%s, areas built now in thin frames)", k.Page, k.Picture)
			if k.Ordered {
				line += ", to be read in the order of the boxes"
			}
			if k.Said != "" {
				line += ": " + pyjson.Dump(k.Said)
			}
			fmt.Println(line)
			for _, b := range k.Boxes {
				line := fmt.Sprintf("    %s %s %s", b.Letter, b.Kind, b.Range)
				if len(b.Parts) > 0 {
					line += " parts " + numbers(b.Parts)
				}
				if len(b.Over) > 0 {
					line += " over areas " + numbers(b.Over)
				} else {
					line += " over no area"
				}
				if b.As != "" {
					to, rng := "area "+strconv.Itoa(b.ToArea), "None"
					if b.ToBox != "" {
						to = "box " + b.ToBox
					}
					if b.ToRange != nil {
						rng = *b.ToRange
					}
					line += " " + b.As + " " + to + " " + rng
				}
				if b.Said != "" {
					line += ": " + pyjson.Dump(b.Said)
				}
				fmt.Println(line)
			}
		}
	}
	if len(t.Noted) > 0 {
		fmt.Println("written freely, for the agent to read and act on (each doubt stays open; rewrite areas.json or answer it):")
		for _, n := range t.Noted {
			fmt.Printf("  p%d %s (%s): %s\n", n.Page, n.Doubt, n.Picture, pyjson.Dump(n.Said))
		}
	}
	return nil
}

func rules(args) error {
	path, text, err := steps.Rules(".")
	if err != nil {
		return err
	}
	if path == "" {
		fmt.Println("no rules")
		return nil
	}
	fmt.Printf("rules %s\n%s\n", path, text)
	return nil
}

// missing is a command that said why itself and ends with 1.
type missing struct{}

func (missing) Error() string { return "" }

func doctor(args) error {
	h := steps.Doctor()
	lacking := false
	for _, p := range h.Programs {
		state, found := "ok     ", p.Found
		if found == "" {
			state, found, lacking = "missing", "not found ("+p.Want+")", true
		}
		fmt.Printf("%s  %s: %s  - for %s\n", state, p.Name, found, p.Use)
	}
	ready := map[bool]string{true: "ready", false: "not ready"}
	fmt.Println("slides (.pptx): " + ready[h.Slides])
	sheets := "sheets (.xlsx): " + ready[h.Sheets]
	if !h.Office {
		sheets += " (charts and EMF images are not drawn without soffice)"
	}
	fmt.Println(sheets)
	if lacking {
		return missing{}
	}
	return nil
}

func look(a args) error {
	cols, err := a.number("cols", 12)
	if err != nil {
		return err
	}
	page, err := a.number("page", 0)
	if err != nil {
		return err
	}
	text := ""
	if a.command == "find" {
		text, err = steps.Find(a.said["file"], page, a.said["what"], cols)
	} else {
		text, err = steps.Look(a.said["file"], page, a.said["what"], cols)
	}
	fmt.Print(text)
	return err
}

func crop(a args) error {
	cols, err := a.number("cols", 12)
	if err != nil {
		return err
	}
	page, err := a.number("page", 0)
	if err != nil {
		return err
	}
	path, err := steps.Crop(a.said["file"], work.Folder(a.said["work"]), page, a.said["what"], cols, a.said["draw"])
	if err != nil {
		return err
	}
	fmt.Println(path)
	return nil
}

func main() {
	a, err := parse(os.Args[1:])
	if err == nil && os.Getenv(imageSaid) != "" && a.command != "rules" { // set outside the container only: the image does not carry it
		os.Exit(inContainer(os.Args[1:], a))
	}
	if err == nil {
		err = commands[a.command].run(a)
	}
	var u usage
	switch {
	case err == nil:
	case errors.As(err, new(missing)):
		os.Exit(1)
	case errors.As(err, &u):
		fmt.Fprintln(os.Stderr, "docslice: error:", u.why)
		os.Exit(2)
	default:
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
