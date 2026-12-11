package sheetsvg

import (
	"bytes"
	"encoding/base64"
	"math"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/ooxml"
	"github.com/marromugi/docslice/internal/pynum"
)

// context is what drawing a part needs: the file, the part's relationships, the theme, and where the drawing goes.
type context struct {
	z           *ooxml.Zip
	rels        ooxml.Rels
	th          theme
	defaultSize float64 // of text, in points
	out         *[]string
	metafile    func(part string) []byte // the PNG of an EMF image, or nil: a browser draws no EMF
}

// at returns the context for another part of the same drawing.
func (c *context) at(part string) *context {
	other := *c
	other.rels = c.z.RelsOf(part)
	return &other
}

func (c *context) add(s string) { *c.out = append(*c.out, s) }

// scaling maps a drawing's units to px; a group nests its own.
type scaling struct{ sx, sy, tx, ty float64 }

var pageScaling = scaling{sx: 1 / ooxml.EMU, sy: 1 / ooxml.EMU}

func (s scaling) rect(xfrm *ooxml.Node) rect {
	off, ext := xfrm.MustChild("off"), xfrm.MustChild("ext")
	n := func(el *ooxml.Node, name string) float64 { return float64(ooxml.Int(el.Must(name))) }
	return rect{s.tx + float64(n(off, "x")*s.sx), s.ty + float64(n(off, "y")*s.sy), n(ext, "cx") * s.sx, n(ext, "cy") * s.sy}
}

// inGroup returns the scaling of what a group holds, the group lying in box.
func inGroup(xfrm *ooxml.Node, box rect) scaling {
	off, ext := xfrm.Child("chOff"), xfrm.Child("chExt")
	if off == nil || ext == nil {
		return pageScaling
	}
	orOne := func(v int) float64 {
		if v == 0 {
			return 1
		}
		return float64(v)
	}
	sx, sy := box.w/orOne(ooxml.Int(ext.Must("cx"))), box.h/orOne(ooxml.Int(ext.Must("cy")))
	return scaling{sx, sy, box.x - float64(float64(ooxml.Int(off.Must("x")))*sx), box.y - float64(float64(ooxml.Int(off.Must("y")))*sy)}
}

// lineStyle returns the stroke attributes of a shape's outline. fallback is its color when the shape names none; "" for none.
func (c *context) lineStyle(spPr, style *ooxml.Node, fallback string) string {
	ln := spPr.Child("ln")
	width, col, dash, ends := 0.75, fallback, "", ""
	if ref := style.Child("lnRef"); ref != nil {
		if idx, _ := ref.Attr("idx"); idx != "0" {
			col = drawingColorOr(ref, c.th, col)
		}
	}
	if ln != nil {
		if has(ln, "w") {
			width = math.Max(float64(ooxml.Int(ln.Must("w")))/12700*pt, 0.4)
		}
		if ln.Child("noFill") != nil {
			col = ""
		} else if fill := ln.Child("solidFill"); fill != nil {
			col, _ = drawingColor(fill, c.th)
		}
		if val, ok := ln.Child("prstDash").Attr("val"); ok && val != "solid" {
			k := 4.0
			if strings.Contains(val, "Dot") || val == "dot" {
				k = 1.5
			}
			dash = ` stroke-dasharray="` + f1(k*width) + " " + f1(math.Max(k*width*0.75, 1.5)) + `"`
		}
		for _, end := range [][2]string{{"headEnd", "marker-start"}, {"tailEnd", "marker-end"}} {
			if e := ln.Child(end[0]); e != nil && e.AttrOr("type", "none") != "none" {
				marker := "tri"
				if e.AttrOr("type", "none") == "arrow" {
					marker = "open"
				}
				ends += " " + end[1] + `="url(#` + marker + `)"`
			}
		}
	}
	if col == "" {
		return `stroke="none"`
	}
	return `stroke="` + col + `" stroke-width="` + f2(width) + `"` + dash + ends
}

// fillStyle returns the fill of a shape.
func (c *context) fillStyle(spPr, style *ooxml.Node, open bool) string {
	if open {
		return "none"
	}
	for _, f := range spPr.Kids() {
		switch f.Local {
		case "noFill":
			return "none"
		case "solidFill":
			return drawingColorOr(f, c.th, "none")
		case "gradFill":
			return drawingColorOr(f.Within(ooxml.A, "gs"), c.th, "none")
		case "pattFill":
			return drawingColorOr(f.Child("bgClr"), c.th, "none")
		case "blipFill":
			return "#DDDDDD"
		}
	}
	if ref := style.Child("fillRef"); ref != nil {
		if idx, _ := ref.Attr("idx"); idx != "0" {
			return drawingColorOr(ref, c.th, "none")
		}
	}
	return "none"
}

