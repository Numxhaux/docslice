package canvas_test

import (
	"bytes"
	"image/png"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/marromugi/docslice/internal/canvas"
	"github.com/marromugi/docslice/internal/model"
)

func blank(w, h int, scale float64) *canvas.Canvas {
	px := make([]byte, w*h*3)
	for i := range px {
		px[i] = 255
	}
	return &canvas.Canvas{W: w, H: h, Px: px, Scale: scale}
}

func noise(r *rand.Rand, w, h int, scale float64) *canvas.Canvas {
	c := blank(w, h, scale)
	for i := range c.Px {
		c.Px[i] = byte(r.IntN(256))
	}
	return c
}

func at(c *canvas.Canvas, x, y int) canvas.Color {
	i := (y*c.W + x) * 3
	return canvas.Color{c.Px[i], c.Px[i+1], c.Px[i+2]}
}

var red = canvas.Color{255, 0, 0}

func TestPNGReadsBackAsTheSamePixels(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	for _, size := range [][2]int{{1, 1}, {3, 7}, {64, 1}, {97, 53}} {
		c := noise(r, size[0], size[1], 1)
		img, err := png.Decode(bytes.NewReader(c.PNG()))
		if err != nil {
			t.Fatalf("%v: %v", size, err)
		}
		if b := img.Bounds(); b.Dx() != c.W || b.Dy() != c.H {
			t.Fatalf("%v: decoded as %v", size, b)
		}
		for y := 0; y < c.H; y++ {
			for x := 0; x < c.W; x++ {
				r16, g16, b16, a16 := img.At(x, y).RGBA()
				want := at(c, x, y)
				if (canvas.Color{byte(r16 >> 8), byte(g16 >> 8), byte(b16 >> 8)}) != want || a16 != 0xffff {
					t.Fatalf("%v: pixel %d,%d differs", size, x, y)
				}
			}
		}
	}
}

func TestSave(t *testing.T) {
	c := blank(2, 2, 1)
	path := filepath.Join(t.TempDir(), "p.png")
	if err := c.Save(path); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); !bytes.Equal(data, c.PNG()) {
		t.Error("Save wrote something other than PNG()")
	}
}

func TestFromPPM(t *testing.T) {
	c, err := canvas.FromPPM([]byte("P6\n# a comment\n2 1\n255\n\x01\x02\x03\x04\x05\x06"), 2)
	if err != nil {
		t.Fatal(err)
	}
	if c.W != 2 || c.H != 1 || c.Scale != 2 || !bytes.Equal(c.Px, []byte{1, 2, 3, 4, 5, 6}) {
		t.Errorf("FromPPM = %+v", c)
	}
	if w, h := c.Size(); w != 1 || h != 0.5 {
		t.Errorf("Size() = %v, %v", w, h)
	}
	for _, bad := range []string{"", "P6 2 1", "P5\n2 1\n255\n\x00\x00", "P6\n2 1\n65535\n", "P6\n2 1\n255\n\x01", "P6\n-1 1\n255\n", "P6\nx 1\n255\n", "P6 # no end"} {
		if _, err := canvas.FromPPM([]byte(bad), 1); err == nil {
			t.Errorf("FromPPM(%q) gave no error", bad)
		}
	}
}

func TestCopyIsApart(t *testing.T) {
	c := blank(2, 2, 1)
	d := c.Copy()
	d.Fill(model.Box{W: 2, H: 2}, red)
	if at(c, 0, 0) != canvas.White || at(d, 1, 1) != red {
		t.Error("marking the copy marked the original")
	}
}

func TestCropKeepsThePixelsOfTheBox(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 8))
	for _, scale := range []float64{1, 2, 0.5, 1.5} {
		c := noise(r, 40, 30, scale)
		w, h := c.Size()
		for i := 0; i < 300; i++ {
			b := model.Box{X: r.Float64()*w*1.2 - w*0.1, Y: r.Float64()*h*1.2 - h*0.1, W: r.Float64() * w, H: r.Float64() * h}
			got := c.Crop(b)
			if got.W < 1 || got.Scale != scale || len(got.Px) != got.W*got.H*3 {
				t.Fatalf("Crop(%+v) at %v: %dx%d with %d bytes", b, scale, got.W, got.H, len(got.Px))
			}
			// every pixel cut out is the picture's pixel at some fixed offset
			found := got.H == 0
			for dx := 0; dx+got.W <= c.W && !found; dx++ {
				for dy := 0; dy+got.H <= c.H && !found; dy++ {
					found = same(c, got, dx, dy)
				}
			}
			if !found {
				t.Fatalf("Crop(%+v) at %v is no part of the picture", b, scale)
			}
		}
	}
}

