package sheetsvg

import (
	"math"
	"sort"
	"strings"

	"github.com/marromugi/docslice/internal/ooxml"
	"github.com/marromugi/docslice/internal/pynum"
	"github.com/marromugi/docslice/internal/pytext"
)

const (
	pt   = 96.0 / 72
	bold = ` font-weight="bold"`
)

var f1 = func(f float64) string { return pynum.Fixed(f, 1) }
var f2 = func(f float64) string { return pynum.Fixed(f, 2) }

// rect is a place on the drawing, in px.
type rect struct{ x, y, w, h float64 }

// escape writes text for the inside of an element.
var escape = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace

// advance is how far a character moves the pen, in its font's size.
func advance(ch rune) float64 {
	i := sort.Search(len(wideRanges), func(i int) bool { return wideRanges[i][1] >= ch })
	if i < len(wideRanges) && wideRanges[i][0] <= ch {
		return 1.0
	}
	return 0.55
}

// wrapped breaks text into lines that fit a width, by the advance of each character.
func wrapped(text string, size, avail float64) []string {
	if avail <= size {
		return []string{text}
	}
	var lines []string
	cur, acc := "", 0.0
	for _, ch := range text {
		w := advance(ch) * size
		if cur != "" && acc+w > avail+0.5 {
			lines = append(lines, cur)
			cur, acc = "", 0.0
		}
		cur += string(ch)
		acc += w
	}
	return append(lines, cur)
}

// textLine is one line to draw: its font size in px, and how it is aligned ("l", "ctr", "r", or anything else for the start).
type textLine struct {
	text  string
	size  float64
	bold  bool
	color string
	align string
}

var anchors = map[string]string{"l": "start", "ctr": "middle", "r": "end"}

// emitLines draws lines into a text area, set to the top, middle or bottom of it ("t", "ctr", "b").
func emitLines(out *[]string, lines []textLine, box rect, valign string, vertical bool) {
	heights := make([]float64, len(lines))
	for i, l := range lines {
		heights[i] = l.size * 1.2
	}
	total := pynum.Sum(heights)
	f := map[string]float64{"t": 0, "ctr": 0.5, "b": 1}[valign]
	anchor := func(l textLine) string {
		if a, ok := anchors[l.align]; ok {
			return a
		}
		return "start"
	}
	weight := func(l textLine) string {
		if l.bold {
			return bold
		}
		return ""
	}
	if !vertical {
		cy := box.y + float64((box.h-total)*f)
		for _, l := range lines {
			s := l.size
			if pytext.Strip(l.text) != "" {
				tx := box.x
				switch l.align {
				case "ctr":
					tx = box.x + box.w/2
				case "r":
					tx = box.x + box.w
				}
				*out = append(*out, `<text x="`+f1(tx)+`" y="`+f1(cy+float64(s*0.98))+`" font-size="`+f2(s)+`" fill="`+l.color+`"`+
					` text-anchor="`+anchor(l)+`"`+weight(l)+` xml:space="preserve">`+escape(l.text)+`</text>`)
			}
			cy += float64(s * 1.2)
		}
		return
	}
	cx := box.x + box.w - float64((box.w-total)*f)
	for _, l := range lines {
		s := l.size
		if pytext.Strip(l.text) != "" {
			ty := box.y
			switch l.align {
			case "ctr":
				ty = box.y + box.h/2
			case "r":
				ty = box.y + box.h
			}
			*out = append(*out, `<text x="`+f1(cx-float64(s*0.6))+`" y="`+f1(ty)+`" font-size="`+f2(s)+`" fill="`+l.color+`"`+
				` writing-mode="vertical-rl" text-anchor="`+anchor(l)+`"`+weight(l)+` xml:space="preserve">`+escape(l.text)+`</text>`)
		}
		cx -= float64(s * 1.2)
	}
}

// drawTextBody draws a DrawingML text body into a box.
func (c *context) drawTextBody(tx *ooxml.Node, box rect, defaultColor, defaultAnchor string) {
	if tx == nil {
		return
	}
	x, y, w, h := box.x, box.y, box.w, box.h
	bp := tx.Child("bodyPr")
	inset := func(name string, emu int) float64 {
		if v, ok := bp.Attr(name); ok {
			emu = ooxml.Int(v)
		}
		return float64(emu) / ooxml.EMU
	}
	li, ti, ri, bi := inset("lIns", 91440), inset("tIns", 45720), inset("rIns", 91440), inset("bIns", 45720)
	vert, anchor, wraps := bp.AttrOr("vert", "horz"), bp.AttrOr("anchor", defaultAnchor), bp.AttrOr("wrap", "square") != "none"
	scale := 1.0
	if na := bp.Child("normAutofit"); has(na, "fontScale") {
		scale = float64(ooxml.Int(na.Must("fontScale"))) / 100000
	}
	vertical := vert == "eaVert" || vert == "vert" || vert == "wordArtVertRtl" || vert == "mongolianVert"
	turned := vert == "vert270"
	if turned {
		*c.out = append(*c.out, `<g transform="rotate(-90 `+f1(x+w/2)+` `+f1(y+h/2)+`)">`)
		x, y, w, h = x+w/2-h/2, y+h/2-w/2, h, w
	}
	area := rect{x + li, y + ti, math.Max(w-li-ri, 1), math.Max(h-ti-bi, 1)}
	var lines []textLine
	for _, p := range tx.FindAll(ooxml.A, "p") {
		align := p.Child("pPr").AttrOr("algn", "l")
		segs, size, sized, isBold, col := []string{""}, 0.0, false, false, ""
		for _, r := range p.Children {
			switch r.Local {
			case "r", "fld":
				if rpr := r.Child("rPr"); rpr != nil && !sized {
					if has(rpr, "sz") {
						size, sized = float64(ooxml.Int(rpr.Must("sz")))/100, true
					}
					b, _ := rpr.Attr("b")
					isBold = b == "1"
					col, _ = drawingColor(rpr.Child("solidFill"), c.th)
				}
				if t := r.Child("t"); t != nil {
					segs[len(segs)-1] += t.Text
				}
			case "br":
				segs = append(segs, "")
			}
		}
		if !sized {
			size = c.defaultSize
			if e := p.Child("endParaRPr"); has(e, "sz") {
				size = float64(ooxml.Int(e.Must("sz"))) / 100
			}
		}
		px := size * pt * scale
		if col == "" {
			col = defaultColor
		}
		for _, s := range segs {
			parts := []string{s}
			if wraps {
				if vertical {
					parts = wrapped(s, px, area.h)
				} else {
					parts = wrapped(s, px, area.w)
				}
			}
			for _, t := range parts {
				lines = append(lines, textLine{text: t, size: px, bold: isBold, color: col, align: align})
			}
		}
	}
	for _, l := range lines {
		if pytext.Strip(l.text) != "" {
			emitLines(c.out, lines, area, anchor, vertical)
			break
		}
	}
	if turned {
		*c.out = append(*c.out, "</g>")
	}
}