var mime = map[string]string{"png": "image/png", "jpeg": "image/jpeg", "jpg": "image/jpeg", "gif": "image/gif", "svg": "image/svg+xml", "bmp": "image/bmp"}

// ImageKind says what an image file is: "png", "jpeg", "gif", "bmp", "svg", "emf", or "" for none of them. It is
// read from the file's first bytes, since a file may be stored under any extension.
func ImageKind(data []byte, name string) string {
	head := func(n int) []byte { return data[:min(n, len(data))] }
	switch {
	case bytes.Equal(head(8), []byte("\x89PNG\r\n\x1a\n")):
		return "png"
	case bytes.Equal(head(3), []byte("\xff\xd8\xff")):
		return "jpeg"
	case bytes.Equal(head(4), []byte("GIF8")):
		return "gif"
	case bytes.Equal(head(2), []byte("BM")) && len(data) >= 10 && bytes.Equal(data[6:10], []byte{0, 0, 0, 0}):
		return "bmp"
	case bytes.Equal(head(4), []byte{1, 0, 0, 0}) && len(data) >= 44 && bytes.Equal(data[40:44], []byte(" EMF")):
		return "emf"
	case strings.HasSuffix(strings.ToLower(name), ".svg") || bytes.Contains(head(1024), []byte("<svg")):
		return "svg"
	}
	return ""
}

// imageURI returns an image as a data: URI, "" when a browser cannot draw it, and the image's file name.
func (c *context) imageURI(rid string) (uri, name string) {
	rel, ok := c.rels.ByID(rid)
	if !ok {
		return "", "?"
	}
	name = path.Base(rel.Target)
	if !c.z.Has(rel.Target) {
		return "", name
	}
	data := c.z.Read(rel.Target)
	kind := ImageKind(data, name)
	if kind == "emf" {
		data, kind = nil, "png"
		if c.metafile != nil {
			data = c.metafile(rel.Target)
		}
	}
	if len(data) == 0 || mime[kind] == "" {
		return "", name
	}
	return "data:" + mime[kind] + ";base64," + base64.StdEncoding.EncodeToString(data), name
}

// hole marks a place whose content is not drawn, with a label saying what it is.
func (c *context) hole(box rect, label string) {
	c.add(`<rect x="` + f1(box.x) + `" y="` + f1(box.y) + `" width="` + f1(box.w) + `" height="` + f1(box.h) + `" fill="#F3E8FF" ` +
		`stroke="#9333EA" stroke-dasharray="4 3"/>` +
		`<text x="` + f1(box.x+4) + `" y="` + f1(box.y+13) + `" font-size="10" fill="#9333EA">` + escape(label) + `</text>`)
}

var fontSize = regexp.MustCompile(`font-size="([0-9.]+)"`)

func (c *context) drawTable(tbl *ooxml.Node, box rect) {
	var cols []float64
	grid := tbl.Find(ooxml.A, "tblGrid")
	if grid == nil {
		ooxml.Fail("a table has no grid")
	}
	for _, col := range grid.Children {
		cols = append(cols, float64(ooxml.Int(col.Must("w")))/ooxml.EMU)
	}
	span := func(i int, tc *ooxml.Node) float64 {
		end := min(max(i+ooxml.Int(tc.AttrOr("gridSpan", "1")), i), len(cols))
		return pynum.Sum(cols[min(i, len(cols)):end])
	}
	cy := box.y
	for _, tr := range tbl.FindAll(ooxml.A, "tr") {
		rh := float64(ooxml.Int(tr.Must("h"))) / ooxml.EMU
		cells := tr.FindAll(ooxml.A, "tc")
		for i, tc := range cells { // a row grows to hold its tallest cell
			if has(tc, "hMerge") || has(tc, "vMerge") || ooxml.Int(tc.AttrOr("rowSpan", "1")) > 1 {
				continue
			}
			keep, tried := c.out, []string{}
			c.out = &tried
			c.drawTextBody(tc.Child("txBody"), rect{0, 0, span(i, tc), rh}, "#000000", "t")
			c.out = keep
			var heights []float64
			for _, m := range fontSize.FindAllStringSubmatch(strings.Join(tried, ""), -1) {
				heights = append(heights, ooxml.Float(m[1])*1.2)
			}
			rh = math.Max(rh, pynum.Sum(heights)+8)
		}
		cx := box.x
		for i, tc := range cells {
			step := 0.0
			if i < len(cols) {
				step = cols[i]
			}
			if has(tc, "hMerge") || has(tc, "vMerge") {
				cx += step
				continue
			}
			cw := span(i, tc)
			pr := tc.Child("tcPr")
			c.add(`<rect x="` + f1(cx) + `" y="` + f1(cy) + `" width="` + f1(cw) + `" height="` + f1(rh) + `" ` +
				`fill="` + drawingColorOr(pr.Child("solidFill"), c.th, "none") + `" stroke="#666" stroke-width="0.5"/>`)
			c.drawTextBody(tc.Child("txBody"), rect{cx, cy, cw, rh}, "#000000", pr.AttrOr("anchor", "t"))
			cx += step
		}
		cy += rh
	}
}

