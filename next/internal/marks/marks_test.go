package marks_test

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"encoding/json"
	"io"
	"os"
	"testing"

	"github.com/marromugi/docslice/internal/canvas"
	"github.com/marromugi/docslice/internal/marks"
	"github.com/marromugi/docslice/internal/model"
)

type op struct {
	Op       string
	Box      [4]float64
	N        int
	Kind     string
	Doubtful bool
	Letter   string
	Start    [2]float64
	End      [2]float64
	Refer    bool
}

type kept struct {
	Colors map[string]string
	RGB    map[string][3]uint8
	Cases  []struct {
		W, H  int
		Scale float64
		Ops   []op
		Px    string
	}
}

// testdata/marks.json was made by make_testdata.py on the python branch.
func load(t *testing.T) kept {
	t.Helper()
	data, err := os.ReadFile("testdata/marks.json")
	if err != nil {
		t.Fatal(err)
	}
	var k kept
	if err := json.Unmarshal(data, &k); err != nil {
		t.Fatal(err)
	}
	return k
}

func pixels(t *testing.T, packed string) []byte {
	t.Helper()
	data, err := base64.StdEncoding.DecodeString(packed)
	if err != nil {
		t.Fatal(err)
	}
	r, err := zlib.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	px, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return px
}

func TestColorsAreTheFirstImplementations(t *testing.T) {
	k := load(t)
	if len(k.Colors) != len(marks.Colors) {
		t.Errorf("%d colors, want %d", len(marks.Colors), len(k.Colors))
	}
	for kind, want := range k.Colors {
		if marks.Colors[kind] != want {
			t.Errorf("Colors[%q] = %q, want %q", kind, marks.Colors[kind], want)
		}
	}
	for kind, want := range k.RGB {
		if got := marks.Color(kind); got != canvas.Color(want) {
			t.Errorf("Color(%q) = %v, want %v", kind, got, want)
		}
	}
}

// An area and a person's box are marked to the pixel as the first implementation marks them. An arrow's head is
// turned by cos and sin, whose last digits differ between Go and Python, so a picture with an arrow may differ in
// the few pixels at the edge of a head.
func TestMarksAreTheFirstImplementations(t *testing.T) {
	for i, c := range load(t).Cases {
		pw, ph := int(float64(c.W)*c.Scale), int(float64(c.H)*c.Scale)
		px := make([]byte, pw*ph*3)
		for k := range px {
			px[k] = 255
		}
		cv := &canvas.Canvas{W: pw, H: ph, Px: px, Scale: c.Scale}
		arrows := 0
		for _, o := range c.Ops {
			box := model.Box{X: o.Box[0], Y: o.Box[1], W: o.Box[2], H: o.Box[3]}
			switch o.Op {
			case "area":
				marks.Area(cv, box, o.N, o.Kind, o.Doubtful)
			case "person":
				marks.Person(cv, box, o.Letter, o.Kind)
			case "link":
				marks.Link(cv, model.Point{X: o.Start[0], Y: o.Start[1]}, model.Point{X: o.End[0], Y: o.End[1]}, o.Kind, o.Refer)
				arrows++
			}
		}
		want := pixels(t, c.Px)
		if len(want) != len(cv.Px) {
			t.Fatalf("case %d: %d bytes, want %d", i, len(cv.Px), len(want))
		}
		differ := 0
		for k := 0; k < len(want); k += 3 {
			if !bytes.Equal(want[k:k+3], cv.Px[k:k+3]) {
				differ++
			}
		}
		if allowed := 12 * arrows; differ > allowed {
			t.Errorf("case %d (%v): %d pixels differ, %d allowed", i, c.Ops, differ, allowed)
		}
	}
}
