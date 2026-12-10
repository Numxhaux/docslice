package draw

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/marromugi/docslice/internal/canvas"
	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/pytext"
)

// DPI is how finely a page is drawn.
const DPI = 192

var fontDirs = []string{"/System/Library/Fonts", "/System/Library/Fonts/Supplemental", "/Library/Fonts", "~/Library/Fonts",
	"/usr/share/fonts", "/usr/local/share/fonts"}

// standIns: fonts a Japanese office file names that a machine may lack, and the one to draw with instead.
var standIns = [][2]string{{"メイリオ", "Hiragino Sans"}, {"Meiryo", "Hiragino Sans"}, {"Meiryo UI", "Hiragino Sans"}, {"ＭＳ Ｐゴシック", "Hiragino Sans"},
	{"MS PGothic", "Hiragino Sans"}, {"ＭＳ ゴシック", "Hiragino Sans"}, {"MS Gothic", "Hiragino Sans"}, {"游ゴシック", "Hiragino Sans"},
	{"Yu Gothic", "Hiragino Sans"}, {"ＭＳ Ｐ明朝", "Hiragino Mincho ProN"}, {"ＭＳ 明朝", "Hiragino Mincho ProN"}, {"MS Mincho", "Hiragino Mincho ProN"}}

// elsewhere: what to draw with where a stand-in is not installed either.
var elsewhere = map[string]string{"Hiragino Sans": "Noto Sans CJK JP", "Hiragino Mincho ProN": "Noto Serif CJK JP"}

// CacheDir returns the folder that keeps what was made from files: $DOCSLICE_CACHE, else .docslice/cache.
func CacheDir() (string, error) {
	dir := os.Getenv("DOCSLICE_CACHE")
	if dir == "" {
		dir = filepath.Join(".docslice", "cache")
	}
	return filepath.Abs(dir)
}

// FileCache returns a folder for what is made from the file as it is now, made if it is not there.
func FileCache(path string) (string, error) {
	st, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	cache, err := CacheDir()
	if err != nil {
		return "", err
	}
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	folder := filepath.Join(cache, fmt.Sprintf("%s-%d-%d", name, st.ModTime().Unix(), st.Size()))
	return folder, os.MkdirAll(folder, 0o755)
}

// fontsConf writes the font settings LibreOffice is run with and returns their path. Headless LibreOffice does
// not look in the system's font folders by itself; without them, Japanese text is not drawn.
func fontsConf(cache string) (string, error) {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0"?><!DOCTYPE fontconfig SYSTEM "fonts.dtd"><fontconfig>`)
	for _, d := range fontDirs {
		if strings.HasPrefix(d, "~/") {
			home, err := os.UserHomeDir()
			if err != nil {
				continue
			}
			d = filepath.Join(home, d[2:])
		}
		if st, err := os.Stat(d); err == nil && st.IsDir() {
			b.WriteString("<dir>" + d + "</dir>")
		}
	}
	b.WriteString("<cachedir>" + filepath.Join(cache, "fontconfig") + "</cachedir>")
	for _, s := range standIns {
		b.WriteString("<alias><family>" + html.EscapeString(s[0]) + "</family><prefer><family>" + s[1] + "</family><family>" + elsewhere[s[1]] + "</family></prefer></alias>")
	}
	b.WriteString("</fontconfig>")
	path := filepath.Join(cache, "fonts.conf")
	return path, os.WriteFile(path, []byte(b.String()), 0o644)
}

// Office runs LibreOffice with its own profile, so a conversion never touches the user's LibreOffice settings.
func Office(cache string, args ...string) error {
	if err := os.MkdirAll(cache, 0o755); err != nil {
		return err
	}
	conf, err := fontsConf(cache)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 600*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "soffice", append([]string{"-env:UserInstallation=file://" + filepath.Join(cache, "profile"), "--headless"}, args...)...)
	cmd.Env = append(os.Environ(), "FONTCONFIG_FILE="+conf)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("soffice %s: %w", strings.Join(args, " "), err)
	}
	return nil
}

// run returns what a program writes.
func run(name string, args ...string) ([]byte, error) {
	out, err := exec.Command(name, args...).Output()
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return out, nil
}

