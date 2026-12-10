package read

import (
	"math"
	"path"
	"strings"

	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/ooxml"
)

// pptx reads a slide's materials from its XML. Nothing here interprets them.
type pptx struct{ z *ooxml.Zip }

func openPptx(file string) (Reader, error) {
	z, err := ooxml.Open(file)
	if err != nil {
		return nil, err
	}
	return &pptx{z}, nil
}

func (p *pptx) Close() error              { return p.z.Close() }
func (p *pptx) Titles() ([]string, error) { return nil, nil }
func (p *pptx) Hidden() ([]int, error)    { return nil, nil }

func (p *pptx) Count() (n int, err error) {
	defer ooxml.Caught(&err)
	return len(p.z.Tree("ppt/presentation.xml").Child("sldIdLst").Kids()), nil
}

func (p *pptx) Image(name string) (data []byte, ok bool, err error) {
	defer ooxml.Caught(&err)
	full := "ppt/media/" + path.Base(name)
	if !p.z.Has(full) {
		return nil, false, nil
	}
	return p.z.Read(full), true, nil
}

// placeholder returns the placeholder a shape stands in for, or nil.
func placeholder(el *ooxml.Node) *ooxml.Node {
	if el.Local != "sp" {
		return nil
	}
	return el.Find(ooxml.P, "nvSpPr").Find(ooxml.P, "nvPr").Find(ooxml.P, "ph")
}

// turned returns the box a shape covers once turned by its rotation, about its centre; nil when the turn leaves the box as it is.
func turned(box model.Box, xfrm *ooxml.Node) *model.Box {
	rad := ooxml.Turn(xfrm)
	if rad == 0 || math.Sin(rad) == 0 {
		return nil
	}
	c, s := math.Abs(math.Cos(rad)), math.Abs(math.Sin(rad))
	w, h := float64(box.W*c)+float64(box.H*s), float64(box.W*s)+float64(box.H*c)
	cx, cy := box.X+box.W/2, box.Y+box.H/2
	return &model.Box{X: cx - w/2, Y: cy - h/2, W: w, H: h}
}

