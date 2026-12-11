package ooxml

import (
	"math"
	"strconv"
	"strings"

	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/pytext"
)

// EMU is how many English Metric Units a CSS pixel is.
const EMU = 9525.0

// IsLineGeometry reports whether a preset shape is a line.
func IsLineGeometry(geometry string) bool {
	return geometry == "line" || geometry == "straightConnector1"
}

// A product that is then added to is written float64(a*b): the conversion keeps the two steps apart, so the
// result does not depend on whether the machine has a fused multiply-add.

// Map takes a group's EMU to pixels; a group nests one inside another.
type Map struct{ sx, sy, tx, ty float64 }

// Page is the map of what lies on the page itself, in no group.
func Page() Map { return Map{sx: 1 / EMU, sy: 1 / EMU} }

// Box returns the box an xfrm gives, and whether it gives one.
func (m Map) Box(xfrm *Node) (model.Box, bool) {
	off, ext := xfrm.Child("off"), xfrm.Child("ext")
	if off == nil || ext == nil {
		return model.Box{}, false
	}
	return model.Box{
		X: m.tx + float64(float64(Int(off.Must("x")))*m.sx),
		Y: m.ty + float64(float64(Int(off.Must("y")))*m.sy),
		W: float64(Int(ext.Must("cx"))) * m.sx,
		H: float64(Int(ext.Must("cy"))) * m.sy,
	}, true
}

// Inside returns the map of what lies in the group whose xfrm and box are given.
func (m Map) Inside(xfrm *Node, box model.Box) Map {
	off, ext := xfrm.Child("chOff"), xfrm.Child("chExt")
	if off == nil || ext == nil {
		return m
	}
	or1 := func(n int) float64 {
		if n == 0 {
			return 1
		}
		return float64(n)
	}
	sx, sy := box.W/or1(Int(ext.Must("cx"))), box.H/or1(Int(ext.Must("cy")))
	return Map{sx: sx, sy: sy, tx: box.X - float64(float64(Int(off.Must("x")))*sx), ty: box.Y - float64(float64(Int(off.Must("y")))*sy)}
}

// Para is a paragraph of a text body that has text.
type Para struct {
	Text       string
	Level      int
	PageNumber bool // it holds the page-number field
}

// Paragraphs returns the paragraphs of a text body that have text. The text carries the marks of pytext.Marked: a
// run's own strike and baseline, over those of its level in the body's list style.
func Paragraphs(tx *Node) []Para {
	var out []Para
	styles := tx.Child("lstStyle")
	for _, p := range tx.FindAll(A, "p") {
		var runs []pytext.Run
		number := false
		level := 0
		if ppr := p.Child("pPr"); ppr != nil {
			level = Int(ppr.AttrOr("lvl", "0"))
		}
		base := runMarks(styles.Child("lvl"+strconv.Itoa(level+1)+"pPr").Child("defRPr"), pytext.Marks{})
		for _, r := range p.Children {
			switch r.Local {
			case "r", "fld":
				text := ""
				if t := r.Child("t"); t != nil {
					text = t.Text
				}
				runs = append(runs, pytext.Run{Text: text, Marks: runMarks(r.Child("rPr"), base)})
				if kind, _ := r.Attr("type"); r.Local == "fld" && kind == "slidenum" {
					number = true
				}
			case "br":
				runs = append(runs, pytext.Run{Text: "\n"})
			}
		}
		if s := pytext.Strip(pytext.Marked(runs)); s != "" {
			out = append(out, Para{Text: s, Level: level, PageNumber: number})
		}
	}
	return out
}

// runMarks returns the marks a run's properties set, over those it inherits.
func runMarks(rpr *Node, base pytext.Marks) pytext.Marks {
	if rpr == nil {
		return base
	}
	out := base
	if strike, ok := rpr.Attr("strike"); ok {
		out.Struck = strike != "noStrike"
	}
	if shift, ok := rpr.Attr("baseline"); ok {
		n := Int(shift)
		out.Raised, out.Lowered = n > 0, n < 0
	}
	return out
}

// Texts returns the texts of the paragraphs.
func Texts(paras []Para) []string {
	out := make([]string, len(paras))
	for i, p := range paras {
		out[i] = p.Text
	}
	return out
}

// Ident returns the id the file gives a shape, and whether it gives one.
func Ident(el *Node) (string, bool) {
	if len(el.Children) == 0 {
		return "", false
	}
	return el.Children[0].Child("cNvPr").Attr("id")
}

// pi is a variable so that degree is worked out in float64, as the angles of the files' lines were settled with.
var pi float64 = math.Pi
var degree = pi / 180

// Turn returns an xfrm's rotation in radians; 0 for a nil xfrm.
func Turn(xfrm *Node) float64 {
	return float64(Int(xfrm.AttrOr("rot", "0"))) / 60000 * degree
}

// adjustments returns the adjustments a preset geometry is given, each as a part of the shape's width or height.
func adjustments(geom *Node) map[string]float64 {
	out := map[string]float64{}
	for _, gd := range geom.All(A, "gd") {
		f := strings.Fields(gd.Must("fmla"))
		if len(f) < 2 {
			Fail("an adjustment is written %q", gd.Must("fmla"))
		}
		out[gd.Must("name")] = float64(Int(f[1])) / 100000
	}
	return out
}

