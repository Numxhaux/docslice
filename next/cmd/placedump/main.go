// Command placedump places pages of a file in the areas given for them, many in one run, and writes each placement
// as JSON for checks/place_same.py to hold against the first implementation's.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/marromugi/docslice/internal/doubt"
	"github.com/marromugi/docslice/internal/draw"
	"github.com/marromugi/docslice/internal/flow"
	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/place"
	"github.com/marromugi/docslice/internal/pyjson"
	"github.com/marromugi/docslice/internal/read"
	"github.com/marromugi/docslice/internal/sheetplace"
	"github.com/marromugi/docslice/internal/write"
)

type asked struct {
	Page    int             `json:"page"`
	Hint    json.RawMessage `json:"hint"`
	Charts  int             `json:"charts"`
	Answers json.RawMessage `json:"answers"`
	Forms   map[string]any  `json:"forms"`
}

type box [4]float64

func b(m model.Box) box { return box{m.X, m.Y, m.W, m.H} }

func boxes(ms []model.Box) []box {
	out := make([]box, len(ms))
	for i, m := range ms {
		out[i] = b(m)
	}
	return out
}

func items(its []*place.Item) []map[string]any {
	out := []map[string]any{}
	for _, it := range its {
		d := map[string]any{"kind": it.Kind, "box": b(it.Box), "text": it.Text, "level": it.Level, "marker": it.Marker, "rows": it.Rows, "drawn": it.Drawn, "source": nil, "seq": nil}
		if it.Source != nil {
			d["source"] = []any{it.Source.Owner, it.Source.At}
		}
		if it.Seq != nil {
			d["seq"] = it.Seq
		}
		out = append(out, d)
	}
	return out
}

func placement(p *place.Placement) map[string]any {
	areas := []map[string]any{}
	for _, a := range p.Areas {
		members := []string{}
		for _, s := range a.Members {
			members = append(members, s.ID)
		}
		blanked := [][]box{}
		for _, bs := range a.Blanked {
			blanked = append(blanked, boxes(bs))
		}
		d := map[string]any{"n": a.N, "hint": b(a.Hint), "kind": a.Kind, "label": a.Label, "items": items(a.Items), "boxes": boxes(a.Boxes),
			"shapes": a.Shapes, "pictures": a.Pictures, "links": a.Links, "box": nil, "form": a.Form, "forms": a.Forms, "left_out": a.LeftOut,
			"omitted": a.Omitted, "cut": boxes(a.Cut), "members": members, "blanked": blanked, "parts": a.Parts()}
		d["flow"] = flowOf(a.Flow)
		if a.Box != nil {
			d["box"] = b(*a.Box)
		}
		areas = append(areas, d)
	}
	t := p.Text
	loose := []box{}
	for _, l := range p.LooseParts {
		loose = append(loose, b(l.Box))
	}
	blocks := [][2]string{}
	for _, bl := range write.Blocks(p) {
		blocks = append(blocks, [2]string{bl.Key, bl.Markdown})
	}
	return map[string]any{"areas": areas, "doubts": doubts(p.Doubts), "loose": items(p.Loose), "loose_parts": loose, "settled": p.Settled, "loose_omitted": p.LooseOmitted,
		"answers_not_applied": p.AnswersNotApplied, "refusals": p.Refusals, "blocks": blocks, "markdown": write.Markdown(p),
		"text": map[string]int{"paragraphs": t.Paragraphs, "written": t.Written, "in_figures": t.InFigures, "in_no_area": t.InNoArea, "omitted": t.Omitted,
			"not_found_in_the_document": t.NotFound, "not_matched_to_the_picture": t.NotMatched, "drawn_lines_not_in_the_file": t.DrawnNotInFile,
			"written_by_answers_not_in_the_file": t.WrittenByAnswers}}
}

func flowOf(f *flow.Flow) any {
	if f == nil {
		return nil
	}
	var structure any
	if err := json.Unmarshal([]byte(pyjson.Dump(f.Structure)), &structure); err != nil {
		panic(err)
	}
	return map[string]any{"lines": f.Lines, "steps": f.Steps, "by_position": f.ByPosition, "unsettled": f.Unsettled, "boxes": boxes(f.Boxes),
		"applied": f.Applied, "refused": f.Refused, "other_unsettled": f.OtherUnsettled, "other_boxes": boxes(f.OtherBoxes), "not_in_file": f.NotInFile,
		"structure": structure}
}

func span(s model.Span) [4]int { return [4]int{s.R1, s.C1, s.R2, s.C2} }

