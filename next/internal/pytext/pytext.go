// Package pytext holds the text rules the document's wording was settled with, where Go's own differ.
package pytext

import (
	"strings"
	"unicode"
)

// IsSpace reports whether r is white space to Strip: Unicode white space, and the four separators U+001C to U+001F.
func IsSpace(r rune) bool {
	return unicode.IsSpace(r) || (r >= 0x1c && r <= 0x1f)
}

// Strip returns s without the white space at its ends.
func Strip(s string) string {
	return strings.TrimFunc(s, IsSpace)
}
