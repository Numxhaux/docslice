package draw

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"image/png"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/read"
)

// fakePrograms puts programs on an otherwise empty PATH: each prints what its entry gives.
func fakePrograms(t *testing.T, programs map[string]string) {
	t.Helper()
	dir := t.TempDir()
	for name, out := range programs {
		file := filepath.Join(dir, name+".out")
		if err := os.WriteFile(file, []byte(out), 0o644); err != nil {
			t.Fatal(err)
		}
		script := "#!/bin/sh\nprintf '%s\\n' \"$*\" > '" + file + ".args'\ncat '" + file + "'\n"
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+"/usr/bin"+string(os.PathListSeparator)+"/bin")
}

func argsOf(t *testing.T, program string) string {
	t.Helper()
	dir := filepath.SplitList(os.Getenv("PATH"))[0]
	data, err := os.ReadFile(filepath.Join(dir, program+".out.args"))
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(data))
}

func TestNewChoosesTheDrawer(t *testing.T) {
	fakePrograms(t, map[string]string{"soffice": "", "pdftoppm": "", "pdftotext": "", "pdfinfo": ""})
	t.Setenv("DOCSLICE_BROWSER", "/a/browser")
	t.Setenv("DOCSLICE_DRAW", "")
	for _, c := range []struct {
		name, path, env string
		want            Drawer
	}{
		{"", "deck.pptx", "", &LibreOffice{}},
		{"", "book.XLSX", "", &Own{"/a/browser"}},
		{"", "book.xlsm", "", &Own{"/a/browser"}},
		{"", "notes.txt", "", &LibreOffice{}},
		{"", "deck.pptx", "own", &Own{"/a/browser"}},
		{"libreoffice", "book.xlsx", "own", &LibreOffice{}},
	} {
		t.Setenv("DOCSLICE_DRAW", c.env)
		got, err := New(c.name, c.path)
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("New(%q, %q) with DOCSLICE_DRAW=%q = %#v, %v; want %#v", c.name, c.path, c.env, got, err, c.want)
		}
	}
	t.Setenv("DOCSLICE_DRAW", "")
	if _, err := New("paint", "x.pptx"); err == nil || err.Error() != "unknown drawer 'paint'; one of: libreoffice, own" {
		t.Errorf("New(paint) error = %v", err)
	}
}

func TestNewNamesWhatIsMissing(t *testing.T) {
	fakePrograms(t, map[string]string{"soffice": ""})
	t.Setenv("DOCSLICE_BROWSER", "/a/browser")
	t.Setenv("DOCSLICE_DRAW", "")
	if _, err := New("", "deck.pptx"); err == nil || !strings.Contains(err.Error(), "`pdftoppm`") {
		t.Errorf("New for a deck without poppler: %v", err)
	}
	if _, err := New("", "book.xlsx"); err == nil || !strings.Contains(err.Error(), "the own drawer needs `pdftoppm`") {
		t.Errorf("New for a book without poppler: %v", err)
	}
}