// PDFPicture returns the picture of a page of a PDF.
func PDFPicture(pdf string, number int, dpi float64) (*canvas.Canvas, error) {
	n := strconv.Itoa(number)
	ppm, err := run("pdftoppm", "-f", n, "-l", n, "-r", strconv.FormatFloat(dpi, 'f', -1, 64), pdf)
	if err != nil {
		return nil, err
	}
	return canvas.FromPPM(ppm, dpi/96)
}

func isASCII(r rune) bool { return r < 0x80 }

// PDFTextLines returns where each line of text is drawn on a page of a PDF.
func PDFTextLines(pdf string, number int) ([]TextLine, error) {
	n := strconv.Itoa(number)
	o, err := run("pdftotext", "-bbox-layout", "-f", n, "-l", n, pdf, "-")
	if err != nil {
		return nil, err
	}
	type word struct {
		x    float64
		text string
	}
	var (
		out     []TextLine
		words   []word
		edges   [4]float64 // of the line being read: left, top, right, bottom
		inLine  bool
		inWord  bool
		nothing bool // the word being read has had no child element yet
	)
	number64 := func(attrs []xml.Attr, name string) (float64, error) {
		for _, a := range attrs {
			if a.Name.Local == name {
				return strconv.ParseFloat(strings.TrimSpace(a.Value), 64)
			}
		}
		return 0, fmt.Errorf("pdftotext wrote a <line> or <word> without %s", name)
	}
	d := xml.NewDecoder(bytes.NewReader(bytes.ToValidUTF8(o, []byte("�"))))
	d.Strict = false
	d.Entity = xml.HTMLEntity
	const k = 96.0 / 72
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("pdftotext %s: %w", pdf, err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch {
			case t.Name.Local == "line":
				inLine, words = true, nil
				for i, a := range []string{"xMin", "yMin", "xMax", "yMax"} {
					if edges[i], err = number64(t.Attr, a); err != nil {
						return nil, err
					}
				}
			case t.Name.Local == "word" && inLine:
				x, err := number64(t.Attr, "xMin")
				if err != nil {
					return nil, err
				}
				words, inWord, nothing = append(words, word{x: x}), true, true
			case inWord:
				nothing = false
			}
		case xml.CharData:
			if inWord && nothing {
				words[len(words)-1].text += string(t)
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "word":
				inWord = false
			case "line":
				inLine = false
				sort.Slice(words, func(i, j int) bool {
					if words[i].x != words[j].x {
						return words[i].x < words[j].x
					}
					return words[i].text < words[j].text
				})
				s := ""
				for _, w := range words {
					last, _ := lastRune(s)
					first, some := firstRune(w.text)
					if s != "" && isASCII(last) && (!some || isASCII(first)) { // Japanese is written without spaces
						s += " "
					}
					s += w.text
				}
				s = pytext.Strip(strings.Map(func(r rune) rune { // bullet glyphs of symbol fonts are not text
					if r >= 0xe000 && r <= 0xf8ff {
						return -1
					}
					return r
				}, s))
				b := model.Box{X: edges[0] * k, Y: edges[1] * k, W: edges[2]*k - edges[0]*k, H: edges[3]*k - edges[1]*k}
				if s != "" && edges[2]*k > edges[0]*k && edges[3]*k > edges[1]*k {
					out = append(out, TextLine{Box: b, Text: s})
				}
			}
		}
	}
	return out, nil
}

func firstRune(s string) (rune, bool) {
	for _, r := range s {
		return r, true
	}
	return 0, false
}

func lastRune(s string) (rune, bool) {
	rs := []rune(s)
	if len(rs) == 0 {
		return 0, false
	}
	return rs[len(rs)-1], true
}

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

// EMFFrame returns the width and height of an EMF in mm, as its header says, and whether it has a size.
func EMFFrame(data []byte) (w, h float64, ok bool) {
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
	cache, err := CacheDir()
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
		w, h, ok := EMFFrame(emfs[name])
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
		if err := Office(cache, append([]string{"--convert-to", "pdf", "--outdir", folder}, docs...)...); err != nil {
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
