package pytext

import (
	"regexp"
	"strings"
)

// Marks are the run styles text carries as marks: ~~struck through~~, <sup>raised</sup>, <sub>lowered</sub>.
type Marks struct{ Struck, Raised, Lowered bool }

// Run is a piece of text and the marks its style sets.
type Run struct {
	Text  string
	Marks Marks
}

var mark = regexp.MustCompile(`~~|</?su[pb]>`)

// Marked writes the text of the runs, each mark around the runs it covers. A mark closes at a line break, and the
// spaces at its ends stay outside it.
func Marked(runs []Run) string {
	var out []string
	for _, line := range lines(runs) {
		var text strings.Builder
		for _, struck := range spans(line, func(m Marks) string {
			if m.Struck {
				return "~~"
			}
			return ""
		}) {
			var inner strings.Builder
			for _, shift := range spans(struck.runs, func(m Marks) string {
				switch {
				case m.Raised:
					return "sup"
				case m.Lowered:
					return "sub"
				}
				return ""
			}) {
				part := joined(shift.runs)
				if shift.key != "" {
					part = wrap(part, "<"+shift.key+">", "</"+shift.key+">")
				}
				inner.WriteString(part)
			}
			if struck.key != "" {
				text.WriteString(wrap(inner.String(), "~~", "~~"))
			} else {
				text.WriteString(inner.String())
			}
		}
		out = append(out, text.String())
	}
	return strings.Join(out, "\n")
}

// Unmarked returns the text without the marks Marked writes.
func Unmarked(s string) string { return mark.ReplaceAllString(s, "") }

// Cut returns the first n characters of the text, the marks not counted, with each mark it leaves open closed at the
// end. A closing mark with nothing open for it is kept as text; a text that fits is returned as it is.
func Cut(s string, n int) string {
	if len([]rune(Unmarked(s))) <= n {
		return s
	}
	var out strings.Builder
	var open []string
	kept, at := 0, 0
	piece := func(p string) bool {
		if kept >= n {
			return false
		}
		rs := []rune(p)
		rs = rs[:min(len(rs), n-kept)]
		kept += len(rs)
		out.WriteString(string(rs))
		return true
	}
	for _, m := range mark.FindAllStringIndex(s, -1) {
		if !piece(s[at:m[0]]) || kept >= n {
			at = len(s)
			break
		}
		p := s[m[0]:m[1]]
		closing := strings.HasPrefix(p, "</")
		if (p == "~~" || closing) && len(open) > 0 && open[len(open)-1] == strings.Replace(p, "</", "<", 1) {
			open = open[:len(open)-1]
		} else if !closing {
			open = append(open, p)
		}
		out.WriteString(p)
		at = m[1]
	}
	if at < len(s) {
		piece(s[at:])
	}
	for i := len(open) - 1; i >= 0; i-- {
		out.WriteString(strings.Replace(open[i], "<", "</", 1))
	}
	return out.String()
}

func lines(runs []Run) [][]Run {
	var out [][]Run
	var line []Run
	for _, r := range runs {
		for k, p := range strings.Split(r.Text, "\n") {
			if k > 0 {
				out = append(out, line)
				line = nil
			}
			if p != "" {
				line = append(line, Run{p, r.Marks})
			}
		}
	}
	return append(out, line)
}

type span struct {
	key  string
	runs []Run
}

func spans(runs []Run, key func(Marks) string) []span {
	var out []span
	for _, r := range runs {
		k := key(r.Marks)
		if len(out) > 0 && out[len(out)-1].key == k {
			out[len(out)-1].runs = append(out[len(out)-1].runs, r)
		} else {
			out = append(out, span{k, []Run{r}})
		}
	}
	return out
}

func joined(runs []Run) string {
	var b strings.Builder
	for _, r := range runs {
		b.WriteString(r.Text)
	}
	return b.String()
}

func wrap(text, start, end string) string {
	core := Strip(text)
	if core == "" {
		return text
	}
	lead := text[:len(text)-len(strings.TrimLeftFunc(text, isSpace))]
	trail := text[len(strings.TrimRightFunc(text, isSpace)):]
	return lead + start + core + end + trail
}
