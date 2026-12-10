// Package place puts a slide's materials into the areas an agent drew, and lists what does not fit as doubts.
// Nothing here judges whether the areas are right: a doubt is a countable mismatch between the areas and the materials.
package place

import (
	"encoding/json"
	"strings"

	"github.com/marromugi/docslice/internal/doubt"
	"github.com/marromugi/docslice/internal/flow"
	"github.com/marromugi/docslice/internal/kinds"
	"github.com/marromugi/docslice/internal/model"
)

// The kinds of an item.
const (
	Paragraph = "paragraph" // a paragraph of the file
	Table     = "table"     // a table of the file
	Row       = "row"       // drawn text no paragraph accounts for
)

// Item is one thing written in an area.
type Item struct {
	Kind   string
	Box    model.Box // where it starts on the page: the first drawn line, or the table
	Text   string
	Level  int
	Marker string // a list marker drawn before a paragraph
	Rows   [][]string
	Drawn  bool    // false: the picture has no lines that spell it; it is placed by its frame
	Source *Source // of a paragraph
	Seq    *[2]int // of an item of a named part: where the part stands in its area, then where the item stands in the part
}

// Source is where a paragraph comes from: its frame's owner, and where it stands in the file.
type Source struct {
	Owner string
	At    int
}

// Area is an area an agent drew, with what landed in it.
type Area struct {
	N        int
	Hint     model.Box // where areas.json puts it
	Kind     string
	Label    string
	Items    []*Item
	Boxes    []model.Box // of everything that landed here
	Shapes   int
	Pictures int
	Links    int
	Box      *model.Box     // what it covers; nil when nothing landed here
	Flow     *flow.Flow     // of a flow: the steps read from the file
	Form     string         // of a flow: "steps" or "mermaid", when the agent says which
	Forms    []string       // the parts to write it as, when said for the area or its kind
	LeftOut  bool           // drawn round a page number or a layout's decoration
	Omitted  bool           // what is here need not be written
	Cut      []model.Box    // the ranges areas.json leaves out of the area's picture
	Members  []*model.Shape // the shapes and pictures that landed here
	Blanked  [][]model.Box  // what a cut paints out of the area's picture: for each thing, the boxes of its parts
}

// Parts returns the parts the area is written as, in order: as said for the area or its kind, else by what it holds.
func (a *Area) Parts() []string {
	if a.Forms != nil {
		return a.Forms
	}
	if a.Kind == kinds.Title { // a title is its text, whatever is drawn beside it
		return []string{kinds.Words}
	}
	var out []string
	if kinds.IsPicture(a.Kind) || a.Links > 0 || a.Pictures > 0 {
		out = append(out, kinds.Picture)
	}
	if a.Kind == kinds.Flow {
		out = append(out, kinds.FlowAsRead)
	}
	if !kinds.IsPicture(a.Kind) {
		out = append(out, kinds.Words)
	}
	return out
}

// Has reports whether the area is written as the part.
func (a *Area) Has(part string) bool {
	for _, p := range a.Parts() {
		if p == part {
			return true
		}
	}
	return false
}

// AsText reports whether the area's paragraphs and tables are written out.
func (a *Area) AsText() bool { return a.Has(kinds.Words) }

// Loose is a shape or a line in no area.
type Loose struct {
	Box   model.Box
	Shape *model.Shape
	Line  *model.Line
}

// Tally says where the file's paragraphs went, and what the picture shows beyond them.
type Tally struct {
	Paragraphs, Written, InFigures, InNoArea, Omitted, NotFound, NotMatched, DrawnNotInFile, WrittenByAnswers int
}

// Placement is a page's materials in its areas.
type Placement struct {
	Areas             []*Area
	Doubts            []doubt.Doubt
	Loose             []*Item // in no area
	LooseParts        []Loose
	Settled           []string          // ids of doubts an answer accepted as they are
	LooseOmitted      bool              // what lies in no area need not be written
	AnswersNotApplied []string          // answers that fit no doubt or area of this placement
	Refusals          map[string]string // doubt id -> why its answer could not be read
	Text              Tally

	answers doubt.Answers
	applied map[string]bool
	matched int
	undrawn int
	strays  int
	written int
}

// AreaHint is an area as areas.json says it.
type AreaHint struct {
	From, To string
	Ranged   bool // "from" or "to" is said
	Parts    []int
	Kind     string
	Label    string
	Omit     bool     // "omit": true
	Cut      []string // "omit": ["F2:G3"]
	As       []string // "as": "picture,mermaid" or a list
	AsWord   string   // "as" when it is one word
}

// Hint is a page's areas.json.
type Hint struct {
	Cols  int
	Areas []AreaHint
}

// UnmarshalJSON reads a page's areas.json; the grid has 12 columns when none is said.
func (h *Hint) UnmarshalJSON(data []byte) error {
	var raw struct {
		Cols  *float64   `json:"cols"`
		Areas []AreaHint `json:"areas"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	h.Cols, h.Areas = 12, raw.Areas
	if raw.Cols != nil {
		h.Cols = int(*raw.Cols)
	}
	return nil
}

// UnmarshalJSON reads an area of areas.json.
func (a *AreaHint) UnmarshalJSON(data []byte) error {
	var raw struct {
		From  *string         `json:"from"`
		To    *string         `json:"to"`
		Parts []int           `json:"parts"`
		Kind  string          `json:"kind"`
		Label string          `json:"label"`
		Omit  json.RawMessage `json:"omit"`
		As    json.RawMessage `json:"as"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	*a = AreaHint{Ranged: raw.From != nil || raw.To != nil, Parts: raw.Parts, Kind: raw.Kind, Label: raw.Label}
	if raw.From != nil {
		a.From = *raw.From
	}
	if raw.To != nil {
		a.To = *raw.To
	}
	var cut []string
	if json.Unmarshal(raw.Omit, &cut) == nil && cut != nil {
		a.Cut = cut
	} else {
		_ = json.Unmarshal(raw.Omit, &a.Omit)
	}
	var word string
	if json.Unmarshal(raw.As, &word) == nil {
		a.AsWord, a.As = word, strings.Split(word, ",")
	} else {
		_ = json.Unmarshal(raw.As, &a.As)
	}
	return nil
}
