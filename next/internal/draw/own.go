package draw

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/marromugi/docslice/internal/canvas"
	"github.com/marromugi/docslice/internal/draw/sheetsvg"
	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/ooxml"
	"github.com/marromugi/docslice/internal/pynum"
	"github.com/marromugi/docslice/internal/read"
)

// Own is the program's own drawing of a sheet: SVG from the file's XML, turned into a PDF by a browser, read with
// poppler. Charts and EMF images are not drawn by it. Where LibreOffice is present it draws them: a chart takes
// the place of its hole, an EMF image is placed as a PNG. A linked picture whose saved image is not drawn is drawn
// as the range of cells it shows.
type Own struct{ browser string }

var browsers = []string{"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", "/Applications/Chromium.app/Contents/MacOS/Chromium",
	"google-chrome", "chromium", "chromium-browser", "chrome"}

// chartHole is the hole sheetsvg leaves for a chart.
var chartHole = regexp.MustCompile(`<rect x="([0-9.-]+)" y="([0-9.-]+)" width="([0-9.]+)" height="([0-9.]+)" fill="#F3E8FF"[^>]*/><text[^>]*>\[未対応: chart\]</text>`)

const (
	mostPixels    = 30e6  // a picture is drawn with at most about this many pixels
	smallestChart = 10000 // pixels: the smaller pictures of LibreOffice's web page are arrows and labels
)

// installed reports whether a program is a file or on PATH.
func installed(program string) bool {
	if _, err := os.Stat(program); err == nil {
		return true
	}
	_, err := exec.LookPath(program)
	return err == nil
}

// Browser returns the Chromium browser the own drawer would use: $DOCSLICE_BROWSER, else the first one found; ""
// when there is none.
func Browser() string {
	if said := os.Getenv("DOCSLICE_BROWSER"); said != "" {
		return said
	}
	for _, b := range browsers {
		if installed(b) {
			return b
		}
	}
	return ""
}

// NewOwn returns the drawer, or an error naming the program it lacks.
func NewOwn() (*Own, error) {
	browser := Browser()
	if browser == "" {
		return nil, errors.New("the own drawer needs a Chromium browser (set DOCSLICE_BROWSER to its program)")
	}
	for _, tool := range []string{"pdftoppm", "pdftotext"} {
		if _, err := exec.LookPath(tool); err != nil {
			return nil, fmt.Errorf("the own drawer needs `%s` on PATH (poppler)", tool)
		}
	}
	return &Own{browser}, nil
}

// SheetSVG draws a sheet in the page's own size, so the row and column names laid over the picture fall on the
// rows and columns drawn. A linked picture whose saved image is not drawn shows the range it is linked to, drawn
// here. metafile gives the PNG of an EMF image by its part, or nil.
func SheetSVG(path string, page *model.Page, metafile func(part string) []byte) (string, error) {
	z, err := ooxml.Open(path)
	if err != nil {
		return "", err
	}
	drawing, err := sheetsvg.Render(z, page.Number, page.Width, page.Height, len(page.Cells.Ys), len(page.Cells.Xs), metafile)
	z.Close()
	if err != nil {
		return "", err
	}
	return withLinked(drawing, path, page, metafile)
}

// chart is LibreOffice's picture of a chart, and the cell of the sheet it is anchored at.
type chart struct {
	row, col int
	file     string
}

// charts returns the charts of each sheet by its number: LibreOffice writes each thing lying over the cells as a
// picture of its own. None without LibreOffice or without a chart in the workbook.
func (o *Own) charts(path string) (found map[int][]chart, err error) {
	defer ooxml.Caught(&err)
	z, err := ooxml.Open(path)
	if err != nil {
		return nil, err
	}
	any := false
	for _, name := range z.Names() {
		any = any || strings.HasPrefix(name, "xl/charts/")
	}
	z.Close()
	if _, err := exec.LookPath("soffice"); err != nil || !any {
		return nil, nil
	}
	kept, err := fileCache(path)
	if err != nil {
		return nil, err
	}
	folder := filepath.Join(kept, "charts")
	page := filepath.Join(folder, strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))+".html")
	if _, err := os.Stat(page); err != nil {
		if err := os.MkdirAll(folder, 0o755); err != nil {
			return nil, err
		}
		cache, err := cacheDir()
		if err != nil {
			return nil, err
		}
		abs, err := filepath.Abs(path)
		if err != nil {
			return nil, err
		}
		office(cache, "--convert-to", "html", "--outdir", folder, abs) // no page made is no chart drawn, seen just below
	}
	text, err := os.ReadFile(page)
	if err != nil {
		return nil, nil
	}
	pictures, err := webPictures(strings.ToValidUTF8(string(text), ""))
	if err != nil {
		return nil, err
	}
	found = map[int][]chart{}
	for _, p := range pictures {
		if p.size >= smallestChart {
			found[p.table] = append(found[p.table], chart{p.row, p.col, filepath.Join(folder, p.src)})
		}
	}
	return found, nil
}

