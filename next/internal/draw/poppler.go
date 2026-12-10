package draw

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/marromugi/docslice/internal/canvas"
	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/pytext"
)

// pageDPI is how finely a page is drawn.
const pageDPI = 192

// run returns what a program writes.
func run(name string, args ...string) ([]byte, error) {
	out, err := exec.Command(name, args...).Output()
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return out, nil
}

// pdfPicture returns the picture of a page of a PDF.
func pdfPicture(pdf string, number int, dpi float64) (*canvas.Canvas, error) {
	n := strconv.Itoa(number)
	ppm, err := run("pdftoppm", "-f", n, "-l", n, "-r", strconv.FormatFloat(dpi, 'f', -1, 64), pdf)
	if err != nil {
		return nil, err
	}
	return canvas.FromPPM(ppm, dpi/96)
}

// pdfTextLines returns where each line of text is drawn on a page of a PDF.
func pdfTextLines(pdf string, number int) ([]TextLine, error) {
	n := strconv.Itoa(number)
	o, err := run("pdftotext", "-bbox-layout", "-f", n, "-l", n, pdf, "-")
	if err != nil {
		return nil, err
	}
	d := xml.NewDecoder(bytes.NewReader(bytes.ToValidUTF8(o, []byte("�"))))
	d.Strict = false
	d.Entity = xml.HTMLEntity
	var l bboxLayout
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("pdftotext %s: %w", pdf, err)
		}
		if err := l.take(tok); err != nil {
			return nil, err
		}
	}
	return l.out, nil
}

// bboxLayout gathers the lines of what pdftotext -bbox-layout writes, a token at a time.
type bboxLayout struct {
	out            []TextLine
	words          []word     // of the line being read
	edges          [4]float64 // of the line being read: left, top, right, bottom
	inLine         bool
	inWord         bool
	wordHasNoChild bool
}

type word struct {
	x    float64
	text string
}

func (l *bboxLayout) take(tok xml.Token) error {
	switch t := tok.(type) {
	case xml.StartElement:
		return l.start(t)
	case xml.CharData:
		if l.inWord && l.wordHasNoChild {
			l.words[len(l.words)-1].text += string(t)
		}
	case xml.EndElement:
		switch t.Name.Local {
		case "word":
			l.inWord = false
		case "line":
			l.inLine = false
			l.endLine()
		}
	}
	return nil
}

func (l *bboxLayout) start(t xml.StartElement) error {
	switch {
	case t.Name.Local == "line":
		l.inLine, l.words = true, nil
		for i, a := range []string{"xMin", "yMin", "xMax", "yMax"} {
			v, err := attrFloat(t.Attr, a)
			if err != nil {
				return err
			}
			l.edges[i] = v
		}
	case t.Name.Local == "word" && l.inLine:
		x, err := attrFloat(t.Attr, "xMin")
		if err != nil {
			return err
		}
		l.words, l.inWord, l.wordHasNoChild = append(l.words, word{x: x}), true, true
	case l.inWord:
		l.wordHasNoChild = false
	}
	return nil
}

// endLine adds the line just read, unless it has no text or no size.
func (l *bboxLayout) endLine() {
	const k = 96.0 / 72
	s := lineText(l.words)
	e := l.edges
	b := model.Box{X: e[0] * k, Y: e[1] * k, W: e[2]*k - e[0]*k, H: e[3]*k - e[1]*k}
	if s != "" && e[2]*k > e[0]*k && e[3]*k > e[1]*k {
		l.out = append(l.out, TextLine{Box: b, Text: s})
	}
}

// lineText returns the text of a line's words, left to right.
func lineText(words []word) string {
	sort.Slice(words, func(i, j int) bool {
		if words[i].x != words[j].x {
			return words[i].x < words[j].x
		}
		return words[i].text < words[j].text
	})
	s := ""
	for _, w := range words {
		last, _ := utf8.DecodeLastRuneInString(s)
		first, size := utf8.DecodeRuneInString(w.text)
		if s != "" && isASCII(last) && (size == 0 || isASCII(first)) { // Japanese is written without spaces
			s += " "
		}
		s += w.text
	}
	return pytext.Strip(strings.Map(func(r rune) rune {
		if isPrivateUse(r) {
			return -1
		}
		return r
	}, s))
}

func isASCII(r rune) bool { return r < 0x80 }

func isPrivateUse(r rune) bool { return r >= 0xe000 && r <= 0xf8ff }

// attrFloat reads a number pdftotext writes on a <line> or <word>.
func attrFloat(attrs []xml.Attr, name string) (float64, error) {
	for _, a := range attrs {
		if a.Name.Local == name {
			return strconv.ParseFloat(strings.TrimSpace(a.Value), 64)
		}
	}
	return 0, fmt.Errorf("pdftotext wrote a <line> or <word> without %s", name)
}
