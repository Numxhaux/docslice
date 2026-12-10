package pytext

import (
	"sort"
	"strings"
	"unicode"
)

// Hangul syllables are taken apart and put together by rule.
const (
	sBase, lBase, vBase, tBase = 0xAC00, 0x1100, 0x1161, 0x11A7
	lCount, vCount, tCount     = 19, 21, 28
	sCount                     = lCount * vCount * tCount
)

// NFKC folds compatibility forms: full-width letters to plain ones, a kana and its sound mark to one character.
func NFKC(s string) string {
	plain := true
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			plain = false
			break
		}
	}
	if plain {
		return s
	}
	var rs []rune
	for _, r := range s {
		switch d, ok := apart[r]; {
		case ok:
			rs = append(rs, []rune(d)...)
		case r >= sBase && r < sBase+sCount:
			i := r - sBase
			rs = append(rs, lBase+i/(vCount*tCount), vBase+i%(vCount*tCount)/tCount)
			if t := i % tCount; t != 0 {
				rs = append(rs, tBase+t)
			}
		default:
			rs = append(rs, r)
		}
	}
	for i := 0; i < len(rs); { // marks on one base stand in the order of their classes
		if order[rs[i]] == 0 {
			i++
			continue
		}
		j := i
		for j < len(rs) && order[rs[j]] != 0 {
			j++
		}
		run := rs[i:j]
		sort.SliceStable(run, func(a, b int) bool { return order[run[a]] < order[run[b]] })
		i = j
	}
	out := rs[:0]
	starter, last := -1, -1 // where the last base stands in out; the class of the last mark kept after it
	for _, r := range rs {
		cc := int(order[r])
		if starter >= 0 && (last < cc || last == -1) {
			if c, ok := together(out[starter], r); ok && (last != -1 || len(out)-1 == starter) {
				out[starter] = c
				continue
			}
		}
		if cc == 0 {
			starter, last = len(out), -1
		} else {
			last = cc
		}
		out = append(out, r)
	}
	return string(out)
}

func together(a, b rune) (rune, bool) {
	if a >= lBase && a < lBase+lCount && b >= vBase && b < vBase+vCount {
		return sBase + ((a-lBase)*vCount+(b-vBase))*tCount, true
	}
	if a >= sBase && a < sBase+sCount && (a-sBase)%tCount == 0 && b > tBase && b < tBase+tCount {
		return a + (b - tBase), true
	}
	c, ok := pairs[[2]rune{a, b}]
	return c, ok
}

// Squash returns text for comparing what is drawn with what the file says: no white space, no private-use glyphs,
// compatibility forms folded.
func Squash(s string) string {
	return strings.Map(func(r rune) rune {
		if isSpace(r) || r >= 0xE000 && r <= 0xF8FF {
			return -1
		}
		return r
	}, NFKC(s))
}

// IsLetter reports whether r is a letter.
func IsLetter(r rune) bool { return unicode.IsLetter(r) }