// metafile returns the PNG of LibreOffice's picture of an EMF image of the workbook, or nil. The pictures of a
// workbook are made in a folder of their own and kept only once all are made, so a failed making is made again.
func (o *Own) metafile(path, part string) ([]byte, error) {
	kept, err := fileCache(path)
	if err != nil {
		return nil, err
	}
	folder := filepath.Join(kept, "metafiles")
	if st, err := os.Stat(folder); err != nil || !st.IsDir() {
		if _, err := exec.LookPath("soffice"); err != nil {
			return nil, nil
		}
		if err := makeMetafiles(path, kept, folder); err != nil {
			return nil, err
		}
	}
	data, err := os.ReadFile(filepath.Join(folder, strings.ReplaceAll(part, "/", "_")+".png"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	return data, err
}

func makeMetafiles(path, kept, folder string) (err error) {
	defer ooxml.Caught(&err)
	z, err := ooxml.Open(path)
	if err != nil {
		return err
	}
	emfs := map[string][]byte{}
	for _, name := range z.Names() {
		if strings.HasPrefix(name, "xl/media/") {
			if data := z.Read(name); sheetsvg.ImageKind(data, name) == "emf" {
				emfs[strings.ReplaceAll(name, "/", "_")] = data
			}
		}
	}
	z.Close()
	making, err := os.MkdirTemp(kept, "making-metafiles-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(making)
	if _, err := EMFPictures(emfs, making, pageDPI); err != nil {
		return err
	}
	if err := os.Rename(making, folder); err != nil {
		if st, statErr := os.Stat(folder); statErr != nil || !st.IsDir() { // else another run kept its pictures first, and those are used
			return err
		}
	}
	return nil
}

// ChartPicture returns the file of LibreOffice's picture of a sheet that is a chart and nothing else, or "".
func (o *Own) ChartPicture(path string, number int) (string, error) {
	found, err := o.charts(path)
	if err != nil || len(found[number]) == 0 {
		return "", err
	}
	return found[number][0].file, nil
}

// webPage returns the page the browser prints for a sheet, and how many chart holes it leaves.
func (o *Own) webPage(path string, page *model.Page) (web string, holes int, err error) {
	var failed error
	drawing, err := SheetSVG(path, page, func(part string) []byte {
		data, err := o.metafile(path, part)
		if err != nil && failed == nil {
			failed = err
		}
		return data
	})
	if err == nil {
		err = failed
	}
	if err != nil {
		return "", 0, err
	}
	var drawn []chart
	if chartHole.MatchString(drawing) {
		found, err := o.charts(path)
		if err != nil {
			return "", 0, err
		}
		drawn = found[page.Number]
	}
	cellAt := func(edges []float64, v float64) int { // the cell whose edge is the last at or before v
		return sort.Search(len(edges), func(i int) bool { return edges[i] > v }) - 1
	}
	drawing = chartHole.ReplaceAllStringFunc(drawing, func(hole string) string { // the hole takes LibreOffice's picture of the chart anchored at the same cell
		if len(drawn) == 0 {
			holes++
			return hole
		}
		m := chartHole.FindStringSubmatch(hole)
		var box [4]string
		var at [2]float64
		for i := range box {
			f, perr := strconv.ParseFloat(m[i+1], 64)
			if perr != nil && failed == nil {
				failed = fmt.Errorf("a chart's hole lies at %q", m[i+1])
			}
			if i < 2 {
				at[i] = f
			}
			box[i] = pynum.Repr(f)
		}
		r, c := cellAt(page.Cells.Ys, at[1]+0.5), cellAt(page.Cells.Xs, at[0]+0.5)
		far := func(d chart) int { return abs(d.row-r) + abs(d.col-c) }
		nearest := drawn[0]
		for _, d := range drawn[1:] {
			if far(d) < far(nearest) {
				nearest = d
			}
		}
		data, rerr := os.ReadFile(nearest.file)
		if rerr != nil && failed == nil {
			failed = rerr
		}
		place := `x="` + box[0] + `" y="` + box[1] + `" width="` + box[2] + `" height="` + box[3] + `"`
		return `<rect ` + place + ` fill="#FFFFFF"/>` +
			`<image ` + place + ` preserveAspectRatio="none" href="data:image/png;base64,` + base64.StdEncoding.EncodeToString(data) + `"/>`
	})
	if failed != nil {
		return "", 0, failed
	}
	w, h := int(math.Ceil(page.Width)), int(math.Ceil(page.Height))
	return `<!doctype html><meta charset="utf-8"><style>@page{size:` + strconv.Itoa(w) + `px ` + strconv.Itoa(h) + `px;margin:0}html,body{margin:0}svg{display:block}</style>` + drawing, holes, nil
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// sheet returns the materials of a sheet.
func sheet(path string, number int) (*model.Page, error) {
	if ext := strings.ToLower(filepath.Ext(path)); ext != ".xlsx" && ext != ".xlsm" {
		return nil, errors.New("the own drawer handles Excel sheets only")
	}
	r, err := read.Open(path)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return r.Page(number)
}

// pdf returns the sheet as a PDF of one page, made once for the file as it is now, and how many chart holes it leaves.
func (o *Own) pdf(path string, number int) (out string, holes int, err error) {
	if ext := strings.ToLower(filepath.Ext(path)); ext != ".xlsx" && ext != ".xlsm" {
		return "", 0, errors.New("the own drawer handles Excel sheets only")
	}
	kept, err := fileCache(path)
	if err != nil {
		return "", 0, err
	}
	out = filepath.Join(kept, "sheet"+strconv.Itoa(number)+".pdf")
	left := out + ".holes"
	if _, err := os.Stat(out); err != nil {
		page, err := sheet(path, number)
		if err != nil {
			return "", 0, err
		}
		if page.Cells == nil {
			return "", 0, fmt.Errorf("sheet %d has no cells to draw", number)
		}
		page0, holes, err := o.webPage(path, page)
		if err != nil {
			return "", 0, err
		}
		web := strings.TrimSuffix(out, ".pdf") + ".html"
		if err := os.WriteFile(web, []byte(page0), 0o644); err != nil {
			return "", 0, err
		}
		args := append([]string{"--headless", "--disable-gpu", "--no-pdf-header-footer"}, strings.Fields(os.Getenv("DOCSLICE_BROWSER_ARGS"))...)
		ctx, cancel := context.WithTimeout(context.Background(), 300*time.Second)
		defer cancel()
		if err := exec.CommandContext(ctx, o.browser, append(args, "--print-to-pdf="+out, "file://"+web)...).Run(); err != nil {
			return "", 0, fmt.Errorf("%s could not print sheet %d: %w", o.browser, number, err)
		}
		os.Remove(web)
		if err := os.WriteFile(left, []byte(strconv.Itoa(holes)), 0o644); err != nil {
			return "", 0, err
		}
	}
	text, err := os.ReadFile(left)
	if err != nil {
		return "", 0, err
	}
	holes, err = strconv.Atoi(strings.TrimSpace(string(text)))
	return out, holes, err
}

func (o *Own) Picture(path string, number int) (*canvas.Canvas, error) {
	pdf, _, err := o.pdf(path, number)
	if err != nil {
		return nil, err
	}
	page, err := sheet(path, number)
	if err != nil {
		return nil, err
	}
	scale := math.Max(0.5, math.Min(2.0, math.Sqrt(mostPixels/math.Max(float64(page.Width*page.Height), 1))))
	return pdfPicture(pdf, 1, math.RoundToEven(96*scale))
}

func (o *Own) TextLines(path string, number int) ([]TextLine, error) {
	pdf, _, err := o.pdf(path, number)
	if err != nil {
		return nil, err
	}
	return pdfTextLines(pdf, 1)
}

func (o *Own) Undrawn(path string, number int) (int, error) {
	_, holes, err := o.pdf(path, number)
	return holes, err
}
