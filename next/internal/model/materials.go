// Package model holds the types and words every other part speaks in. Nothing here reads a file or draws.
package model

// Box is a place on a page in CSS pixels (96 per inch) from the page's top left.
type Box struct{ X, Y, W, H float64 }

// Point is a spot on a page, in the same units as Box.
type Point struct{ X, Y float64 }

// Right and Bottom are the far edges of the box.
func (b Box) Right() float64  { return b.X + b.W }
func (b Box) Bottom() float64 { return b.Y + b.H }

// Paragraph is one paragraph of text, in the frame that holds it.
type Paragraph struct {
	Frame Box
	Text  string
	Level int
	Owner string // id of the shape that holds it; "" when the file gives none
}

// Table is a table as the file has it: rows of cell texts.
type Table struct {
	Box  Box
	Rows [][]string
	ID   string
}

// ShapeKind tells a drawn shape from a picture.
type ShapeKind string

const (
	KindShape   ShapeKind = "shape"
	KindPicture ShapeKind = "picture" // a picture, or a frame whose contents are not read: a chart, a diagram
)

// Linked is what Excel calls a linked picture: a picture of a range of cells.
const Linked = "リンクされた図"

// Shape is a shape or picture on a page.
type Shape struct {
	ID        string
	Box       Box
	Kind      ShapeKind
	Text      string
	Geometry  string // the preset's name, "custom", "chart" for a sheet's chart, or "" when the file names none
	FrameOnly bool   // holds text and draws nothing of its own
	Group     string // id of the outermost group it is in; "" when in none
	Image     string // for a picture: the name of the image file it shows; the same name is the same image
	Shows     string // for a linked picture: the range of cells it shows, with its sheet's page number (p2「素材」の $5:$5)
	Turned    *Box   // the box it covers once turned by its rotation; nil when it is not turned
}

// Line is a line or connector.
type Line struct {
	ID       string
	Box      Box
	Ends     [2]Point  // start, then end
	Path     []Point   // the points it runs through, start to end
	Connects [2]string // the shape id the file ties each end to; "" for an end it ties to nothing
	Dashed   bool
	Arrow    [2]bool // at start, at end
	Group    string
}

// BoxText is a text with the box it is drawn in.
type BoxText struct {
	Box  Box
	Text string
}

// Page is what a reader hands over: one page's contents, each with its place and what the file records of it.
type Page struct {
	Number          int
	Width, Height   float64
	Name            string // a sheet's name
	Paragraphs      []Paragraph
	Tables          []Table
	Shapes          []Shape
	Lines           []Line
	PageNumberBoxes []Box     // frames the file marks as holding the page number
	Backdrop        []Box     // what comes from a layout shared by other pages
	BackdropTexts   []BoxText // the text among it
	Cells           *Cells    // a worksheet: the shapes and lines then lie over these cells
}
