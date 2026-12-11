package pytext_test

import (
	"strings"
	"testing"

	"github.com/marromugi/docslice/internal/pytext"
)

var (
	plain   = pytext.Marks{}
	struck  = pytext.Marks{Struck: true}
	raised  = pytext.Marks{Raised: true}
	lowered = pytext.Marks{Lowered: true}
)

func TestMarked(t *testing.T) {
	for _, c := range []struct {
		runs []pytext.Run
		want string
	}{
		// a mark covers the runs it spans and leaves spaces outside
		{[]pytext.Run{{"締切は ", plain}, {"3月", struck}, {"1日 ", struck}, {"3月15日", plain}}, "締切は ~~3月1日~~ 3月15日"},
		{[]pytext.Run{{"取り消し", struck}, {"2", pytext.Marks{Struck: true, Raised: true}}, {" 残る", plain}}, "~~取り消し<sup>2</sup>~~ 残る"},
		{[]pytext.Run{{"H", plain}, {"2", lowered}, {"O", plain}}, "H<sub>2</sub>O"},
		{[]pytext.Run{{"x", plain}, {"2", raised}}, "x<sup>2</sup>"},
		{[]pytext.Run{{"x", plain}, {" 2 ", raised}}, "x <sup>2</sup> "},
		{[]pytext.Run{{"a", plain}, {" b", struck}}, "a ~~b~~"},
		// a mark closes at a line break
		{[]pytext.Run{{"a", struck}, {"\n", plain}, {"b", struck}}, "~~a~~\n~~b~~"},
		{[]pytext.Run{{"a\n", struck}}, "~~a~~\n"},
		// an empty run does not split a mark, and marked spaces get none
		{[]pytext.Run{{"a", struck}, {"", plain}, {"b", struck}}, "~~ab~~"},
		{[]pytext.Run{{"a", plain}, {"  ", struck}, {"b", plain}}, "a  b"},
		{nil, ""},
	} {
		if got := pytext.Marked(c.runs); got != c.want {
			t.Errorf("Marked(%v) = %q, want %q", c.runs, got, c.want)
		}
	}
}

func TestCutCountsNoMarkAndClosesTheMarksItLeavesOpen(t *testing.T) {
	for _, c := range []struct {
		text string
		n    int
		want string
	}{
		{"H<sub>2</sub>O ~~消す~~", 5, "H<sub>2</sub>O ~~消~~"},
		{"~~a<sup>bc</sup>d~~", 2, "~~a<sup>b</sup>~~"},
		{"ab~~cd~~", 2, "ab"},
		{"plain", 3, "pla"},
		{"~~a<sup>b</sup>c~~d<sub>e</sub>f", 5, "~~a<sup>b</sup>c~~d<sub>e</sub>"},
		{strings.Repeat("x</sup>y", 9), 3, "x</sup>yx"},
		{"価格 ~~ 未定", 40, "価格 ~~ 未定"},
		{"日本語の文", 2, "日本"},
		// a text that fits is left as it is, even with marks that do not pair up
		{"a~~b", 3, "a~~b"},
		{"a~~b", 2, "a~~b"},
		// a mark closes only the same mark open last; an opening tag opens another
		{"<sup>a<sup>bc", 2, "<sup>a<sup>b</sup></sup>"},
		{"a<sup>b</sub>cd", 3, "a<sup>b</sub>c</sup>"},
		{"~~a<sup>b~~cd", 3, "~~a<sup>b~~c~~</sup>~~"},
	} {
		if got := pytext.Cut(c.text, c.n); got != c.want {
			t.Errorf("Cut(%q, %d) = %q, want %q", c.text, c.n, got, c.want)
		}
	}
}

func TestUnmarkedTextIsWhatTheFileSpells(t *testing.T) {
	if got := pytext.Unmarked("締切は ~~3月1日~~ x<sup>2</sup> H<sub>2</sub>O"); got != "締切は 3月1日 x2 H2O" {
		t.Errorf("Unmarked = %q", got)
	}
	if got := pytext.Squash("~~3月 1日~~"); got != "3月1日" {
		t.Errorf("Squash = %q", got)
	}
	if pytext.Unmarked("") != "" || pytext.Squash("") != "" {
		t.Error("an empty text is not empty")
	}
}
