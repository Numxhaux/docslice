// Command owndump has the own drawer draw every sheet of a workbook and prints what it hands over, as JSON, for
// checks/own_same.py to hold against the first implementation's.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/marromugi/docslice/internal/draw"
	"github.com/marromugi/docslice/internal/read"
)

func run(path string, pictures bool) error {
	r, err := read.Open(path)
	if err != nil {
		return err
	}
	defer r.Close()
	count, err := r.Count()
	if err != nil {
		return err
	}
	d, err := draw.NewOwn()
	if err != nil {
		return err
	}
	pages := []any{}
	for n := 1; n <= count; n++ {
		page, err := r.Page(n)
		if err != nil {
			return err
		}
		if page.Cells == nil {
			file, err := d.ChartPicture(path, n)
			if err != nil {
				return err
			}
			pages = append(pages, map[string]any{"chart": filepath.Base(file)})
			continue
		}
		holes, err := d.Undrawn(path, n)
		if err != nil {
			return fmt.Errorf("sheet %d: %w", n, err)
		}
		out := map[string]any{"holes": holes}
		if pictures {
			pic, err := d.Picture(path, n)
			if err != nil {
				return err
			}
			lines, err := d.TextLines(path, n)
			if err != nil {
				return err
			}
			sum := sha256.Sum256(pic.Px)
			texts := []any{}
			for _, l := range lines {
				texts = append(texts, []any{l.Box.X, l.Box.Y, l.Box.W, l.Box.H, l.Text})
			}
			out["picture"] = map[string]any{"w": pic.W, "h": pic.H, "scale": pic.Scale, "sha": hex.EncodeToString(sum[:])}
			out["lines"] = texts
		}
		pages = append(pages, out)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	return enc.Encode(pages)
}

func main() {
	if len(os.Args) < 2 || len(os.Args) > 3 || len(os.Args) == 3 && os.Args[2] != "pictures" {
		fmt.Fprintln(os.Stderr, "usage: owndump FILE.xlsx [pictures]   (pictures: also the picture and text lines of each sheet)")
		os.Exit(2)
	}
	if err := run(os.Args[1], len(os.Args) == 3); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
