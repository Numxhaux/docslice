package steps

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/marromugi/docslice/internal/canvas"
	"github.com/marromugi/docslice/internal/draw"
	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/pyjson"
	"github.com/marromugi/docslice/internal/read"
	"github.com/marromugi/docslice/internal/sheetfacts"
	"github.com/marromugi/docslice/internal/slidefacts"
	"github.com/marromugi/docslice/internal/work"
)

var purple = canvas.Color{162, 28, 175}

// GridAsk is what the grid step is asked.
type GridAsk struct {
	File   string
	Work   work.Folder
	Pages  string // "3,5-8"; "" for all
	Cols   int    // of a slide's grid
	Hidden string // "" for as last said
	Draw   string // the drawer's name; "" for the usual one
}

// GridPage is what the grid step made of one page.
type GridPage struct {
	Number    int
	Files     []string // the files kept in the page's folder, in the order they are told
	ChartOnly bool     // a sheet that is a chart and nothing else: no areas to decide, nothing kept
	Sheet     bool
	Name      string // a sheet's name
	Hidden    bool
}

func isWorkbook(file string) bool {
	ext := strings.ToLower(filepath.Ext(file))
	return ext == ".xlsx" || ext == ".xlsm"
}

// Grid keeps, for each page asked for, the pictures and facts an agent decides the page's areas from. chosen is
// called once the pages are known, made after each page.
func Grid(ask GridAsk, chosen func(Chosen), made func(GridPage)) error {
	if ask.Hidden != "" {
		if err := ask.Work.SayHidden(ask.Hidden); err != nil {
			return err
		}
	}
	r, err := read.Open(ask.File)
	if err != nil {
		return err
	}
	defer r.Close()
	d, err := draw.New(ask.Draw, ask.File)
	if err != nil {
		return err
	}
	pages, err := choose(r, ask.Work, ask.Pages)
	if err != nil {
		return err
	}
	chosen(pages)
	for _, n := range pages.Pages {
		page, err := r.Page(n)
		if err != nil {
			return err
		}
		out := ask.Work.Page(n)
		if err := os.MkdirAll(out, 0o755); err != nil {
			return err
		}
		one := GridPage{Number: n}
		switch {
		case page.Cells == nil && isWorkbook(ask.File):
			one.ChartOnly = true
		case page.Cells != nil: // a sheet: areas are named by its own columns and rows
			one.Sheet, one.Name, one.Hidden = true, page.Name, page.Cells.Hidden
			pic, err := d.Picture(ask.File, n)
			if err != nil {
				return err
			}
			for _, p := range sheetfacts.Pictures(pic, page.Cells) {
				if err := p.Canvas.Save(filepath.Join(out, p.Name)); err != nil {
					return err
				}
				one.Files = append(one.Files, p.Name)
			}
			if err := os.WriteFile(filepath.Join(out, "facts.md"), []byte(sheetfacts.Facts(page)), 0o644); err != nil {
				return err
			}
			one.Files = append(one.Files, "facts.md")
		default:
			if one.Files, err = slideGrid(d, ask, page, out); err != nil {
				return err
			}
		}
		made(one)
	}
	return nil
}

func slideGrid(d draw.Drawer, ask GridAsk, page *model.Page, out string) ([]string, error) {
	pic, err := d.Picture(ask.File, page.Number)
	if err != nil {
		return nil, err
	}
	pictures := slidefacts.Pictures(pic, page.Width, page.Height, ask.Cols)
	white := canvas.White
	for _, part := range model.Parts(page) { // the numbered parts, on a picture of their own so the grid stays readable
		pic.Frame(part.Box, purple, 1.5, false)
		pic.Text(part.Box.X+2, part.Box.Y+2, strconv.Itoa(part.N), purple, 2, &white)
	}
	pictures = append(pictures, slidefacts.Picture{Name: "parts.png", Canvas: pic})
	var files []string
	names := []any{}
	for _, p := range pictures {
		if err := p.Canvas.Save(filepath.Join(out, p.Name)); err != nil {
			return nil, err
		}
		files, names = append(files, p.Name), append(names, p.Name)
	}
	facts := append(slidefacts.Facts(page, ask.Cols), pyjson.Member{Key: "pictures_of_the_page", Value: names})
	return append(files, "facts.json"), work.WriteJSON(filepath.Join(out, "facts.json"), facts)
}

func page(file string, number int) (*model.Page, error) {
	r, err := read.Open(file)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return r.Page(number)
}

// Look returns what the file holds in a range of a page: squares of a slide's grid, or cells of a sheet.
func Look(file string, number int, where string, cols int) (string, error) {
	p, err := page(file, number)
	if err != nil {
		return "", err
	}
	text, err := "", error(nil)
	if p.Cells == nil {
		text, err = slidefacts.Look(p, where, cols)
	} else {
		text, err = sheetfacts.Look(p, where)
	}
	if err == slidefacts.ErrRange || err == sheetfacts.ErrRange {
		return "", Refusal{err.Error()}
	}
	return text, err
}

// Find returns where a text is on a page.
func Find(file string, number int, word string, cols int) (string, error) {
	p, err := page(file, number)
	if err != nil {
		return "", err
	}
	if p.Cells == nil {
		return slidefacts.Find(p, word, cols), nil
	}
	return sheetfacts.Find(p, word), nil
}

var notNameSafe = regexp.MustCompile(`[^A-Za-z0-9]+`)

// Crop keeps the picture of one range, as large as the page's picture has it, for a closer look than grid.png
// gives, and returns its file.
func Crop(file string, folder work.Folder, number int, where string, cols int, drawer string) (string, error) {
	p, err := page(file, number)
	if err != nil {
		return "", err
	}
	d, err := draw.New(drawer, file)
	if err != nil {
		return "", err
	}
	out := folder.Page(number)
	if err := os.MkdirAll(out, 0o755); err != nil {
		return "", err
	}
	var cut *canvas.Canvas
	if p.Cells != nil {
		rng, err := sheetfacts.CellRange(where)
		if err != nil {
			return "", Refusal{err.Error()}
		}
		pic, err := d.Picture(file, number)
		if err != nil {
			return "", err
		}
		if cut, err = sheetfacts.Piece(pic, p.Cells, rng); err != nil {
			return "", err
		}
	} else {
		box, err := slidefacts.Range(p, where, cols)
		if err != nil {
			return "", Refusal{err.Error()}
		}
		if isWorkbook(file) {
			return "", refuse("sheet %d is a chart and nothing else: there is no range to cut", number)
		}
		pic, err := d.Picture(file, number)
		if err != nil {
			return "", err
		}
		cut = slidefacts.Pictures(pic, p.Width, p.Height, cols)[0].Canvas.Crop(box)
	}
	path := filepath.Join(out, "crop_"+notNameSafe.ReplaceAllString(strings.ToUpper(where), "-")+".png")
	return path, cut.Save(path)
}
