// Package sheetplace puts a sheet's cells and the things over them into the areas an agent named, and writes them
// as Markdown.
//
// An area is a range of cells, both ends included: {"range": "A3:N85", "kind": "table", "label": "..."}. On the
// picture only some columns and rows carry a name; a name stands for the band up to the next named one, and an
// area's end runs to the end of its band unless another area was said to be there.
//
// What goes into an area: each cell with text, and each shape, picture or line over the cells, by its centre. A
// merged cell is one thing: it goes to the area that holds most of it, and the area then reaches to its ends. Where
// areas overlap, the smallest takes it.
//
// Written without a heading per area. Cells keep the file's rows and columns, columns with no text left out; with
// merged cells the table is an HTML table, so the spans are exact. An area with one cell in every row and no cell
// ruled on all four sides is written as lines, whatever its kind. A shape's text is written apart from the cells, as
// a quote at the end of the sheet; where a line runs from the shape to a cell, the cell gets a footnote mark and the
// text is the footnote. An area called 図 or 画像, and any area a picture lies in, is shown as a picture; the text of
// its shapes is then not written out. Cells and shapes in no area are written at the end.
package sheetplace

import (
	"encoding/json"
	"strings"

	"github.com/marromugi/docslice/internal/doubt"
	"github.com/marromugi/docslice/internal/flow"
	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/sheetfacts"
)

// Part is a shape or a line over the cells.
type Part struct {
	Shape *model.Shape
	Line  *model.Line
}

// Box returns where the part lies.
func (p Part) Box() model.Box {
	if p.Shape != nil {
		return p.Shape.Box
	}
	return p.Line.Box
}

func (p Part) isShape() bool   { return p.Shape != nil && p.Shape.Kind == model.KindShape }
func (p Part) isPicture() bool { return p.Shape != nil && p.Shape.Kind == model.KindPicture }

// How an area's cells are written.
const (
	AsLines = "lines"
	AsTable = "table"
)

// Area is an area an agent named, with what landed in it.
type Area struct {
	N         int
	Kind      string
	Label     string
	Said      model.Span // the range as the agent wrote it
	Range     model.Span // the range it stands for
	Box       model.Box
	Cells     model.ByCell[string]
	Parts     []Part // shapes and lines over the cells
	Omitted   bool
	Pictured  bool
	WrittenAs string // AsLines, AsTable, or "" when it holds no cells
	ShownToo  bool   // its picture is written because the kind was said to have one, not because it holds one
	Ruled     int    // cells ruled on all four sides
	Flow      *flow.Flow
	SaidAs    []string // what the agent said to write it as
}

// Facts counts what the area holds.
type Facts struct {
	Range                   string
	Cells                   int
	WrittenAs               string
	RuledCells              int
	Shapes, Pictures, Lines int
}

// Facts returns the counts of what the area holds.
func (a *Area) Facts() Facts {
	f := Facts{Range: sheetfacts.RangeName(a.Range), Cells: a.Cells.Len(), WrittenAs: a.WrittenAs, RuledCells: a.Ruled}
	for _, p := range a.Parts {
		switch {
		case p.Line != nil:
			f.Lines++
		case p.isPicture():
			f.Pictures++
		case p.isShape():
			f.Shapes++
		}
	}
	return f
}

// Tally says where the sheet's cells and shape texts went.
type Tally struct {
	Cells, Written, HiddenUnderMerged, InNoArea, Omitted, CellsNotFound, ShapeTexts, ShapeTextsOnlyInPicture, ShapeTextsNotFound, ShapesInNoArea int
}

// Block is the Markdown of one area under its number, of one note, or of what lies in no area under "loose".
type Block struct{ Key, Markdown string }

// Placement is a sheet's cells and parts in its areas, and the sheet written from them.
type Placement struct {
	Areas             []*Area
	Doubts            []doubt.Doubt
	Markdown          string
	Blocks            []Block
	Settled           []string
	AnswersNotApplied []string
	Text              Tally
	Refusals          map[string]string
}

// AreaHint is an area as areas.json says it.
type AreaHint struct {
	Range *string
	Kind  string
	Label string
	Omit  bool
	As    []string
}

// Hint is a sheet's areas.json.
type Hint struct {
	Areas []AreaHint `json:"areas"`
}

// UnmarshalJSON reads an area of areas.json.
func (a *AreaHint) UnmarshalJSON(data []byte) error {
	var raw struct {
		Range *string         `json:"range"`
		Kind  string          `json:"kind"`
		Label string          `json:"label"`
		Omit  json.RawMessage `json:"omit"`
		As    json.RawMessage `json:"as"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	*a = AreaHint{Range: raw.Range, Kind: raw.Kind, Label: raw.Label}
	switch said := strings.TrimSpace(string(raw.Omit)); said {
	case "", "null", "false", "0", `""`, "[]", "{}":
	default:
		a.Omit = true
	}
	var word string
	if json.Unmarshal(raw.As, &word) == nil {
		a.As = strings.Split(word, ",")
	} else {
		_ = json.Unmarshal(raw.As, &a.As)
	}
	return nil
}
