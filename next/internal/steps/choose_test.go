package steps

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/marromugi/docslice/internal/kinds"
	"github.com/marromugi/docslice/internal/read"
	"github.com/marromugi/docslice/internal/work"
)

// The pages asked for are chosen, and refused, as _pages and _named choose them.
func TestChooseIsTheFirstImplementations(t *testing.T) {
	var cases []struct {
		Hidden, Asked string
		Pages         []int
		Printed       string
		Refused       *string
	}
	load(t, "choose.json", &cases)
	r, err := read.Open(testFile(t, "book.xlsx"))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	for _, c := range cases {
		t.Run(fmt.Sprintf("%s %q", c.Hidden, c.Asked), func(t *testing.T) {
			switch {
			case c.Asked == "٣" || c.Asked == "１":
				t.Skip("differs from the first implementation: --pages takes digits 0 to 9 only; Python's \\d takes any decimal digit, full-width and other scripts' too")
			case c.Refused != nil && c.Printed != "":
				t.Skip("differs from the first implementation: the hidden sheets left out are said only once the pages are chosen; Python says them before it refuses --pages")
			}
			dir := lay(t, map[string]string{"hidden.json": fmt.Sprintf(`{"hidden": %q}`, c.Hidden)}, nil)
			got, err := choose(r, work.Folder(dir), c.Asked)
			if c.Refused != nil {
				if err == nil || err.Error() != *c.Refused {
					t.Errorf("%v; want it refused: %s", err, *c.Refused)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			said := ""
			if len(got.LeftOut) > 0 {
				var names []string
				for _, n := range got.LeftOut {
					names = append(names, fmt.Sprint("p", n))
				}
				said = "hidden sheets left out: " + strings.Join(names, " ") + "\n"
			}
			if !reflect.DeepEqual(ints(got.Pages), ints(c.Pages)) || said != c.Printed {
				t.Errorf("%v, said %q; want %v, %q", got.Pages, said, c.Pages, c.Printed)
			}
		})
	}
}

// What is said of a kind's areas at build is kept in forms.json, or refused, as cmd_build keeps it. The page asked
// for has no areas.json: nothing is drawn, but the drawer of the file has to be made.
func TestBuildKeepsTheFormsAsTheFirstImplementation(t *testing.T) {
	file := testFile(t, "book.xlsx")
	needDrawer(t, file)
	var cases [][]struct {
		Said    [][2]string
		Printed string
		Refused *string
		Written map[string]string
	}
	load(t, "forms.json", &cases)
	for i, steps := range cases {
		dir := t.TempDir()
		for _, s := range steps {
			var forms []work.Form
			for _, k := range s.Said {
				forms = append(forms, work.Form{Kind: k[0], Parts: []string{k[1]}})
			}
			said := ""
			err := Build(BuildAsk{File: file, Work: work.Folder(dir), Pages: "1", Forms: forms}, func(Chosen) {}, func(p BuiltPage) {
				if p.NoAreas {
					said += fmt.Sprintf("p%d no areas.json\n", p.Number)
				}
			})
			what := fmt.Sprint("case ", i, " ", s.Said)
			switch {
			case s.Refused != nil && (err == nil || err.Error() != *s.Refused):
				t.Errorf("%s: %v; want it refused: %s", what, err, *s.Refused)
			case s.Refused == nil && err != nil:
				t.Errorf("%s: %v", what, err)
			case said != s.Printed:
				t.Errorf("%s: said %q, want %q", what, said, s.Printed)
			}
			sameFiles(t, what, dir, s.Written, []string{"forms.json"})
		}
	}
}

func TestPagesNamesTheHiddenSheets(t *testing.T) {
	count, hidden, err := Pages(testFile(t, "book.xlsx"))
	if err != nil || count != 3 || !reflect.DeepEqual(hidden, []HiddenSheet{{2, "Secret"}}) {
		t.Errorf("Pages(book) = %d, %v, %v", count, hidden, err)
	}
	count, hidden, err = Pages(testFile(t, "slides.pptx"))
	if err != nil || count != 2 || hidden != nil {
		t.Errorf("Pages(slides) = %d, %v, %v", count, hidden, err)
	}
	if _, _, err := Pages(testFile(t, "uri.json")); err == nil {
		t.Error("Pages took a file that is neither")
	}
}

// Every kind is a kind an answer can name, and nothing else is.
func TestIsKind(t *testing.T) {
	for _, k := range kinds.All {
		if !isKind(k.Key) {
			t.Errorf("%s is not a kind", k.Key)
		}
	}
	if isKind("図") || isKind("") {
		t.Error("a name that is no kind's key is taken as a kind")
	}
}
