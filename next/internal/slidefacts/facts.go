package slidefacts

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/pyjson"
	"github.com/marromugi/docslice/internal/pynum"
	"github.com/marromugi/docslice/internal/pytext"
)

// grid is a page cut into squares.
type grid struct {
	cell       float64
	cols, rows int
}

func gridOf(page *model.Page, cols int) grid {
	return grid{page.Width / float64(cols), cols, Rows(page, cols)}
}

// squares names the squares a box touches, as "B2-H5".
func (g grid) squares(box model.Box) string {
	clamp := func(v float64, top int) int { return max(0, min(top-1, int(pynum.FloorDiv(v, g.cell)))) }
	x0, x1 := clamp(box.X, g.cols), clamp(box.X+math.Max(box.W-0.01, 0), g.cols)
	y0, y1 := clamp(box.Y, g.rows), clamp(box.Y+math.Max(box.H-0.01, 0), g.rows)
	return ColName(x0) + strconv.Itoa(y0+1) + "-" + ColName(x1) + strconv.Itoa(y1+1)
}

// Facts returns what the file records about a page, for the agent that draws the areas: the numbered parts, each
// with the squares it touches. A text frame's box is where the file puts the frame; drawn text may run past it.
func Facts(page *model.Page, cols int) pyjson.Object {
	g := gridOf(page, cols)
	numbered := model.Parts(page)
	held := map[string]bool{}
	parts := []any{}
	for _, p := range numbered {
		held[p.ID] = true
		d := pyjson.Object{{Key: "n", Value: p.N}, {Key: "type", Value: p.Type}, {Key: "squares", Value: g.squares(p.Box)}, {Key: "starts", Value: p.Starts}}
		if p.Paragraphs > 0 {
			d = append(d, pyjson.Member{Key: "paragraphs", Value: p.Paragraphs})
		}
		if p.Type == model.PartTable {
			for _, t := range page.Tables {
				if t.ID == p.ID {
					columns := 0
					for _, r := range t.Rows {
						columns = max(columns, len(r))
					}
					d = append(d, pyjson.Member{Key: "rows", Value: len(t.Rows)}, pyjson.Member{Key: "columns", Value: columns})
					break
				}
			}
		}
		parts = append(parts, d)
	}
	unnumbered, tied := 0, 0
	for _, s := range page.Shapes {
		if !held[s.ID] {
			unnumbered++
		}
	}
	for _, ln := range page.Lines {
		if ln.Connects[0] != "" && ln.Connects[1] != "" {
			tied++
		}
	}
	frames := []any{}
	for _, b := range page.PageNumberBoxes {
		frames = append(frames, g.squares(b))
	}
	return pyjson.Object{{Key: "cols", Value: cols}, {Key: "rows", Value: g.rows}, {Key: "parts", Value: parts},
		{Key: "shapes_without_a_number", Value: unnumbered},
		{Key: "lines", Value: pyjson.Object{{Key: "count", Value: len(page.Lines)}, {Key: "tied_at_both_ends", Value: tied}}},
		{Key: "page_number_frames", Value: frames}}
}

