// Package slidefacts is what an agent decides a slide's areas from: the slide under a lettered grid, the file's
// facts, and two ways to check a fact (look at a range of squares, find a text). Facts only: nothing here decides.
package slidefacts

import (
	"fmt"
	"math"
	"regexp"
	"strconv"

	"github.com/marromugi/docslice/internal/canvas"
	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/pynum"
)

var blue = canvas.Color{37, 99, 235}

// ColName names a column of squares, counted from 0: A to Z, then AA to AZ.
func ColName(i int) string {
	if i < 26 {
		return string(rune('A' + i))
	}
	return "A" + string(rune('A'+i-26))
}

func colIndex(s string) int {
	if len(s) == 1 {
		return int(s[0]) - 'A'
	}
	return 26 + int(s[1]) - 'A'
}

var square = regexp.MustCompile(`^(A?[A-Z])([0-9]+)$`)

// SquareBox returns the box two squares span, both included, and whether both names are squares'. Squares are
// named column then row: A1, B3, ... Z9, AA1. cell is the side of a square.
func SquareBox(a, b string, cell float64) (model.Box, bool) {
	var xs, ys [2]int
	for i, name := range []string{a, b} {
		m := square.FindStringSubmatch(name)
		if m == nil {
			return model.Box{}, false
		}
		row, err := strconv.Atoi(m[2])
		if err != nil {
			return model.Box{}, false
		}
		xs[i], ys[i] = colIndex(m[1]), row-1
	}
	x0, x1, y0, y1 := min(xs[0], xs[1]), max(xs[0], xs[1]), min(ys[0], ys[1]), max(ys[0], ys[1])
	return model.Box{X: float64(float64(x0) * cell), Y: float64(float64(y0) * cell), W: float64(float64(x1-x0+1) * cell), H: float64(float64(y1-y0+1) * cell)}, true
}

// Rows returns how many rows of squares a page has when its width is cut into cols columns.
func Rows(page *model.Page, cols int) int {
	return pynum.CeilDiv(page.Height, page.Width/float64(cols))
}

// Picture is a picture to keep, and the name of its file.
type Picture struct {
	Name   string
	Canvas *canvas.Canvas
}

// Pictures returns the page under the grid, and a tall page also in pieces so the names stay readable.
func Pictures(pic *canvas.Canvas, width, height float64, cols int) []Picture {
	cell := width / float64(cols)
	rows := pynum.CeilDiv(height, cell)
	g := pic.Copy()
	for i := 1; i < cols; i++ {
		g.Fill(model.Box{X: float64(float64(i) * cell), Y: 0, W: 1, H: height}, blue)
	}
	for j := 1; j < rows; j++ {
		g.Fill(model.Box{X: 0, Y: float64(float64(j) * cell), W: width, H: 1}, blue)
	}
	dot := math.Max(1, pynum.Round(cell/70, 1))
	white := canvas.White
	for i := 0; i < cols; i++ {
		for j := 0; j < rows; j++ {
			g.Text(float64(float64(i)*cell)+float64(3*dot), float64(float64(j)*cell)+float64(3*dot), ColName(i)+strconv.Itoa(j+1), blue, dot, &white)
		}
	}
	out := []Picture{{"grid.png", g}}
	if height > 1.4*width {
		bands := pynum.CeilDiv(height, 1.2*width)
		step := float64((rows+bands-1)/bands) * cell
		for k := 0; k < bands; k++ {
			top := float64(float64(k) * step)
			out = append(out, Picture{fmt.Sprintf("grid_%d.png", k+1), g.Crop(model.Box{X: 0, Y: top, W: width, H: math.Min(step, height-top)})})
		}
	}
	return out
}
