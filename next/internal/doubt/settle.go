package doubt

import (
	"sort"
	"strings"

	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/pyjson"
	"github.com/marromugi/docslice/internal/pytext"
)

// Missing is the doubt for texts that should be in the written page and are not, each at the box it comes from.
func Missing(texts []string, boxes []model.Box) Doubt {
	sample := []string{}
	for _, t := range texts[:min(5, len(texts))] {
		sample = append(sample, pytext.First(t, 30))
	}
	return Doubt{ID: "missing", What: "書いたはずの文字が、文書に見つからない", Boxes: boxes,
		More: pyjson.Object{{Key: "count", Value: len(texts)}, {Key: "sample", Value: sample}}}
}

// Settle sets apart the doubts an answer accepted, then the flows whose answers were used, by key. It returns the
// doubts still open and the ids settled, in that order, and the same ids as a set.
func Settle(doubts []Doubt, answers Answers, applied map[string]bool) (open []Doubt, settled []string, isSettled map[string]bool) {
	isSettled = map[string]bool{}
	for _, d := range doubts {
		// A malformed grid area must be rewritten; it has no accept choice.
		if d.Kind() != "grid" && answers.Accepted(d.ID) {
			settled, isSettled[d.ID] = append(settled, d.ID), true
		} else {
			open = append(open, d)
		}
	}
	var flows []string
	for k := range applied {
		if strings.HasPrefix(k, "flow-") && !isSettled[k] {
			flows = append(flows, k)
		}
	}
	sort.Strings(flows)
	for _, k := range flows {
		settled, isSettled[k] = append(settled, k), true
	}
	return open, settled, isSettled
}
