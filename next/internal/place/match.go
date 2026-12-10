package place

import (
	"math"
	"strings"

	"github.com/marromugi/docslice/internal/draw"
	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/pytext"
)

// line is a drawn line of text, known by where it stands among the page's lines.
type line struct {
	at int
	draw.TextLine
}

func lineBox(l line) model.Box { return l.Box }

func isMarker(s string) bool {
	n := 0
	for _, r := range s {
		if pytext.IsLetter(r) {
			return false
		}
		n++
	}
	return 0 < n && n <= 4
}

// spelling is a paragraph the drawn lines spell out exactly: its lines, and the list marker drawn before it.
type spelling struct {
	para   int // where the paragraph stands in the file
	lines  []line
	marker string
}

func attempt(want string, cand []line) (got []line, marker string, ok bool) {
	for i := range cand {
		got, marker = nil, ""
		acc := ""
		for _, b := range cand[i:] {
			t := pytext.Squash(b.Text)
			if len(got) == 0 && !strings.HasPrefix(want, t) { // a list marker is drawn but is not in the file's text
				rs, k := []rune(t), 1
				for ; k < 5; k++ {
					if len(rs) > k && isMarker(string(rs[:k])) && strings.HasPrefix(want, string(rs[k:])) {
						break
					}
				}
				if k == 5 {
					break
				}
				marker, t = string(rs[:k]), string(rs[k:])
			}
			if t == "" || !strings.HasPrefix(want, acc+t) {
				break
			}
			acc += t
			got = append(got, b)
			if acc == want {
				return got, marker, true
			}
		}
	}
	return nil, "", false
}

// matchParagraphs returns the paragraphs the drawn lines spell out exactly, and the lines left over.
func matchParagraphs(paragraphs []model.Paragraph, lines []line) (out []spelling, left []line) {
	used := map[int]bool{}
	for k, para := range paragraphs {
		want := pytext.Squash(para.Text)
		if want == "" {
			continue
		}
		f := para.Frame
		var free, inside, below []line
		for _, b := range lines {
			if !used[b.at] {
				free = append(free, b)
			}
		}
		near := func(b line, pad float64) bool { c := centre(b.Box); return f.X-pad <= c.X && c.X <= f.X+f.W+pad }
		for _, b := range free {
			c := centre(b.Box)
			if near(b, 4) && f.Y-4 <= c.Y && c.Y <= f.Y+f.H+4 {
				inside = append(inside, b)
			}
			if near(b, 16) && c.Y >= f.Y-16 { // drawn text may run past its frame
				below = append(below, b)
			}
		}
		got, marker, ok := attempt(want, ReadingOrder(inside, lineBox))
		if !ok {
			if got, marker, ok = attempt(want, ReadingOrder(below, lineBox)); !ok {
				continue
			}
		}
		for _, b := range got {
			used[b.at] = true
		}
		if marker == "" { // a marker drawn as a line of its own, left of the first line
			first := got[0]
			var lone *line
			for i, b := range free {
				if !used[b.at] && isMarker(pytext.Squash(b.Text)) && b.Box.X+b.Box.W <= first.Box.X+1 &&
					math.Abs(centre(b.Box).Y-centre(first.Box).Y) <= first.Box.H*0.5 && (lone == nil || b.Box.X > lone.Box.X) {
					lone = &free[i]
				}
			}
			if lone != nil {
				used[lone.at] = true
				marker = pytext.Squash(lone.Text)
				got = append([]line{*lone}, got...)
			}
		}
		out = append(out, spelling{k, got, marker})
	}
	for _, b := range lines {
		if !used[b.at] {
			left = append(left, b)
		}
	}
	return out, left
}

// spelledBy reports whether a drawn line is cell texts run together: it splits into pieces, each a whole cell or
// two or more characters of one.
func spelledBy(text string, cells map[string]bool) bool {
	rs := []rune(text)
	for len(rs) > 0 {
		n := len(rs)
		for ; n > 0; n-- {
			piece := string(rs[:n])
			if cells[piece] {
				break
			}
			if n > 1 {
				within := false
				for c := range cells {
					if strings.Contains(c, piece) {
						within = true
						break
					}
				}
				if within {
					break
				}
			}
		}
		if n == 0 {
			return false
		}
		rs = rs[n:]
	}
	return true
}

// textRow is drawn lines at one height, joined left to right.
type textRow struct {
	box  model.Box
	text string
}

func rowsOf(lines []line) []textRow {
	var rows [][]line
	for _, b := range ReadingOrder(lines, lineBox) {
		if n := len(rows); n > 0 && math.Abs(centre(rows[n-1][len(rows[n-1])-1].Box).Y-centre(b.Box).Y) <= b.Box.H*0.5 {
			rows[n-1] = append(rows[n-1], b)
		} else {
			rows = append(rows, []line{b})
		}
	}
	var out []textRow
	for _, row := range rows {
		s, boxes := row[0].Text, []model.Box{row[0].Box}
		for i := 1; i < len(row); i++ {
			p, q := row[i-1].Box, row[i].Box
			if q.X-(p.X+p.W) > p.H*1.2 {
				s += " | "
			}
			s += row[i].Text
			boxes = append(boxes, q)
		}
		if s = pytext.Strip(s); s != "" {
			out = append(out, textRow{Union(boxes), s})
		}
	}
	return out
}
