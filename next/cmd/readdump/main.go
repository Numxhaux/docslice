// Command readdump prints what the readers hand over for a file, as JSON, for checks/read_same.py to hold against
// the first implementation's.
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/read"
)

func box(b model.Box) []float64 { return []float64{b.X, b.Y, b.W, b.H} }

func boxes(bs []model.Box) [][]float64 {
	out := [][]float64{}
	for _, b := range bs {
		out = append(out, box(b))
	}
	return out
}

// absent writes "" as null: the fields that take it are those the file may give no value for.
func absent(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func page(pg *model.Page) map[string]any {
	out := map[string]any{"number": pg.Number, "width": pg.Width, "height": pg.Height, "name": pg.Name,
		"page_number_boxes": boxes(pg.PageNumberBoxes), "backdrop": boxes(pg.Backdrop), "cells": nil}
	paragraphs := []any{}
	for _, p := range pg.Paragraphs {
		paragraphs = append(paragraphs, map[string]any{"frame": box(p.Frame), "text": p.Text, "level": p.Level, "owner": absent(p.Owner)})
	}
	tables := []any{}
	for _, t := range pg.Tables {
		rows := [][]string{}
		for _, r := range t.Rows {
			rows = append(rows, r)
		}
		tables = append(tables, map[string]any{"box": box(t.Box), "rows": rows, "id": absent(t.ID)})
	}
	shapes := []any{}
	for _, s := range pg.Shapes {
		var turned any
		if s.Turned != nil {
			turned = box(*s.Turned)
		}
		shapes = append(shapes, map[string]any{"id": absent(s.ID), "box": box(s.Box), "kind": string(s.Kind), "text": s.Text, "geometry": absent(s.Geometry),
			"frame_only": s.FrameOnly, "group": absent(s.Group), "image": absent(s.Image), "shows": absent(s.Shows), "turned": turned})
	}
	lines := []any{}
	for _, l := range pg.Lines {
		path := [][]float64{}
		for _, p := range l.Path {
			path = append(path, []float64{p.X, p.Y})
		}
		lines = append(lines, map[string]any{"id": absent(l.ID), "box": box(l.Box), "ends": [][]float64{{l.Ends[0].X, l.Ends[0].Y}, {l.Ends[1].X, l.Ends[1].Y}},
			"path": path, "connects": []any{absent(l.Connects[0]), absent(l.Connects[1])}, "dashed": l.Dashed, "arrow": l.Arrow, "group": absent(l.Group)})
	}
	texts := []any{}
	for _, t := range pg.BackdropTexts {
		texts = append(texts, []any{box(t.Box), t.Text})
	}
	out["paragraphs"], out["tables"], out["shapes"], out["lines"], out["backdrop_texts"] = paragraphs, tables, shapes, lines, texts
	if c := pg.Cells; c != nil {
		text, border, merged := []any{}, []any{}, []any{}
		for _, k := range c.Text.Keys() {
			v, _ := c.Text.Get(k)
			text = append(text, []any{k.Row, k.Col, v})
		}
		for _, k := range c.Border.Keys() {
			v, _ := c.Border.Get(k)
			sides := map[string]string{}
			for _, side := range []string{"left", "right", "top", "bottom"} {
				if v.Of(side) != "" {
					sides[side] = v.Of(side)
				}
			}
			border = append(border, []any{k.Row, k.Col, sides})
		}
		for _, k := range c.Merged.Keys() {
			v, _ := c.Merged.Get(k)
			merged = append(merged, []int{k.Row, k.Col, v.Row, v.Col})
		}
		out["cells"] = map[string]any{"name": c.Name, "text": text, "border": border, "merged": merged, "xs": c.Xs, "ys": c.Ys, "hidden": c.Hidden}
	}
	return out
}

func run(path string) error {
	r, err := read.Open(path)
	if err != nil {
		return err
	}
	defer r.Close()
	count, err := r.Count()
	if err != nil {
		return err
	}
	titles, err := r.Titles()
	if err != nil {
		return err
	}
	hidden, err := r.Hidden()
	if err != nil {
		return err
	}
	if hidden == nil {
		hidden = []int{}
	}
	pages := []any{}
	for n := 1; n <= count; n++ {
		pg, err := r.Page(n)
		if err != nil {
			pages = append(pages, map[string]any{"error": err.Error()})
			continue
		}
		pages = append(pages, page(pg))
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	return enc.Encode(map[string]any{"count": count, "titles": titles, "hidden": hidden, "pages": pages})
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: readdump FILE")
		os.Exit(2)
	}
	if err := run(os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
