package place

import (
	"fmt"
	"strings"

	"github.com/marromugi/docslice/internal/doubt"
	"github.com/marromugi/docslice/internal/flow"
	"github.com/marromugi/docslice/internal/kinds"
	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/pyjson"
)

// ReadFlow reads the flow of area n inside a box, with the answers given to it. It returns the flow (nil when no
// line there is tied to a shape), its doubts, the keys of the answers used, and why each answer that could not be
// read was refused.
func ReadFlow(page *model.Page, n int, box model.Box, form string, answers doubt.Answers, others, hidden map[string]bool) (*flow.Flow, []doubt.Doubt, []string, map[string]string) {
	whole := fmt.Sprintf("flow-%d", n)
	mine := whole + "-"
	given := map[string]string{}
	for _, key := range answers.Keys {
		if v, _ := answers.Get(key); strings.HasPrefix(key, mine) {
			switch {
			case v.Choice == kinds.Accept:
				given[key[len(mine):]] = flow.Accept
			case v.Choice == kinds.Set && v.Value != "":
				given[key[len(mine):]] = v.Value
			}
		}
	}
	said, _ := answers.Get(whole) // accept: what is left over stays as it is; all: every question of the flow too
	settled := said.Choice == kinds.Accept || said.Choice == kinds.All_
	var used []string
	if settled {
		used = append(used, whole)
	}
	if said.Choice == kinds.All_ {
		given[flow.Every] = flow.Accept
	}
	f := flow.Build(page, box, form, given, others, hidden)
	if f == nil {
		return nil, nil, used, nil
	}
	var doubts []doubt.Doubt
	for i := range f.Asks {
		q := &f.Asks[i]
		doubts = append(doubts, doubt.Doubt{ID: mine + q.Key, What: q.Question, Boxes: []model.Box{q.Box}, Within: n, Ask: q})
	}
	if f.OtherUnsettled > 0 && !settled {
		doubts = append(doubts, doubt.Doubt{ID: whole, What: "橙の枠の所は、フロー図のどこにつながるか決めきれませんでした。どうしますか", Areas: []int{n}, Boxes: f.OtherBoxes,
			More: pyjson.Object{{Key: "count", Value: f.OtherUnsettled}}})
	}
	for _, k := range f.Applied {
		used = append(used, mine+k)
	}
	refused := map[string]string{}
	for k, why := range f.Refused {
		refused[mine+k] = why
	}
	return f, doubts, used, refused
}

// readFlow reads the flow of an area of the placement.
func (p *placing) readFlow(a *Area, answers doubt.Answers) (asked []doubt.Doubt, used []string, refused map[string]string) {
	others, hidden := map[string]bool{}, map[string]bool{}
	for id, n := range p.home {
		if n != a.N {
			others[id] = true
		}
	}
	for _, s := range a.Members {
		box := s.Box
		if s.Turned != nil {
			box = *s.Turned
		}
		for _, unit := range a.Blanked {
			for _, b := range unit {
				if b == box.Grow(blankPad) {
					hidden[s.ID] = true
				}
			}
		}
	}
	a.Flow, asked, used, refused = ReadFlow(p.page, a.N, model.Union([]model.Box{a.Hint, *a.Box}), a.Form, answers, others, hidden)
	return asked, used, refused
}
