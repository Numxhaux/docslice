package model

import (
	"sort"
	"strings"
)

// The types of a part.
const (
	PartTable   = "表"
	PartPicture = "画像"
	PartText    = "文字" // a frame that only holds text
	PartShape   = "図形" // a drawn shape with text
)

// Part is a numbered part of a page an agent can name when it draws areas: what the file records as one thing.
// A part is a table, a picture that stands alone, or a shape that holds text. Shapes without text, pictures inside
// a group and lines get no number; an area takes those in by where they lie.
type Part struct {
	N          int
	Type       string
	Box        Box
	ID         string // of the shape or table it stands for
	Paragraphs int
	Starts     string
}

// Parts returns the page's parts, numbered from 1 down the page and then across it.
func Parts(page *Page) []Part {
	var found []Part
	for _, s := range page.Shapes {
		switch {
		case s.Kind == KindPicture:
			if s.Group == "" { // a picture inside a group is part of a drawing
				found = append(found, Part{Type: PartPicture, Box: s.Box, ID: s.ID})
			}
		case s.Text != "" && s.FrameOnly:
			found = append(found, Part{Type: PartText, Box: s.Box, ID: s.ID})
		case s.Text != "":
			found = append(found, Part{Type: PartShape, Box: s.Box, ID: s.ID})
		}
	}
	for _, t := range page.Tables {
		found = append(found, Part{Type: PartTable, Box: t.Box, ID: t.ID})
	}
	sort.SliceStable(found, func(i, j int) bool {
		a, b := found[i].Box, found[j].Box
		return a.Y < b.Y || a.Y == b.Y && a.X < b.X
	})
	for i := range found {
		p := &found[i]
		p.N = i + 1
		for _, para := range page.Paragraphs {
			if para.Owner == p.ID {
				if p.Paragraphs == 0 {
					first, _, _ := strings.Cut(para.Text, "\n")
					p.Starts = firstRunes(first, 30)
				}
				p.Paragraphs++
			}
		}
		if p.Type == PartTable {
			p.Starts = ""
			for _, t := range page.Tables {
				if t.ID == p.ID {
					if len(t.Rows) > 0 {
						var cells []string
						for _, c := range t.Rows[0][:min(6, len(t.Rows[0]))] {
							cells = append(cells, firstRunes(c, 12))
						}
						p.Starts = strings.Join(cells, " / ")
					}
					break
				}
			}
		}
	}
	return found
}

func firstRunes(s string, n int) string {
	runes := []rune(s)
	if len(runes) > n {
		runes = runes[:n]
	}
	return string(runes)
}
