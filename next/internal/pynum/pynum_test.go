package pynum_test

import (
	"math"
	"math/big"
	"math/rand/v2"
	"strconv"
	"testing"

	"github.com/marromugi/docslice/internal/pynum"
)

// The expected strings are what Python 3.14 writes for the same numbers.

func TestRepr(t *testing.T) {
	for _, c := range []struct {
		in   float64
		want string
	}{
		{1, "1.0"},
		{0.1, "0.1"},
		{1e16, "1e+16"},
		{1e-5, "1e-05"},
		{1e15, "1000000000000000.0"},
		{9999999999999998, "9999999999999998.0"},
		{0.0001, "0.0001"},
		{math.Copysign(0, -1), "-0.0"},
		{2.5e-5, "2.5e-05"},
		{1.5e300, "1.5e+300"},
		{123.456, "123.456"},
		{5e-324, "5e-324"},
		{1.0 / 3, "0.3333333333333333"},
		{1e22, "1e+22"},
		{0.00012, "0.00012"},
		{math.NaN(), "nan"},
		{math.Inf(1), "inf"},
		{math.Inf(-1), "-inf"},
	} {
		if got := pynum.Repr(c.in); got != c.want {
			t.Errorf("Repr(%v) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestReprReadsBackTheSameNumber(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for i := 0; i < 100000; i++ {
		f := math.Float64frombits(r.Uint64())
		if math.IsNaN(f) {
			continue
		}
		s := pynum.Repr(f)
		back, err := strconv.ParseFloat(s, 64)
		if err != nil || math.Float64bits(back) != math.Float64bits(f) {
			t.Fatalf("Repr(%b) = %q reads back as %v (%v)", f, s, back, err)
		}
	}
}

func TestSum(t *testing.T) {
	tenths := make([]float64, 10)
	for i := range tenths {
		tenths[i] = 0.1
	}
	for _, c := range []struct {
		in   []float64
		want float64
	}{
		{nil, 0},
		{[]float64{2.5}, 2.5},
		{tenths, 1.0},
		{[]float64{1e100, 1.0, -1e100}, 1.0},
		{[]float64{0.1, 0.2, 0.3}, 0.6},
		{[]float64{1e16, 1.0, 1.0}, 1.0000000000000002e+16},
		{[]float64{math.Inf(1), 1}, math.Inf(1)},
	} {
		if got := pynum.Sum(c.in); got != c.want {
			t.Errorf("Sum(%v) = %v, want %v", c.in, got, c.want)
		}
	}
	if got := pynum.Sum([]float64{math.Inf(1), math.Inf(-1)}); !math.IsNaN(got) {
		t.Errorf("Sum(inf, -inf) = %v, want nan", got)
	}
}

// exactSum returns the true sum of the numbers, rounded once to a float64.
func exactSum(items []float64) float64 {
	total := new(big.Float).SetPrec(4096)
	for _, x := range items {
		total.Add(total, new(big.Float).SetFloat64(x))
	}
	f, _ := total.Float64()
	return f
}

func ulpsApart(a, b float64) uint64 {
	ia, ib := int64(math.Float64bits(a)), int64(math.Float64bits(b))
	if ia < 0 {
		ia = math.MinInt64 - ia
	}
	if ib < 0 {
		ib = math.MinInt64 - ib
	}
	if ia > ib {
		return uint64(ia - ib)
	}
	return uint64(ib - ia)
}

func TestSumIsWithinAnUlpOfTheTrueSumInAnyOrder(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	for i := 0; i < 20000; i++ {
		items := make([]float64, r.IntN(20))
		for k := range items {
			items[k] = math.Ldexp(r.Float64()+0.5, r.IntN(40)-20)
			if r.IntN(2) == 0 {
				items[k] = -items[k]
			}
		}
		want := exactSum(items)
		for range 3 {
			r.Shuffle(len(items), func(a, b int) { items[a], items[b] = items[b], items[a] })
			if got := pynum.Sum(items); ulpsApart(got, want) > 1 {
				t.Fatalf("Sum(%v) = %v, the true sum is %v", items, got, want)
			}
		}
	}
}

func TestFixed(t *testing.T) {
	for _, c := range []struct {
		in     float64
		digits int
		want   string
	}{
		{2.675, 2, "2.67"},
		{0.5, 0, "0"},
		{1.5, 0, "2"},
		{2.5, 0, "2"},
		{-0.04, 1, "-0.0"},
		{12, 1, "12.0"},
	} {
		if got := pynum.Fixed(c.in, c.digits); got != c.want {
			t.Errorf("Fixed(%v, %d) = %q, want %q", c.in, c.digits, got, c.want)
		}
	}
}
