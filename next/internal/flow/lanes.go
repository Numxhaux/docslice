package flow

import (
	"math"
	"sort"

	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/pytext"
)

// lane is a band of the page a flow's boxes stand in.
type lane struct {
	name       string
	start, end float64
	axis       int       // 1: a row, the flow runs across it; 0: a column, the flow runs down it
	head       model.Box // of its header
	within     *lane     // the lane whose header spans this one's
	ids        []string  // the page's own shapes the header is made of; none for a header of the layout
}

// head is a text that may head a lane.
type head struct {
	box    model.Box
	text   string
	ids    []string
	extent *model.Span // of a sheet's cell
	of     any         // what the box is the box of: two heads over one thing do not span each other
}

// lanesOf makes lanes from header texts: two or more stacked left of `left` (rows, axis 1), and two or more side by
// side above `top` (columns, axis 0). There may be either, both, or none. A header that spans others, further from
// the shapes, is the lane those are within; it comes before them.
func lanesOf(heads []*head, left, top float64, headsALane func(h *head, axis int) bool) []*lane {
	var out []*lane
	used := map[*head]bool{}
	for _, axis := range []int{1, 0} {
		edge := top
		if axis == 1 {
			edge = left
		}
		var at []*head
		for _, h := range heads {
			if from(h.box, 1-axis)+size(h.box, 1-axis) <= edge && !used[h] && (headsALane == nil || headsALane(h, axis)) {
				at = append(at, h)
			}
		}
		lo := func(h *head) float64 { return from(h.box, axis) }
		hi := func(h *head) float64 { return from(h.box, axis) + size(h.box, axis) }
		spans := func(b, o *head) bool {
			return (b.of == nil || o.of != b.of) && o != b && from(o.box, 1-axis) > from(b.box, 1-axis) && lo(b)-1 <= lo(o) && hi(o) <= hi(b)+1
		}
		var leaf []*head
		for _, h := range at {
			spanning := false
			for _, o := range at {
				spanning = spanning || spans(h, o)
			}
			if !spanning {
				leaf = append(leaf, h)
			}
		}
		sort.SliceStable(leaf, func(i, j int) bool { return lo(leaf[i]) < lo(leaf[j]) })
		apart := true
		for i := 0; i+1 < len(leaf); i++ {
			apart = apart && hi(leaf[i]) <= lo(leaf[i+1])+1
		}
		if len(leaf) < 2 || !apart {
			continue
		}
		made := map[*head]*lane{}
		var order []*lane
		var laneOf func(h *head) *lane
		laneOf = func(h *head) *lane {
			if l, ok := made[h]; ok {
				return l
			}
			var over *head
			for _, p := range at {
				if spans(p, h) && (over == nil || from(p.box, 1-axis) > from(over.box, 1-axis)) {
					over = p
				}
			}
			var within *lane
			if over != nil {
				within = laneOf(over) // made first, so that it is listed first
			}
			l := &lane{name: pytext.Bare(h.text), start: lo(h), end: hi(h), axis: axis, head: h.box, within: within, ids: h.ids}
			made[h], order = l, append(order, l)
			return l
		}
		for _, h := range leaf {
			laneOf(h)
		}
		out = append(out, order...)
		for _, h := range at {
			used[h] = true
		}
	}
	return out
}

// pageHeads returns what may head a lane on the page itself: a box with text that no line is tied to, and a bare
// text laid over such a box that has no text of its own.
func pageHeads(shapes []*model.Shape, tied map[string]bool) []*head {
	var loose []*model.Shape
	var heads []*head
	for _, s := range shapes {
		if s.Kind == model.KindShape && s.Group == "" && !tied[s.ID] {
			loose = append(loose, s)
			if s.Text != "" && !s.FrameOnly {
				heads = append(heads, &head{box: s.Box, text: s.Text, ids: []string{s.ID}, of: s})
			}
		}
	}
	for _, s := range loose {
		if s.Text == "" || !s.FrameOnly {
			continue
		}
		var under *model.Shape
		for _, o := range loose {
			if o.Text == "" && o.Box.Holds(s.Box.Centre()) && (under == nil || o.Box.Area() < under.Box.Area()) {
				under = o
			}
		}
		if under != nil {
			heads = append(heads, &head{box: under.Box, text: s.Text, ids: []string{s.ID, under.ID}, of: under})
		}
	}
	return heads
}

