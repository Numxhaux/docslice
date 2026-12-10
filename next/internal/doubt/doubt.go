// Package doubt is what does not fit between a page's areas and its materials, and what was answered to it.
package doubt

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/marromugi/docslice/internal/flow"
	"github.com/marromugi/docslice/internal/kinds"
	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/pyjson"
)

// Doubt is one countable mismatch between the areas and the materials.
type Doubt struct {
	ID     string
	What   string
	Areas  []int
	Boxes  []model.Box    // where it is, to mark on the page's picture
	More   pyjson.Object  // what its kind adds for the reader: counts, samples
	Within int            // of a question of a flow: the flow's area
	Ask    *flow.Question // of a question of a flow
}

// Kind returns the kind of the doubt: what its id begins with.
func (d Doubt) Kind() string {
	kind, _, _ := strings.Cut(d.ID, "-")
	return kind
}

func (d Doubt) Choices() []string {
	c, _ := kinds.Choices(d.Kind())
	return c
}

// Answer is what was answered to a doubt.
type Answer struct {
	Choice string
	Area   int // 0 when none is said
	Kind   string
	Value  string
}

// Answers are the answers given to a page's doubts, in the order they were given.
type Answers struct {
	Keys []string
	by   map[string]Answer
}

func (a Answers) Get(id string) (Answer, bool) {
	v, ok := a.by[id]
	return v, ok
}

func (a Answers) Accepted(id string) bool { return a.by[id].Choice == kinds.Accept }

// Add puts an answer after the ones given; an answer to the same doubt takes the earlier one's place.
func (a *Answers) Add(id string, v Answer) {
	if a.by == nil {
		a.by = map[string]Answer{}
	}
	if _, ok := a.by[id]; !ok {
		a.Keys = append(a.Keys, id)
	}
	a.by[id] = v
}

// Remove takes back the answer given to a doubt.
func (a *Answers) Remove(id string) {
	if _, ok := a.by[id]; !ok {
		return
	}
	delete(a.by, id)
	for i, k := range a.Keys {
		if k == id {
			a.Keys = append(a.Keys[:i:i], a.Keys[i+1:]...)
			break
		}
	}
}

// ParseAnswers reads {"doubt id": {"choice": ..., "area": N, "kind": ..., "value": ...}, ...}, keeping the order.
func ParseAnswers(data []byte) (Answers, error) {
	var out Answers
	dec := json.NewDecoder(bytes.NewReader(data))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return out, fmt.Errorf("answers are not an object")
	}
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return out, err
		}
		var said map[string]any
		if err := dec.Decode(&said); err != nil {
			return out, fmt.Errorf("the answer to %v is not an object", t)
		}
		v := Answer{}
		v.Choice, _ = said["choice"].(string)
		v.Kind, _ = said["kind"].(string)
		v.Value, _ = said["value"].(string)
		if n, ok := said["area"].(float64); ok && n == float64(int(n)) {
			v.Area = int(n)
		}
		out.Add(t.(string), v)
	}
	return out, nil
}
