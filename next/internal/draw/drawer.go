// Package draw makes a page's picture. The rest of the program asks a Drawer and does not care which one answers.
package draw

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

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
	// Undrawn returns how many charts of the page the picture leaves as marked holes.
	Undrawn(path string, number int) (int, error)
	// ChartPicture returns the file of a picture of a page that is a chart and nothing else; "" when there is none.
	ChartPicture(path string, number int) (string, error)
}

// drawers are the drawers by the names they are asked for.
var drawers = map[string]func() (Drawer, error){
	"libreoffice": func() (Drawer, error) { return NewLibreOffice() },
	"own":         func() (Drawer, error) { return NewOwn() },
}

// Names are the names a drawer can be asked for by, in the order they are listed.
var Names = []string{"libreoffice", "own"}

// New returns the drawer of the name; of an empty name, the one $DOCSLICE_DRAW names, else the one for the file's
// format. LibreOffice's pages of a sheet do not map to the sheet's cells, so a sheet is drawn by Own.
func New(name, path string) (Drawer, error) {
	if name == "" {
		name = os.Getenv("DOCSLICE_DRAW")
	}
	if name == "" {
		name = "libreoffice"
		if ext := strings.ToLower(filepath.Ext(path)); ext == ".xlsx" || ext == ".xlsm" {
			name = "own"
		}
	}
	make, ok := drawers[name]
	if !ok {
		return nil, fmt.Errorf("unknown drawer '%s'; one of: %s", name, strings.Join(Names, ", "))
	}
	return make()
}