// cellHeads returns a sheet's cells that may head a lane: a cell with text, ruled on all four sides.
func cellHeads(cells *model.Cells, inside func(model.Point) bool) []*head {
	if cells == nil {
		return nil
	}
	var heads []*head
	for _, at := range cells.Text.Keys() {
		text, _ := cells.Text.Get(at)
		e := cells.Extent(at)
		e.R2, e.C2 = min(e.R2, len(cells.Ys)-2), min(e.C2, len(cells.Xs)-2)
		ruled := true
		for c := e.C1; c <= e.C2; c++ {
			ruled = ruled && cells.Ruled(model.Cell{Row: e.R1, Col: c}, "top") && cells.Ruled(model.Cell{Row: e.R2, Col: c}, "bottom")
		}
		for r := e.R1; r <= e.R2; r++ {
			ruled = ruled && cells.Ruled(model.Cell{Row: r, Col: e.C1}, "left") && cells.Ruled(model.Cell{Row: r, Col: e.C2}, "right")
		}
		if box := cells.Box(e); ruled && inside(box.Centre()) {
			extent := e
			heads = append(heads, &head{box: box, text: text, extent: &extent})
		}
	}
	return heads
}

// ruledOn reports whether a rule runs on from the header cell along an edge of its lane, unbroken, as far as `at`
// px, among the flow's shapes.
func ruledOn(cells *model.Cells, e model.Span, axis int, at float64) bool {
	edges := cells.Xs
	if axis == 0 {
		edges = cells.Ys
	}
	k := sort.Search(len(edges), func(i int) bool { return edges[i] > at }) - 1
	run := func(first, last int, cell func(i int) model.Cell, side string) bool {
		for i := first; i <= last; i++ {
			if !cells.Ruled(cell(i), side) {
				return false
			}
		}
		return true
	}
	if axis == 0 {
		return k > e.R2 && (run(e.R2+1, k, func(r int) model.Cell { return model.Cell{Row: r, Col: e.C1} }, "left") ||
			run(e.R2+1, k, func(r int) model.Cell { return model.Cell{Row: r, Col: e.C2} }, "right"))
	}
	return k > e.C2 && (run(e.C2+1, k, func(c int) model.Cell { return model.Cell{Row: e.R1, Col: c} }, "top") ||
		run(e.C2+1, k, func(c int) model.Cell { return model.Cell{Row: e.R2, Col: c} }, "bottom"))
}

func plain(ln *model.Line) bool {
	return !ln.Arrow[0] && !ln.Arrow[1] && ln.Connects[0] == "" && ln.Connects[1] == "" && len(pathOf(ln)) == 2
}

// partsLanes reports whether a line draws the lanes: straight, with no arrow, tied to nothing, and either along the
// edge of a lane or across all of them.
func partsLanes(ln *model.Line, bands []*lane) bool {
	if !plain(ln) {
		return false
	}
	a, b := ln.Ends[0], ln.Ends[1]
	for axis := 0; axis < 2; axis++ {
		lo, hi, any, atEdge := math.Inf(1), math.Inf(-1), false, false
		for _, l := range bands {
			if l.axis == axis {
				any, lo, hi = true, math.Min(lo, l.start), math.Max(hi, l.end)
				atEdge = atEdge || math.Abs(along(a, axis)-l.start) <= nearPx || math.Abs(along(a, axis)-l.end) <= nearPx
			}
		}
		if !any {
			continue
		}
		if math.Abs(along(a, axis)-along(b, axis)) <= samePx && atEdge {
			return true
		}
		if math.Abs(along(a, 1-axis)-along(b, 1-axis)) <= samePx && math.Min(along(a, axis), along(b, axis)) <= lo+nearPx &&
			math.Max(along(a, axis), along(b, axis)) >= hi-nearPx {
			return true
		}
	}
	return false
}
