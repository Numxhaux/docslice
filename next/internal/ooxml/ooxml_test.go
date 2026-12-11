package ooxml_test

import (
	"archive/zip"
	"errors"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"testing"

	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/ooxml"
)

// zipOf writes a file holding the parts, in the order given, and opens it.
func zipOf(t *testing.T, parts ...[2]string) *ooxml.Zip {
	t.Helper()
	path := filepath.Join(t.TempDir(), "f.zip")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	for _, p := range parts {
		pw, err := w.Create(p[0])
		if err != nil {
			t.Fatal(err)
		}
		pw.Write([]byte(p[1]))
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()
	z, err := ooxml.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { z.Close() })
	return z
}

// tree reads XML that declares the a: and p: namespaces on its root.
func tree(t *testing.T, xml string) *ooxml.Node {
	t.Helper()
	return zipOf(t, [2]string{"x.xml", xml}).Tree("x.xml")
}

const ns = `xmlns:a="` + ooxml.A + `" xmlns:p="` + ooxml.P + `" xmlns:r="` + ooxml.R + `"`

// caught runs f and returns the error a Fail inside it raises.
func caught(f func()) (err error) {
	defer ooxml.Caught(&err)
	f()
	return nil
}

func TestNodeLookups(t *testing.T) {
	root := tree(t, `<p:root `+ns+` k="v" r:id="rId1">head<a:x n="1"><p:y n="deep"/></a:x>tail<p:x n="2"/><p:y n="3"/><a:x n="4"/></p:root>`)
	if root.Text != "head" {
		t.Errorf("Text = %q; want the text before the first child", root.Text)
	}
	if v, ok := root.Attr("k"); !ok || v != "v" {
		t.Errorf("Attr(k) = %q, %v", v, ok)
	}
	if _, ok := root.Attr("id"); ok {
		t.Error("Attr found an attribute that has a namespace")
	}
	if v, _ := root.AttrNS(ooxml.R, "id"); v != "rId1" {
		t.Errorf("AttrNS(r, id) = %q", v)
	}
	if root.AttrOr("missing", "def") != "def" || root.AttrOr("k", "def") != "v" {
		t.Error("AttrOr")
	}
	n := func(e *ooxml.Node) string { v, _ := e.Attr("n"); return v }
	if got := n(root.Child("x")); got != "1" {
		t.Errorf("Child(x) is n=%s; want the first in any namespace", got)
	}
	if got := n(root.Find(ooxml.P, "x")); got != "2" {
		t.Errorf("Find(p, x) is n=%s", got)
	}
	if got := n(root.Within(ooxml.P, "y")); got != "deep" {
		t.Errorf("Within(p, y) is n=%s; want the first in the file's order", got)
	}
	var all []string
	for _, e := range root.All(ooxml.P, "y") {
		all = append(all, n(e))
	}
	if !slices.Equal(all, []string{"deep", "3"}) {
		t.Errorf("All(p, y) = %v", all)
	}
	if len(root.All(ooxml.P, "root")) != 1 {
		t.Error("All leaves out the node itself")
	}
	var found []string
	for _, e := range root.FindAll(ooxml.A, "x") {
		found = append(found, n(e))
	}
	if !slices.Equal(found, []string{"1", "4"}) {
		t.Errorf("FindAll(a, x) = %v", found)
	}
	if len(root.Kids()) != 4 || root.Find(ooxml.A, "y") != nil {
		t.Error("Kids or Find")
	}
}

func TestNilNodeHasNothing(t *testing.T) {
	var n *ooxml.Node
	if _, ok := n.Attr("x"); ok {
		t.Error("Attr")
	}
	if n.AttrOr("x", "d") != "d" || n.Child("x") != nil || n.Kids() != nil || n.Find("", "x") != nil ||
		n.FindAll("", "x") != nil || n.Within("", "x") != nil || n.All("", "x") != nil {
		t.Error("a nil node has something")
	}
}