func sheet(p *sheetplace.Placement) map[string]any {
	areas := []map[string]any{}
	for _, a := range p.Areas {
		cells, parts := [][]any{}, []string{}
		for _, k := range a.Cells.Keys() {
			v, _ := a.Cells.Get(k)
			cells = append(cells, []any{k.Row, k.Col, v})
		}
		for _, q := range a.Parts {
			if q.Shape != nil {
				parts = append(parts, q.Shape.ID)
			} else {
				parts = append(parts, q.Line.ID)
			}
		}
		f := a.Facts()
		var as any
		if a.WrittenAs != "" {
			as = a.WrittenAs
		}
		areas = append(areas, map[string]any{"n": a.N, "kind": a.Kind, "label": a.Label, "said": span(a.Said), "rng": span(a.Range), "box": b(a.Box), "cells": cells,
			"parts": parts, "omitted": a.Omitted, "pictured": a.Pictured, "written_as": as, "shown_too": a.ShownToo, "ruled": a.Ruled, "flow": flowOf(a.Flow),
			"facts": map[string]any{"range": f.Range, "cells": f.Cells, "written_as": as, "ruled_cells": f.RuledCells, "shapes": f.Shapes, "pictures": f.Pictures, "lines": f.Lines}})
	}
	blocks := [][2]string{}
	for _, bl := range p.Blocks {
		blocks = append(blocks, [2]string{bl.Key, bl.Markdown})
	}
	t := p.Text
	return map[string]any{"areas": areas, "doubts": doubts(p.Doubts), "settled": p.Settled, "answers_not_applied": p.AnswersNotApplied, "refusals": p.Refusals,
		"blocks": blocks, "markdown": p.Markdown,
		"text": map[string]int{"cells": t.Cells, "written": t.Written, "hidden_under_a_merged_cell": t.HiddenUnderMerged, "in_no_area": t.InNoArea, "omitted": t.Omitted,
			"cells_not_found_in_the_document": t.CellsNotFound, "shape_texts": t.ShapeTexts, "shape_texts_only_in_a_picture": t.ShapeTextsOnlyInPicture,
			"shape_texts_not_found_in_the_document": t.ShapeTextsNotFound, "shapes_in_no_area": t.ShapesInNoArea}}
}

func doubts(all []doubt.Doubt) []map[string]any {
	doubts := []map[string]any{}
	for _, dd := range all {
		more := map[string]any{}
		for _, m := range dd.More {
			more[m.Key] = m.Value
		}
		if q := dd.Ask; q != nil {
			marks, options := [][2]any{}, []map[string]string{}
			for _, m := range q.Marks {
				if m.Box != nil {
					marks = append(marks, [2]any{m.Name, b(*m.Box)})
				} else {
					marks = append(marks, [2]any{m.Name, [2]float64{m.Point.X, m.Point.Y}})
				}
			}
			for _, o := range q.Options {
				options = append(options, map[string]string{"says": o.Says, "value": o.Value})
			}
			pairs := func(o pyjson.Object) map[string]any {
				out := map[string]any{}
				for _, m := range o {
					out[m.Key] = m.Value
				}
				return out
			}
			more = map[string]any{"within": dd.Within, "marks": marks, "texts": pairs(q.Texts), "lines": pairs(q.Lines), "options": options, "write": q.Write}
		}
		ns := dd.Areas
		if ns == nil {
			ns = []int{}
		}
		doubts = append(doubts, map[string]any{"id": dd.ID, "what": dd.What, "areas": ns, "boxes": boxes(dd.Boxes), "more": more, "choices": dd.Choices()})
	}
	return doubts
}

func run(file, cases string) error {
	data, err := os.ReadFile(cases)
	if err != nil {
		return err
	}
	var all []asked
	if err := json.Unmarshal(data, &all); err != nil {
		return err
	}
	r, err := read.Open(file)
	if err != nil {
		return err
	}
	defer r.Close()
	d, err := draw.New("", file)
	if err != nil {
		return err
	}
	pages, lines := map[int]*model.Page{}, map[int][]draw.TextLine{}
	out := []map[string]any{}
	for _, c := range all {
		if pages[c.Page] == nil {
			if pages[c.Page], err = r.Page(c.Page); err != nil {
				return err
			}
			if pages[c.Page].Cells == nil {
				if lines[c.Page], err = d.TextLines(file, c.Page); err != nil {
					return err
				}
			}
		}
		answers, err := doubt.ParseAnswers(c.Answers)
		if err != nil {
			return err
		}
		forms := map[string][]string{}
		for kind, said := range c.Forms {
			switch v := said.(type) {
			case string:
				forms[kind] = strings.Split(v, ",")
			case []any:
				for _, w := range v {
					if s, ok := w.(string); ok {
						forms[kind] = append(forms[kind], s)
					}
				}
			}
		}
		if pages[c.Page].Cells != nil {
			var hint sheetplace.Hint
			if err := json.Unmarshal(c.Hint, &hint); err != nil {
				return err
			}
			out = append(out, sheet(sheetplace.Place(pages[c.Page], hint, answers, c.Charts, forms)))
			continue
		}
		var hint place.Hint
		if err := json.Unmarshal(c.Hint, &hint); err != nil {
			return err
		}
		p := place.Put(pages[c.Page], lines[c.Page], hint, answers, forms)
		p.Close(write.NotFound(p, write.Markdown(p)))
		out = append(out, placement(p))
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	return enc.Encode(out)
}

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: placedump FILE CASES.json")
		os.Exit(2)
	}
	if err := run(os.Args[1], os.Args[2]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