// adjustments reads a preset shape's adjust values; one that is not a whole number is left out.
func adjustments(geom *ooxml.Node) map[string]int {
	adj := map[string]int{}
	if geom == nil {
		return adj
	}
	for _, gd := range geom.All(ooxml.A, "gd") {
		name, _ := gd.Attr("name")
		if words := strings.Fields(gd.Must("fmla")); len(words) > 1 {
			if v, err := strconv.Atoi(words[1]); err == nil {
				adj[name] = v
			}
		}
	}
	return adj
}

// unturned returns the box an anchor gives as the outline before turning: for a turn that rounds to 90 or 270
// degrees the anchor holds the turned outline, so width and height swap about the same center.
func unturned(xfrm *ooxml.Node, box rect) rect {
	if xfrm == nil {
		return box
	}
	deg := int(math.RoundToEven(float64(ooxml.Int(xfrm.AttrOr("rot", "0"))) / 60000))
	if ((deg%180)+180)%180 != 90 {
		return box
	}
	return rect{box.x + box.w/2 - box.h/2, box.y + box.h/2 - box.w/2, box.h, box.w}
}

// drawNode draws one element of a drawing and what it holds. box is where an anchor puts it; nil for where it says itself.
func (c *context) drawNode(el *ooxml.Node, s scaling, box *rect) {
	if el.Local == "AlternateContent" {
		pick := el.Child("Fallback")
		if pick == nil || len(pick.Children) == 0 {
			pick = el.Child("Choice")
		}
		for _, k := range pick.Kids() {
			c.drawNode(k, s, box)
		}
		return
	}
	switch el.Local {
	case "sp", "cxnSp", "pic", "grpSp", "graphicFrame":
	default:
		return
	}
	if len(el.Children) == 0 {
		ooxml.Fail("<%s> is empty", el.Local)
	}
	nv := el.Children[0]
	if hidden, _ := nv.Child("cNvPr").Attr("hidden"); hidden == "1" {
		return
	}
	switch el.Local {
	case "grpSp":
		xf := el.Child("grpSpPr").Child("xfrm")
		if xf == nil {
			return
		}
		inside := box
		if inside == nil {
			r := s.rect(xf)
			inside = &r
		}
		inner := inGroup(xf, *inside)
		for _, k := range el.Children {
			c.drawNode(k, inner, nil)
		}
		return
	case "graphicFrame":
		frame := box
		if xf := el.Child("xfrm"); frame == nil && xf != nil {
			r := s.rect(xf)
			frame = &r
		}
		gd := el.Within(ooxml.A, "graphicData")
		if frame == nil || gd == nil {
			return
		}
		if tbl := gd.Find(ooxml.A, "tbl"); tbl != nil {
			c.drawTable(tbl, *frame)
			return
		}
		uri := gd.AttrOr("uri", "?")
		c.hole(*frame, "[未対応: "+uri[strings.LastIndex(uri, "/")+1:]+"]")
		return
	}
	spPr, style := el.Child("spPr"), el.Child("style")
	xf := spPr.Child("xfrm")
	if box == nil {
		if xf == nil {
			return
		}
		r := s.rect(xf)
		box = &r
	} else {
		r := unturned(xf, *box)
		box = &r
	}
	w, h := box.w, box.h
	rot := 0.0
	if xf != nil {
		rot = float64(ooxml.Int(xf.AttrOr("rot", "0"))) / 60000
	}
	flipH, _ := xf.Attr("flipH")
	flipV, _ := xf.Attr("flipV")
	tr := "translate(" + f2(box.x) + " " + f2(box.y) + ")"
	if rot != 0 {
		tr += " rotate(" + f2(rot) + " " + f2(w/2) + " " + f2(h/2) + ")"
	}
	c.add(`<g transform="` + tr + `">`)
	if el.Local == "pic" {
		c.drawPicture(el, w, h)
	} else {
		c.drawShape(el, nv, spPr, style, w, h, flipH == "1", flipV == "1")
	}
	c.add("</g>")
}

