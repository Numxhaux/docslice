package draw

import (
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// An EMF is laid on a page to be drawn: LibreOffice draws a drawing on an A4 page whatever size the file asks for.
const (
	pageWidth, pageHeight = 200.0, 280.0 // mm
	longest               = 4000         // a picture of an EMF has at most this many pixels on a side
)

const fodg = `<?xml version="1.0" encoding="UTF-8"?><office:document xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" ` +
	`xmlns:draw="urn:oasis:names:tc:opendocument:xmlns:drawing:1.0" xmlns:svg="urn:oasis:names:tc:opendocument:xmlns:svg-compatible:1.0" ` +
	`office:version="1.3" office:mimetype="application/vnd.oasis.opendocument.graphics"><office:body><office:drawing><draw:page draw:name="p">` +
	`<draw:frame svg:x="0mm" svg:y="0mm" svg:width="%smm" svg:height="%smm"><draw:image><office:binary-data>%s</office:binary-data></draw:image>` +
	`</draw:frame></draw:page></office:drawing></office:body></office:document>`

// emfFrame returns the width and height of an EMF in mm, as its header says, and whether it has a size.
func emfFrame(data []byte) (w, h float64, ok bool) {
	if len(data) < 40 {
		return 0, 0, false
	}
	edge := func(i int) int32 { return int32(binary.LittleEndian.Uint32(data[24+4*i:])) } // in 0.01 mm
	left, top, right, bottom := edge(0), edge(1), edge(2), edge(3)
	if right <= left || bottom <= top {
		return 0, 0, false
	}
	return float64(int64(right)-int64(left)) / 100, float64(int64(bottom)-int64(top)) / 100, true
}

// EMFPictures draws EMFs: {name: PNG file} for {name: the bytes of an EMF}. Each is laid at the corner of a page,
// shrunk to fit it, and cut out of the PDF of that page. One without a size, smaller than a pixel, or that
// LibreOffice makes no PDF of, is left out. LibreOffice or poppler failing is an error.
func EMFPictures(emfs map[string][]byte, folder string, dpi float64) (map[string]string, error) {
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return nil, err
	}
	cache, err := cacheDir()
	if err != nil {
		return nil, err
	}
	type laidOut struct {
		name, doc     string
		width, height int
		perInch       float64
	}
	names := make([]string, 0, len(emfs))
	for name := range emfs {
		names = append(names, name)
	}
	sort.Strings(names)
	var laid []laidOut
	var docs []string
	for k, name := range names {
		w, h, ok := emfFrame(emfs[name])
		if !ok {
			continue
		}
		perInch := math.Min(dpi, longest*25.4/math.Max(w, h))
		pw, ph := int(math.RoundToEven(w/25.4*perInch)), int(math.RoundToEven(h/25.4*perInch))
		if min(pw, ph) < 1 {
			continue
		}
		fit := math.Min(1, math.Min(pageWidth/w, pageHeight/h))
		doc := filepath.Join(folder, strconv.Itoa(k)+".fodg")
		text := fmt.Sprintf(fodg, pyFloat(w*fit), pyFloat(h*fit), base64.StdEncoding.EncodeToString(emfs[name]))
		if err := os.WriteFile(doc, []byte(text), 0o644); err != nil {
			return nil, err
		}
		laid = append(laid, laidOut{name, doc, pw, ph, perInch / fit}) // the page holds the picture shrunk by fit
		docs = append(docs, doc)
	}
	if len(laid) > 0 {
		if err := office(cache, append([]string{"--convert-to", "pdf", "--outdir", folder}, docs...)...); err != nil {
			return nil, err
		}
	}
	found := map[string]string{}
	for _, l := range laid {
		pdf, out := strings.TrimSuffix(l.doc, ".fodg")+".pdf", filepath.Join(folder, l.name)
		if _, err := os.Stat(pdf); err == nil {
			if _, err := run("pdftoppm", "-r", strconv.FormatFloat(l.perInch, 'f', 2, 64), "-x", "0", "-y", "0", "-W", strconv.Itoa(l.width), "-H", strconv.Itoa(l.height),
				"-png", "-singlefile", pdf, out); err != nil {
				return nil, err
			}
			found[l.name] = out + ".png"
			os.Remove(pdf)
		}
		os.Remove(l.doc)
	}
	return found, nil
}

// pyFloat writes a number as the first implementation wrote it into a drawing: the shortest digits that read back
// the same, with ".0" after a whole number.
func pyFloat(f float64) string {
	s := strconv.FormatFloat(f, 'g', -1, 64)
	if !strings.ContainsAny(s, ".eE") {
		s += ".0"
	}
	return s
}
