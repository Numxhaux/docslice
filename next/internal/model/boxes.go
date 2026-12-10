package model

import "math"

// Centre is the middle of the box.
func (b Box) Centre() Point { return Point{X: b.X + b.W/2, Y: b.Y + b.H/2} }

// Area is the box's width times its height.
func (b Box) Area() float64 { return b.W * b.H }

// Holds reports whether p lies in the box, its edges included.
func (b Box) Holds(p Point) bool {
	return b.X <= p.X && p.X <= b.X+b.W && b.Y <= p.Y && p.Y <= b.Y+b.H
}

// HoldsNear reports whether p lies within pad of the box, or in it.
func (b Box) HoldsNear(p Point, pad float64) bool {
	return b.X-pad <= p.X && p.X <= b.X+b.W+pad && b.Y-pad <= p.Y && p.Y <= b.Y+b.H+pad
}

// Meets reports whether two boxes overlap; boxes that only touch do not.
func (b Box) Meets(c Box) bool {
	return b.X < c.X+c.W && c.X < b.X+b.W && b.Y < c.Y+c.H && c.Y < b.Y+b.H
}

// Inside reports whether the box lies wholly in c.
func (b Box) Inside(c Box) bool {
	return c.X <= b.X && c.Y <= b.Y && b.X+b.W <= c.X+c.W && b.Y+b.H <= c.Y+c.H
}

// Grow returns the box with d more on every side.
func (b Box) Grow(d float64) Box {
	return Box{X: b.X - d, Y: b.Y - d, W: b.W + 2*d, H: b.H + 2*d}
}

// Union returns the box round all the boxes.
func Union(boxes []Box) Box {
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, b := range boxes {
		x0, y0, x1, y1 = math.Min(x0, b.X), math.Min(y0, b.Y), math.Max(x1, b.X+b.W), math.Max(y1, b.Y+b.H)
	}
	return Box{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}
