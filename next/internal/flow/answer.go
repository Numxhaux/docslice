package flow

import (
	"strconv"
	"strings"
	"unicode"

	"github.com/marromugi/docslice/internal/pytext"
)

const letters = "ABCDEFGH" // the lines of a question

// said is an answer as it was read: the name given, the label given to each line, and which of the question's
// texts it used.
type said struct {
	name    *string
	labels  []label // in the order they were said
	used    []int   // numbers of the texts, from 1
	written int     // texts it wrote that the file does not hold
}

type label struct {
	line int
	text string
}

func (s *said) label(line int) string {
	for _, l := range s.labels {
		if l.line == line {
			return l.text
		}
	}
	return ""
}

func (s *said) setLabel(line int, text string) {
	for i, l := range s.labels {
		if l.line == line {
			s.labels[i].text = text
			return
		}
	}
	s.labels = append(s.labels, label{line, text})
}

func bare(s string) string { return pytext.Bare(s) }

// shown writes a text as it is written: its paragraphs kept apart by a space. (A name is compared without them.)
func shown(s string) string {
	var parts []string
	for _, p := range strings.Split(s, "\n") {
		if t := bare(p); t != "" {
			parts = append(parts, t)
		}
	}
	return strings.Join(parts, " ")
}

func digits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

// readAnswer reads an answer written as `name=3 A=2 B=1`: numbers are the question's texts, letters its lines, `-`
// is nothing. Anything else after `=` is taken as the text itself. It returns the answer, or why it cannot be read.
func readAnswer(value string, texts []string, lines int, withName bool) (*said, string) {
	out := &said{}
	has := func(k int) bool {
		for _, u := range out.used {
			if u == k {
				return true
			}
		}
		return false
	}
	for _, token := range pytext.Fields(value) {
		slot, v, eq := strings.Cut(token, "=")
		if !eq || v == "" {
			return nil, pytext.Repr(token) + " is not slot=value"
		}
		isName, line := slot == "name" || slot == "名前", -1
		if isName {
			if !withName {
				return nil, "this question has no name to give"
			}
		} else {
			if rs := []rune(slot); len(rs) == 1 {
				line = strings.IndexRune(letters[:min(lines, len(letters))], unicode.ToUpper(rs[0]))
			}
			if line < 0 {
				return nil, "no line " + pytext.Repr(slot) + " in this question"
			}
		}
		text := ""
		numbers := true
		for _, part := range strings.Split(v, "+") {
			numbers = numbers && digits(part)
		}
		switch {
		case v == "-":
		case numbers:
			var picked []int
			var words []string
			for _, part := range strings.Split(v, "+") {
				k, err := strconv.Atoi(part)
				if err != nil || k < 1 || k > len(texts) || has(k) {
					return nil, pytext.Repr(v) + ": a number is not one of the texts, or is used twice"
				}
				picked, words = append(picked, k), append(words, bare(texts[k-1]))
			}
			out.used, text = append(out.used, picked...), strings.Join(words, " ")
		default:
			text = bare(v)
			var same []int
			for k, t := range texts {
				if bare(t) == text && !has(k+1) {
					same = append(same, k+1)
				}
			}
			switch {
			case len(same) > 1:
				return nil, pytext.Repr(v) + " is the text of more than one of the numbered things: say which by its number"
			case len(same) == 1:
				out.used = append(out.used, same[0])
			default:
				out.written++
			}
		}
		if isName {
			out.name = &text
		} else {
			out.setLabel(line, text)
		}
	}
	return out, ""
}
