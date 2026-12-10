package read_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/read"
)

// The expected pages are what the first implementation's reader gives for testdata/slides.

func openSlides(t *testing.T) read.Reader {
	t.Helper()
	r, err := read.Open(zipDir(t, "slides", ".pptx"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close() })
	return r
}

func TestPptxCountTitlesHidden(t *testing.T) {
	r := openSlides(t)
	if n, err := r.Count(); err != nil || n != 2 {
		t.Errorf("Count() = %d, %v; want 2", n, err)
	}
	if titles, err := r.Titles(); err != nil || titles != nil {
		t.Errorf("Titles() = %v, %v; want nil", titles, err)
	}
	if hidden, err := r.Hidden(); err != nil || len(hidden) != 0 {
		t.Errorf("Hidden() = %v, %v; want none", hidden, err)
	}
}

func TestPptxNoPage(t *testing.T) {
	r := openSlides(t)
	for _, n := range []int{0, 3} {
		_, err := r.Page(n)
		var np read.NoPage
		if !errors.As(err, &np) || np != (read.NoPage{Kind: "slide", Number: n, Count: 2}) {
			t.Errorf("Page(%d) error = %v", n, err)
		}
	}
}

func TestPptxImage(t *testing.T) {
	r := openSlides(t)
	data, ok, err := r.Image("image1.png")
	if err != nil || !ok || string(data) != "not really a png" {
		t.Errorf("Image(image1.png) = %q, %v, %v", data, ok, err)
	}
	if _, ok, err := r.Image("missing.png"); ok || err != nil {
		t.Errorf("Image(missing.png) = %v, %v; want none", ok, err)
	}
}

func box(x, y, w, h float64) model.Box { return model.Box{X: x, Y: y, W: w, H: h} }

func pt(x, y float64) model.Point { return model.Point{X: x, Y: y} }

func TestPptxPage(t *testing.T) {
	r := openSlides(t)
	pg, err := r.Page(1)
	if err != nil {
		t.Fatal(err)
	}
	title := box(88.0, 38.333333333333336, 1104.0, 139.166719160105) // the layout's, by type
	body := box(88.0, 191.66666666666669, 1104.0, 456.8333858267717) // the master's, by idx
	want := &model.Page{
		Number: 1, Width: 1280, Height: 720,
		Paragraphs: []model.Paragraph{
			{Frame: title, Text: "Quarterly  report", Owner: "2"},
			{Frame: body, Text: "Point one", Owner: "3"},
			{Frame: body, Text: "first\nsecond", Level: 1, Owner: "3"},
			{Frame: box(96, 96, 96, 48), Text: "In group", Owner: "11"},
			{Frame: box(0, 600, 300, 40), Text: "Free text", Owner: "50"},
			{Frame: box(400, 600, 200, 40), Text: "Styled", Owner: "51"},
		},
		Tables: []model.Table{{Box: box(0, 400, 400, 80), Rows: [][]string{{"Name (full)", ""}, {"Ann", "42"}}, ID: "20"}},
		Shapes: []model.Shape{
			{ID: "2", Box: title, Kind: model.KindShape, Text: "Quarterly  report", FrameOnly: true},
			{ID: "3", Box: body, Kind: model.KindShape, Text: "Point one\nfirst\nsecond", FrameOnly: true},
			{ID: "11", Box: box(96, 96, 96, 48), Kind: model.KindShape, Text: "In group", Geometry: "rect", Group: "10"},
			{ID: "21", Box: box(500, 400, 300, 200), Kind: model.KindPicture},
			{ID: "30", Box: box(840, 100, 200, 100), Kind: model.KindPicture, Image: "image1.png",
				Turned: &model.Box{X: 828.3974596215561, Y: 56.698729810778076, W: 223.20508075688775, H: 186.60254037844385}},
			{ID: "50", Box: box(0, 600, 300, 40), Kind: model.KindShape, Text: "Free text", Geometry: "rect", FrameOnly: true},
			{ID: "51", Box: box(400, 600, 200, 40), Kind: model.KindShape, Text: "Styled", Geometry: "roundRect",
				Turned: &model.Box{X: 480, Y: 520, W: 40.000000000000014, H: 200}},
		},
		Lines: []model.Line{
			{ID: "13", Box: box(192, 96, 96, 48), Ends: [2]model.Point{pt(192, 96), pt(288, 144)}, Path: []model.Point{pt(192, 96), pt(288, 144)},
				Connects: [2]string{"11", "5"}, Dashed: true, Arrow: [2]bool{true, false}, Group: "10"},
			{ID: "40", Box: box(1000, 300, 200, 100), Ends: [2]model.Point{pt(1150, 450), pt(1050, 250)},
				Path: []model.Point{pt(1150, 450), pt(1150, 400), pt(1050, 400), pt(1050, 250)}, Arrow: [2]bool{false, true}},
			{ID: "52", Box: box(700, 600, 200, 40), Ends: [2]model.Point{pt(700, 640), pt(900, 600)}, Path: []model.Point{pt(700, 640), pt(900, 600)}},
		},
		PageNumberBoxes: []model.Box{box(904, 667.3333333333334, 288, 38.333333333333336), box(10, 667.3333333333334, 50, 20)},
		Backdrop:        []model.Box{box(1, 2, 100, 30), box(0, 680, 1280, 1), box(10, 0, 1, 10), box(100, 640, 200, 40)},
		BackdropTexts:   []model.BoxText{{Box: box(1, 2, 100, 30), Text: "CompanyLtd"}, {Box: box(110, 640, 100, 40), Text: "Footer"}},
	}
	comparePages(t, pg, want)
}

func TestPptxPageWithNoLayout(t *testing.T) {
	r := openSlides(t)
	pg, err := r.Page(2)
	if err != nil {
		t.Fatal(err)
	}
	comparePages(t, pg, &model.Page{Number: 2, Width: 1280, Height: 720,
		Shapes: []model.Shape{{ID: "2", Box: box(0, 0, 10, 10), Kind: model.KindShape, Geometry: "ellipse"}}})
}

// comparePages reports each part of a page that differs.
func comparePages(t *testing.T, got, want *model.Page) {
	t.Helper()
	g, w := reflect.ValueOf(got).Elem(), reflect.ValueOf(want).Elem()
	for i := 0; i < g.NumField(); i++ {
		a, b := g.Field(i), w.Field(i)
		if a.Kind() == reflect.Slice && a.Len() == 0 && b.Len() == 0 {
			continue
		}
		if !reflect.DeepEqual(a.Interface(), b.Interface()) {
			t.Errorf("%s:\n got %+v\nwant %+v", g.Type().Field(i).Name, a.Interface(), b.Interface())
		}
	}
}