// The expected lines are what the first implementation reads from the same pdftotext output.
func TestPdfTextLines(t *testing.T) {
	bbox, err := os.ReadFile(filepath.Join("testdata", "bbox.html"))
	if err != nil {
		t.Fatal(err)
	}
	fakePrograms(t, map[string]string{"pdftotext": string(bbox)})
	got, err := pdfTextLines("x.pdf", 3)
	if err != nil {
		t.Fatal(err)
	}
	want := []TextLine{
		{model.Box{X: 48, Y: 24, W: 192, H: 24}, "Hello, world"},
		{model.Box{X: 48, Y: 53.33333333333333, W: 218.66666666666663, H: 26.66666666666667}, "売上合計100円"},
		{model.Box{X: 48, Y: 93.33333333333333, W: 218.66666666666663, H: 26.66666666666667}, "A Tom & Jerry"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("pdfTextLines:\n got %+v\nwant %+v", got, want)
	}
	if a := argsOf(t, "pdftotext"); a != "-bbox-layout -f 3 -l 3 x.pdf -" {
		t.Errorf("pdftotext was run with %q", a)
	}
}

func TestPdfTextLinesNeedsTheEdges(t *testing.T) {
	fakePrograms(t, map[string]string{"pdftotext": `<doc><line xMin="1" yMin="2" xMax="3"><word xMin="1">a</word></line></doc>`})
	if _, err := pdfTextLines("x.pdf", 1); err == nil {
		t.Error("a line without yMax gave no error")
	}
}

func TestPdfPicture(t *testing.T) {
	fakePrograms(t, map[string]string{"pdftoppm": "P6\n2 1\n255\n\x01\x02\x03\x04\x05\x06"})
	c, err := pdfPicture("x.pdf", 2, 192)
	if err != nil {
		t.Fatal(err)
	}
	if c.W != 2 || c.H != 1 || c.Scale != 2 || !bytes.Equal(c.Px, []byte{1, 2, 3, 4, 5, 6}) {
		t.Errorf("pdfPicture = %+v", c)
	}
	if a := argsOf(t, "pdftoppm"); a != "-f 2 -l 2 -r 192 x.pdf" {
		t.Errorf("pdftoppm was run with %q", a)
	}
}

func TestRunNamesTheProgramThatFailed(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if _, err := run("pdftoppm", "-v"); err == nil || !strings.HasPrefix(err.Error(), "pdftoppm -v: ") {
		t.Errorf("run error = %v", err)
	}
}

// The expected pictures are what the first implementation finds in the same page.
func TestWebPictures(t *testing.T) {
	page := `<!DOCTYPE html><HTML><head><style>td { x: "<img src=no.png>" }</style><script>var s = "<table><img src='no2.png' width=500 height=500>";</script></head>
<body><!-- <table><img src="c.png" width="999" height="999"> -->
<TABLE><TR><TD ROWSPAN=2 colspan="2"><IMG SRC="a&amp;b.png" WIDTH="200" HEIGHT="100"></TD><td>x</td><td><img src='q.png' width=10 height=10 /></td></TR>
<tr><td>y</td><th colspan=" 2 "><img src=r.png width=50 height=300></th></tr>
<tr/><tr><td><img src="nosize.png"></td></tr></TABLE>
<p>between</p>
<table><tr><td></td><td rowspan="3"></td><td><img alt=">" src="s.png" width="120" height="100"></td></tr><tr><td></td><td><img src="t.png" width="1" height="1"></td></tr></table>
</body></HTML>`
	got, err := webPictures(page)
	if err != nil {
		t.Fatal(err)
	}
	want := []webPicture{{1, 0, 0, "a&b.png", 20000}, {1, 0, 3, "q.png", 100}, {1, 1, 3, "r.png", 15000}, {1, 3, 0, "nosize.png", 0},
		{2, 0, 2, "s.png", 12000}, {2, 1, 2, "t.png", 1}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("webPictures:\n got %v\nwant %v", got, want)
	}
	for _, bad := range []string{`<table><tr><td rowspan="two"></td></tr></table>`, `<img width=10 height=10/>`} {
		if _, err := webPictures(bad); err == nil {
			t.Errorf("webPictures(%q) gave no error", bad)
		}
	}
	for _, odd := range []string{"", "<", "<!-- open", "<img src='open", "<script>never closed", "< img>", "<img =x src=a.png>"} {
		if _, err := webPictures(odd); err != nil {
			t.Errorf("webPictures(%q) = %v", odd, err)
		}
	}
}

// emf returns a header and end record of an EMF whose frame runs between the edges, in 0.01 mm.
func emf(left, top, right, bottom int32) []byte {
	var b bytes.Buffer
	w := func(v ...any) {
		for _, x := range v {
			binary.Write(&b, binary.LittleEndian, x)
		}
	}
	w(uint32(1), uint32(88), int32(0), int32(0), int32(96), int32(48), left, top, right, bottom)
	b.WriteString(" EMF")
	w(uint32(0x10000), uint32(108), uint32(2), uint16(1), uint16(0), uint32(0), uint32(0), uint32(0), int32(1920), int32(1080), int32(508), int32(285))
	w(uint32(14), uint32(20), uint32(0), uint32(16), uint32(20))
	return b.Bytes()
}

func TestEMFFrame(t *testing.T) {
	for _, c := range []struct {
		data     []byte
		w, h     float64
		hasFrame bool
	}{
		{emf(0, 0, 2540, 1270), 25.4, 12.7, true},
		{emf(-100, 50, 100, 51), 2, 0.01, true},
		{emf(0, 0, 0, 100), 0, 0, false},
		{emf(0, 100, 100, 50), 0, 0, false},
		{emf(-2147483648, 0, 2147483647, 1), 42949672.95, 0.01, true},
		{make([]byte, 39), 0, 0, false},
	} {
		w, h, ok := emfFrame(c.data)
		if w != c.w || h != c.h || ok != c.hasFrame {
			t.Errorf("emfFrame = %v, %v, %v; want %v, %v, %v", w, h, ok, c.w, c.h, c.hasFrame)
		}
	}
}

func TestEMFPicturesLeavesOutWhatHasNoSize(t *testing.T) {
	t.Setenv("PATH", t.TempDir()) // LibreOffice is never run
	t.Setenv("DOCSLICE_CACHE", t.TempDir())
	folder := filepath.Join(t.TempDir(), "out")
	got, err := EMFPictures(map[string][]byte{"flat.emf": emf(0, 0, 100, 0), "tiny.emf": emf(0, 0, 1, 1)}, folder, 96)
	if err != nil || len(got) != 0 {
		t.Errorf("EMFPictures = %v, %v; want none", got, err)
	}
	if st, err := os.Stat(folder); err != nil || !st.IsDir() {
		t.Error("the folder was not made")
	}
}

func TestEMFPicturesSize(t *testing.T) {
	for _, tool := range []string{"soffice", "pdftoppm"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("no %s", tool)
		}
	}
	if testing.Short() {
		t.Skip("runs LibreOffice")
	}
	t.Setenv("DOCSLICE_CACHE", t.TempDir())
	folder := t.TempDir()
	// 25.4 by 12.7 mm at 96 dpi is 96 by 48 pixels; 300 by 30 mm is larger than the page and is shrunk to lie on it,
	// then drawn at its own size: 1134 by 113 pixels at 96 dpi.
	got, err := EMFPictures(map[string][]byte{"a.emf": emf(0, 0, 2540, 1270), "b.emf": emf(0, 0, 30000, 3000)}, folder, 96)
	if err != nil {
		t.Fatal(err)
	}
	for name, size := range map[string][2]int{"a.emf": {96, 48}, "b.emf": {1134, 113}} {
		f, err := os.Open(got[name])
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		cfg, err := png.DecodeConfig(f)
		f.Close()
		if err != nil || cfg.Width != size[0] || cfg.Height != size[1] {
			t.Errorf("%s is %dx%d (%v); want %dx%d", name, cfg.Width, cfg.Height, err, size[0], size[1])
		}
	}
	left, _ := filepath.Glob(filepath.Join(folder, "*.fodg"))
	pdfs, _ := filepath.Glob(filepath.Join(folder, "*.pdf"))
	if len(left)+len(pdfs) != 0 {
		t.Errorf("left behind: %v %v", left, pdfs)
	}
}