func TestMustFailsAsMalformed(t *testing.T) {
	root := tree(t, `<root><kid/></root>`)
	err := caught(func() { root.Must("gone") })
	var m ooxml.Malformed
	if !errors.As(err, &m) || m.What != "<root> has no gone" {
		t.Errorf("Must error = %v", err)
	}
	if err := caught(func() { root.MustChild("none") }); err == nil || err.Error() != "<root> has no <none>" {
		t.Errorf("MustChild error = %v", err)
	}
	if err := caught(func() { root.MustChild("kid") }); err != nil {
		t.Errorf("MustChild(kid) = %v", err)
	}
	for _, s := range []string{"1.5", "x", ""} {
		if caught(func() { ooxml.Int(s) }) == nil {
			t.Errorf("Int(%q) did not fail", s)
		}
	}
	if caught(func() { ooxml.Float("abc") }) == nil {
		t.Error("Float(abc) did not fail")
	}
	if ooxml.Int(" 42 ") != 42 || ooxml.Float(" -2.5 ") != -2.5 {
		t.Error("Int or Float of a number with spaces around it")
	}
}

func TestCaughtLetsOtherPanicsThrough(t *testing.T) {
	defer func() {
		if r := recover(); r != "not malformed" {
			t.Errorf("recovered %v", r)
		}
	}()
	caught(func() { panic("not malformed") })
	t.Error("the panic was swallowed")
}

func TestZip(t *testing.T) {
	z := zipOf(t, [2]string{"a/b.xml", "<first/>"}, [2]string{"a/b.xml", "<second/>"}, [2]string{"c.bin", "data"})
	names := z.Names()
	slices.Sort(names)
	if !slices.Equal(names, []string{"a/b.xml", "c.bin"}) {
		t.Errorf("Names() = %v", names)
	}
	if z.Tree("a/b.xml").Local != "first" {
		t.Error("a part listed twice is not read from its first entry")
	}
	if !z.Has("c.bin") || z.Has("d") || string(z.Read("c.bin")) != "data" {
		t.Error("Has or Read")
	}
	if err := caught(func() { z.Read("d") }); err == nil || err.Error() != "the file has no d" {
		t.Errorf("Read of a missing part: %v", err)
	}
	if err := caught(func() { z.Tree("c.bin") }); err == nil {
		t.Error("Tree of a part that is not XML did not fail")
	}
	if _, err := ooxml.Open(filepath.Join(t.TempDir(), "none.zip")); err == nil {
		t.Error("Open of a missing file")
	}
}

