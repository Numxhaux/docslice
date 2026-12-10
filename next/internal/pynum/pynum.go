// Package pynum writes and adds numbers as Python does, where what is written must be the first implementation's to the last digit.
package pynum

import (
	"math"
	"strconv"
	"strings"
)

// Repr writes a number as Python's repr: the shortest digits that read back the same, ".0" after a whole number,
// and an exponent below 1e-4 and from 1e16.
func Repr(f float64) string {
	switch {
	case math.IsNaN(f):
		return "nan"
	case math.IsInf(f, 1):
		return "inf"
	case math.IsInf(f, -1):
		return "-inf"
	}
	e := strconv.FormatFloat(f, 'e', -1, 64)
	exp, _ := strconv.Atoi(e[strings.IndexByte(e, 'e')+1:])
	if exp < -4 || exp >= 16 {
		return e
	}
	s := strconv.FormatFloat(f, 'f', -1, 64)
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	return s
}

// Sum adds numbers as Python's sum does: in order, keeping what each addition after the first rounds away, and
// adding that at the end.
func Sum(items []float64) float64 {
	if len(items) == 0 {
		return 0
	}
	total, lost := 0+items[0], 0.0
	for _, x := range items[1:] {
		t := total + x
		if math.Abs(total) >= math.Abs(x) {
			lost += (total - t) + x
		} else {
			lost += (x - t) + total
		}
		total = t
	}
	if lost != 0 && !math.IsInf(lost, 0) && !math.IsNaN(lost) {
		return total + lost
	}
	return total
}

// Fixed writes a number with a set count of digits after the point.
func Fixed(f float64, digits int) string {
	return strconv.FormatFloat(f, 'f', digits, 64)
}

// FloorDiv divides as Python's // does on floats: the whole number at or below the exact quotient.
func FloorDiv(a, b float64) float64 {
	mod := math.Mod(a, b)
	div := (a - mod) / b
	if mod != 0 && (b < 0) != (mod < 0) {
		div--
	}
	if div == 0 {
		return math.Copysign(0, a/b)
	}
	floor := math.Floor(div)
	if div-floor > 0.5 {
		floor++
	}
	return floor
}

// CeilDiv is -(-a // b): the whole number at or above the exact quotient.
func CeilDiv(a, b float64) int {
	return int(-FloorDiv(-a, b))
}

// Round rounds to a count of digits after the point, as Python's round does.
func Round(f float64, digits int) float64 {
	r, _ := strconv.ParseFloat(strconv.FormatFloat(f, 'f', digits, 64), 64)
	return r
}
