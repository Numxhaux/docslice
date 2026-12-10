// Command drawdump prints what the LibreOffice drawer hands over for each page of a file, and what the picture
// becomes when marked and cut, as JSON, for checks/draw_same.py to hold against the first implementation's.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"

	"github.com/marromugi/docslice/internal/canvas"
	"github.com/marromugi/docslice/internal/draw"
	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/read"
)

func sum(c *canvas.Canvas) map[string]any {
	h := sha256.Sum256(c.Px)
	return map[string]any{"w": c.W, "h": c.H, "scale": c.Scale, "sha": hex.EncodeToString(h[:])}
}

// marked makes every kind of mark; checks/draw_same.py makes the same ones.
func marked(pic *canvas.Canvas) (c *canvas.Canvas, around canvas.Color) {
	c = pic.Copy()
	w, h := c.Size()
	pt := func(x, y float64) model.Point { return model.Point{X: x, Y: y} }
	c.Fill(model.Box{X: 10.3, Y: 20.7, W: 50.5, H: 30.2}, canvas.Color{255, 0, 0})
	c.Frame(model.Box{X: w * 0.2, Y: h * 0.2, W: w * 0.3, H: h * 0.25}, canvas.Color{0, 120, 255}, 3, false)
	c.Frame(model.Box{X: w * 0.5, Y: h * 0.5, W: w * 0.33, H: h * 0.21}, canvas.Color{0, 160, 0}, 2.5, true)
	c.Line(pt(-50, -20), pt(w+40, h*0.7), canvas.Color{200, 0, 200}, 3, true)
	c.Line(pt(w*0.1, h*0.9), pt(w*0.1, h*0.1), canvas.Color{10, 10, 10}, 1.5, false)
	c.Arrow(pt(w*0.3, h*0.8), pt(w*0.77, h*0.31), canvas.Color{255, 128, 0}, 3, false)
	c.Arrow(pt(w*0.9, h*0.1), pt(w*1.2, h*0.4), canvas.Color{0, 0, 0}, 2, true)
	c.Text(w*0.4, h*0.1, "AB12?Z9 x", canvas.Color{0, 0, 0}, 2.0, &canvas.Color{255, 255, 0})
	c.Text(5.5, 5.5, "Q7", canvas.Color{255, 255, 255}, 1.0, nil)
	return c, pic.Around(model.Box{X: w * 0.2, Y: h * 0.2, W: w * 0.3, H: h * 0.25})
}

func run(path, png string) error {
	r, err := read.Open(path)
	if err != nil {
		return err
	}
	defer r.Close()
	count, err := r.Count()
	if err != nil {
		return err
	}
	d, err := draw.NewLibreOffice()
	if err != nil {
		return err
	}
	pages := []any{}
	for n := 1; n <= count; n++ {
		pic, err := d.Picture(path, n)
		if err != nil {
			return err
		}
		lines, err := d.TextLines(path, n)
		if err != nil {
			return err
		}
		m, around := marked(pic)
		w, h := pic.Size()
		cut := m.Crop(model.Box{X: w * 0.15, Y: h * 0.15, W: w * 0.5, H: h * 0.4})
		out := []any{}
		for _, l := range lines {
			out = append(out, []any{l.Box.X, l.Box.Y, l.Box.W, l.Box.H, l.Text})
		}
		pages = append(pages, map[string]any{"picture": sum(pic), "marked": sum(m), "cut": sum(cut), "margin": sum(cut.Margin(12.5, 20, canvas.Color{240, 240, 240})),
			"around": []int{int(around[0]), int(around[1]), int(around[2])}, "lines": out})
		if n == 1 {
			if err := m.Save(png); err != nil {
				return err
			}
		}
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	return enc.Encode(pages)
}

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: drawdump FILE.pptx PNG   (PNG: where to save the first page, marked)")
		os.Exit(2)
	}
	if err := run(os.Args[1], os.Args[2]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
