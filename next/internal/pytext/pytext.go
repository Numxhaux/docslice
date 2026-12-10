// Package pytext holds the text rules the document's wording was settled with, where Go's own differ.
package pytext

import (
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