func TestRelsOf(t *testing.T) {
	rels := `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
		`<Relationship Id="rId1" Type="http://x/relationships/slideLayout" Target="../slideLayouts/slideLayout2.xml"/>` +
		`<Relationship Id="rId2" Type="http://x/relationships/hyperlink" Target="https://example.com" TargetMode="External"/>` +
		`<Relationship Id="rId3" Type="http://x/relationships/image" Target="/ppt/media/image9.png"/>` +
		`<Relationship Id="rId4" Type="http://x/relationships/image" Target="./img.png"/>` +
		`<Relationship Id="rId1" Type="http://x/relationships/notesSlide" Target="../notesSlides/n1.xml"/>` +
		`</Relationships>`
	z := zipOf(t, [2]string{"ppt/slides/_rels/slide1.xml.rels", rels})
	got := z.RelsOf("ppt/slides/slide1.xml")
	want := ooxml.Rels{
		{ID: "rId1", Kind: "notesSlide", Target: "ppt/notesSlides/n1.xml"},
		{ID: "rId3", Kind: "image", Target: "ppt/media/image9.png"},
		{ID: "rId4", Kind: "image", Target: "ppt/slides/img.png"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("RelsOf:\n got %+v\nwant %+v", got, want)
	}
	if r, ok := got.ByID("rId3"); !ok || r.Target != "ppt/media/image9.png" {
		t.Errorf("ByID(rId3) = %+v, %v", r, ok)
	}
	if _, ok := got.ByID("rId2"); ok {
		t.Error("an external relationship is kept")
	}
	if got.First("image") != "ppt/media/image9.png" || got.First("chart") != "" {
		t.Error("First")
	}
	if len(z.RelsOf("ppt/slides/slide2.xml")) != 0 {
		t.Error("a part with no relationships file has some")
	}
}

func xfrm(t *testing.T, attrs, inner string) *ooxml.Node {
	return tree(t, `<a:xfrm `+ns+` `+attrs+`>`+inner+`</a:xfrm>`)
}

func TestMapBoxAndInside(t *testing.T) {
	outer := xfrm(t, "", `<a:off x="952500" y="1905000"/><a:ext cx="1905000" cy="952500"/><a:chOff x="100" y="0"/><a:chExt cx="3810000" cy="0"/>`)
	b, ok := ooxml.Page().Box(outer)
	if !ok || b != (model.Box{X: 100, Y: 200, W: 200, H: 100}) {
		t.Fatalf("Box = %+v, %v", b, ok)
	}
	inner := ooxml.Page().Inside(outer, b)
	child := xfrm(t, "", `<a:off x="100" y="10"/><a:ext cx="1905000" cy="2"/>`)
	// x: 0.5 of the page's scale from 100 at chOff 100; y: chExt 0 counts as 1, so a unit is the whole box's height.
	if got, _ := inner.Box(child); got != (model.Box{X: 100, Y: 1200, W: 100, H: 200}) {
		t.Errorf("inner Box = %+v", got)
	}
	if _, ok := ooxml.Page().Box(xfrm(t, "", `<a:off x="0" y="0"/>`)); ok {
		t.Error("an xfrm without ext gives a box")
	}
	plain := xfrm(t, "", `<a:off x="0" y="0"/><a:ext cx="9525" cy="9525"/>`)
	if ooxml.Page().Inside(plain, b) != ooxml.Page() {
		t.Error("a group with no child extent changes the map")
	}
}

func TestParagraphs(t *testing.T) {
	tx := tree(t, `<p:txBody `+ns+`><a:bodyPr/>`+
		`<a:p><a:r><a:t> one </a:t></a:r><a:r><a:t>two</a:t></a:r></a:p>`+
		`<a:p><a:pPr lvl="3"/><a:r><a:t>a</a:t></a:r><a:br/><a:fld type="datetime"><a:t>b</a:t></a:fld></a:p>`+
		`<a:p><a:r><a:t>&#x3000;</a:t></a:r><a:br/></a:p>`+
		`<a:p><a:fld type="slidenum"><a:t>‹#›</a:t></a:fld></a:p>`+
		`<a:p><a:r><a:t>x</a:t><a:rPr/></a:r></a:p>`+
		`</p:txBody>`)
	got := ooxml.Paragraphs(tx)
	want := []ooxml.Para{{Text: "one two"}, {Text: "a\nb", Level: 3}, {Text: "‹#›", PageNumber: true}, {Text: "x"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Paragraphs:\n got %+v\nwant %+v", got, want)
	}
	if !slices.Equal(ooxml.Texts(got), []string{"one two", "a\nb", "‹#›", "x"}) {
		t.Error("Texts")
	}
}

func TestIdentGeometryTurn(t *testing.T) {
	sp := tree(t, `<p:sp `+ns+`><p:nvSpPr><p:cNvPr id="7" name="n"/></p:nvSpPr><p:spPr><a:prstGeom prst="ellipse"/></p:spPr></p:sp>`)
	if id, ok := ooxml.Ident(sp); !ok || id != "7" {
		t.Errorf("Ident = %q, %v", id, ok)
	}
	if _, ok := ooxml.Ident(tree(t, `<p:sp `+ns+`/>`)); ok {
		t.Error("an empty element has an id")
	}
	if g, geom := ooxml.Geometry(sp.Child("spPr")); g != "ellipse" || geom == nil {
		t.Errorf("Geometry = %q", g)
	}
	if g, geom := ooxml.Geometry(tree(t, `<p:spPr `+ns+`><a:custGeom/></p:spPr>`)); g != "custom" || geom != nil {
		t.Errorf("Geometry of a custom shape = %q", g)
	}
	if g, _ := ooxml.Geometry(tree(t, `<p:spPr/>`)); g != "" {
		t.Errorf("Geometry of none = %q", g)
	}
	if ooxml.Turn(nil) != 0 || ooxml.Turn(xfrm(t, `rot="10800000"`, "")) != math.Pi {
		t.Error("Turn")
	}
	if !ooxml.IsLineGeometry("line") || !ooxml.IsLineGeometry("straightConnector1") || ooxml.IsLineGeometry("bentConnector3") {
		t.Error("IsLineGeometry")
	}
}

