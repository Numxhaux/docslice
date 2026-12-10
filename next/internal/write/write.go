// Package write writes a placement as Markdown. Text and tables are the file's; a figure is a picture and nothing else.
package write

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/marromugi/docslice/internal/kinds"
	"github.com/marromugi/docslice/internal/place"
	"github.com/marromugi/docslice/internal/pytext"
)

// PictureName names the file of an area's picture.
func PictureName(a *place.Area) string { return fmt.Sprintf("area_%d.png", a.N) }

// RedrawName names the file of an area's flow drawn again.
func RedrawName(a *place.Area) string { return fmt.Sprintf("flow_%d.svg", a.N) }

// NeedsPicture reports whether the area is written with its picture.
func NeedsPicture(a *place.Area) bool { return a.Has(kinds.Picture) }

// NeedsRedraw reports whether the area's flow is drawn again.
func NeedsRedraw(a *place.Area) bool { return a.Has(kinds.Redraw) && a.Flow != nil }

func table(rows [][]string) []string {
	width := 0
	for _, r := range rows {
		width = max(width, len(r))
	}
	row := func(r []string) string {
		cells := make([]string, width)
		for i, c := range r {
			cells[i] = strings.ReplaceAll(strings.ReplaceAll(c, "\n", " "), "|", "／")
		}
		return "| " + strings.Join(cells, " | ") + " |"
	}
	out := []string{row(rows[0]), "|" + strings.Repeat(" --- |", width)}
	for _, r := range rows[1:] {
		out = append(out, row(r))
	}
	return out
}

var numbered = regexp.MustCompile(`^\(?[0-9]+[.)]$`)

func items(its []*place.Item) []string {
	var out []string
	listing := false
	for _, it := range its {
		if it.Kind == place.Table {
			if len(it.Rows) > 0 {
				out = append(append(append(out, ""), table(it.Rows)...), "")
			}
			listing = false
			continue
		}
		text := strings.ReplaceAll(it.Text, "\n", "  \n")
		if it.Kind == place.Paragraph && (it.Marker != "" || it.Level != 0) {
			lead := "- "
			if numbered.MatchString(it.Marker) {
				lead = it.Marker + " "
			}
			if !listing {
				out = append(out, "")
			}
			indent := strings.Repeat("  ", it.Level)
			out = append(out, indent+lead+strings.ReplaceAll(text, "\n", "\n"+indent+"  "))
			listing = true
		} else {
			out = append(out, "", text)
			listing = false
		}
	}
	return out
}

// heading writes a title's first paragraph as a heading; what follows it as it is.
func heading(its []*place.Item) []string {
	for k, it := range its {
		if it.Kind != place.Table && pytext.Strip(it.Text) != "" {
			out := append(items(its[:k]), "", "# "+pytext.JoinLines(pytext.Strip(it.Text), " "), "")
			return append(out, items(its[k+1:])...)
		}
	}
	return items(its)
}

func bare(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '|' || r == '／' {
			return -1
		}
		return r
	}, pytext.Bare(s))
}

// NotFound returns what should be in the Markdown and is not: each paragraph and table cell of the areas written
// as text, and of no area.
func NotFound(p *place.Placement, text string) []place.Missing {
	flat := bare(text)
	var kept []*place.Item
	for _, a := range p.Areas {
		if !(a.LeftOut || a.Omitted || a.Box == nil || !a.AsText()) {
			kept = append(kept, a.Items...)
		}
	}
	if !p.LooseOmitted {
		kept = append(kept, p.Loose...)
	}
	var out []place.Missing
	for _, it := range kept {
		texts := []string{it.Text}
		if it.Kind == place.Table {
			texts = nil
			for _, row := range it.Rows {
				texts = append(texts, row...)
			}
		}
		for _, t := range texts {
			if b := bare(t); b != "" && !strings.Contains(flat, b) {
				out = append(out, place.Missing{Text: t, Box: it.Box})
			}
		}
	}
	return out
}

// Block is the Markdown of one area, under its number, or of what lies in no area, under "loose".
type Block struct{ Key, Markdown string }

var blankLines = regexp.MustCompile(`\n{3,}`)

func tidy(md []string) string {
	return strings.Trim(blankLines.ReplaceAllString(strings.Join(md, "\n"), "\n\n"), "\n")
}

// Blocks returns each area's text, then what lies in no area.
func Blocks(p *place.Placement) []Block {
	var out []Block
	add := func(key string, md []string) {
		if s := tidy(md); s != "" {
			out = append(out, Block{key, s})
		}
	}
	for _, a := range p.Areas {
		if a.LeftOut || a.Omitted {
			continue
		}
		var md []string
		if a.Box == nil {
			md = []string{"（何も入らなかった）"}
		}
		for _, part := range a.Parts() {
			switch {
			case a.Box == nil:
			case part == kinds.Picture:
				md = append(md, "", "!["+a.Label+"]("+PictureName(a)+")")
			case part == kinds.Redraw && a.Flow != nil:
				md = append(md, "", "!["+a.Label+"（読み取った構造から描いた図）]("+RedrawName(a)+")")
			case (part == kinds.FlowAsRead || part == kinds.Steps || part == kinds.Mermaid) && a.Flow != nil:
				md = append(append(md, ""), a.Flow.Lines...)
			case part == kinds.Words && a.Kind == kinds.Title:
				md = append(md, heading(a.Items)...)
			case part == kinds.Words:
				md = append(md, items(a.Items)...)
			}
		}
		add(strconv.Itoa(a.N), md)
	}
	if (len(p.Loose) > 0 || len(p.LooseParts) > 0) && !p.LooseOmitted {
		// no heading: the doubt says they are there, and shapes without text have nothing to write
		if md := items(p.Loose); len(md) > 0 {
			add("loose", append([]string{"<!-- どの領域にも入らなかったもの -->"}, md...))
		}
	}
	return out
}

// Markdown returns the page as one text.
func Markdown(p *place.Placement) string {
	blocks := Blocks(p)
	texts := make([]string, len(blocks))
	for i, b := range blocks {
		texts[i] = b.Markdown
	}
	return strings.Join(texts, "\n\n") + "\n"
}
