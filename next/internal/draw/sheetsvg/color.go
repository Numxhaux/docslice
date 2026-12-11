// Package sheetsvg draws a sheet as SVG from the file's XML alone: cells, borders, fills and plain shapes. A chart
// is left as a marked hole.
package sheetsvg

import (
	"fmt"
	"math"
	"strconv"

	"github.com/marromugi/docslice/internal/ooxml"
)

// theme maps a theme color's name to its six hex digits.
type theme map[string]string

func themeColors(z *ooxml.Zip, part string) theme {
	scheme := z.Tree(part).Within(ooxml.A, "clrScheme")
	if scheme == nil {
		ooxml.Fail("%s has no color scheme", part)
	}
	th := theme{}
	for _, c := range scheme.Children {
		if len(c.Children) == 0 {
			ooxml.Fail("%s: the theme color %s has no value", part, c.Local)
		}
		v := c.Children[0]
		if v.Local == "srgbClr" {
			th[c.Local], _ = v.Attr("val")
		} else {
			th[c.Local], _ = v.Attr("lastClr")
		}
	}
	for alias, name := range map[string]string{"tx1": "dk1", "bg1": "lt1", "tx2": "dk2", "bg2": "lt2"} {
		rgb, ok := th[name]
		if !ok {
			ooxml.Fail("%s: the theme has no %s", part, name)
		}
		th[alias] = rgb
	}
	return th
}

// change is one of the changes a color element lists for its color, with its amount from 0 to 1.
type change struct {
	kind   string
	amount float64
}

// adjusted returns "#RRGGBB" for six hex digits with the changes made in order.
func adjusted(rgb string, changes []change) string {
	if len(rgb) < 6 {
		ooxml.Fail("%q is not a color", rgb)
	}
	var c [3]float64
	for i := range c {
		v, err := strconv.ParseUint(rgb[2*i:2*i+2], 16, 8)
		if err != nil {
			ooxml.Fail("%q is not a color", rgb)
		}
		c[i] = float64(v)
	}
	for _, ch := range changes {
		for i, x := range c {
			switch ch.kind {
			case "lumMod", "shade":
				c[i] = x * ch.amount
			case "lumOff":
				c[i] = x + float64(255*ch.amount)
			case "tint":
				c[i] = x + float64((255-x)*(1-ch.amount))
			}
		}
	}
	level := func(x float64) int { return int(math.Max(0, math.Min(255, math.RoundToEven(x)))) }
	return fmt.Sprintf("#%02X%02X%02X", level(c[0]), level(c[1]), level(c[2]))
}

// drawingColor returns the color a DrawingML element holds as an srgbClr, schemeClr, sysClr or prstClr child.
func drawingColor(holder *ooxml.Node, th theme) (string, bool) {
	for _, c := range holder.Kids() {
		var rgb string
		switch c.Local {
		case "srgbClr":
			rgb, _ = c.Attr("val")
		case "schemeClr":
			name, _ := c.Attr("val")
			var ok bool
			if rgb, ok = th[name]; !ok {
				rgb = "000000"
			}
		case "sysClr":
			rgb = c.AttrOr("lastClr", "000000")
		case "prstClr":
			switch name, _ := c.Attr("val"); name {
			case "black":
				rgb = "000000"
			case "white":
				rgb = "FFFFFF"
			default:
				rgb = "808080"
			}
		default:
			continue
		}
		var changes []change
		for _, m := range c.Children {
			changes = append(changes, change{m.Local, float64(ooxml.Int(m.AttrOr("val", "0"))) / 100000})
		}
		return adjusted(rgb, changes), true
	}
	return "", false
}

// drawingColorOr returns the color the element holds, or the fallback.
func drawingColorOr(holder *ooxml.Node, th theme, fallback string) string {
	if c, ok := drawingColor(holder, th); ok {
		return c
	}
	return fallback
}

var indexed = map[int]string{0: "000000", 1: "FFFFFF", 2: "FF0000", 3: "00FF00", 4: "0000FF", 5: "FFFF00", 6: "FF00FF", 7: "00FFFF",
	8: "000000", 9: "FFFFFF", 10: "FF0000", 11: "00FF00", 12: "0000FF", 13: "FFFF00", 14: "FF00FF",
	15: "00FFFF", 22: "C0C0C0", 23: "808080", 26: "FFFFCC", 27: "CCFFFF", 31: "CCCCFF", 41: "CCFFFF",
	42: "CCFFCC", 43: "FFFF99", 44: "99CCFF", 45: "FF99CC", 46: "CC99FF", 47: "FFCC99", 55: "969696",
	64: "000000", 65: "FFFFFF"}

var themeOrder = []string{"lt1", "dk1", "lt2", "dk2", "accent1", "accent2", "accent3", "accent4", "accent5", "accent6", "hlink", "folHlink"}

// has reports whether the element has the attribute with something in it.
func has(n *ooxml.Node, name string) bool {
	v, _ := n.Attr(name)
	return v != ""
}

// sheetColor returns the color a SpreadsheetML color element gives: by rgb, by theme and tint, or by index.
func sheetColor(el *ooxml.Node, th theme) (string, bool) {
	switch {
	case el == nil:
		return "", false
	case has(el, "rgb"):
		rgb, _ := el.Attr("rgb")
		return "#" + rgb[max(0, len(rgb)-6):], true
	case has(el, "theme"):
		base := "000000"
		if i := ooxml.Int(el.Must("theme")); i >= 0 && i < len(themeOrder) {
			if rgb, ok := th[themeOrder[i]]; ok {
				base = rgb
			}
		} else if i < 0 {
			ooxml.Fail("%d is not a theme color", i)
		}
		tint := ooxml.Float(el.AttrOr("tint", "0"))
		switch {
		case tint > 0:
			return adjusted(base, []change{{"tint", 1 - tint}}), true
		case tint < 0:
			return adjusted(base, []change{{"shade", 1 + tint}}), true
		}
		return adjusted(base, nil), true
	case has(el, "indexed"):
		rgb, ok := indexed[ooxml.Int(el.Must("indexed"))]
		if !ok {
			rgb = "000000"
		}
		return "#" + rgb, true
	}
	return "", false
}

func sheetColorOr(el *ooxml.Node, th theme, fallback string) string {
	if c, ok := sheetColor(el, th); ok {
		return c
	}
	return fallback
}