func (p *pptx) Page(number int) (pg *model.Page, err error) {
	defer ooxml.Caught(&err)
	z := p.z
	pres := z.Tree("ppt/presentation.xml")
	ids := pres.Child("sldIdLst").Kids()
	if number < 1 || number > len(ids) {
		return nil, NoPage{"slide", number, len(ids)}
	}
	rid, _ := ids[number-1].AttrNS(ooxml.R, "id")
	rel, ok := z.RelsOf("ppt/presentation.xml").ByID(rid)
	if !ok {
		ooxml.Fail("slide %d is not among the presentation's parts", number)
	}
	slide := rel.Target
	slideRels := z.RelsOf(slide)
	layout := slideRels.First("slideLayout")
	master := ""
	if layout != "" {
		master = z.RelsOf(layout).First("slideMaster")
	}
	size := pres.Child("sldSz")
	pg = &model.Page{Number: number, Width: float64(ooxml.Int(size.Must("cx"))) / ooxml.EMU, Height: float64(ooxml.Int(size.Must("cy"))) / ooxml.EMU}

	tree := z.Tree(slide).Within(ooxml.P, "spTree")
	images := map[string]string{}
	for _, r := range slideRels {
		if r.Kind == "image" {
			images[r.ID] = path.Base(r.Target)
		}
	}
	var above []*ooxml.Node // the layout's shapes, then the master's
	for _, part := range []string{layout, master} {
		if part != "" {
			above = append(above, z.Tree(part).Within(ooxml.P, "spTree"))
		}
	}

	// A placeholder with no position of its own takes the layout's, then the master's.
	inherited := func(ph *ooxml.Node) (model.Box, bool) {
		idx, _ := ph.Attr("idx")
		for _, t := range above {
			for _, cand := range t.Kids() {
				cp := placeholder(cand)
				if cp == nil {
					continue
				}
				cidx, _ := cp.Attr("idx")
				if idx != "" && cidx == idx || cp.AttrOr("type", "body") == ph.AttrOr("type", "body") {
					if xf := cand.Child("spPr").Child("xfrm"); xf != nil {
						if box, ok := ooxml.Page().Box(xf); ok {
							return box, true
						}
					}
				}
			}
		}
		return model.Box{}, false
	}

	var walk func(el *ooxml.Node, m ooxml.Map, top string)
	walk = func(el *ooxml.Node, m ooxml.Map, top string) {
		id, _ := ooxml.Ident(el)
		switch el.Local {
		case "grpSp":
			xf := el.Child("grpSpPr").Child("xfrm")
			if xf == nil {
				return
			}
			box, ok := m.Box(xf)
			if !ok {
				return
			}
			if top == "" {
				top = id
			}
			inner := m.Inside(xf, box)
			for _, c := range el.Children {
				walk(c, inner, top)
			}
			return
		case "graphicFrame":
			xf := el.Child("xfrm")
			if xf == nil {
				return
			}
			box, ok := m.Box(xf)
			if !ok {
				return
			}
			tbl := el.Within(ooxml.A, "tbl")
			if tbl == nil {
				pg.Shapes = append(pg.Shapes, model.Shape{ID: id, Box: box, Kind: model.KindPicture, Group: top})
				return
			}
			var rows [][]string
			for _, tr := range tbl.FindAll(ooxml.A, "tr") {
				row := []string{}
				for _, tc := range tr.FindAll(ooxml.A, "tc") {
					text := ""
					if tx := tc.Child("txBody"); tx != nil {
						text = strings.Join(ooxml.Texts(ooxml.Paragraphs(tx)), " ")
					}
					row = append(row, text)
				}
				rows = append(rows, row)
			}
			pg.Tables = append(pg.Tables, model.Table{Box: box, Rows: rows, ID: id})
			return
		case "sp", "cxnSp", "pic":
		default:
			return
		}
		sp := el.Child("spPr")
		xf := sp.Child("xfrm")
		ph := placeholder(el)
		var box model.Box
		ok := false
		if xf != nil {
			box, ok = m.Box(xf)
		} else if ph != nil {
			box, ok = inherited(ph)
		}
		if !ok {
			return
		}
		geometry, geom := ooxml.Geometry(sp)
		if el.Local == "pic" {
			embed, _ := el.Within(ooxml.A, "blip").AttrNS(ooxml.R, "embed")
			pg.Shapes = append(pg.Shapes, model.Shape{ID: id, Box: box, Turned: turned(box, xf), Kind: model.KindPicture, Group: top, Image: images[embed]})
			return
		}
		if xf != nil && (el.Local == "cxnSp" || ooxml.IsLineGeometry(geometry)) {
			pg.Lines = append(pg.Lines, ooxml.LineOf(el, sp, xf, geom, id, box, geometry, top))
			return
		}
		var paras []ooxml.Para
		if tx := el.Child("txBody"); tx != nil {
			paras = ooxml.Paragraphs(tx)
		}
		text := strings.Join(ooxml.Texts(paras), "\n")
		numbers := len(paras) > 0
		for _, para := range paras {
			numbers = numbers && para.PageNumber
		}
		if kind, _ := ph.Attr("type"); ph != nil && kind == "sldNum" || numbers {
			pg.PageNumberBoxes = append(pg.PageNumberBoxes, box)
			return
		}
		if ph != nil && len(paras) == 0 {
			return // an empty placeholder draws nothing
		}
		filled, outlined := ooxml.Drawn(el, sp)
		pg.Shapes = append(pg.Shapes, model.Shape{ID: id, Box: box, Turned: turned(box, xf), Kind: model.KindShape, Text: text, Geometry: geometry, Group: top,
			FrameOnly: text != "" && (!filled && !outlined || ph != nil && geometry == "")})
		for _, para := range paras {
			pg.Paragraphs = append(pg.Paragraphs, model.Paragraph{Frame: box, Text: para.Text, Level: para.Level, Owner: id})
		}
	}
	for _, el := range tree.Kids() {
		walk(el, ooxml.Page(), "")
	}

	var backdropText func(el *ooxml.Node, m ooxml.Map)
	backdropText = func(el *ooxml.Node, m ooxml.Map) {
		switch {
		case el.Local == "grpSp":
			xf := el.Child("grpSpPr").Child("xfrm")
			if xf == nil {
				return
			}
			if box, ok := m.Box(xf); ok {
				for _, c := range el.Children {
					backdropText(c, m.Inside(xf, box))
				}
			}
		case el.Local == "sp" && placeholder(el) == nil:
			xf := el.Child("spPr").Child("xfrm")
			if xf == nil {
				return
			}
			box, ok := m.Box(xf)
			text := ""
			if tx := el.Child("txBody"); tx != nil {
				text = strings.Join(ooxml.Texts(ooxml.Paragraphs(tx)), "")
			}
			if ok && text != "" {
				pg.BackdropTexts = append(pg.BackdropTexts, model.BoxText{Box: box, Text: text})
			}
		}
	}
	for _, t := range above {
		for _, el := range t.Kids() {
			backdropText(el, ooxml.Page())
		}
	}
	for _, t := range above {
		for _, el := range t.Kids() {
			switch el.Local {
			case "sp", "cxnSp", "pic", "grpSp", "graphicFrame":
			default:
				continue
			}
			if placeholder(el) != nil {
				continue
			}
			if xf := el.Within(ooxml.A, "xfrm"); xf != nil {
				if box, ok := ooxml.Page().Box(xf); ok {
					pg.Backdrop = append(pg.Backdrop, model.Box{X: box.X, Y: box.Y, W: math.Max(box.W, 1), H: math.Max(box.H, 1)})
				}
			}
		}
	}
	return pg, nil
}