func TestDrawn(t *testing.T) {
	for _, c := range []struct {
		spPr, style      string
		filled, outlined bool
	}{
		{``, ``, false, false},
		{`<a:solidFill/>`, ``, true, false},
		{`<a:ln><a:gradFill/></a:ln>`, ``, false, true},
		{``, `<a:fillRef idx="1"/><a:lnRef idx="2"/>`, true, true},
		{``, `<a:fillRef idx="0"/><a:lnRef idx="0"/>`, false, false},
		{`<a:noFill/><a:ln><a:noFill/></a:ln>`, `<a:fillRef idx="1"/><a:lnRef idx="2"/>`, false, false},
		{`<a:pattFill/><a:ln><a:blipFill/></a:ln>`, ``, true, true},
	} {
		el := tree(t, `<p:sp `+ns+`><p:spPr>`+c.spPr+`</p:spPr><p:style>`+c.style+`</p:style></p:sp>`)
		f, o := ooxml.Drawn(el, el.Child("spPr"))
		if f != c.filled || o != c.outlined {
			t.Errorf("Drawn(%s | %s) = %v, %v; want %v, %v", c.spPr, c.style, f, o, c.filled, c.outlined)
		}
	}
}

func p(x, y float64) model.Point { return model.Point{X: x, Y: y} }

func TestLineOfPath(t *testing.T) {
	b := model.Box{X: 10, Y: 20, W: 100, H: 40}
	for _, c := range []struct {
		attrs, geometry, adj string
		want                 []model.Point
	}{
		{``, "line", ``, []model.Point{p(10, 20), p(110, 60)}},
		{`flipH="1"`, "line", ``, []model.Point{p(110, 20), p(10, 60)}},
		{`flipV="1"`, "straightConnector1", ``, []model.Point{p(10, 60), p(110, 20)}},
		{``, "bentConnector2", ``, []model.Point{p(10, 20), p(110, 20), p(110, 60)}},
		{``, "bentConnector3", ``, []model.Point{p(10, 20), p(60, 20), p(60, 60), p(110, 60)}},
		{``, "bentConnector3", `<a:gd name="adj1" fmla="val -25000"/>`, []model.Point{p(10, 20), p(-15, 20), p(-15, 60), p(110, 60)}},
		{``, "bentConnector4", `<a:gd name="adj1" fmla="val 25000"/><a:gd name="adj2" fmla="val 150000"/>`,
			[]model.Point{p(10, 20), p(35, 20), p(35, 80), p(110, 80), p(110, 60)}},
		{`rot="10800000"`, "line", ``, []model.Point{p(110, 60), p(10, 20)}},
	} {
		el := tree(t, `<p:cxnSp `+ns+`><p:nvCxnSpPr><p:cNvPr id="3"/></p:nvCxnSpPr><p:spPr><a:prstGeom prst="`+c.geometry+`"><a:avLst>`+c.adj+`</a:avLst></a:prstGeom></p:spPr></p:cxnSp>`)
		sp := el.Child("spPr")
		line := ooxml.LineOf(el, sp, xfrm(t, c.attrs, ""), sp.Child("prstGeom"), "3", b, c.geometry, "")
		if len(line.Path) != len(c.want) {
			t.Errorf("%s %s: path %v, want %v", c.geometry, c.attrs, line.Path, c.want)
			continue
		}
		for i := range c.want {
			if math.Abs(line.Path[i].X-c.want[i].X) > 1e-9 || math.Abs(line.Path[i].Y-c.want[i].Y) > 1e-9 {
				t.Errorf("%s %s: path %v, want %v", c.geometry, c.attrs, line.Path, c.want)
				break
			}
		}
		if line.Ends != [2]model.Point{line.Path[0], line.Path[len(line.Path)-1]} {
			t.Errorf("Ends %v are not the path's ends", line.Ends)
		}
	}
}

