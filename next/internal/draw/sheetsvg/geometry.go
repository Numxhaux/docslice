package sheetsvg

import (
	"math"
	"strconv"

	"github.com/marromugi/docslice/internal/ooxml"
	"github.com/marromugi/docslice/internal/pynum"
)

// openShapes are the preset shapes that are lines: they are not filled.
var openShapes = map[string]bool{"line": true, "straightConnector1": true, "bentConnector2": true, "bentConnector3": true, "bentConnector4": true,
	"bentConnector5": true, "curvedConnector2": true, "curvedConnector3": true, "curvedConnector4": true, "leftBracket": true, "rightBracket": true,
	"leftBrace": true, "rightBrace": true, "bracketPair": true, "arc": true}

// cat joins the parts of a path: a string as it is, a number as pynum.Repr writes it.
func cat(parts ...any) string {
	var b []byte
	for _, p := range parts {
		switch v := p.(type) {
		case string:
			b = append(b, v...)
		case float64:
			b = append(b, pynum.Repr(v)...)
		case int:
			b = strconv.AppendInt(b, int64(v), 10)
		}
	}
	return string(b)
}

// flip says a preset path is drawn mirrored.
type flip int

const (
	noFlip flip = iota
	flipAcross
	flipDown
)

// presetPath returns the path of a preset shape in a w by h box, and whether the shape is one it knows. prst is ""
// for a shape that names none.
func presetPath(prst string, w, h float64, adj map[string]int) (d string, mirrored flip, known bool) {
	m := math.Min(w, h)
	a := func(name string, def int) float64 {
		if v, ok := adj[name]; ok {
			def = v
		}
		return float64(def) / 100000
	}
	rectangle := cat("M0,0H", w, "V", h, "H0Z")
	ellipse := cat("M0,", h/2, "A", w/2, ",", h/2, " 0 1 1 ", w, ",", h/2, "A", w/2, ",", h/2, " 0 1 1 0,", h/2, "Z")
	switch prst {
	case "", "rect", "flowChartProcess":
		return rectangle, noFlip, true
	case "roundRect", "flowChartAlternateProcess", "flowChartTerminator":
		r := m * a("adj", 16667)
		if prst == "flowChartTerminator" {
			r = h / 2
		}
		r = math.Min(r, math.Min(w/2, h/2))
		return cat("M", r, ",0H", w-r, "A", r, ",", r, " 0 0 1 ", w, ",", r, "V", h-r, "A", r, ",", r, " 0 0 1 ", w-r, ",", h,
			"H", r, "A", r, ",", r, " 0 0 1 0,", h-r, "V", r, "A", r, ",", r, " 0 0 1 ", r, ",0Z"), noFlip, true
	case "mathMultiply":
		t, x0, y0, d := m*a("adj1", 23520)/2*0.7071, w/2, h/2, math.Min(w, h)*0.38
		pts := [][2]float64{{x0, y0 - 2*t}, {x0 + d - t, y0 - d - t}, {x0 + d + t, y0 - d + t}, {x0 + 2*t, y0},
			{x0 + d + t, y0 + d - t}, {x0 + d - t, y0 + d + t}, {x0, y0 + 2*t}, {x0 - d + t, y0 + d + t},
			{x0 - d - t, y0 + d - t}, {x0 - 2*t, y0}, {x0 - d - t, y0 - d + t}, {x0 - d + t, y0 - d - t}}
		out := "M"
		for i, p := range pts {
			if i > 0 {
				out += "L"
			}
			out += f1(p[0]) + "," + f1(p[1])
		}
		return out + "Z", noFlip, true
	case "donut":
		t := m * a("adj", 25000)
		rx, ry := w/2-t, h/2-t
		return cat("M0,", h/2, "A", w/2, ",", h/2, " 0 1 1 ", w, ",", h/2, "A", w/2, ",", h/2, " 0 1 1 0,", h/2, "Z",
			"M", t, ",", h/2, "A", rx, ",", ry, " 0 1 0 ", w-t, ",", h/2, "A", rx, ",", ry, " 0 1 0 ", t, ",", h/2, "Z"), noFlip, true
	case "ellipse", "flowChartConnector":
		return ellipse, noFlip, true
	case "diamond", "flowChartDecision":
		return cat("M", w/2, ",0L", w, ",", h/2, "L", w/2, ",", h, "L0,", h/2, "Z"), noFlip, true
	case "triangle", "flowChartExtract":
		return cat("M", w*a("adj", 50000), ",0L", w, ",", h, "L0,", h, "Z"), noFlip, true
	case "flowChartMerge":
		return cat("M0,0H", w, "L", w/2, ",", h, "Z"), noFlip, true
	case "rtTriangle":
		return cat("M0,0L", w, ",", h, "L0,", h, "Z"), noFlip, true
	case "parallelogram", "flowChartInputOutput":
		o := math.Min(m*a("adj", 25000), w)
		if prst == "flowChartInputOutput" {
			o = w * 0.2
		}
		return cat("M", o, ",0H", w, "L", w-o, ",", h, "H0Z"), noFlip, true
	case "trapezoid", "flowChartManualOperation":
		o := float64(w * 0.2)
		if prst == "flowChartManualOperation" {
			return cat("M0,0H", w, "L", w-o, ",", h, "H", o, "Z"), noFlip, true
		}
		return cat("M", o, ",0H", w-o, "L", w, ",", h, "H0Z"), noFlip, true
	case "hexagon", "flowChartPreparation":
		o := float64(w * 0.2)
		if prst == "hexagon" {
			o = math.Min(m*a("adj", 25000), w/2)
		}
		return cat("M", o, ",0H", w-o, "L", w, ",", h/2, "L", w-o, ",", h, "H", o, "L0,", h/2, "Z"), noFlip, true
	case "homePlate":
		o := math.Min(m*a("adj", 50000), w)
		return cat("M0,0H", w-o, "L", w, ",", h/2, "L", w-o, ",", h, "H0Z"), noFlip, true
	case "chevron":
		o := math.Min(m*a("adj", 50000), w)
		return cat("M0,0H", w-o, "L", w, ",", h/2, "L", w-o, ",", h, "H0L", o, ",", h/2, "Z"), noFlip, true
	case "flowChartMagneticDisk", "can":
		ry := h / 6
		return cat("M0,", ry, "A", w/2, ",", ry, " 0 0 1 ", w, ",", ry, "V", h-ry, "A", w/2, ",", ry, " 0 0 1 0,", h-ry, "Z",
			"M0,", ry, "A", w/2, ",", ry, " 0 0 0 ", w, ",", ry), noFlip, true
	case "flowChartDocument", "flowChartMultidocument":
		return cat("M0,0H", w, "V", h*0.85, "C", w*0.75, ",", h*0.7, " ", w*0.25, ",", h*1.1, " 0,", h*0.9, "Z"), noFlip, true
	case "flowChartPredefinedProcess":
		return cat("M0,0H", w, "V", h, "H0ZM", w/8, ",0V", h, "M", w*7/8, ",0V", h), noFlip, true
	case "flowChartManualInput":
		return cat("M0,", h/5, "L", w, ",0V", h, "H0Z"), noFlip, true
	case "flowChartOffpageConnector":
		return cat("M0,0H", w, "V", h*0.8, "L", w/2, ",", h, "L0,", h*0.8, "Z"), noFlip, true
	case "leftBracket":
		r := math.Min(m*a("adj", 8333), h/2)
		return cat("M", w, ",0A", w, ",", r, " 0 0 0 0,", r, "V", h-r, "A", w, ",", r, " 0 0 0 ", w, ",", h), noFlip, true
	case "rightBracket":
		r := math.Min(m*a("adj", 8333), h/2)
		return cat("M0,0A", w, ",", r, " 0 0 1 ", w, ",", r, "V", h-r, "A", w, ",", r, " 0 0 1 0,", h), noFlip, true
	case "leftBrace":
		return cat("M", w, ",0Q", w/2, ",0 ", w/2, ",", h*0.08, "V", h*0.42, "Q", w/2, ",", h/2, " 0,", h/2,
			"Q", w/2, ",", h/2, " ", w/2, ",", h*0.58, "V", h*0.92, "Q", w/2, ",", h, " ", w, ",", h), noFlip, true
	case "rightBrace":
		return cat("M0,0Q", w/2, ",0 ", w/2, ",", h*0.08, "V", h*0.42, "Q", w/2, ",", h/2, " ", w, ",", h/2,
			"Q", w/2, ",", h/2, " ", w/2, ",", h*0.58, "V", h*0.92, "Q", w/2, ",", h, " 0,", h), noFlip, true
	case "bracketPair":
		r := float64(m * 0.17)
		return cat("M", r, ",0Q0,0 0,", r, "V", h-r, "Q0,", h, " ", r, ",", h,
			"M", w-r, ",0Q", w, ",0 ", w, ",", r, "V", h-r, "Q", w, ",", h, " ", w-r, ",", h), noFlip, true
	case "rightArrow", "leftArrow":
		t, hd := a("adj1", 50000), a("adj2", 50000)
		hl, y1, y2 := math.Min(m*hd, w), h*(1-t)/2, h*(1+t)/2
		d := cat("M0,", y1, "H", w-hl, "V0L", w, ",", h/2, "L", w-hl, ",", h, "V", y2, "H0Z")
		if prst == "leftArrow" {
			return d, flipAcross, true
		}
		return d, noFlip, true
	case "downArrow", "upArrow":
		t, hd := a("adj1", 50000), a("adj2", 50000)
		hl, x1, x2 := math.Min(m*hd, h), w*(1-t)/2, w*(1+t)/2
		d := cat("M", x1, ",0V", h-hl, "H0L", w/2, ",", h, "L", w, ",", h-hl, "H", x2, "V0Z")
		if prst == "upArrow" {
			return d, flipDown, true
		}
		return d, noFlip, true
	case "wedgeRectCallout", "wedgeRoundRectCallout", "wedgeEllipseCallout":
		px, py := w/2+float64(w*a("adj1", -20833)), h/2+float64(h*a("adj2", 62500))
		body := rectangle
		if prst == "wedgeEllipseCallout" {
			body = ellipse
		}
		bx := math.Min(math.Max(px, w*0.2), w*0.8)
		var by any = h / 2
		if py < 0 {
			by = 0
		} else if py > h {
			by = h
		}
		return body + cat("M", bx-float64(w*0.08), ",", by, "L", px, ",", py, "L", bx+float64(w*0.08), ",", by), noFlip, true
	case "line", "straightConnector1":
		return cat("M0,0L", w, ",", h), noFlip, true
	case "bentConnector2":
		return cat("M0,0H", w, "V", h), noFlip, true
	case "bentConnector3":
		return cat("M0,0H", w*a("adj1", 50000), "V", h, "H", w), noFlip, true
	case "bentConnector4":
		return cat("M0,0H", w*a("adj1", 50000), "V", h*a("adj2", 50000), "H", w, "V", h), noFlip, true
	case "bentConnector5":
		return cat("M0,0H", w*a("adj1", 50000), "V", h*a("adj2", 50000), "H", w*a("adj3", 50000), "V", h, "H", w), noFlip, true
	case "curvedConnector2":
		return cat("M0,0Q", w, ",0 ", w, ",", h), noFlip, true
	case "curvedConnector3", "curvedConnector4":
		x := w * a("adj1", 50000)
		return cat("M0,0C", x, ",0 ", x, ",", h, " ", w, ",", h), noFlip, true
	}
	return "", noFlip, false
}