func same(c, part *canvas.Canvas, dx, dy int) bool {
	for y := 0; y < part.H; y++ {
		for x := 0; x < part.W; x++ {
			if at(c, x+dx, y+dy) != at(part, x, y) {
				return false
			}
		}
	}
	return true
}

func TestCrop(t *testing.T) {
	c := blank(10, 10, 2) // 5 by 5 CSS pixels
	c.Fill(model.Box{X: 1, Y: 1, W: 1, H: 1}, red)
	got := c.Crop(model.Box{X: 1, Y: 1, W: 2, H: 1.5})
	if got.W != 4 || got.H != 3 || at(got, 0, 0) != red || at(got, 1, 1) != red || at(got, 2, 0) != canvas.White {
		t.Errorf("Crop = %dx%d", got.W, got.H)
	}
	if got := c.Crop(model.Box{X: 2, Y: 2}); got.W != 1 || got.H != 1 {
		t.Errorf("an empty box crops to %dx%d; want one pixel", got.W, got.H)
	}
	if got := c.Crop(model.Box{X: 4, Y: 4, W: 10, H: 10}); got.W != 2 || got.H != 2 {
		t.Errorf("a box past the edge crops to %dx%d", got.W, got.H)
	}
	if got := c.Crop(model.Box{X: 10, Y: 10, W: 1, H: 1}); got.H != 0 || len(got.Px) != 0 {
		t.Errorf("a box off the picture crops to %dx%d", got.W, got.H)
	}
}

func TestMargin(t *testing.T) {
	r := rand.New(rand.NewPCG(9, 10))
	for _, scale := range []float64{1, 2} {
		c := noise(r, 7, 5, scale)
		got := c.Margin(3, 2, red)
		dl, dt := int(3*scale), int(2*scale)
		if got.W != c.W+dl || got.H != c.H+dt || len(got.Px) != got.W*got.H*3 || got.Scale != scale {
			t.Fatalf("Margin at %v: %dx%d", scale, got.W, got.H)
		}
		for y := 0; y < got.H; y++ {
			for x := 0; x < got.W; x++ {
				want := red
				if x >= dl && y >= dt {
					want = at(c, x-dl, y-dt)
				}
				if at(got, x, y) != want {
					t.Fatalf("Margin at %v: pixel %d,%d", scale, x, y)
				}
			}
		}
	}
}

func TestFillIsClippedToThePicture(t *testing.T) {
	c := blank(4, 4, 1)
	c.Fill(model.Box{X: -10, Y: 2, W: 12, H: 100}, red)
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			if want := y >= 2 && x < 2; (at(c, x, y) == red) != want {
				t.Errorf("pixel %d,%d red is %v", x, y, !want)
			}
		}
	}
	c.Fill(model.Box{X: 3, Y: 0, W: -2, H: 1}, canvas.Color{})
	if at(c, 2, 0) != canvas.White {
		t.Error("a box of negative width was filled")
	}
}

func TestFrameDrawsOutside(t *testing.T) {
	c := blank(10, 10, 1)
	c.Frame(model.Box{X: 3, Y: 3, W: 4, H: 4}, red, 1, false)
	if at(c, 2, 2) != red || at(c, 7, 7) != red || at(c, 5, 2) != red || at(c, 3, 3) != canvas.White || at(c, 6, 6) != canvas.White {
		t.Error("the frame is not just outside the box")
	}
	d := blank(40, 5, 1)
	d.Frame(model.Box{X: 1, Y: 2, W: 38, H: 1}, red, 1, true)
	if at(d, 5, 1) != red || at(d, 12, 1) != canvas.White || at(d, 17, 1) != red {
		t.Error("a dashed frame is not 10 on, 6 off")
	}
}

