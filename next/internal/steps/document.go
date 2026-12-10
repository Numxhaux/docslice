package steps

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/marromugi/docslice/internal/pages"
	"github.com/marromugi/docslice/internal/pyjson"
	"github.com/marromugi/docslice/internal/pynum"
	"github.com/marromugi/docslice/internal/read"
	"github.com/marromugi/docslice/internal/redraw"
	"github.com/marromugi/docslice/internal/work"
)

// Count is how much of the file's text went one way.
type Count struct {
	What string
	N    int
}

// Document is what joining the built pages made.
type Document struct {
	Pages      int
	NotBuilt   []int
	LeftOut    []int // hidden sheets that are not read
	Doubts     int
	DoubtPages int
	Flows      int
	Areas      bool    // areas.html was written
	Text       []Count // where the file's text went, over the whole file
	Open       []Open  // the pages with something for a person to answer or look over
}

// Open is a page for a person to open.
type Open struct{ Name, URI string }

// pictures are the pictures a page's Markdown names, which the document reaches through the page's folder.
var pictures = regexp.MustCompile(`(!\[[^\]]*\]\()((?:area_[0-9]+\.png|chart\.png|flow_[0-9]+\.svg)\))`)

func inFolder(markdown string, number int) string {
	return pictures.ReplaceAllString(markdown, fmt.Sprintf("${1}p%d/${2}", number))
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func number(v any) (float64, bool) {
	switch x := v.(type) {
	case int:
		return float64(x), true
	case float64:
		return x, true
	}
	return 0, false
}

// spot returns a box in page units as parts of the picture's width and height; nil without the box or the size.
func spot(box, size []any) *[4]float64 {
	if len(box) != 4 || len(size) != 2 {
		return nil
	}
	var out [4]float64
	for i := range out {
		v, ok1 := number(box[i])
		by, ok2 := number(size[i%2])
		if !ok1 || !ok2 {
			return nil
		}
		out[i] = pynum.Round(v/by, 4)
	}
	return &out
}

// fileURI writes a path as a file: address, as Python's Path.as_uri does.
func fileURI(path string) string {
	var b strings.Builder
	b.WriteString("file://")
	for _, c := range []byte(path) {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("_.-~/", c) >= 0 {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// report reads a page's doubts.json.
func report(out string) (pyjson.Object, error) {
	data, err := os.ReadFile(filepath.Join(out, work.ReportFile))
	if err != nil {
		return nil, err
	}
	v, err := pyjson.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Join(out, work.ReportFile), err)
	}
	obj, ok := v.(pyjson.Object)
	if !ok {
		return nil, fmt.Errorf("%s is not an object", filepath.Join(out, work.ReportFile))
	}
	return obj, nil
}

func doubtful(report pyjson.Object) map[int]bool {
	out := map[int]bool{}
	for _, d := range report.List("doubts") {
		dd, _ := d.(pyjson.Object)
		for _, n := range dd.List("areas") {
			if k, ok := n.(int); ok {
				out[k] = true
			}
		}
	}
	return out
}

// MakeDocument joins the built pages into WORK/document.md and WORK/doubts.json, and writes the pages for a person.
// A page that is not built, or whose areas are newer than its document, is named and not passed over.
func MakeDocument(file string, folder work.Folder, hidden string) (*Document, error) {
	if hidden != "" {
		if err := folder.SayHidden(hidden); err != nil {
			return nil, err
		}
	}
	r, err := read.Open(file)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	chosen, err := choose(r, folder, "")
	if err != nil {
		return nil, err
	}
	titles, err := r.Titles()
	if err != nil {
		return nil, err
	}
	doc := &Document{Pages: len(chosen.Pages), LeftOut: chosen.LeftOut}
	var md []string
	var left []pyjson.Object
	var drawable []pages.Page
	var flows []pages.Flow
	totals := pyjson.Object{}
	for _, n := range chosen.Pages {
		out := folder.Page(n)
		md = append(md, fmt.Sprintf("<!-- page %d -->", n))
		if titles != nil {
			md = append(md, "", fmt.Sprintf("# シート %d: %s", n, titles[n-1]))
		}
		built, errBuilt := os.Stat(filepath.Join(out, work.PageFile))
		said, errSaid := os.Stat(filepath.Join(out, work.AreasFile))
		if errBuilt != nil || errSaid == nil && said.ModTime().After(built.ModTime()) {
			doc.NotBuilt = append(doc.NotBuilt, n)
			md = append(md, "", "（このページはまだ作られていない）", "")
			continue
		}
		text, err := os.ReadFile(filepath.Join(out, work.PageFile))
		if err != nil {
			return nil, err
		}
		page := string(text)
		if titles != nil {
			page = strings.ReplaceAll(page, "\n## ", "\n### ")
		}
		md = append(md, "", strings.Trim(inFolder(page, n), "\n"), "")
		rep, err := report(out)
		if err != nil {
			return nil, err
		}
		for _, d := range rep.List("doubts") {
			dd, _ := d.(pyjson.Object)
			left = append(left, dd.Set("page", n).Set("picture", fmt.Sprintf("p%d/doubt_%s.png", n, dd.Text("id"))))
		}
		open := doubtful(rep)
		areas := rep.List("areas") // a sheet that is a chart and nothing else has none (docslice#3)
		if exists(filepath.Join(out, work.AreasPicture)) {
			one := pages.Page{Number: n, Picture: fmt.Sprintf("p%d/%s", n, work.AreasPicture)}
			for _, v := range areas {
				a, _ := v.(pyjson.Object)
				k, _ := a.Int("n")
				one.Areas = append(one.Areas, pages.Area{N: k, Kind: a.Text("kind"), Label: a.Text("label"), Doubtful: open[k], At: spot(a.List("box"), rep.List("size"))})
			}
			drawable = append(drawable, one)
		}
		for _, v := range areas {
			a, _ := v.(pyjson.Object)
			k, _ := a.Int("n")
			data, err := os.ReadFile(filepath.Join(out, fmt.Sprintf("flow_%d.json", k)))
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return nil, err
			}
			st, err := redraw.Read(data)
			if err != nil {
				return nil, err
			}
			f := pages.Flow{Page: n, Area: k, Label: a.Text("label"), Picture: fmt.Sprintf("p%d/area_%d.png", n, k), Drawn: fmt.Sprintf("p%d/flow_%d.svg", n, k), Lines: len(st.Lines)}
			var found []string
			for _, nd := range st.Nodes {
				if nd.Name != "" {
					f.Nodes++
					found = append(found, nd.Basis)
				}
			}
			for _, ln := range st.Lines {
				found = append(found, ln.FromBasis, ln.ToBasis, ln.LabelBasis)
			}
			for _, basis := range found {
				switch basis {
				case redraw.Position:
					f.Position++
				case redraw.Unsettled:
					f.Unsettled++
				}
			}
			flows = append(flows, f)
		}
		counts, _ := rep.Lookup("text").(pyjson.Object)
		for _, m := range counts { // where the file's text went, over the whole file
			v, _ := m.Value.(int)
			had, _ := totals.Int(m.Key)
			totals = totals.Set(m.Key, had+v)
		}
	}
	dir := string(folder)
	if err := os.WriteFile(filepath.Join(dir, "document.md"), []byte(strings.TrimRight(strings.Join(md, "\n"), "\n")+"\n"), 0o644); err != nil {
		return nil, err
	}
	ints := func(ns []int) []int {
		if ns == nil {
			return []int{}
		}
		return ns
	}
	doubts := make([]any, len(left))
	onPages := map[any]bool{}
	for i, dd := range left {
		doubts[i], onPages[dd.Lookup("page")] = dd, true
	}
	if err := work.WriteJSON(filepath.Join(dir, work.ReportFile), pyjson.Object{{Key: "pages", Value: doc.Pages}, {Key: "not_built", Value: ints(doc.NotBuilt)},
		{Key: "hidden_sheets_left_out", Value: ints(doc.LeftOut)}, {Key: "text", Value: totals}, {Key: "doubts", Value: doubts}}); err != nil {
		return nil, err
	}
	title := filepath.Base(file)
	for _, page := range []struct {
		name  string
		there bool
		text  func() string
	}{
		{"questions.html", true, func() string { return pages.Questions(left, title) }},
		{"areas.html", len(drawable) > 0, func() string { return pages.Areas(drawable, title) }},
		{"flows.html", len(flows) > 0, func() string { return pages.Flows(flows, title) }},
	} {
		if page.there {
			if err := os.WriteFile(filepath.Join(dir, page.name), []byte(page.text()), 0o644); err != nil {
				return nil, err
			}
		}
	}
	doc.Doubts, doc.DoubtPages, doc.Flows, doc.Areas = len(left), len(onPages), len(flows), len(drawable) > 0
	for _, m := range totals {
		n, _ := m.Value.(int)
		doc.Text = append(doc.Text, Count{m.Key, n})
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	for _, p := range []struct {
		name  string
		there bool
	}{{"questions.html", len(left) > 0}, {"flows.html", len(flows) > 0}, {"areas.html", len(drawable) > 0}} {
		if p.there {
			doc.Open = append(doc.Open, Open{p.name, fileURI(filepath.Join(abs, p.name))})
		}
	}
	return doc, nil
}
