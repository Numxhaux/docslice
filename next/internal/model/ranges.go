package model

import "unicode"

// ColName returns the letters of column i, counted from 0: A, B, ... Z, AA.
func ColName(i int) string {
	s := ""
	for i++; i > 0; {
		k := (i - 1) % 26
		i = (i - 1) / 26
		s = string(rune('A'+k)) + s
	}
	return s
}

// ColIndex returns the column, counted from 0, that the letters of a reference such as "AB12" name.
func ColIndex(ref string) int {
	n := 0
	for _, ch := range ref {
		if unicode.IsLetter(ch) {
			n = n*26 + int(unicode.ToUpper(ch)) - 64
		}
	}
	return n - 1
}
