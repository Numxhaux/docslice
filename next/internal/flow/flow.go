// Package flow reads a flow diagram as numbered steps, from what the file records: shapes, the lines tied to them,
// and lane headers.
//
// What the file does not record is filled in by position. Neither that nor what could not be settled is marked in
// the text: both are counted, each name, end and label says how it was found in the record ("basis"), and what is
// not settled is asked about. The text holds nothing the file does not. Lanes are used when the page has them and
// left out when it does not: headers in the layout, or boxes on the page (cells on a sheet) that lines part.
package flow

import (
	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/pyjson"
)

// Marks ride behind a name or a label while the flow is built, to be counted; they are never written.
const (
	unsettled  = ""
	byPosition = ""
	namelessL  = "" // round the words that stand for a box with no name: a question shows them, the text does not
	namelessR  = ""
)

var shapeNames = map[string]string{"diamond": "分岐", "flowChartDecision": "分岐", "flowChartConnector": "丸", "ellipse": "丸",
	"flowChartMagneticDisk": "データ", "can": "データ", "flowChartDocument": "書類"}

func namedShape(shape string) bool {
	return shape == "分岐" || shape == "丸" || shape == "データ" || shape == "書類"
}

// Mark is a letter or a number drawn on the page's picture for a question: at a box, or at a point.
type Mark struct {
	Name  string
	Box   *model.Box
	Point *model.Point
}

// Option is one way to answer a question.
type Option struct{ Says, Value string }

// Question is one unsettled spot that can be answered.
type Question struct {
	Key      string
	Question string
	Box      model.Box
	Write    string // how an answer that is none of the options is written
	Options  []Option
	Texts    pyjson.Object // number -> text
	Lines    pyjson.Object // letter -> what the line joins
	Marks    []Mark
}

// Flow is a flow diagram as it was read.
type Flow struct {
	Lines          []string // the Markdown lines
	Steps          int
	ByPosition     int
	Unsettled      int
	Boxes          []model.Box       // where the unsettled spots are
	Asks           []Question        // the unsettled spots that can be answered
	Applied        []string          // keys of the answers that were used
	Refused        map[string]string // key -> why the answer could not be read
	OtherUnsettled int               // unsettled spots that belong to no question
	OtherBoxes     []model.Box       // where those are, as far as their place is known
	NotInFile      int               // texts an answer wrote that the file does not hold
	Structure      pyjson.Object     // the lanes, boxes and lines every form is written from
}

// The forms a flow is written in.
const (
	Mermaid = "mermaid" // a flowchart, each lane a group
	Steps   = "steps"   // numbered steps, each led by its lane
)

// Accept is the answer that leaves a question as it is; the key Every answers every question.
const (
	Accept = "accept"
	Every  = "*"
)
