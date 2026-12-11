package read

import (
	"math"
	"strconv"
	"strings"

	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/ooxml"
	"github.com/marromugi/docslice/internal/pynum"
)

// noID is the id of a thing over a sheet that the file gives none.
const noID = "None"

// over reads the drawing of a sheet: each anchored thing, with the box place gives its anchor.
func (x *xlsx) over(part string, pg *model.Page, place func(anchor *ooxml.Node) (model.Box, bool)) {
	dr := x.z.RelsOf(part).First("drawing")
	if dr == "" {
		return
	}
	d := &sheetDrawing{pg: pg, images: imageNames(x.z.RelsOf(dr)), sheets: x.sheets()}
	for _, an := range ooxml.Anchors(x.z.Tree(dr)) {
		if box, ok := place(an); ok {
			for _, el := range an.Children {
				d.walk(el, ooxml.Page(), "", &box)
			}
		}
	}
}

// sheetDrawing gathers what lies over one sheet.
type sheetDrawing struct {
	pg     *model.Page
	images map[string]string
	sheets []sheet
}

// walk adds what an element draws. anchor is the anchor's box for what the anchor holds itself, and nil for what
// lies in a group.
func (d *sheetDrawing) walk(el *ooxml.Node, m ooxml.Map, top string, anchor *model.Box) {
	if len(el.Children) > 0 {
		if hidden, _ := el.Children[0].Child("cNvPr").Attr("hidden"); hidden == "1" { // not drawn either
			return
		}
	}
	switch el.Local {
	case "grpSp":
		d.group(el, m, top, anchor)
	case "sp", "cxnSp", "pic", "graphicFrame":
		d.thing(el, m, top, anchor)
	}
}

// placed returns the box of what an anchor holds itself: the anchor's, set upright when the xfrm turns it onto
// its side. For what lies in a group, it is the box the xfrm gives.
func placed(xfrm *ooxml.Node, m ooxml.Map, anchor *model.Box) (model.Box, bool) {
	if anchor == nil {
		if xfrm == nil {
			return model.Box{}, false
		}
		return m.Box(xfrm)
	}
	if xfrm != nil && quarterTurned(xfrm) {
		return upright(*anchor), true
	}
	return *anchor, true
}

func (d *sheetDrawing) group(el *ooxml.Node, m ooxml.Map, top string, anchor *model.Box) {
	xf := el.Child("grpSpPr").Child("xfrm")
	if xf == nil {
		return
	}
	box, ok := placed(xf, m, anchor)
	if !ok {
		return
	}
	id, _ := ooxml.Ident(el)
	inner, top := enterGroup(m, xf, box, top, id)
	for _, c := range el.Children {
		d.walk(c, inner, top, nil)
	}
}

// thing adds a chart or other frame, a picture, a line, or a shape and its text.
func (d *sheetDrawing) thing(el *ooxml.Node, m ooxml.Map, top string, anchor *model.Box) {
	id, ok := ooxml.Ident(el)
	if !ok {
		id = noID
	}
	sp := el.Child("spPr")
	xf := sp.Child("xfrm")
	if sp == nil {
		xf = el.Child("xfrm")
	}
	box, ok := placed(xf, m, anchor)
	if !ok {
		return
	}
	switch el.Local {
	case "graphicFrame":
		geometry := ""
		if el.Within(ooxml.C, "chart") != nil {
			geometry = "chart"
		}
		d.pg.Shapes = append(d.pg.Shapes, model.Shape{ID: id, Box: box, Kind: model.KindPicture, Group: top, Geometry: geometry})
		return
	case "pic":
		d.pg.Shapes = append(d.pg.Shapes, model.Shape{ID: id, Box: box, Kind: model.KindPicture, Group: top, Image: imageOf(el, d.images),
			Shows: d.linkedLabel(ooxml.LinkedRange(el))})
		return
	}
	geometry, geom := ooxml.Geometry(sp)
	if isLine(el, geometry) {
		d.pg.Lines = append(d.pg.Lines, ooxml.LineOf(el, sp, xf, geom, id, box, geometry, top))
		return
	}
	paras := paragraphsOf(el)
	text := joined(paras, "\n")
	filled, outlined := ooxml.Drawn(el, sp)
	addTextShape(d.pg, model.Shape{ID: id, Box: box, Kind: model.KindShape, Text: text, Geometry: geometry, Group: top,
		FrameOnly: text != "" && !filled && !outlined}, paras)
}

