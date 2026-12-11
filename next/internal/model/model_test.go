package model_test

import (
	"slices"
	"testing"

	"github.com/marromugi/docslice/internal/model"
)

func TestColName(t *testing.T) {
	for i, want := range map[int]string{0: "A", 25: "Z", 26: "AA", 27: "AB", 701: "ZZ", 702: "AAA", 16383: "XFD"} {
		if got := model.ColName(i); got != want {
			t.Errorf("ColName(%d) = %q, want %q", i, got, want)
		}
	}
}

func TestColIndex(t *testing.T) {
	for ref, want := range map[string]int{"A1": 0, "AB12": 27, "ab12": 27, "$C$3": 2, "XFD1048576": 16383, "Z": 25} {
		if got := model.ColIndex(ref); got != want {
			t.Errorf("ColIndex(%q) = %d, want %d", ref, got, want)
		}
	}
}

func TestColNameAndColIndexAreInverse(t *testing.T) {
	for i := 0; i < 20000; i++ {
		name := model.ColName(i)
		if got := model.ColIndex(name + "7"); got != i {
			t.Fatalf("ColIndex(ColName(%d) = %q) = %d", i, name, got)
		}
	}
}

func TestByCellKeepsTheOrderCellsWereFirstSetIn(t *testing.T) {
	var m model.ByCell[string]
	if _, ok := m.Get(model.Cell{}); ok || m.Has(model.Cell{}) || m.Len() != 0 || len(m.Keys()) != 0 {
		t.Fatal("an empty ByCell holds something")
	}
	order := []model.Cell{{5, 1}, {0, 0}, {2, 9}, {0, 3}}
	for i, c := range order {
		m.Set(c, string(rune('a'+i)))
	}
	m.Set(model.Cell{0, 0}, "again")
	if !slices.Equal(m.Keys(), order) {
		t.Errorf("Keys() = %v, want %v", m.Keys(), order)
	}
	if m.Len() != 4 {
		t.Errorf("Len() = %d, want 4", m.Len())
	}
	if v, ok := m.Get(model.Cell{0, 0}); !ok || v != "again" {
		t.Errorf("Get(0,0) = %q, %v; want the value set last", v, ok)
	}
	if v, ok := m.Get(model.Cell{5, 1}); !ok || v != "a" {
		t.Errorf("Get(5,1) = %q, %v", v, ok)
	}
	if m.Has(model.Cell{1, 1}) {
		t.Error("Has a cell never set")
	}
}

func TestByCellOrderHoldsForManyCells(t *testing.T) {
	var m model.ByCell[int]
	var want []model.Cell
	for i := 0; i < 500; i++ {
		c := model.Cell{Row: (i * 7919) % 101, Col: (i * 104729) % 37}
		if !m.Has(c) {
			want = append(want, c)
		}
		m.Set(c, i)
	}
	if !slices.Equal(m.Keys(), want) {
		t.Error("Keys() is not the order of first setting")
	}
}

func TestSidesOf(t *testing.T) {
	s := model.Sides{Left: "thin", Right: "thick", Top: "dashed", Bottom: "double"}
	for side, want := range map[string]string{"left": "thin", "right": "thick", "top": "dashed", "bottom": "double", "middle": ""} {
		if got := s.Of(side); got != want {
			t.Errorf("Of(%q) = %q, want %q", side, got, want)
		}
	}
}

func TestWidthAndHeightOf(t *testing.T) {
	c := &model.Cells{
		ColWidths:  []model.ColWidth{{First: 1, Last: 3, Width: 50}, {First: 2, Last: 2, Width: 99}},
		ColWidth:   64,
		RowHeights: map[int]float64{4: 0, 7: 30},
		RowHeight:  18,
	}
	for col, want := range map[int]float64{0: 64, 1: 50, 2: 50, 3: 50, 4: 64, 1000: 64} {
		if got := c.WidthOf(col); got != want {
			t.Errorf("WidthOf(%d) = %v, want %v", col, got, want)
		}
	}
	for row, want := range map[int]float64{0: 18, 4: 0, 7: 30, 500: 18} {
		if got := c.HeightOf(row); got != want {
			t.Errorf("HeightOf(%d) = %v, want %v", row, got, want)
		}
	}
}

func TestAnchor(t *testing.T) {
	c := &model.Cells{}
	c.Merged.Set(model.Cell{1, 1}, model.Cell{2, 3})
	c.Merged.Set(model.Cell{5, 0}, model.Cell{5, 0})
	for cell, want := range map[model.Cell]model.Cell{{1, 1}: {1, 1}, {1, 3}: {1, 1}, {2, 2}: {1, 1}, {2, 3}: {1, 1}, {5, 0}: {5, 0}} {
		if got, ok := c.Anchor(cell); !ok || got != want {
			t.Errorf("Anchor(%v) = %v, %v; want %v", cell, got, ok, want)
		}
	}
	for _, cell := range []model.Cell{{0, 1}, {1, 0}, {3, 1}, {1, 4}, {5, 1}} {
		if got, ok := c.Anchor(cell); ok {
			t.Errorf("Anchor(%v) = %v, but it lies in no merged cell", cell, got)
		}
	}
}

func TestBoxEdges(t *testing.T) {
	b := model.Box{X: 10, Y: 20, W: 5, H: 7}
	if b.Right() != 15 || b.Bottom() != 27 {
		t.Errorf("Right, Bottom = %v, %v", b.Right(), b.Bottom())
	}
}

func TestBoxPlaces(t *testing.T) {
	b := model.Box{X: 10, Y: 20, W: 4, H: 6}
	if c := b.Centre(); c != (model.Point{X: 12, Y: 23}) {
		t.Errorf("Centre = %v", c)
	}
	if !b.Holds(model.Point{X: 14, Y: 26}) || b.Holds(model.Point{X: 14.5, Y: 26}) {
		t.Error("Holds takes the edges in and nothing past them")
	}
	if !b.HoldsNear(model.Point{X: 15, Y: 19}, 1) || b.HoldsNear(model.Point{X: 15.5, Y: 19}, 1) {
		t.Error("HoldsNear takes in pad round the box and nothing past it")
	}
	if b.Meets(model.Box{X: 14, Y: 20, W: 2, H: 2}) || !b.Meets(model.Box{X: 13, Y: 25, W: 2, H: 2}) {
		t.Error("Meets is true for an overlap, not for a shared edge")
	}
	if !(model.Box{X: 11, Y: 21, W: 3, H: 5}).Inside(b) || (model.Box{X: 11, Y: 21, W: 4, H: 5}).Inside(b) {
		t.Error("Inside is true only for a box wholly in the other")
	}
	if g := b.Grow(2); g != (model.Box{X: 8, Y: 18, W: 8, H: 10}) {
		t.Errorf("Grow(2) = %v", g)
	}
	if u := model.Union([]model.Box{b, {X: 0, Y: 30, W: 1, H: 1}}); u != (model.Box{X: 0, Y: 20, W: 14, H: 11}) {
		t.Errorf("Union = %v", u)
	}
	if b.Area() != 24 {
		t.Errorf("Area = %v", b.Area())
	}
}
