package sheetplace

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/marromugi/docslice/internal/kinds"
	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/pytext"
)

var escapedShift = regexp.MustCompile(`&lt;(/?su[pb])&gt;`)

// escape writes text for an HTML table: every <, > and & escaped, except the raise and lower marks, which stay tags.
func escape(s string) string {
	return escapedShift.ReplaceAllString(strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s), "<$1>")
}

// table writes cells with the rows and columns they have in the file. With merged cells it is an HTML table, so
// that the spans are exact.
func table(s *model.Cells, cells *model.ByCell[string]) []string {
	rowSet, colSet := map[int]bool{}, map[int]bool{}
	for _, k := range cells.Keys() {
		rowSet[k.Row], colSet[k.Col] = true, true
	}
	var rs, cs []int
	for r := range rowSet {
		rs = append(rs, r)
	}
	for c := range colSet {
		cs = append(cs, c)
	}
	sort.Ints(rs)
	sort.Ints(cs)
	covered := func(k model.Cell) bool {
		a, merged := s.Anchor(k)
		return !cells.Has(k) && merged && cells.Has(a)
	}
	merged := false
	for _, r := range rs {
		for _, c := range cs {
			merged = merged || covered(model.Cell{Row: r, Col: c})
		}
	}
	if !merged {
		var lines []string
		for _, r := range rs {
			texts := make([]string, len(cs))
			for i, c := range cs {
				t, _ := cells.Get(model.Cell{Row: r, Col: c})
				texts[i] = strings.ReplaceAll(pytext.JoinLines(pytext.Strip(t), "<br>"), "|", `\|`) // a table cell cannot hold a line break
			}
			lines = append(lines, "| "+strings.Join(texts, " | ")+" |")
		}
		// Markdown wants a heading row: the table's first row stands there
		return append([]string{lines[0], "|" + strings.Repeat("---|", len(cs))}, lines[1:]...)
	}
	out := []string{"<table>"}
	for _, r := range rs {
		row := "<tr>"
		for _, c := range cs {
			k := model.Cell{Row: r, Col: c}
			if covered(k) {
				continue
			}
			e := model.Span{R1: r, C1: c, R2: r, C2: c}
			if cells.Has(k) {
				e = s.Extent(k)
			}
			down, across := 0, 0
			for _, x := range rs {
				if e.R1 <= x && x <= e.R2 {
					down++
				}
			}
			for _, x := range cs {
				if e.C1 <= x && x <= e.C2 {
					across++
				}
			}
			row += "<td"
			if down > 1 {
				row += fmt.Sprintf(` rowspan="%d"`, down)
			}
			if across > 1 {
				row += fmt.Sprintf(` colspan="%d"`, across)
			}
			t, _ := cells.Get(k)
			row += ">" + pytext.JoinLines(escape(pytext.Strip(t)), "<br>")
		}
		out = append(out, row)
	}
	return append(out, "</table>")
}

// plain keeps a text's line breaks: outside a table, a line break stays a line break.
func plain(t string) string { return pytext.BreakLines(pytext.Strip(t)) }

func quote(t string) string {
	lines := strings.Split(plain(t), "\n")
	for i, ln := range lines {
		lines[i] = "> " + ln
	}
	return strings.Join(lines, "\n")
}

func named(a *Area) string {
	if a.Label != "" {
		return a.Label
	}
	return "領域 " + strconv.Itoa(a.N)
}

var notLookedFor = regexp.MustCompile(`<br>|\\|\[\^[0-9-]+\]:?`)

// bare is a text as it is looked for in the document: no white space, line breaks, escapes or footnote marks.
func bare(t string) string { return pytext.Bare(notLookedFor.ReplaceAllString(t, "")) }

// asLines writes an area's cells a row to a line; a title's first row is a heading.
func asLines(a *Area, cells []model.Cell) []string {
	var md []string
	for i := 0; i < len(cells); {
		j := i
		var shownAs []string
		broken := false
		for ; j < len(cells) && cells[j].Row == cells[i].Row; j++ {
			v, _ := a.Cells.Get(cells[j])
			shownAs = append(shownAs, plain(v))
			broken = broken || strings.Contains(pytext.Strip(v), "\n")
		}
		switch {
		case a.Kind == kinds.Title && i == 0:
			for k := range shownAs {
				shownAs[k] = strings.ReplaceAll(shownAs[k], "  \n", " ")
			}
			md = append(md, "# "+strings.Join(shownAs, " | "), "")
		case broken:
			md = append(md, strings.Join(shownAs, "  \n")+"  ")
		default:
			md = append(md, strings.Join(shownAs, " | ")+"  ")
		}
		i = j
	}
	return md
}