// pi is a variable so that an angle is turned to radians in float64, as the first implementation's were.
var pi float64 = math.Pi
var degree = pi / 180

// customPath returns the path of a shape that gives its own, scaled into a w by h box.
func customPath(cg *ooxml.Node, w, h float64) string {
	d := ""
	pair := func(p [2]float64) string { return f2(p[0]) + "," + f2(p[1]) }
	for _, path := range cg.All(ooxml.A, "path") {
		size := func(name string) float64 {
			if !has(path, name) {
				return 0
			}
			return ooxml.Float(path.Must(name))
		}
		pw, ph, sx, sy := size("w"), size("h"), 1/ooxml.EMU, 1/ooxml.EMU
		if pw != 0 {
			sx = w / pw
		}
		if ph != 0 {
			sy = h / ph
		}
		cur := [2]float64{}
		for _, c := range path.Children {
			var pts [][2]float64
			for _, p := range c.FindAll(ooxml.A, "pt") {
				pts = append(pts, [2]float64{ooxml.Float(p.Must("x")) * sx, ooxml.Float(p.Must("y")) * sy})
			}
			first := func() [2]float64 {
				if len(pts) == 0 {
					ooxml.Fail("a custom shape's <%s> has no point", c.Local)
				}
				return pts[0]
			}
			all := func() string {
				s := ""
				for i, p := range pts {
					if i > 0 {
						s += " "
					}
					s += pair(p)
				}
				return s
			}
			switch c.Local {
			case "moveTo":
				d += "M" + pair(first())
			case "lnTo":
				d += "L" + pair(first())
			case "cubicBezTo":
				d += "C" + all()
			case "quadBezTo":
				d += "Q" + all()
			case "close":
				d += "Z"
			case "arcTo":
				wr, hr := ooxml.Float(c.Must("wR"))*sx, ooxml.Float(c.Must("hR"))*sy
				st, sw := float64(ooxml.Int(c.Must("stAng")))/60000*degree, float64(ooxml.Int(c.Must("swAng")))/60000*degree
				cx, cy := cur[0]-float64(wr*math.Cos(st)), cur[1]-float64(hr*math.Sin(st))
				pts = [][2]float64{{cx + float64(wr*math.Cos(st+sw)), cy + float64(hr*math.Sin(st+sw))}}
				large, sweep := "0", "0"
				if math.Abs(sw) > pi {
					large = "1"
				}
				if sw > 0 {
					sweep = "1"
				}
				d += "A" + f2(wr) + "," + f2(hr) + " 0 " + large + " " + sweep + " " + pair(pts[0])
			}
			if len(pts) > 0 {
				cur = pts[len(pts)-1]
			}
		}
	}
	return d
}
