// Package read gives a file's pages as materials. Nothing outside it and ooxml opens the file's XML for them.
package read

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/marromugi/docslice/internal/model"
)

// Reader reads one opened file.
type Reader interface {
	// Count returns how many pages (slides or sheets) the file has.
	Count() (int, error)
	// Page returns the materials of a page, counted from 1.
	Page(number int) (*model.Page, error)
	// Titles returns what each page is called in the document; nil for a format whose pages have no names.
	Titles() ([]string, error)
	// Hidden returns the numbers of the pages the file does not show.
	Hidden() ([]int, error)
	// Image returns the bytes of an image file, by the name Shape.Image gives, and whether the file has it.
	Image(name string) ([]byte, bool, error)
	// Close closes the file.
	Close() error
}

// NoPage is asked for a page the file does not have.
type NoPage struct {
	Kind          string // "slide" or "sheet"
	Number, Count int
}

func (e NoPage) Error() string {
	return fmt.Sprintf("no %s %d: the file has %d", e.Kind, e.Number, e.Count)
}

// Open opens a file with the reader of its format.
func Open(path string) (Reader, error) {
	switch ext := strings.ToLower(filepath.Ext(path)); ext {
	case ".pptx":
		return openPptx(path)
	case ".xlsx", ".xlsm":
		return openXlsx(path)
	default:
		if ext == "" {
			ext = fmt.Sprintf("%q", path)
		}
		return nil, fmt.Errorf("no reader for %s; one of: .pptx, .xlsx, .xlsm", ext)
	}
}
