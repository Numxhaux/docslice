package doubt_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/marromugi/docslice/internal/doubt"
	"github.com/marromugi/docslice/internal/model"
)

func TestMissingSamplesFiveTextsOfThirtyCharacters(t *testing.T) {
	texts := []string{strings.Repeat("あ", 40), "b", "c", "d", "e", "f"}
	d := doubt.Missing(texts, make([]model.Box, len(texts)))
	if d.ID != "missing" || len(d.Boxes) != 6 {
		t.Fatalf("got %+v", d)
	}
	if d.More[0].Value != 6 || !reflect.DeepEqual(d.More[1].Value, []string{strings.Repeat("あ", 30), "b", "c", "d", "e"}) {
		t.Errorf("more = %v", d.More)
	}
}

func TestSettleTakesAcceptedDoubtsThenUsedFlowsByKey(t *testing.T) {
	answers, err := doubt.ParseAnswers([]byte(`{"kind-2": {"choice": "accept"}, "flow-1": {"choice": "accept"}}`))
	if err != nil {
		t.Fatal(err)
	}
	doubts := []doubt.Doubt{{ID: "kind-1"}, {ID: "kind-2"}, {ID: "flow-1"}}
	applied := map[string]bool{"flow-3-n4": true, "flow-1": true, "flow-2-t5": true, "loose": true}
	open, settled, isSettled := doubt.Settle(doubts, answers, applied)
	if len(open) != 1 || open[0].ID != "kind-1" {
		t.Errorf("open = %v", open)
	}
	if want := []string{"kind-2", "flow-1", "flow-2-t5", "flow-3-n4"}; !reflect.DeepEqual(settled, want) {
		t.Errorf("settled = %v, want %v", settled, want)
	}
	if len(isSettled) != 4 || isSettled["loose"] {
		t.Errorf("isSettled = %v", isSettled)
	}
}

func TestSettleLeavesGridDoubtsOpen(t *testing.T) {
	answers, err := doubt.ParseAnswers([]byte(`{"grid-1": {"choice": "accept"}, "kind-2": {"choice": "accept"}}`))
	if err != nil {
		t.Fatal(err)
	}
	open, settled, isSettled := doubt.Settle([]doubt.Doubt{{ID: "grid-1"}, {ID: "kind-2"}}, answers, nil)
	if len(open) != 1 || open[0].ID != "grid-1" {
		t.Errorf("open = %v, want grid-1", open)
	}
	if !reflect.DeepEqual(settled, []string{"kind-2"}) || isSettled["grid-1"] {
		t.Errorf("settled = %v, want only kind-2", settled)
	}
}