func TestLineOfTurnKeepsTheCentreAndLength(t *testing.T) {
	b := model.Box{X: 0, Y: 0, W: 120, H: 50}
	el := tree(t, `<p:cxnSp `+ns+`><p:spPr/></p:cxnSp>`)
	for rot := 0; rot < 21600000; rot += 1234567 {
		x := xfrm(t, `rot="`+strconv.Itoa(rot)+`"`, "")
		line := ooxml.LineOf(el, el.Child("spPr"), x, nil, "", b, "line", "")
		a, z := line.Ends[0], line.Ends[1]
		if math.Abs((a.X+z.X)/2-60) > 1e-9 || math.Abs((a.Y+z.Y)/2-25) > 1e-9 || math.Abs(math.Hypot(z.X-a.X, z.Y-a.Y)-130) > 1e-9 {
			t.Errorf("rot %d: ends %v", rot, line.Ends)
		}
	}
}

func TestLineOfEndsAndLook(t *testing.T) {
	el := tree(t, `<p:cxnSp `+ns+`><p:nvCxnSpPr><p:cNvPr id="3"/><p:cNvCxnSpPr><a:stCxn id="8" idx="1"/></p:cNvCxnSpPr></p:nvCxnSpPr>`+
		`<p:spPr><a:ln><a:prstDash val="sysDot"/><a:headEnd type="none"/><a:tailEnd type="stealth"/></a:ln></p:spPr></p:cxnSp>`)
	line := ooxml.LineOf(el, el.Child("spPr"), nil, nil, "3", model.Box{W: 1, H: 1}, "line", "g")
	if line.Connects != [2]string{"8", ""} || !line.Dashed || line.Arrow != [2]bool{false, true} || line.Group != "g" || line.ID != "3" {
		t.Errorf("LineOf = %+v", line)
	}
	if caught(func() {
		g := tree(t, `<a:prstGeom `+ns+` prst="bentConnector3"><a:avLst><a:gd name="adj1" fmla="val"/></a:avLst></a:prstGeom>`)
		ooxml.LineOf(el, el.Child("spPr"), nil, g, "3", model.Box{}, "bentConnector3", "")
	}) == nil {
		t.Error("an adjustment without a value did not fail")
	}
}

func TestAnAlternateContentGivesItsChoiceElseItsFallback(t *testing.T) {
	root := tree(t, `<wsDr xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006"><a/>`+
		`<mc:AlternateContent><mc:Choice><b/></mc:Choice><mc:Fallback><c/></mc:Fallback></mc:AlternateContent>`+
		`<mc:AlternateContent><mc:Choice/><mc:Fallback><d/></mc:Fallback></mc:AlternateContent><mc:AlternateContent><mc:Choice/></mc:AlternateContent>`+
		`<mc:AlternateContent><mc:Choice><mc:AlternateContent><mc:Choice><e/></mc:Choice></mc:AlternateContent></mc:Choice></mc:AlternateContent>`+
		`<mc:AlternateContent><mc:Fallback><x/></mc:Fallback><mc:Choice><f/></mc:Choice><mc:Choice><y/></mc:Choice></mc:AlternateContent></wsDr>`)
	var got []string
	for _, an := range ooxml.Anchors(root) {
		got = append(got, an.Local)
	}
	if !reflect.DeepEqual(got, []string{"a", "b", "d", "e", "f"}) {
		t.Errorf("anchors %v", got)
	}
}
