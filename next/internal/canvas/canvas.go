// Package canvas is a page's picture that can be marked and cut.
//
// Coordinates given to a Canvas are CSS pixels; Scale is image pixels per CSS pixel.
package canvas

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"math"
	"os"
	"strconv"

	"github.com/marromugi/docslice/internal/model"
)

// Color is red, green and blue, each 0 to 255.
type Color [3]uint8

// White is the color of an empty page.
var White = Color{255, 255, 255}

// Canvas is a picture: W by H image pixels, three bytes a pixel, rows from the top.
type Canvas struct {
	W, H  int
	Px    []byte
	Scale float64
}

func isSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\v' || b == '\f' || b == '\r'
}

// FromPPM reads a binary PPM (P6, 8 bits a channel), as pdftoppm writes.
func FromPPM(data []byte, scale float64) (*Canvas, error) {
	var fields [][]byte
	pos := 0
	for len(fields) < 4 {
		for pos < len(data) && isSpace(data[pos]) {
			pos++
		}
		if pos >= len(data) {
			return nil, fmt.Errorf("not a PPM: it ends in its header")
		}
		if data[pos] == '#' {
			end := bytes.IndexByte(data[pos:], '\n')
			if end < 0 {
				return nil, fmt.Errorf("not a PPM: it ends in its header")
			}
			pos += end + 1
			continue
		}
		end := pos
		for end < len(data) && !isSpace(data[end]) {
			end++
		}
		fields = append(fields, data[pos:end])
		pos = end
	}
	if string(fields[0]) != "P6" || string(fields[3]) != "255" {
		return nil, fmt.Errorf("not an 8-bit binary PPM")
	}
	w, errW := strconv.Atoi(string(fields[1]))
	h, errH := strconv.Atoi(string(fields[2]))
	if errW != nil || errH != nil || w < 0 || h < 0 || len(data) < pos+1+w*h*3 {
		return nil, fmt.Errorf("not a PPM: its size does not fit its pixels")
	}
	px := make([]byte, w*h*3)
	copy(px, data[pos+1:])
	return &Canvas{W: w, H: h, Px: px, Scale: scale}, nil
}

// Copy returns a picture that can be marked without marking this one.
func (c *Canvas) Copy() *Canvas {
	return &Canvas{W: c.W, H: c.H, Px: bytes.Clone(c.Px), Scale: c.Scale}
}

// Size returns the picture's width and height in CSS pixels.
func (c *Canvas) Size() (w, h float64) {
	return float64(c.W) / c.Scale, float64(c.H) / c.Scale
}

// px returns the image pixel a CSS pixel coordinate falls on: the nearest, a half going to the even one.
func (c *Canvas) px(v float64) int {
	return int(math.RoundToEven(v * c.Scale))
}

// Around returns the color met most often just outside a box: what lies behind what the box holds.
func (c *Canvas) Around(box model.Box) Color {
	x0, y0, x1, y1 := c.px(box.X)-1, c.px(box.Y)-1, c.px(box.X+box.W), c.px(box.Y+box.H)
	seen := map[Color]int{}
	var order []Color
	meet := func(x, y int) {
		if 0 <= x && x < c.W && 0 <= y && y < c.H {
			i := (y*c.W + x) * 3
			col := Color{c.Px[i], c.Px[i+1], c.Px[i+2]}
			if seen[col] == 0 {
				order = append(order, col)
			}
			seen[col]++
		}
	}
	for x := x0; x <= x1; x++ {
		meet(x, y0)
		meet(x, y1)
	}
	for y := y0; y <= y1; y++ {
		meet(x0, y)
		meet(x1, y)
	}
	best := White
	for i, col := range order { // of colors met equally often, the one met first
		if i == 0 || seen[col] > seen[best] {
			best = col
		}
	}
	return best
}

// Fill paints a rectangle.
func (c *Canvas) Fill(box model.Box, color Color) {
	x0, y0 := max(0, c.px(box.X)), max(0, c.px(box.Y))
	x1, y1 := min(c.W, c.px(box.X+box.W)), min(c.H, c.px(box.Y+box.H))
	if x1 <= x0 {
		return
	}
	for y := y0; y < y1; y++ {
		row := c.Px[(y*c.W+x0)*3 : (y*c.W+x1)*3]
		for i := 0; i < len(row); i += 3 {
			row[i], row[i+1], row[i+2] = color[0], color[1], color[2]
		}
	}
}

// Frame draws the outline of a rectangle, outward from the box's edge.
func (c *Canvas) Frame(box model.Box, color Color, width float64, dashed bool) {
	x, y, w, h := box.X, box.Y, box.W, box.H
	sides := []model.Box{{X: x - width, Y: y - width, W: w + 2*width, H: width}, {X: x - width, Y: y + h, W: w + 2*width, H: width},
		{X: x - width, Y: y, W: width, H: h}, {X: x + w, Y: y, W: width, H: h}}
	for k, s := range sides {
		if !dashed {
			c.Fill(s, color)
			continue
		}
		if k < 2 {
			for n := 0.0; n < s.W; n += 16 {
				c.Fill(model.Box{X: s.X + n, Y: s.Y, W: math.Min(10, s.W-n), H: s.H}, color)
			}
		} else {
			for n := 0.0; n < s.H; n += 16 {
				c.Fill(model.Box{X: s.X, Y: s.Y + n, W: s.W, H: math.Min(10, s.H-n)}, color)
			}
		}
	}
}