func or(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// listing writes a line for each of the page's things that keep lets through: numbered parts, shapes without a number, lines.
func listing(page *model.Page, cols int, keep func(box model.Box, text string) bool) []string {
	g := gridOf(page, cols)
	numbered := model.Parts(page)
	number, shapes, tables := map[string]int{}, map[string]*model.Shape{}, map[string]*model.Table{}
	for _, p := range numbered {
		number[p.ID] = p.N
	}
	for i := range page.Shapes {
		shapes[page.Shapes[i].ID] = &page.Shapes[i]
	}
	for i := range page.Tables {
		tables[page.Tables[i].ID] = &page.Tables[i]
	}
	name := func(id string) string { // how a line's end is told: the thing the file ties it to
		s, ok := shapes[id]
		if !ok {
			return "（ページにない図形）"
		}
		said := "「" + pytext.Flat(s.Text, 20) + "」"
		if s.Text == "" { // a drawing of several shapes: the text is often on another shape of its group
			said = "文字のない図形（" + or(s.Geometry, string(s.Kind)) + "）"
			var near []string
			for _, o := range page.Shapes {
				if s.Group != "" && o.Group == s.Group && o.Text != "" {
					near = append(near, pytext.Flat(o.Text, 20))
				}
			}
			if len(near) > 0 {
				said += "、同じグループ " + s.Group + " の文字「" + strings.Join(near[:min(3, len(near))], "」「") + "」"
			}
		}
		if n, ok := number[id]; ok {
			said = "部品 " + strconv.Itoa(n) + " " + said
		}
		return said + " " + g.squares(s.Box)
	}
	var out []string
	for _, p := range numbered {
		var texts []string
		for _, q := range page.Paragraphs {
			if q.Owner == p.ID {
				texts = append(texts, q.Text)
			}
		}
		text := or(strings.Join(texts, "\n"), p.Starts)
		if !keep(p.Box, text) {
			continue
		}
		line := "- 部品 " + strconv.Itoa(p.N) + " " + p.Type
		if p.Type == model.PartTable {
			line += " " + strconv.Itoa(len(tables[p.ID].Rows)) + " 行"
		}
		line += " " + g.squares(p.Box)
		if s, ok := shapes[p.ID]; ok && s.Group != "" {
			line += " グループ " + s.Group
		}
		if text != "" {
			line += " 「" + pytext.Flat(text, 40) + "」"
		}
		out = append(out, line)
	}
	for _, s := range page.Shapes {
		if _, ok := number[s.ID]; ok || !keep(s.Box, s.Text) {
			continue
		}
		line := "- 番号のない図形（"
		if s.Kind == model.KindPicture {
			line = "- 番号のない画像（"
		}
		line += or(s.Geometry, string(s.Kind)) + "） " + g.squares(s.Box)
		if s.Group != "" {
			line += " グループ " + s.Group
		}
		out = append(out, line)
	}
	for _, ln := range page.Lines {
		if !keep(ln.Box, "") {
			continue
		}
		end := func(k int) string {
			if ln.Connects[k] != "" {
				return name(ln.Connects[k])
			}
			return "結ばれていない端 " + g.squares(model.Box{X: ln.Ends[k].X, Y: ln.Ends[k].Y})
		}
		sign := "線"
		if ln.Dashed {
			sign = "点線"
		}
		switch {
		case ln.Arrow[0] && ln.Arrow[1]:
			sign += "、矢印は始点と終点"
		case ln.Arrow[0]:
			sign += "、矢印は始点"
		case ln.Arrow[1]:
			sign += "、矢印は終点"
		default:
			sign += "、矢印なし"
		}
		line := "- " + sign + ": " + end(0) + " から " + end(1) + " へ"
		if ln.Group != "" {
			line += " グループ " + ln.Group
		}
		out = append(out, line)
	}
	return out
}

// ErrRange says a range of squares was not written as one.
var ErrRange = errors.New("a range is written B2 or B2:H5, in the squares of grid.png")

// Range returns the box a range of squares names: "B2", "B2:H5" or "B2-H5", in either case.
func Range(page *model.Page, where string, cols int) (model.Box, error) {
	a, b, _ := strings.Cut(strings.ReplaceAll(strings.ToUpper(where), "-", ":"), ":")
	box, ok := SquareBox(a, or(b, a), page.Width/float64(cols))
	if !ok {
		return model.Box{}, ErrRange
	}
	return box, nil
}

// Look writes what the file holds in a range of squares: the parts, the shapes without a number, and the lines
// with what each end is tied to.
func Look(page *model.Page, where string, cols int) (string, error) {
	box, err := Range(page, where, cols)
	if err != nil {
		return "", err
	}
	out := listing(page, cols, func(o model.Box, _ string) bool {
		return o.X < box.X+box.W && box.X < o.X+math.Max(o.W, 1) && o.Y < box.Y+box.H && box.Y < o.Y+math.Max(o.H, 1)
	})
	if len(out) == 0 {
		out = []string{"- 何もない"}
	}
	return fmt.Sprintf("# %s にあるもの（マスは %d 列）\n", where, cols) + strings.Join(out, "\n") + "\n", nil
}

// Find writes where a text is: the parts that hold it, and the lines tied to them.
func Find(page *model.Page, word string, cols int) string {
	word = pytext.Bare(pytext.Unmarked(word))
	holds := func(text string) bool {
		return text != "" && strings.Contains(pytext.Bare(pytext.Unmarked(text)), word)
	}
	out := listing(page, cols, func(_ model.Box, text string) bool { return holds(text) })
	holders, groups := map[string]bool{}, map[string]bool{}
	for _, s := range page.Shapes {
		if holds(s.Text) {
			holders[s.ID] = true
			if s.Group != "" {
				groups[s.Group] = true
			}
		}
	}
	for _, s := range page.Shapes { // a line may be tied to another shape of the text's group
		if groups[s.Group] {
			holders[s.ID] = true
		}
	}
	tied := map[model.Box]bool{}
	for _, ln := range page.Lines {
		if ln.Connects[0] != "" && holders[ln.Connects[0]] || ln.Connects[1] != "" && holders[ln.Connects[1]] {
			tied[ln.Box] = true
		}
	}
	for _, l := range listing(page, cols, func(o model.Box, text string) bool { return text == "" && tied[o] }) {
		if strings.HasPrefix(l, "- 線") || strings.HasPrefix(l, "- 点線") {
			out = append(out, l)
		}
	}
	if len(out) == 0 {
		out = []string{"- 見つからない"}
	}
	return strings.Join(out, "\n") + "\n"
}
