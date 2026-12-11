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
	Used   Cell // how many rows and columns run up to the last that holds a cell with text or a border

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

// Ruled reports whether a border line is drawn on that side of the cell, by the cell or by its neighbour.
func (c *Cells) Ruled(cell Cell, side string) bool {
	other, next := "", cell
	switch side {
	case "left":
		other, next = "right", Cell{cell.Row, cell.Col - 1}
	case "right":
		other, next = "left", Cell{cell.Row, cell.Col + 1}
	case "top":
		other, next = "bottom", Cell{cell.Row - 1, cell.Col}
	case "bottom":
		other, next = "top", Cell{cell.Row + 1, cell.Col}
	}
	own, _ := c.Border.Get(cell)
	theirs, _ := c.Border.Get(next)
	return own.Of(side) != "" || theirs.Of(other) != ""
}

// Span is a block of cells, from its top left cell to its bottom right one, both included.
type Span struct{ R1, C1, R2, C2 int }

// First returns the block's top left cell.
func (s Span) First() Cell { return Cell{s.R1, s.C1} }

// Single reports whether the block is one cell.
func (s Span) Single() bool { return s.R1 == s.R2 && s.C1 == s.C2 }

// Extent returns the merged cell that holds the cell, or the cell itself.
func (c *Cells) Extent(cell Cell) Span {
	if a, ok := c.Anchor(cell); ok {
		end, _ := c.Merged.Get(a)
		return Span{a.Row, a.Col, end.Row, end.Col}
	}
	return Span{cell.Row, cell.Col, cell.Row, cell.Col}
}

// Boxed reports whether the cell (a merged cell as a whole) is ruled on all four sides.
func (c *Cells) Boxed(cell Cell) bool {
	e := c.Extent(cell)
	for k := e.C1; k <= e.C2; k++ {
		if !c.Ruled(Cell{e.R1, k}, "top") || !c.Ruled(Cell{e.R2, k}, "bottom") {
			return false
		}
	}
	for k := e.R1; k <= e.R2; k++ {
		if !c.Ruled(Cell{k, e.C1}, "left") || !c.Ruled(Cell{k, e.C2}, "right") {
			return false
		}
	}
	return true
}

// Box returns the place of a block of cells on the page. A block that runs past the cells in use ends with them.
func (c *Cells) Box(s Span) Box {
	c2, r2 := min(s.C2, len(c.Xs)-2), min(s.R2, len(c.Ys)-2)
	c1, r1 := min(s.C1, c2), min(s.R1, r2)
	return Box{c.Xs[c1], c.Ys[r1], c.Xs[c2+1] - c.Xs[c1], c.Ys[r2+1] - c.Ys[r1]}
}

// InMerges returns every cell that lies in a merged cell, in no order.
func (c *Cells) InMerges() []Cell {
	c.Anchor(Cell{})
	cells := make([]Cell, 0, len(c.anchor))
	for cell := range c.anchor {
		cells = append(cells, cell)
	}
	return cells
}
