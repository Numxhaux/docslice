package place

import (
	"github.com/marromugi/docslice/internal/doubt"
	"github.com/marromugi/docslice/internal/model"
)

// readFlow reads the flow of an area of the placement.
func (p *placing) readFlow(a *Area, answers doubt.Answers) []doubt.Doubt {
	others, hidden := map[string]bool{}, map[string]bool{}
	for id, n := range p.home {
		if n != a.N {
			others[id] = true
		}
	}
	for _, s := range a.Members {
		for _, unit := range a.Blanked {
			for _, b := range unit {
				if b == seen(s).Grow(blankPad) {
					hidden[s.ID] = true
				}
			}
		}
	}
	f, asked := doubt.ReadFlow(p.page, a.N, model.Union([]model.Box{a.Hint, *a.Box}), a.Form, answers, others, hidden, p.applied, p.refused)
	a.Flow = f
	return asked
}
