// Package kinds is the words areas, their writing and the answers to doubts are said in.
package kinds

// Kind is a kind of area, and what a person is shown for it.
type Kind struct{ Key, Name string }

// All is every kind of area, in the order they are offered.
var All = []Kind{{"title", "タイトル"}, {"text", "文章"}, {"table", "表"}, {"form", "帳票"}, {"figure", "図"}, {"flow", "フロー"},
	{"image", "画像"}, {"note", "注記"}, {"other", "その他"}}

// The kinds the code tells apart.
const (
	Title  = "title"
	Figure = "figure"
	Flow   = "flow"
	Image  = "image"
)

// IsText reports whether a kind is text and nothing else.
func IsText(kind string) bool { return kind == Title || kind == "text" || kind == "note" }

// IsPicture reports whether a kind is shown by a picture; its paragraphs are not written out.
func IsPicture(kind string) bool { return kind == Figure || kind == Image || kind == Flow }

// What an area can be written as.
const (
	Picture    = "picture" // the file's picture of the area
	Words      = "words"   // its paragraphs and tables
	Steps      = "steps"   // a flow in words
	Mermaid    = "mermaid" // a flow as a Mermaid chart
	Redraw     = "redraw"  // a flow drawn again from what was read
	FlowAsRead = "flow"    // a flow in the wording the area or an answer says; never said, only come to
)

// Parts is what can be said for an area or a kind, in the order it is told.
var Parts = []string{Picture, Words, Steps, Mermaid, Redraw}

// PartsSaid keeps the parts among the words said; nil when none is one.
func PartsSaid(said []string) []string {
	var got []string
	for _, s := range said {
		for _, p := range Parts {
			if s == p {
				got = append(got, s)
			}
		}
	}
	return got
}

// Form returns the wording of a flow among parts: the first of Steps and Mermaid, or "" when neither is there.
func Form(parts []string) string {
	for _, p := range parts {
		if p == Steps || p == Mermaid {
			return p
		}
	}
	return ""
}

// The answers to a doubt.
const (
	Accept    = "accept"
	Merge     = "merge"
	Into      = "into"
	Drop      = "drop"
	SetKind   = "kind"
	Omit      = "omit"
	Set       = "set"
	AcceptAll = "all" // to a flow: what is left over, and every question
)

var choices = map[string][]string{"overlap": {Accept, Merge, Into}, "para": {Accept, Merge, Into}, "across": {Accept, Merge}, "empty": {Accept, Drop},
	"kind": {Accept, SetKind, Omit}, "loose": {Accept, Into, Omit}, "undrawn": {Accept}, "flow": {Accept, Set, AcceptAll}, "grid": {},
	"blank": {Accept}, "range": {}, "pointer": {Accept}, "charts": {Accept}, "missing": {Accept}}

// Choices returns what may be answered to a kind of doubt ("overlap", "kind", ...), and whether there is such a kind.
// "grid" and "range" are answered by rewriting the areas.
func Choices(doubt string) ([]string, bool) {
	c, ok := choices[doubt]
	return c, ok
}
