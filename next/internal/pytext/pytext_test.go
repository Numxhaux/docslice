package pytext_test

import (
	"testing"
	"unicode/utf8"

	"github.com/marromugi/docslice/internal/pytext"
)

// pythonSpaces are the characters Python 3.14's str.isspace holds true.
var pythonSpaces = map[rune]bool{0x9: true, 0xa: true, 0xb: true, 0xc: true, 0xd: true, 0x1c: true, 0x1d: true, 0x1e: true, 0x1f: true,
	0x20: true, 0x85: true, 0xa0: true, 0x1680: true, 0x2000: true, 0x2001: true, 0x2002: true, 0x2003: true, 0x2004: true,
	0x2005: true, 0x2006: true, 0x2007: true, 0x2008: true, 0x2009: true, 0x200a: true, 0x2028: true, 0x2029: true,
	0x202f: true, 0x205f: true, 0x3000: true}

func TestStripTakesOffWhatPythonTakesOff(t *testing.T) {
	for r := rune(0); r <= utf8.MaxRune; r++ {
		if !utf8.ValidRune(r) {
			continue
		}
		in := string(r) + "x" + string(r)
		want := in
		if pythonSpaces[r] {
			want = "x"
		}
		if got := pytext.Strip(in); got != want {
			t.Fatalf("Strip(%+q) = %+q, want %+q", in, got, want)
		}
	}
}

func TestStrip(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"", ""},
		{"  a b  ", "a b"},
		{"　見出し　", "見出し"},
		{"\x1c\x1fa\x1e", "a"},
		{"​a​", "​a​"},
		{"a\n", "a"},
	} {
		if got := pytext.Strip(c.in); got != c.want {
			t.Errorf("Strip(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