func TestLine(t *testing.T) {
	c := blank(40, 40, 2) // pages are drawn at 2 image pixels a CSS pixel
	c.Line(model.Point{X: 2, Y: 10}, model.Point{X: 17, Y: 10}, red, 1, false)
	for x := 4; x < 34; x++ {
		if at(c, x, 19) != red || at(c, x, 20) != red {
			t.Errorf("no ink at x=%d", x)
		}
	}
	if at(c, 20, 17) != canvas.White || at(c, 20, 22) != canvas.White || at(c, 1, 20) != canvas.White || at(c, 37, 20) != canvas.White {
		t.Error("ink away from the line")
	}
}

func TestLineFarOffThePictureEnds(t *testing.T) {
	c := blank(10, 10, 1)
	start := time.Now()
	c.Line(model.Point{X: -1e12, Y: 5}, model.Point{X: 1e12, Y: 5}, red, 1, false)
	c.Line(model.Point{X: -1e12, Y: -1e12}, model.Point{X: -1e12 + 1, Y: 1e12}, red, 1, false)
	if time.Since(start) > 2*time.Second {
		t.Error("stepping along a long line took more than 2s")
	}
	if at(c, 5, 4) != red && at(c, 5, 5) != red {
		t.Error("the part on the picture was not drawn")
	}
}

func TestArrowHasAHead(t *testing.T) {
	plain, arrow := blank(30, 30, 1), blank(30, 30, 1)
	a, b := model.Point{X: 2, Y: 15}, model.Point{X: 28, Y: 15}
	plain.Line(a, b, red, 1, false)
	arrow.Arrow(a, b, red, 1, false)
	if count(arrow) <= count(plain) {
		t.Error("the arrow draws no head")
	}
	if at(arrow, 24, 12) != red && at(arrow, 24, 13) != red {
		t.Error("no head behind the point")
	}
}

func count(c *canvas.Canvas) int {
	n := 0
	for y := 0; y < c.H; y++ {
		for x := 0; x < c.W; x++ {
			if at(c, x, y) == red {
				n++
			}
		}
	}
	return n
}

func TestText(t *testing.T) {
	c := blank(20, 9, 1)
	back := canvas.Color{0, 0, 255}
	c.Text(1, 1, "I", red, 1, &back)
	var rows []string
	for y := 1; y < 8; y++ {
		var b strings.Builder
		for x := 1; x < 6; x++ {
			if at(c, x, y) == red {
				b.WriteByte('#')
			} else {
				b.WriteByte('.')
			}
		}
		rows = append(rows, b.String())
	}
	if got := strings.Join(rows, "/"); got != ".###./..#../..#../..#../..#../..#../.###." {
		t.Errorf("I is drawn %s", got)
	}
	if at(c, 0, 0) != back || at(c, 7, 8) != canvas.White || at(c, 6, 7) != back {
		t.Error("the back is not painted around the text")
	}
	d := blank(10, 10, 1)
	d.Text(0, 0, "a~", red, 1, nil)
	if count(d) != 0 {
		t.Error("characters with no glyph left ink")
	}
}

func TestAround(t *testing.T) {
	c := blank(10, 10, 1)
	if got := c.Around(model.Box{X: 3, Y: 3, W: 3, H: 3}); got != canvas.White {
		t.Errorf("Around on a white page = %v", got)
	}
	c.Fill(model.Box{X: 0, Y: 0, W: 10, H: 3}, red)
	c.Fill(model.Box{X: 4, Y: 4, W: 1, H: 1}, canvas.Color{0, 0, 0})
	// the ring around 3..6 runs along row 2 (red) and rows 3 to 6 of columns 2 and 6 and row 6: white wins
	if got := c.Around(model.Box{X: 3, Y: 3, W: 3, H: 3}); got != canvas.White {
		t.Errorf("Around = %v; want white", got)
	}
	if got := c.Around(model.Box{X: 1, Y: 1, W: 8, H: 0}); got != red {
		t.Errorf("Around a box within red = %v", got)
	}
	tie := blank(3, 1, 1)
	tie.Px = []byte{0, 0, 9, 255, 255, 255, 0, 0, 7}
	if got := tie.Around(model.Box{X: 1, Y: 0, W: 1, H: 0}); got != (canvas.Color{0, 0, 9}) {
		t.Errorf("of colors met equally often, Around chose %v", got)
	}
	if got := blank(1, 1, 1).Around(model.Box{X: 5, Y: 5, W: 1, H: 1}); got != canvas.White {
		t.Errorf("Around a box off the picture = %v", got)
	}
}
