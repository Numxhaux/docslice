package steps

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/marromugi/docslice/internal/pyjson"
	"github.com/marromugi/docslice/internal/work"
)

// A sheet is built, then answered step by step, as the first implementation builds and answers it: an answer that
// does not fit is refused and not kept, one that is not taken is refused, answering again takes the earlier answer
// back, and what is written freely is a note that is settled with the doubt. This draws the sheet.
func TestAnswersOnADrawnPageAreTheFirstImplementations(t *testing.T) {
	if testing.Short() {
		t.Skip("draws a sheet")
	}
	file := testFile(t, "book.xlsx")
	needDrawer(t, file)
	var c struct {
		Areas string
		Steps []struct {
			Step, Doubt, Said string
			Boxes             json.RawMessage
			Printed           string
			Refused           *string
			Written           map[string]string
		}
	}
	load(t, "drawn.json", &c)
	t.Setenv("DOCSLICE_CACHE", t.TempDir())
	dir := lay(t, map[string]string{"p1/areas.json": c.Areas}, nil)
	folder := work.Folder(dir)
	for _, s := range c.Steps {
		what := strings.TrimSpace(s.Step + " " + s.Doubt + " " + string(s.Boxes) + " " + s.Said)
		var said string
		var err error
		switch s.Step {
		case "build":
			err = Build(BuildAsk{File: file, Work: folder, Pages: "1"}, func(Chosen) {}, func(p BuiltPage) {
				said = fmt.Sprintf("p%d areas %d doubts %s\n", p.Number, p.Report.Areas, strings.Join(p.Report.DoubtIDs(), " "))
			})
		case "answer":
			var got *Answered
			if got, err = Answer(AnswerAsk{File: file, Work: folder, Page: 1, Doubt: s.Doubt, Choice: s.Said}); err == nil {
				said = fmt.Sprintf("p%d doubts %s | settled %s\n", got.Page, orZero(got.Doubts), orZero(got.Settled))
			}
		case "boxes":
			drawn, perr := pyjson.Parse(s.Boxes)
			if perr != nil {
				t.Fatal(perr)
			}
			_, err = keepBoxes(file, folder, "", 1, drawn.([]any), s.Said, s.Said != "")
		case "said":
			_, err = keepSaid(file, folder, "", 1, s.Doubt, s.Said)
		}
		switch {
		case s.Refused != nil && (err == nil || plain(err.Error(), dir) != *s.Refused):
			t.Errorf("%s: %v; want it refused: %s", what, err, *s.Refused)
		case s.Refused == nil && err != nil:
			t.Fatalf("%s: %v", what, err)
		case plain(said, dir) != s.Printed:
			t.Errorf("%s: said %q, want %q", what, said, s.Printed)
		}
		if s.Step == "boxes" {
			sameFiles(t, what, dir, s.Written, []string{"area_feedback.json"})
			continue
		}
		sameFiles(t, what, dir, s.Written, []string{"p1/doubts.json", "p1/page.md", "p1/answers.json"})
	}
}

func orZero(ids []string) string {
	if len(ids) == 0 {
		return "0"
	}
	return strings.Join(ids, " ")
}
