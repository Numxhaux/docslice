package place

import (
	"math"
	"sort"

	"github.com/marromugi/docslice/internal/model"
)

const blankPad = 2.0 // how far a stroke may reach past the box the file gives

func pad(b model.Box, d float64) model.Box {
	return model.Box{X: b.X - d, Y: b.Y - d, W: b.W + 2*d, H: b.H + 2*d}
}

func centre(b model.Box) model.Point { return model.Point{X: b.X + b.W/2, Y: b.Y + b.H/2} }

// Union returns the box round all the boxes.
func Union(boxes []model.Box) model.Box {
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, b := range boxes {
		x0, y0, x1, y1 = math.Min(x0, b.X), math.Min(y0, b.Y), math.Max(x1, b.X+b.W), math.Max(y1, b.Y+b.H)
	}
	return model.Box{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}

func holds(b model.Box, p model.Point) bool {
	return b.X <= p.X && p.X <= b.X+b.W && b.Y <= p.Y && p.Y <= b.Y+b.H
}

func meet(b, c model.Box) bool {
	return b.X < c.X+c.W && c.X < b.X+b.W && b.Y < c.Y+c.H && c.Y < b.Y+b.H
}

// ReadingOrder puts things top to bottom; things at one height run left to right.
func ReadingOrder[T any](items []T, box func(T) model.Box) []T {
	sorted := append([]T(nil), items...)
	middle := func(it T) float64 { b := box(it); return b.Y + b.H/2 }
	sort.SliceStable(sorted, func(i, j int) bool { return middle(sorted[i]) < middle(sorted[j]) })
	type row struct {
		at    float64
		items []T
	}
	var rows []row
	for _, it := range sorted {
		cy := middle(it)
		if n := len(rows); n > 0 && math.Abs(rows[n-1].at-cy) <= box(it).H*0.5 {
			rows[n-1].items = append(rows[n-1].items, it)
		} else {
			rows = append(rows, row{cy, []T{it}})
		}
	}
	out := make([]T, 0, len(items))
	for _, r := range rows {
		sort.SliceStable(r.items, func(i, j int) bool { return box(r.items[i]).X < box(r.items[j]).X })
		out = append(out, r.items...)
	}
	return out
}

// crosses reports whether a line runs through the inside of a box.
func crosses(b model.Box, path []model.Point) bool {
	inner := model.Box{X: b.X + 1, Y: b.Y + 1, W: b.W - 2, H: b.H - 2}
	for i := 0; i+1 < len(path); i++ {
		p, q := path[i], path[i+1]
		steps := max(1, int(math.Floor(math.Max(math.Abs(q.X-p.X), math.Abs(q.Y-p.Y))/2)))
		for k := 0; k <= steps; k++ {
			if holds(inner, model.Point{X: p.X + float64((q.X-p.X)*float64(k))/float64(steps), Y: p.Y + float64((q.Y-p.Y)*float64(k))/float64(steps)}) {
				return true
			}
		}
	}
	return false
}
