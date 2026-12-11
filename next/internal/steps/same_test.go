package steps

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/marromugi/docslice/internal/draw"
	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/pyjson"
	"github.com/marromugi/docslice/internal/read"
	"github.com/marromugi/docslice/internal/work"
)

// The cases are made by make_testdata.py on the python branch, which runs the first implementation over the same files and work folders.

func load(t *testing.T, name string, v any) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		t.Fatal(err)
	}
}

func testFile(t *testing.T, name string) string {
	t.Helper()
	path, err := filepath.Abs(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return path
}

var (
	old   = time.Unix(1_700_000_000, 0)
	newer = time.Unix(1_700_000_100, 0)
)

// lay writes a work folder's files, the ones named newer after the rest.
func lay(t *testing.T, files map[string]string, later []string) string {
	t.Helper()
	dir := t.TempDir()
	for rel, text := range files {
		path := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		at := old
		for _, n := range later {
			if n == rel {
				at = newer
			}
		}
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// plain writes the work folder as WORK, as the cases do.
func plain(s, dir string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, fileURI(dir), "WORKURI"), dir, "WORK")
}

// sameFiles compares the files a command wrote with the first implementation's; a file it did not write is not there.
func sameFiles(t *testing.T, what, dir string, want map[string]string, names []string) {
	t.Helper()
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(dir, name))
		w, there := want[name]
		switch {
		case err != nil && there:
			t.Errorf("%s: %s was not written", what, name)
		case err == nil && !there:
			t.Errorf("%s: %s was written, and the first implementation writes none", what, name)
		case err == nil && plain(string(data), dir) != w:
			g, wl := strings.Split(plain(string(data), dir), "\n"), strings.Split(w, "\n")
			for k := 0; k < len(g) && k < len(wl); k++ {
				if g[k] != wl[k] {
					t.Errorf("%s: %s line %d:\n  %s\nwant\n  %s", what, name, k+1, g[k], wl[k])
					break
				}
			}
			if len(g) != len(wl) {
				t.Errorf("%s: %s has %d lines, want %d", what, name, len(g), len(wl))
			}
		}
	}
}

// needDrawer skips a test when the drawer a file is drawn by cannot be made here; nothing is drawn.
func needDrawer(t *testing.T, file string) {
	t.Helper()
	if _, err := draw.New("", file); err != nil {
		t.Skip(err)
	}
}

func TestFileURIIsPathlibs(t *testing.T) {
	var cases []struct{ Path, URI string }
	load(t, "uri.json", &cases)
	for _, c := range cases {
		if got := fileURI(c.Path); got != c.URI {
			t.Errorf("fileURI(%q) = %q, want %q", c.Path, got, c.URI)
		}
	}
}

func TestSpotIsTheFirstImplementations(t *testing.T) {
	data, err := os.ReadFile("testdata/spot.json")
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := pyjson.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range parsed.([]any) {
		c := v.(pyjson.Object)
		got, want := spot(c.List("box"), c.List("size")), c.List("spot")
		if (got == nil) != (want == nil) {
			t.Errorf("spot(%v, %v) = %v, want %v", c.Lookup("box"), c.Lookup("size"), got, want)
			continue
		}
		for i := range want {
			if got[i] != want[i].(float64) {
				t.Errorf("spot(%v, %v) = %v, want %v", c.Lookup("box"), c.Lookup("size"), *got, want)
				break
			}
		}
	}
}

func TestInFolder(t *testing.T) {
	for in, want := range map[string]string{
		"![a](area_2.png) ![b](chart.png) ![c](flow_3.svg)": "![a](p4/area_2.png) ![b](p4/chart.png) ![c](p4/flow_3.svg)",
		"![x](area_x.png) ![o](other.png) [l](area_2.png)":  "![x](area_x.png) ![o](other.png) [l](area_2.png)",
		"![](area_12.png)![図 [1]](area_1.png)":              "![](p4/area_12.png)![図 [1]](area_1.png)",
		"![a](flow_1.json) ![a](area_1.pngx)":               "![a](flow_1.json) ![a](area_1.pngx)",
	} {
		if got := inFolder(in, 4); got != want {
			t.Errorf("inFolder(%q) = %q, want %q", in, got, want)
		}
	}
}

