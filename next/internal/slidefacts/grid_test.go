package slidefacts_test

import (
	"fmt"
	"testing"

	"github.com/marromugi/docslice/internal/canvas"
	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/slidefacts"
)

func blank(t *testing.T, w, h int) *canvas.Canvas {
	t.Helper()
	data := append([]byte(fmt.Sprintf("P6\n%d %d\n255\n", w, h)), make([]byte, w*h*3)...)
	c, err := canvas.FromPPM(data, 1)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestAWidePageIsOnePicture(t *testing.T) {
	got := slidefacts.Pictures(blank(t, 960, 540), 960, 540, 12)
	if len(got) != 1 || got[0].Name != "grid.png" {
		t.Fatalf("got %v", got)
	}
	if w, h := got[0].Canvas.Size(); w != 960 || h != 540 {
		t.Errorf("size %v x %v", w, h)
	}
}

func TestATallPageIsAlsoInPiecesThatCoverIt(t *testing.T) {
	got := slidefacts.Pictures(blank(t, 100, 400), 100, 400, 4)
	if len(got) < 3 || got[0].Name != "grid.png" {
		t.Fatalf("got %d pictures", len(got))
	}
	top := 0.0
	for k, p := range got[1:] {
		if p.Name != fmt.Sprintf("grid_%d.png", k+1) {
			t.Errorf("piece %d is %s", k, p.Name)
		}
		w, h := p.Canvas.Size()
		if w != 100 {
			t.Errorf("%s is %v wide", p.Name, w)
		}
		top += h
	}
	if top != 400 {
		t.Errorf("the pieces cover %v of 400", top)
	}
}

func TestSquareBoxSpansBothSquares(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want model.Box
		ok   bool
	}{
		{"A1", "A1", model.Box{W: 10, H: 10}, true},
		{"C2", "B4", model.Box{X: 10, Y: 10, W: 20, H: 30}, true},
		{"AB1", "AA2", model.Box{X: 260, W: 20, H: 20}, true},
		{"1A", "A1", model.Box{}, false},
		{"A", "A1", model.Box{}, false},
	} {
		got, ok := slidefacts.SquareBox(c.a, c.b, 10)
		if ok != c.ok || ok && got != c.want {
			t.Errorf("SquareBox(%q, %q) = %v, %v; want %v, %v", c.a, c.b, got, ok, c.want, c.ok)
		}
	}
	if slidefacts.Rows(&model.Page{Width: 120, Height: 95}, 12) != 10 || slidefacts.ColName(27) != "AB" {
		t.Error("rows or column name")
	}
}
