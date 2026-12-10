// Package pytext holds the text rules the document's wording was settled with, where Go's own differ.
package pytext

import (
	"fmt"
	"strings"
	"unicode"
)

// isSpace reports whether r is white space to Strip: Unicode white space, and the four separators U+001C to U+001F.
func isSpace(r rune) bool {
	return unicode.IsSpace(r) || (r >= 0x1c && r <= 0x1f)
}

// Strip returns s without the white space at its ends.
func Strip(s string) string {
	return strings.TrimFunc(s, isSpace)
}

// Flat writes text on one line: each run of white space as one space, none at the ends, and at most n characters.
func Flat(s string, n int) string {
	runes := []rune(Strip(strings.Join(strings.FieldsFunc(s, isSpace), " ")))
	if len(runes) > n {
		runes = runes[:n]
	}
	return string(runes)
}

// Bare returns text without its white space.
func Bare(s string) string {
	return strings.Join(strings.FieldsFunc(s, isSpace), "")
}

// First returns at most the first n characters of text.
func First(s string, n int) string {
	runes := []rune(s)
	if len(runes) > n {
		runes = runes[:n]
	}
	return string(runes)
}

// Fields splits text at its white space.
func Fields(s string) []string { return strings.FieldsFunc(s, isSpace) }

// Repr writes text in quotes as Python's repr does.
func Repr(s string) string {
	q := byte('\'')
	if strings.Contains(s, "'") && !strings.Contains(s, `"`) {
		q = '"'
	}
	var b strings.Builder
	b.WriteByte(q)
	for _, r := range s {
		switch {
		case r == rune(q) || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, `\x%02x`, r)
		case r < 0x7f || unicode.IsPrint(r):
			b.WriteRune(r)
		case r < 0x100:
			fmt.Fprintf(&b, `\x%02x`, r)
		case r < 0x10000:
			fmt.Fprintf(&b, `\u%04x`, r)
		default:
			fmt.Fprintf(&b, `\U%08x`, r)
		}
	}
	b.WriteByte(q)
	return b.String()
}

// JoinLines writes each line break, with the white space round it, as sep.
func JoinLines(s, sep string) string {
	rs := []rune(s)
	var b strings.Builder
	for i := 0; i < len(rs); {
		if !isSpace(rs[i]) {
			b.WriteRune(rs[i])
			i++
			continue
		}
		j, broken := i, false
		for j < len(rs) && isSpace(rs[j]) {
			broken = broken || rs[j] == '\n'
			j++
		}
		if broken {
			b.WriteString(sep)
		} else {
			b.WriteString(string(rs[i:j]))
		}
		i = j
	}
	return b.String()
}

// BreakLines writes each line break as two spaces and a line break, without the spaces and tabs before it and the
// white space after it: a line break that Markdown keeps.
func BreakLines(s string) string {
	rs := []rune(s)
	var b strings.Builder
	for i := 0; i < len(rs); {
		j := i
		for j < len(rs) && (rs[j] == ' ' || rs[j] == '\t') {
			j++
		}
		if j == len(rs) || rs[j] != '\n' {
			b.WriteRune(rs[i])
			i++
			continue
		}
		for j < len(rs) && isSpace(rs[j]) {
			j++
		}
		b.WriteString("  \n")
		i = j
	}
	return b.String()
}

// Spaced writes each run of white space as one space.
func Spaced(s string) string {
	var b strings.Builder
	space := false
	for _, r := range s {
		if isSpace(r) {
			space = true
			continue
		}
		if space {
			b.WriteByte(' ')
		}
		b.WriteRune(r)
		space = false
	}
	if space {
		b.WriteByte(' ')
	}
	return b.String()
}
