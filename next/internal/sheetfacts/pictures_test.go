package sheetfacts_test

import (
	"fmt"
	"testing"

	"github.com/marromugi/docslice/internal/canvas"
	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/sheetfacts"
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

func cells(cols, rows int, w, h float64) *model.Cells {
	c := &model.Cells{}
	for i := 0; i <= cols; i++ {
		c.Xs = append(c.Xs, float64(i)*w)
	}
	for i := 0; i <= rows; i++ {
		c.Ys = append(c.Ys, float64(i)*h)
	}
	return c
}

func TestASheetIsFramedByItsNames(t *testing.T) {
	got := sheetfacts.Pictures(blank(t, 320, 200), cells(5, 10, 64, 20))
	if len(got) != 1 || got[0].Name != "grid.png" {
		t.Fatalf("got %v", got)
	}
	if w, h := got[0].Canvas.Size(); w != 320+44 || h != 200+22 {
		t.Errorf("size %v x %v, want the sheet with room for the names", w, h)
	}
}

func TestATallSheetIsAlsoInPiecesThatCoverIt(t *testing.T) {
	got := sheetfacts.Pictures(blank(t, 128, 4000), cells(2, 200, 64, 20))
	if len(got) < 3 {
		t.Fatalf("got %d pictures", len(got))
	}
	sum := 0.0
	for k, p := range got[1:] {
		if p.Name != fmt.Sprintf("grid_%d.png", k+1) {
			t.Errorf("piece %d is %s", k, p.Name)
		}
		_, h := p.Canvas.Size()
		sum += h - 22
	}
	if sum != 4000 {
		t.Errorf("the pieces cover %v of 4000", sum)
	}
}

func TestAPieceShowsARangeWithTheNamesBeforeIt(t *testing.T) {
	c := cells(5, 10, 64, 20)
	pic := blank(t, 320, 200)
	piece, err := sheetfacts.Piece(pic, c, model.Span{R1: 2, C1: 1, R2: 3, C2: 2})
	if err != nil {
		t.Fatal(err)
	}
	if w, h := piece.Size(); w <= 44 || h <= 22 || w > 320+44 || h > 200+22 {
		t.Errorf("size %v x %v", w, h)
	}
	if _, err := sheetfacts.Piece(blank(t, 0, 0), &model.Cells{Xs: []float64{0}, Ys: []float64{0}}, model.Span{}); err == nil {
		t.Error("a sheet with no cells gives a piece")
	}
}
