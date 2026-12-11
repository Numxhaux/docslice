// Package marks is how areas and a person's boxes are marked on a page's picture: one color for each kind, the same
// in areas.png, drawn.png and areas.html. An area is a thin frame with its number in the kind's color, and "?" after
// the number when a doubt is left on it. A person's box is a thick frame with its letter in white on the kind's
// color; a box the person left without a kind is dashed, and a box over what is not to be written is gray. A box
// that is a note on another box or area has a solid arrow to it in its own color; one to be written apart and
// referred to from it, a dashed arrow.
package marks

import (
	"strconv"

	"github.com/marromugi/docslice/internal/canvas"
	"github.com/marromugi/docslice/internal/model"
)

// What a person's box can be besides an area's kind.
const (
	Unsure = "?"    // its kind is left open
	Omit   = "omit" // it lies over what need not be written at all
)

// Colors are the colors of the kinds, as HTML writes them.
var Colors = map[string]string{"title": "#DC2626", "text": "#2563EB", "table": "#059669", "form": "#0891B2", "figure": "#9333EA", "flow": "#EA580C",
	"image": "#DB2777", "note": "#CA8A04", "other": "#4B5563", Omit: "#94A3B8", Unsure: "#111827"}

var white = canvas.Color{255, 255, 255}

// Color returns the color of a kind; of a word that is no kind, the color of "other".
func Color(kind string) canvas.Color {
	h, ok := Colors[kind]
	if !ok {
		h = Colors["other"]
	}
	var c canvas.Color
	for i := range c {
		v, _ := strconv.ParseUint(h[1+2*i:3+2*i], 16, 8)
		c[i] = uint8(v)
	}
	return c
}

// Area marks an area. box is the area's box padded as it is to be framed.
func Area(c *canvas.Canvas, box model.Box, n int, kind string, doubtful bool) {
	color, name := Color(kind), strconv.Itoa(n)
	if doubtful {
		name += "?"
	}
	c.Frame(box, color, 3, false)
	c.Text(box.X+3, box.Y+3, name, color, 2, &white)
}

// Person marks a box a person drew.
func Person(c *canvas.Canvas, box model.Box, letter, kind string) {
	color := Color(kind)
	c.Frame(box, color, 6, kind == Unsure)
	c.Text(box.X+4, box.Y+4, letter, white, 3, &color)
}

// Link draws an arrow from a person's box to the box or area it is a note on (solid) or is referred to from (dashed).
func Link(c *canvas.Canvas, start, end model.Point, kind string, refer bool) {
	c.Arrow(start, end, Color(kind), 4, refer)
}