// linePoints returns the points a line runs through, start to end, after its flips and rotation.
// xfrm may be nil: the line is then neither flipped nor turned.
func linePoints(box model.Box, xfrm *Node, geometry string, adjust map[string]float64) []model.Point {
	w, h := box.W, box.H
	a := func(k string) float64 {
		if v, ok := adjust[k]; ok {
			return v
		}
		return 0.5
	}
	pt := func(x, y float64) model.Point { return model.Point{X: x, Y: y} }
	var bends []model.Point
	switch geometry {
	case "bentConnector2":
		bends = []model.Point{pt(0, 0), pt(w, 0), pt(w, h)}
	case "bentConnector3":
		bends = []model.Point{pt(0, 0), pt(a("adj1")*w, 0), pt(a("adj1")*w, h), pt(w, h)}
	case "bentConnector4":
		bends = []model.Point{pt(0, 0), pt(a("adj1")*w, 0), pt(a("adj1")*w, a("adj2")*h), pt(w, a("adj2")*h), pt(w, h)}
	default:
		bends = []model.Point{pt(0, 0), pt(w, h)}
	}
	rad := Turn(xfrm)
	cos, sin := math.Cos(rad), math.Sin(rad)
	flipH, _ := xfrm.Attr("flipH")
	flipV, _ := xfrm.Attr("flipV")
	out := make([]model.Point, 0, len(bends))
	for _, p := range bends {
		px, py := p.X, p.Y
		if flipH == "1" {
			px = w - px
		}
		if flipV == "1" {
			py = h - py
		}
		dx, dy := px-w/2, py-h/2
		out = append(out, model.Point{
			X: box.X + w/2 + float64(dx*cos) - float64(dy*sin),
			Y: box.Y + h/2 + float64(dx*sin) + float64(dy*cos),
		})
	}
	return out
}

// painted reports whether a shape's properties (or its line's) give it a fill.
func painted(holder *Node) bool {
	for _, k := range []string{"solidFill", "gradFill", "blipFill", "pattFill"} {
		if holder.Child(k) != nil {
			return true
		}
	}
	return false
}

// Drawn reports whether a shape is filled and whether it is outlined: by its own properties, or by its style where
// the properties do not say there is none.
func Drawn(el, sp *Node) (filled, outlined bool) {
	style := el.Child("style")
	ref := func(k string) bool {
		r := style.Child(k)
		return r != nil && r.AttrOr("idx", "0") != "0"
	}
	ln := sp.Child("ln")
	filled = painted(sp) || sp.Child("noFill") == nil && ref("fillRef")
	outlined = painted(ln) || ln.Child("noFill") == nil && ref("lnRef")
	return filled, outlined
}

// LineOf reads a line or connector: its path, what its ends are tied to, and how it is drawn.
func LineOf(el, sp, xfrm, geom *Node, id string, box model.Box, geometry, group string) model.Line {
	ln := sp.Child("ln")
	dash := ln.Child("prstDash")
	tip := func(k string) bool {
		e := ln.Child(k)
		return e != nil && e.AttrOr("type", "none") != "none"
	}
	tied := func(k string) string {
		v, _ := el.Within(A, k).Attr("id")
		return v
	}
	adjust := map[string]float64{}
	if geom != nil {
		adjust = adjustments(geom)
	}
	pts := linePoints(box, xfrm, geometry, adjust)
	dashed := false
	if dash != nil {
		v, _ := dash.Attr("val")
		dashed = v != "solid"
	}
	return model.Line{ID: id, Box: box, Ends: [2]model.Point{pts[0], pts[len(pts)-1]}, Path: pts, Group: group,
		Connects: [2]string{tied("stCxn"), tied("endCxn")}, Dashed: dashed, Arrow: [2]bool{tip("headEnd"), tip("tailEnd")}}
}

// Geometry returns the name of a shape's preset geometry, "custom" for one drawn by its own path, or "" for none,
// and the preset's element.
func Geometry(sp *Node) (string, *Node) {
	if geom := sp.Child("prstGeom"); geom != nil {
		name, _ := geom.Attr("prst")
		return name, geom
	}
	if sp.Child("custGeom") != nil {
		return "custom", nil
	}
	return "", nil
}

// a14 is the namespace of Office 2010's drawing additions, among them the cameraTool that marks a linked picture.
const a14 = "http://schemas.microsoft.com/office/drawing/2010/main"

// Anchors returns the anchors of a sheet's drawing, also those an mc:AlternateContent holds: its first Choice that
// holds any element, else its Fallback.
func Anchors(drawing *Node) []*Node {
	var out []*Node
	for _, an := range drawing.Kids() {
		if an.Local != "AlternateContent" {
			out = append(out, an)
			continue
		}
		var pick *Node
		for _, c := range an.Children {
			if c.Local == "Choice" && len(c.Children) > 0 {
				pick = c
				break
			}
		}
		if pick == nil {
			pick = an.Child("Fallback")
		}
		out = append(out, Anchors(pick)...)
	}
	return out
}

// LinkedRange returns the range of cells a linked picture shows, as the file writes it; "" for any other picture.
func LinkedRange(pic *Node) string {
	ref, _ := pic.Within(a14, "cameraTool").Attr("cellRange")
	return ref
}