// zipDir packs the files under dir into a file named name, and returns its path.
func zipDir(t *testing.T, dir, name string) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), name)
	f, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		part, err := w.Create(filepath.ToSlash(rel))
		if err != nil {
			return err
		}
		_, err = part.Write(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	w.Close()
	f.Close()
	return out
}

func book(t *testing.T) string {
	return zipDir(t, filepath.Join("..", "read", "testdata", "book"), "book.xlsx")
}

func TestWebPageLeavesAChartHoleWithoutLibreOffice(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	t.Setenv("DOCSLICE_CACHE", t.TempDir())
	path := book(t)
	r, err := read.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	page, err := r.Page(1)
	if err != nil {
		t.Fatal(err)
	}
	web, holes, err := (&Own{}).webPage(path, page)
	if err != nil {
		t.Fatal(err)
	}
	if holes != 1 || !chartHole.MatchString(web) {
		t.Errorf("%d holes", holes)
	}
	if !strings.HasPrefix(web, `<!doctype html><meta charset="utf-8"><style>@page{size:637px 410px;margin:0}`) || !strings.Contains(web, `<svg xmlns="http://www.w3.org/2000/svg" width="637" height="410"`) {
		t.Errorf("web page starts %.200s", web)
	}
}

func TestOwnHandlesSheetsOnly(t *testing.T) {
	o := &Own{"/a/browser"}
	if _, err := o.Picture("deck.pptx", 1); err == nil {
		t.Error("Own drew a slide")
	}
	if n, err := (LibreOffice{}).Undrawn("deck.pptx", 1); n != 0 || err != nil {
		t.Error("LibreOffice leaves charts undrawn")
	}
	if _, err := (LibreOffice{}).Picture("book.xlsx", 1); err == nil {
		t.Error("LibreOffice drew a sheet")
	}
}

func TestOwnDrawsASheet(t *testing.T) {
	if testing.Short() {
		t.Skip("runs a browser")
	}
	t.Setenv("DOCSLICE_CACHE", t.TempDir())
	o, err := NewOwn()
	if err != nil {
		t.Skip(err)
	}
	path := book(t)
	pic, err := o.Picture(path, 1)
	if err != nil {
		t.Fatal(err)
	}
	if pic.Scale != 2 || pic.W < 1272 || pic.W > 1276 || pic.H < 818 || pic.H > 822 {
		t.Errorf("the picture is %dx%d at %v; want about 1274x820 at 2", pic.W, pic.H, pic.Scale)
	}
	lines, err := o.TextLines(path, 1)
	if err != nil {
		t.Fatal(err)
	}
	seen := false
	for _, l := range lines {
		seen = seen || l.Text == "見出し"
	}
	if !seen {
		t.Errorf("no line reads %q among %v", "見出し", lines)
	}
	if n, err := o.Undrawn(path, 1); err != nil || (n != 1 && n != 0) {
		t.Errorf("Undrawn = %d, %v", n, err)
	}
	if n, err := o.Undrawn(path, 2); err != nil || n != 0 {
		t.Errorf("Undrawn of a sheet with no chart = %d, %v", n, err)
	}
	if _, err := o.Picture(path, 3); err == nil {
		t.Error("a chart sheet was drawn by its cells")
	}
}