func pageOf(t *testing.T, file string, n int) *model.Page {
	t.Helper()
	r, err := read.Open(testFile(t, file))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	p, err := r.Page(n)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func builtAreas(raw []struct {
	N   int
	Box *[4]float64
}) []builtArea {
	var out []builtArea
	for _, a := range raw {
		one := builtArea{n: a.N}
		if a.Box != nil {
			one.box = &model.Box{X: a.Box[0], Y: a.Box[1], W: a.Box[2], H: a.Box[3]}
		}
		out = append(out, one)
	}
	return out
}

// What a box covers is what boxes.where says: the range, the numbered parts of a slide, the areas it overlaps.
func TestCoveredIsTheFirstImplementations(t *testing.T) {
	var cases []struct {
		File  string
		Page  int
		Box   [4]float64
		Cols  int
		Areas []struct {
			N   int
			Box *[4]float64
		}
		Range string
		Parts []int
		Over  []int
	}
	load(t, "where.json", &cases)
	pages := map[string]*model.Page{}
	for _, c := range cases {
		key := fmt.Sprint(c.File, c.Page)
		if pages[key] == nil {
			pages[key] = pageOf(t, c.File, c.Page)
		}
		box := model.Box{X: c.Box[0], Y: c.Box[1], W: c.Box[2], H: c.Box[3]}
		rng, parts := covered(pages[key], box, c.Cols)
		over := overlapped(box, builtAreas(c.Areas))
		if rng != c.Range || len(parts)+len(c.Parts) > 0 && !reflect.DeepEqual(parts, c.Parts) || len(over)+len(c.Over) > 0 && !reflect.DeepEqual(over, c.Over) {
			t.Errorf("%s p%d %v cols %d: %s %v %v; want %s %v %v", c.File, c.Page, c.Box, c.Cols, rng, parts, over, c.Range, c.Parts, c.Over)
		}
	}
}

// What a box says it is to another box or area is read as boxes.relation reads it, and refused in its words.
func TestRelateIsTheFirstImplementations(t *testing.T) {
	data, err := os.ReadFile("testdata/relation.json")
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := pyjson.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	k := parsed.(pyjson.Object)
	var areas []builtArea
	for _, v := range k.List("areas") {
		a := v.(pyjson.Object)
		n, _ := a.Int("n")
		one := builtArea{n: n}
		if b := a.List("box"); b != nil {
			f := make([]float64, 4)
			for i := range f {
				f[i], _ = number(b[i])
			}
			one.box = &model.Box{X: f[0], Y: f[1], W: f[2], H: f[3]}
		}
		areas = append(areas, one)
	}
	page := pageOf(t, "slides.pptx", 1)
	for _, v := range k.List("cases") {
		c := v.(pyjson.Object)
		var boxes []Box
		for _, b := range k.List("boxes") {
			o := b.(pyjson.Object)
			boxes = append(boxes, Box{Letter: o.Text("letter"), Range: o.Text("range")})
		}
		what := fmt.Sprintf("relate(%s, %s)", pyjson.Dump(c.Lookup("rel")), pyjson.Dump(c.Lookup("to")))
		if refused, ok := c.Get("refused"); ok && writtenAsPython(refused.(string)) {
			t.Run(what, func(t *testing.T) { t.Skip(differsWriting, refused) })
			continue
		}
		err := relate(page, 12, areas, boxes, 1, c.Lookup("rel"), c.Lookup("to"))
		if refused, ok := c.Get("refused"); ok {
			if err == nil || err.Error() != refused {
				t.Errorf("%s: %v; want it refused: %s", what, err, refused)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", what, err)
			continue
		}
		made := c.Lookup("made").(pyjson.Object)
		b := boxes[1]
		got := pyjson.Object{}
		if b.As != "" {
			var to, rng any = b.ToArea, nil
			if b.ToBox != "" {
				to = b.ToBox
			}
			if b.ToRange != nil {
				rng = *b.ToRange
			}
			got = pyjson.Object{{Key: "as", Value: b.As}, {Key: "to", Value: to}, {Key: "to_range", Value: rng}}
		}
		if pyjson.Dump(got) != pyjson.Dump(made) {
			t.Errorf("%s = %s, want %s", what, pyjson.Dump(got), pyjson.Dump(made))
		}
	}
}

// differsWriting: a refusal writes a value that is not text as JSON writes it (false, ["A"]); the first
// implementation writes it as Python's repr does (False, ['A']).
const differsWriting = "differs from the first implementation: a value that is true, false or a list is written as JSON writes it, not as repr does:"

// writtenAsPython reports whether a refusal of the first implementation writes a value that is true, false or a list.
func writtenAsPython(refused string) bool {
	return strings.Contains(refused, "True") || strings.Contains(refused, "False") || strings.Contains(refused, "['")
}

// differs are the cases where the second implementation does not do what the first does, and why.
var differs = map[string]string{
	"a level written true": "differs from the first implementation: a heading's level of true is refused; Python takes True as the level 1",
	"flow-3-q1 \"01\"":     "differs from the first implementation: an option's number written with a leading zero is the first option, accepted; Python takes it as setting the first option's value, which is empty, and refuses it",
	"flow-3-q1 \"１\"":      "differs from the first implementation: an option's number in full-width digits is read as the digit, so １ accepts; Python takes only the text \"1\" as accept, and refuses １ as setting the first option's empty value",
	"flow-3-q1 \"٣\"":      "differs from the first implementation: an option's number in other scripts' digits (٣) is not read as a number; Python's isdigit and int take it",
	"loose-4 \"into=0\"":   "differs from the first implementation: into=0 is refused, the area 0 being no area; Python keeps the answer with the area 0",
	"replies 4":            "differs from the first implementation: a page that is not a number is refused as \"'x' is not a number\"; Python says \"invalid literal for int() with base 10: 'x'\"",
}

func skipIfDiffers(t *testing.T, name string) {
	t.Helper()
	if why, ok := differs[name]; ok {
		t.Skip(why)
	}
}

type folderCase struct {
	Name    string
	File    string
	Hidden  string
	Files   map[string]string
	Newer   []string
	Printed string
	Refused *string
	Written map[string]string
}

// documentSaid is what cmd_document prints of what joining the pages made.
func documentSaid(d *Document) string {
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
	var text []string
	for _, c := range d.Text {
		text = append(text, strings.ReplaceAll(c.What, "_", " ")+" "+fmt.Sprint(c.N))
	}
	out := line + "\ntext " + strings.Join(text, " | ") + "\n"
	for _, o := range d.Open {
		out += "open " + o.Name + " " + o.URI + "\n"
	}
	return out
}

var documentFiles = []string{"document.md", "doubts.json", "questions.html", "areas.html", "flows.html", "hidden.json"}

// MakeDocument writes document.md, doubts.json and the pages for a person as cmd_document does, to the byte, and finds
// what it prints. Nothing is drawn.
func TestMakeDocumentIsTheFirstImplementations(t *testing.T) {
	var cases []folderCase
	load(t, "document.json", &cases)
	for _, c := range cases {
		dir := lay(t, c.Files, c.Newer)
		d, err := MakeDocument(testFile(t, c.File), work.Folder(dir), c.Hidden)
		if err != nil {
			t.Errorf("%s: %v", c.Name, err)
			continue
		}
		sameFiles(t, c.Name, dir, c.Written, documentFiles)
		if got := plain(documentSaid(d), dir); got != c.Printed {
			t.Errorf("%s: said\n%s\nwant\n%s", c.Name, got, c.Printed)
		}
	}
}

// A sheet that is a chart and nothing else has a doubts.json with no areas: the first implementation falls over on it
// (docslice#3); MakeDocument joins it.
func TestMakeDocumentTakesAReportWithNoAreas(t *testing.T) {
	dir := lay(t, map[string]string{"p3/page.md": "![グラフ](chart.png)\n", "p3/doubts.json": `{"doubts": []}`}, nil)
	if _, err := MakeDocument(testFile(t, "book.xlsx"), work.Folder(dir), ""); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(dir, "document.md"))
	if !strings.Contains(string(data), "![グラフ](p3/chart.png)") {
		t.Errorf("document.md:\n%s", data)
	}
}

func TestMakeDocumentRefusesABrokenReport(t *testing.T) {
	for name, text := range map[string]string{"not JSON": "{", "not an object": "[]"} {
		dir := lay(t, map[string]string{"p1/page.md": "x\n", "p1/doubts.json": text}, nil)
		if _, err := MakeDocument(testFile(t, "slides.pptx"), work.Folder(dir), ""); err == nil || !strings.Contains(err.Error(), "doubts.json") {
			t.Errorf("%s: %v", name, err)
		}
	}
	dir := lay(t, map[string]string{"p1/page.md": "x\n"}, nil)
	if _, err := MakeDocument(testFile(t, "slides.pptx"), work.Folder(dir), ""); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a built page with no doubts.json: %v", err)
	}
}