// Line draws a straight line from a to b. Only the part on the picture is stepped along.
func (c *Canvas) Line(a, b model.Point, color Color, width float64, dashed bool) {
	dx, dy := b.X-a.X, b.Y-a.Y
	n := max(1, int(math.Hypot(dx, dy)))
	lo, hi := 0.0, 1.0 // the part of the line, from a (0) to b (1), within the picture and a width around it
	w, h := c.Size()
	for _, s := range [4][3]float64{{dx, a.X, -width}, {-dx, -a.X, -(w + width)}, {dy, a.Y, -width}, {-dy, -a.Y, -(h + width)}} {
		d, p, edge := s[0], s[1], s[2]
		switch {
		case d == 0:
			if p < edge {
				return
			}
		case d > 0:
			lo = math.Max(lo, (edge-p)/d)
		default:
			hi = math.Min(hi, (edge-p)/d)
		}
	}
	if lo > hi {
		return
	}
	fn := float64(n)
	for k := int(math.Floor(lo * fn)); k <= int(math.Ceil(hi*fn)); k++ {
		if dashed && ((k%16)+16)%16 >= 10 {
			continue
		}
		fk := float64(k)
		c.Fill(model.Box{X: a.X + float64(dx*fk)/fn - width/2, Y: a.Y + float64(dy*fk)/fn - width/2, W: width, H: width}, color)
	}
}

// Arrow draws a line from a to b with a head at b.
func (c *Canvas) Arrow(a, b model.Point, color Color, width float64, dashed bool) {
	c.Line(a, b, color, width, dashed)
	angle, size := math.Atan2(b.Y-a.Y, b.X-a.X), 6*width
	for _, turn := range []float64{2.6, -2.6} {
		c.Line(b, model.Point{X: b.X + float64(size*math.Cos(angle+turn)), Y: b.Y + float64(size*math.Sin(angle+turn))}, color, width, false)
	}
}

// Text writes capital letters, digits and "?", top left at (x, y); each dot is dot CSS pixels. Any other
// character leaves its place empty. back, when given, is painted behind the text.
func (c *Canvas) Text(x, y float64, s string, color Color, dot float64, back *Color) {
	runes := []rune(s)
	if back != nil {
		c.Fill(model.Box{X: x - dot, Y: y - dot, W: float64(len(runes)*6+1) * dot, H: 9 * dot}, *back)
	}
	for n, ch := range runes {
		rows, ok := glyphs[ch]
		if !ok {
			continue
		}
		for r, row := range rows {
			for col := 0; col < 5; col++ {
				if row&(1<<(4-col)) != 0 {
					c.Fill(model.Box{X: x + float64(float64(n*6+col)*dot), Y: y + float64(float64(r)*dot), W: dot, H: dot}, color)
				}
			}
		}
	}
}

// Crop returns the part of the picture in the box, at least one pixel each way.
func (c *Canvas) Crop(box model.Box) *Canvas {
	x0, y0 := max(0, c.px(box.X)), max(0, c.px(box.Y))
	x1, y1 := min(c.W, c.px(box.X+box.W)), min(c.H, c.px(box.Y+box.H))
	x1, y1 = max(x1, x0+1), max(y1, y0+1)
	out := &Canvas{W: x1 - x0, H: y1 - y0, Scale: c.Scale}
	out.Px = make([]byte, 0, out.W*out.H*3)
	for y := y0; y < y1; y++ {
		lo, hi := min((y*c.W+x0)*3, len(c.Px)), min((y*c.W+x1)*3, len(c.Px))
		out.Px = append(out.Px, c.Px[lo:hi]...)
	}
	if len(out.Px) < out.W*out.H*3 { // the box lies off the picture
		out.H = len(out.Px) / (out.W * 3)
		out.Px = out.Px[:out.W*out.H*3]
	}
	return out
}

// Margin returns the picture with room added at its left and top.
func (c *Canvas) Margin(left, top float64, color Color) *Canvas {
	dl, dt := c.px(left), c.px(top)
	out := &Canvas{W: c.W + dl, H: c.H + dt, Scale: c.Scale}
	out.Px = make([]byte, 0, out.W*out.H*3)
	room := func(pixels int) {
		for i := 0; i < pixels; i++ {
			out.Px = append(out.Px, color[0], color[1], color[2])
		}
	}
	room(out.W * dt)
	for y := 0; y < c.H; y++ {
		room(dl)
		out.Px = append(out.Px, c.Px[y*c.W*3:(y+1)*c.W*3]...)
	}
	return out
}

// PNG returns the picture as a PNG file.
func (c *Canvas) PNG() []byte {
	stride := c.W * 3
	raw := make([]byte, 0, c.H*(stride+1))
	for y := 0; y < c.H; y++ {
		raw = append(raw, 0)
		raw = append(raw, c.Px[y*stride:(y+1)*stride]...)
	}
	var packed bytes.Buffer
	z, _ := zlib.NewWriterLevel(&packed, 6)
	z.Write(raw)
	z.Close()
	var out bytes.Buffer
	chunk := func(tag string, body []byte) {
		binary.Write(&out, binary.BigEndian, uint32(len(body)))
		out.WriteString(tag)
		out.Write(body)
		binary.Write(&out, binary.BigEndian, crc32.ChecksumIEEE(append([]byte(tag), body...)))
	}
	out.WriteString("\x89PNG\r\n\x1a\n")
	head := make([]byte, 13)
	binary.BigEndian.PutUint32(head[0:], uint32(c.W))
	binary.BigEndian.PutUint32(head[4:], uint32(c.H))
	head[8], head[9] = 8, 2 // 8 bits a channel, red green blue
	chunk("IHDR", head)
	chunk("IDAT", packed.Bytes())
	chunk("IEND", nil)
	return out.Bytes()
}

// Save writes the picture as a PNG file.
func (c *Canvas) Save(path string) error {
	return os.WriteFile(path, c.PNG(), 0o644)
}