func (c *context) drawPicture(el *ooxml.Node, w, h float64) {
	uri, name := "", "?"
	if blip := el.Within(ooxml.A, "blip"); blip != nil {
		rid, _ := blip.AttrNS(ooxml.R, "embed")
		uri, name = c.imageURI(rid)
	}
	if uri == "" {
		if shows := ooxml.LinkedRange(el); shows != "" {
			c.hole(rect{0, 0, w, h}, "["+model.Linked+": "+shows+"]")
		} else {
			c.hole(rect{0, 0, w, h}, "[画像: "+name+"]")
		}
		return
	}
	c.add(`<image width="` + f1(w) + `" height="` + f1(h) + `" preserveAspectRatio="none" href="` + uri + `"/>`)
}

func (c *context) drawShape(el, nv, spPr, style *ooxml.Node, w, h float64, flipH, flipV bool) {
	pg, cg := spPr.Child("prstGeom"), spPr.Child("custGeom")
	prst, _ := pg.Attr("prst")
	var d, mirror string
	open, known := false, true
	if cg != nil {
		d = customPath(cg, w, h)
	} else {
		var mirrored flip
		d, mirrored, known = presetPath(prst, w, h, adjustments(pg))
		open = openShapes[prst]
		switch mirrored {
		case flipAcross:
			mirror = cat("translate(", w, " 0) scale(-1 1)")
		case flipDown:
			mirror = cat("translate(0 ", h, ") scale(1 -1)")
		}
		if !known {
			d = cat("M0,0H", w, "V", h, "H0Z")
		}
	}
	flipped := ""
	if flipH || flipV {
		tx, ty, sx, sy := 0.0, 0.0, "1", "1"
		if flipH {
			tx, sx = w, "-1"
		}
		if flipV {
			ty, sy = h, "-1"
		}
		flipped = "translate(" + f2(tx) + " " + f2(ty) + ") scale(" + sx + " " + sy + ")"
	}
	textBox := false
	for _, k := range nv.Children {
		if tb, _ := k.Attr("txBox"); k.Local == "cNvSpPr" && tb == "1" {
			textBox = true
			break
		}
	}
	fallback := ""
	if el.Local == "cxnSp" || open {
		fallback = "#000000"
	}
	ls := c.lineStyle(spPr, style, fallback)
	if !open && cg == nil {
		ls, _, _ = strings.Cut(ls, " marker-")
	}
	if !known {
		ls = `stroke="#9333EA" stroke-width="1" stroke-dasharray="4 3"`
	}
	c.add(`<path transform="` + flipped + " " + mirror + `" d="` + d + `" fill="` + c.fillStyle(spPr, style, open) + `" ` + ls + ` fill-rule="evenodd"/>`)
	textColor := "#000000"
	if ref := style.Child("fontRef"); ref != nil && !textBox {
		textColor = drawingColorOr(ref, c.th, "#000000")
	}
	c.drawTextBody(el.Child("txBody"), rect{0, 0, w, h}, textColor, "t")
}

const defs = `<defs>` +
	`<marker id="tri" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" ` +
	`markerUnits="userSpaceOnUse" orient="auto-start-reverse"><path d="M0,0L10,5L0,10Z" fill="context-stroke"/></marker>` +
	`<marker id="open" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" ` +
	`markerUnits="userSpaceOnUse" orient="auto-start-reverse"><path d="M0,0L10,5L0,10" fill="none" ` +
	`stroke="context-stroke" stroke-width="1.5"/></marker></defs>`

const fontFamily = `'MS PGothic','Hiragino Kaku Gothic ProN','Hiragino Sans','Noto Sans CJK JP',sans-serif`

// document wraps what was drawn as an SVG that shows width by height px from the drawing's corner.
func document(out []string, x, y string, width, height float64) string {
	return `<svg xmlns="http://www.w3.org/2000/svg" width="` + pynum.Fixed(width, 0) + `" height="` + pynum.Fixed(height, 0) + `" ` +
		cat(`viewBox="`, x, " ", y, " ", width, " ", height, `" font-family="`, fontFamily, `">`, defs,
			`<rect x="`, x, `" y="`, y, `" width="`, width, `" height="`, height, `" fill="#FFFFFF"/>`) + strings.Join(out, "\n") + "</svg>"
}
