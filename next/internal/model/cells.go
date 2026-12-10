package model

// Cell names a worksheet cell. Rows and columns count from 0.
type Cell struct{ Row, Col int }

// Sides holds a border style for each side of a cell the cell rules; "" for a side it does not.
type Sides struct{ Left, Right, Top, Bottom string }

// Of returns the style of the side named "left", "right", "top" or "bottom".
func (s Sides) Of(side string) string {
	switch side {
	case "left":
		return s.Left
	case "right":
		return s.Right
	case "top":
		return s.Top
	case "bottom":
		return s.Bottom
	}
	return ""
}

// ByCell maps cells to values and keeps the order the cells were first set in, which is the file's.
type ByCell[V any] struct {
	keys []Cell
	at   map[Cell]V
}

// Set puts v at c. A cell set again keeps its first place in the order.
func (m *ByCell[V]) Set(c Cell, v V) {
	if m.at == nil {
		m.at = map[Cell]V{}
	}
	if _, ok := m.at[c]; !ok {
		m.keys = append(m.keys, c)
	}
	m.at[c] = v
}

// Get returns the value at c, and whether there is one.
func (m *ByCell[V]) Get(c Cell) (V, bool) {
	v, ok := m.at[c]
	return v, ok
}

// Has reports whether c holds a value.
func (m *ByCell[V]) Has(c Cell) bool {
	_, ok := m.at[c]
	return ok
}

// Keys returns the cells in the order they were first set. The caller must not change it.
func (m *ByCell[V]) Keys() []Cell { return m.keys }

// Len returns how many cells hold a value.
func (m *ByCell[V]) Len() int { return len(m.keys) }

// ColWidth is the width given to a run of columns, both ends included.
type ColWidth struct {
	First, Last int
	Width       float64
}

// Cells is a worksheet's cells. A merged cell is known by its top left cell.
type Cells struct {
	Name   string
	Text   ByCell[string] // the cells that have text; a date is written as the sheet shows it
	Border ByCell[Sides]  // the sides each cell rules
	Merged ByCell[Cell]   // top left -> bottom right
	Xs     []float64      // left edge of each column, then the right edge of the last
	Ys     []float64      // top edge of each row, then the bottom edge of the last
	Hidden bool

	ColWidths  []ColWidth      // as the file lists them; the first that covers a column gives its width
	RowHeights map[int]float64 // rows the file gives a height
	ColWidth   float64         // of a column the file gives no width
	RowHeight  float64         // of a row the file gives no height

	anchor map[Cell]Cell
}

// WidthOf returns the width of column i, also beyond the cells in use.
func (c *Cells) WidthOf(i int) float64 {
	for _, w := range c.ColWidths {
		if w.First <= i && i <= w.Last {
			return w.Width
		}
	}
	return c.ColWidth
}

// HeightOf returns the height of row i, also beyond the cells in use.
func (c *Cells) HeightOf(i int) float64 {
	if h, ok := c.RowHeights[i]; ok {
		return h
	}
	return c.RowHeight
}

// Anchor returns the top left cell of the merged cell that holds cell, and whether cell is in one.
func (c *Cells) Anchor(cell Cell) (Cell, bool) {
	if c.anchor == nil {
		c.anchor = map[Cell]Cell{}
		for _, a := range c.Merged.Keys() {
			end, _ := c.Merged.Get(a)
			for r := a.Row; r <= end.Row; r++ {
				for col := a.Col; col <= end.Col; col++ {
					c.anchor[Cell{r, col}] = a
				}
			}
		}
	}
	a, ok := c.anchor[cell]
	return a, ok
}
