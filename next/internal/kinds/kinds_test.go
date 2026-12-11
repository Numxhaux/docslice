package kinds_test

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/marromugi/docslice/internal/kinds"
)

// file is testdata/kinds.json, made by make_testdata.py on the python branch from the first implementation.
type file struct {
	Kinds   [][2]string         `json:"kinds"`
	Parts   []string            `json:"parts"`
	Choices map[string][]string `json:"choices"`
	Picture []string            `json:"picture"`
	Text    []string            `json:"text"`
	Said    [][2][]string       `json:"said"`
}

func TestKindsPartsAndChoicesAreTheFirstImplementations(t *testing.T) {
	data, err := os.ReadFile("testdata/kinds.json")
	if err != nil {
		t.Fatal(err)
	}
	var f file
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	var all [][2]string
	for _, k := range kinds.All {
		all = append(all, [2]string{k.Key, k.Name})
	}
	if !reflect.DeepEqual(all, f.Kinds) || !reflect.DeepEqual(kinds.Parts, f.Parts) {
		t.Errorf("kinds %v, parts %v", all, kinds.Parts)
	}
	for doubt, want := range f.Choices {
		got, ok := kinds.Choices(doubt)
		if !ok || len(got)+len(want) > 0 && !reflect.DeepEqual(got, want) {
			t.Errorf("Choices(%s) = %v, %v; want %v", doubt, got, ok, want)
		}
	}
	if _, ok := kinds.Choices("nothing"); ok {
		t.Error("a doubt of no kind has choices")
	}
	for _, k := range kinds.All {
		if kinds.IsPicture(k.Key) != contains(f.Picture, k.Key) || kinds.IsText(k.Key) != contains(f.Text, k.Key) {
			t.Errorf("%s: picture %v, text %v", k.Key, kinds.IsPicture(k.Key), kinds.IsText(k.Key))
		}
	}
	for _, s := range f.Said {
		if got := kinds.PartsSaid(s[0]); !reflect.DeepEqual(got, s[1]) {
			t.Errorf("PartsSaid(%q) = %q, want %q", s[0], got, s[1])
		}
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func TestFormIsTheFirstWordingOfAFlow(t *testing.T) {
	for _, c := range []struct {
		parts []string
		want  string
	}{{nil, ""}, {[]string{"picture", "words"}, ""}, {[]string{"redraw", "mermaid", "steps"}, "mermaid"}, {[]string{"steps"}, "steps"}} {
		if got := kinds.Form(c.parts); got != c.want {
			t.Errorf("Form(%v) = %q, want %q", c.parts, got, c.want)
		}
	}
}