var arrangeFiles = []string{"blocks.md", "arranged.md", "arranged.json"}

// ListPieces and Arrange write blocks.md, arranged.md and arranged.json as arrange.listing and arrange.apply do, to
// the byte. The pieces come from page.md alone: nothing is drawn, but the drawer of the file has to be made.
func TestArrangeIsTheFirstImplementations(t *testing.T) {
	needDrawer(t, testFile(t, "book.xlsx"))
	var cases []folderCase
	load(t, "arrange.json", &cases)
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			skipIfDiffers(t, c.Name)
			arrangeOne(t, c)
		})
	}
}

func arrangeOne(t *testing.T, c folderCase) {
	{
		dir := lay(t, c.Files, nil)
		listed, err := ListPieces(testFile(t, c.File), work.Folder(dir))
		if err != nil {
			t.Fatalf("%s: %v", c.Name, err)
		}
		said := fmt.Sprintf("pieces %d on %d pages -> %s\n", listed.Pieces, listed.Pages, listed.Path)
		if !strings.HasPrefix(c.Printed, plain(said, dir)) {
			t.Errorf("%s: listed %q; the first implementation says %q", c.Name, plain(said, dir), c.Printed)
		}
		if _, err := Arrange(testFile(t, c.File), work.Folder(dir)); err != nil {
			t.Fatalf("%s: %v", c.Name, err)
		}
		sameFiles(t, c.Name, dir, c.Written, arrangeFiles)
	}
}

