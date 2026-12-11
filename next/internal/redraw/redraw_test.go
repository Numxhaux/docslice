package redraw_test

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/redraw"
)

// Each structure is drawn to the byte as the first implementation's redraw.svg draws it. testdata/svg.json was made by make_testdata.py
// on the python branch.
func TestSVGIsTheFirstImplementations(t *testing.T) {
	data, err := os.ReadFile("testdata/svg.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Structure json.RawMessage
		Box       [4]float64
		Title     string
		Images    map[string]string
		SVG       string
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for i, c := range cases {
		s, err := redraw.Read(c.Structure)
		if err != nil {
			t.Fatalf("case %d: %v", i, err)
		}
		images := map[string][]byte{}
		for name, b64 := range c.Images {
			if images[name], err = base64.StdEncoding.DecodeString(b64); err != nil {
				t.Fatal(err)
			}
		}
		got := redraw.SVG(s, model.Box{X: c.Box[0], Y: c.Box[1], W: c.Box[2], H: c.Box[3]}, c.Title, images)
		if got != c.SVG {
			g, w := strings.Split(got, "\n"), strings.Split(c.SVG, "\n")
			for k := 0; k < len(g) && k < len(w); k++ {
				if g[k] != w[k] {
					t.Errorf("case %d line %d:\n  %s\nwant\n  %s\nstructure %s", i, k+1, g[k], w[k], c.Structure)
					break
				}
			}
			if len(g) != len(w) {
				t.Errorf("case %d: %d lines, want %d", i, len(g), len(w))
			}
		}
	}
}

func TestReadRefusesWhatIsNotAStructure(t *testing.T) {
	for _, text := range []string{"", "[]", `{"nodes": 3}`} {
		if _, err := redraw.Read([]byte(text)); err == nil {
			t.Errorf("Read(%q) took it", text)
		}
	}
}