// linkedLabel returns a linked picture's range with its sheet's page number: p2「素材」の $5:$5, or このシートの $A$1
// for the sheet the picture is on. A sheet not in the workbook is left as the file writes it; "" stays "".
func (d *sheetDrawing) linkedLabel(ref string) string {
	if ref == "" {
		return ""
	}
	name, cells, ok := SplitRange(ref)
	if !ok {
		return "このシートの " + cells
	}
	for i, s := range d.sheets {
		if s.name == name {
			return "p" + strconv.Itoa(i+1) + "「" + name + "」の " + cells
		}
	}
	return ref
}

// SplitRange splits a range as a formula writes it into its sheet's name, unquoted, and its cells; ok is false
// when it names no sheet.
func SplitRange(ref string) (name, cells string, ok bool) {
	i := strings.LastIndex(ref, "!")
	if i <= 0 {
		return "", ref[i+1:], false
	}
	name, cells = ref[:i], ref[i+1:]
	if strings.HasPrefix(name, "'") {
		name = strings.ReplaceAll(name[1:max(1, len(name)-1)], "''", "'")
	}
	return name, cells, true
}

// quarterTurned reports whether an xfrm turns its shape onto its side: the anchor then holds the turned outline.
func quarterTurned(xfrm *ooxml.Node) bool {
	turns := int(math.RoundToEven(float64(ooxml.Int(xfrm.AttrOr("rot", "0"))) / 60000))
	return ((turns%180)+180)%180 == 90
}

func upright(box model.Box) model.Box {
	return model.Box{X: box.X + box.W/2 - box.H/2, Y: box.Y + box.H/2 - box.W/2, W: box.H, H: box.W}
}

// anchorBox returns the box an anchor gives, and whether it is a kind of anchor that gives one.
func anchorBox(c *model.Cells, an *ooxml.Node) (model.Box, bool) {
	switch an.Local {
	case "twoCellAnchor":
		ax, ay := anchorCorner(c, an.MustChild("from"))
		bx, by := anchorCorner(c, an.MustChild("to"))
		return model.Box{X: ax, Y: ay, W: bx - ax, H: by - ay}, true
	case "oneCellAnchor":
		ax, ay := anchorCorner(c, an.MustChild("from"))
		ext := an.MustChild("ext")
		return model.Box{X: ax, Y: ay, W: float64(ooxml.Int(ext.Must("cx"))) / ooxml.EMU, H: float64(ooxml.Int(ext.Must("cy"))) / ooxml.EMU}, true
	}
	return model.Box{}, false
}

// anchorCorner returns the point a from or to element names: a cell's top left, moved by an offset.
func anchorCorner(c *model.Cells, e *ooxml.Node) (float64, float64) {
	num := func(name string) int { return ooxml.Int(e.MustChild(name).Text) }
	ex, ey := edge(c, num("col"), num("row"))
	return ex + float64(num("colOff"))/ooxml.EMU, ey + float64(num("rowOff"))/ooxml.EMU
}

// edge returns the left of column col and the top of row row, also beyond the cells in use.
func edge(c *model.Cells, col, row int) (x, y float64) {
	beyond := func(edges []float64, i int, step func(int) float64) float64 {
		if i < len(edges) {
			return edges[i]
		}
		var steps []float64
		for k := len(edges) - 1; k < i; k++ {
			steps = append(steps, step(k))
		}
		return edges[len(edges)-1] + pynum.Sum(steps)
	}
	return beyond(c.Xs, col, c.WidthOf), beyond(c.Ys, row, c.HeightOf)
}
