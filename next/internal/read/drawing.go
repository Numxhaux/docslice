package read

import (
	"path"
	"strings"

	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/ooxml"
)

// What both formats draw the same way: groups, pictures, lines and shapes that hold text.

// media returns the bytes of an image file in folder, by the name Shape.Image gives, and whether the file has it.
func media(z *ooxml.Zip, folder, name string) (data []byte, ok bool, err error) {
	defer ooxml.Caught(&err)
	full := folder + path.Base(name)
	if !z.Has(full) {
		return nil, false, nil
	}
	return z.Read(full), true, nil
}

// imageNames maps each image relationship to the name of the image file it points to.
func imageNames(rels ooxml.Rels) map[string]string {
	out := map[string]string{}
	for _, r := range rels {
		if r.Kind == "image" {
			out[r.ID] = path.Base(r.Target)
		}
	}
	return out
}

// imageOf returns the name of the image file a picture shows.
func imageOf(pic *ooxml.Node, images map[string]string) string {
	embed, _ := pic.Within(ooxml.A, "blip").AttrNS(ooxml.R, "embed")
	return images[embed]
}

// enterGroup returns the map of what lies in a group, and the id of the outermost group it lies in.
func enterGroup(m ooxml.Map, xfrm *ooxml.Node, box model.Box, top, id string) (ooxml.Map, string) {
	if top == "" {
		top = id
	}
	return m.Inside(xfrm, box), top
}

// isLine reports whether a shape is drawn as a line.
func isLine(el *ooxml.Node, geometry string) bool {
	return el.Local == "cxnSp" || ooxml.IsLineGeometry(geometry)
}

// paragraphsOf returns the paragraphs of an element's text body that have text; none when it has no text body.
func paragraphsOf(el *ooxml.Node) []ooxml.Para {
	if tx := el.Child("txBody"); tx != nil {
		return ooxml.Paragraphs(tx)
	}
	return nil
}

// joined returns the texts of the paragraphs, sep between each.
func joined(paras []ooxml.Para, sep string) string {
	return strings.Join(ooxml.Texts(paras), sep)
}

// addTextShape adds a shape and the paragraphs it holds.
func addTextShape(pg *model.Page, s model.Shape, paras []ooxml.Para) {
	pg.Shapes = append(pg.Shapes, s)
	for _, para := range paras {
		pg.Paragraphs = append(pg.Paragraphs, model.Paragraph{Frame: s.Box, Text: para.Text, Level: para.Level, Owner: s.ID})
	}
}
