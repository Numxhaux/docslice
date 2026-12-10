// Package draw makes a page's picture. The rest of the program asks a Drawer and does not care which one answers.
package draw

import (
	"github.com/marromugi/docslice/internal/canvas"
	"github.com/marromugi/docslice/internal/model"
)

// TextLine is a line of text as it is drawn on the page.
type TextLine struct {
	Box  model.Box
	Text string
}

// Drawer draws the pages of a file.
type Drawer interface {
	// Picture returns the picture of a whole page, counted from 1.
	Picture(path string, number int) (*canvas.Canvas, error)
	// TextLines returns where each line of text is drawn on the page.
	TextLines(path string, number int) ([]TextLine, error)
}
