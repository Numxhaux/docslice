package pytext_test

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/marromugi/docslice/internal/pytext"
)

// textFile is testdata/text.json, made by make_testdata.py.
type textFile struct {
	Unicode string `json:"unicode"`
	Cases   []struct {
		Text   string   `json:"text"`
		Fields []string `json:"fields"`
		Repr   string   `json:"repr"`
		Join   string   `json:"join"`
		Breaks string   `json:"breaks"`
		Squash string   `json:"squash"`
		Strip  string   `json:"strip"`
		Flat   string   `json:"flat"`
	} `json:"cases"`
	Escaped    [][2]rune `json:"escaped"`
	Unassigned [][2]rune `json:"unassigned"`
}

func load(t *testing.T) textFile {
	t.Helper()
	data, err := os.ReadFile("testdata/text.json")
	if err != nil {
		t.Fatal(err)
	}
	var f textFile
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestTextIsSplitQuotedJoinedAndSquashedAsPythonDoes(t *testing.T) {
	for _, c := range load(t).Cases {
		fields := pytext.Fields(c.Text)
		if len(fields) == 0 {
			fields = []string{}
		}
		if !reflect.DeepEqual(fields, c.Fields) {
			t.Errorf("Fields(%+q) = %+q, want %+q", c.Text, fields, c.Fields)
		}
		if got := pytext.Repr(c.Text); got != c.Repr {
			t.Errorf("Repr(%+q) = %+q, want %+q", c.Text, got, c.Repr)
		}
		if got := pytext.JoinLines(c.Text, "<br>"); got != c.Join {
			t.Errorf("JoinLines(%+q) = %+q, want %+q", c.Text, got, c.Join)
		}
		if got := pytext.BreakLines(c.Text); got != c.Breaks {
			t.Errorf("BreakLines(%+q) = %+q, want %+q", c.Text, got, c.Breaks)
		}
		if got := pytext.Squash(c.Text); got != c.Squash {
			t.Errorf("Squash(%+q) = %+q, want %+q", c.Text, got, c.Squash)
		}
		if got := pytext.Strip(c.Text); got != c.Strip {
			t.Errorf("Strip(%+q) = %+q, want %+q", c.Text, got, c.Strip)
		}
		if got := pytext.Flat(c.Text, 5); got != c.Flat {
			t.Errorf("Flat(%+q, 5) = %+q, want %+q", c.Text, got, c.Flat)
		}
	}
}

func runes(runs [][2]rune) map[rune]bool {
	out := map[rune]bool{}
	for _, run := range runs {
		for r := run[0]; r <= run[1]; r++ {
			out[r] = true
		}
	}
	return out
}

// Repr escapes a character exactly where Python's repr does, over every code point Python's Unicode has a character
// at. Where it has none, Go's unicode.IsPrint may know a character of a later Unicode and leave it as it is.
func TestReprEscapesWhatPythonEscapes(t *testing.T) {
	f := load(t)
	escaped, unassigned := runes(f.Escaped), runes(f.Unassigned)
	var differ []rune
	for r := rune(0); r <= utf8.MaxRune; r++ {
		if !utf8.ValidRune(r) || r == '\'' || r == '\\' {
			continue
		}
		got := pytext.Repr(string(r)) != "'"+string(r)+"'"
		if got != escaped[r] && !unassigned[r] {
			differ = append(differ, r)
		}
	}
	if len(differ) > 0 {
		t.Errorf("Repr escapes %d code points differently from Python's repr (Unicode %s), e.g. %U", len(differ), f.Unicode, differ[:min(5, len(differ))])
	}
}

func TestReprQuotesAsPythonChooses(t *testing.T) {
	for in, want := range map[string]string{`it's`: `"it's"`, `say "hi"`: `'say "hi"'`, `it's "x"`: `'it\'s "x"'`, "\x00\t": `'\x00\t'`} {
		if got := pytext.Repr(in); got != want {
			t.Errorf("Repr(%q) = %s, want %s", in, got, want)
		}
	}
	if pytext.First("日本語", 2) != "日本" || pytext.Bare(" a　b\n") != "ab" || !strings.HasPrefix(pytext.Flat(" a \n b ", 9), "a b") {
		t.Error("First, Bare or Flat")
	}
}