type answerCase struct {
	File    string
	Files   map[string]string
	Doubt   string
	Choice  string
	Refused string
	Written map[string]string
}

// An answer is read, kept or refused as _answer does it: the page's areas.json names a kind there is not, so
// building the page again stops before anything is drawn, with answers.json as the answer left it.
func TestAnswerReadsAsTheFirstImplementation(t *testing.T) {
	needDrawer(t, testFile(t, "book.xlsx"))
	var cases []answerCase
	load(t, "answer.json", &cases)
	for _, c := range cases {
		what := fmt.Sprintf("%s %q", c.Doubt, c.Choice)
		t.Run(what, func(t *testing.T) {
			skipIfDiffers(t, what)
			dir := lay(t, c.Files, nil)
			_, err := Answer(AnswerAsk{File: testFile(t, c.File), Work: work.Folder(dir), Page: 1, Doubt: c.Doubt, Choice: c.Choice})
			if err == nil || plain(err.Error(), dir) != c.Refused {
				t.Errorf("%v; want %s", err, c.Refused)
			}
			sameFiles(t, what, dir, c.Written, []string{"p1/answers.json"})
		})
	}
}

type repliesCase struct {
	File    string
	Files   map[string]string
	Replies json.RawMessage
	Printed string
	Written map[string]string
}

var repliesFiles = []string{"feedback.json", "area_feedback.json", "p1/answers.json", "document.md", "doubts.json", "questions.html", "flows.html"}

// TakeReplies takes, keeps and refuses replies as cmd_answer --from does, and joins the pages again. Building a page
// again stops before anything is drawn, as in TestAnswerReadsAsTheFirstImplementation.
func TestTakeRepliesIsTheFirstImplementations(t *testing.T) {
	needDrawer(t, testFile(t, "book.xlsx"))
	var cases []repliesCase
	load(t, "replies.json", &cases)
	for i, c := range cases {
		t.Run(fmt.Sprint("replies ", i), func(t *testing.T) {
			skipIfDiffers(t, fmt.Sprint("replies ", i))
			repliesOne(t, i, c)
		})
	}
}

func repliesOne(t *testing.T, i int, c repliesCase) {
	{
		dir := lay(t, c.Files, nil)
		taken, err := TakeReplies(testFile(t, c.File), work.Folder(dir), "", c.Replies)
		if err != nil {
			t.Fatalf("case %d: %v", i, err)
		}
		sameFiles(t, fmt.Sprint("case ", i), dir, c.Written, repliesFiles)
		said := fmt.Sprintf("answers %d | taken %d | written freely %d | on flows %d | on areas %d | left open %d | refused %d\n",
			taken.Replies, taken.Answers, len(taken.Noted), len(taken.OnFlows), len(taken.OnAreas), taken.LeftOpen, len(taken.Refused))
		for _, r := range taken.Refused {
			said += "  " + r + "\n"
		}
		said = documentSaid(taken.Document) + said
		if got := plain(said, dir); !strings.HasPrefix(c.Printed, got) {
			t.Errorf("case %d: said\n%s\nthe first implementation says\n%s", i, got, c.Printed)
		}
	}
}
