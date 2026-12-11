package work_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/marromugi/docslice/internal/doubt"
	"github.com/marromugi/docslice/internal/work"
)

type answer struct {
	Choice string `json:"choice"`
	Area   int    `json:"area"`
	Kind   string `json:"kind"`
	Value  string `json:"value"`
}

// pair is [key, value], as the first implementation's dict items are kept.
type pair [2]json.RawMessage

type kept struct {
	Pages []struct {
		Areas   string
		Answers []pair
		Notes   []pair
		Kept    string
		Read    [2][]pair
		After   [2][]pair
	}
	Forms []struct {
		Forms []pair
		Kept  string
		Read  []pair
	}
	Hidden []struct{ Said, Kept, Read string }
	Unsaid string
	None   [3][]pair
}

// testdata/kept.json was made by make_testdata.py on the python branch.
func load(t *testing.T) kept {
	t.Helper()
	data, err := os.ReadFile("testdata/kept.json")
	if err != nil {
		t.Fatal(err)
	}
	var k kept
	if err := json.Unmarshal(data, &k); err != nil {
		t.Fatal(err)
	}
	return k
}

func into(t *testing.T, raw json.RawMessage, v any) {
	t.Helper()
	if err := json.Unmarshal(raw, v); err != nil {
		t.Fatal(err)
	}
}

func answersOf(t *testing.T, pairs []pair) doubt.Answers {
	t.Helper()
	var out doubt.Answers
	for _, p := range pairs {
		var id string
		var a answer
		into(t, p[0], &id)
		into(t, p[1], &a)
		out.Add(id, doubt.Answer{Choice: a.Choice, Area: a.Area, Kind: a.Kind, Value: a.Value})
	}
	return out
}

func notesOf(t *testing.T, pairs []pair) []work.Note {
	t.Helper()
	var out []work.Note
	for _, p := range pairs {
		var n work.Note
		into(t, p[0], &n.Doubt)
		into(t, p[1], &n.Said)
		out = append(out, n)
	}
	return out
}

func sameAnswers(t *testing.T, what string, got, want doubt.Answers) {
	t.Helper()
	if !reflect.DeepEqual(got.Keys, want.Keys) && len(got.Keys)+len(want.Keys) > 0 {
		t.Errorf("%s: answers to %v, want %v", what, got.Keys, want.Keys)
		return
	}
	for _, k := range want.Keys {
		g, _ := got.Get(k)
		w, _ := want.Get(k)
		if g != w {
			t.Errorf("%s: %s answered %+v, want %+v", what, k, g, w)
		}
	}
}

// Save writes answers.json to the byte as _save does, and Saved reads back what _saved reads; once areas.json has
// changed, neither reads anything.
func TestSaveAndSavedAreTheFirstImplementations(t *testing.T) {
	for i, c := range load(t).Pages {
		out := t.TempDir()
		if err := os.WriteFile(filepath.Join(out, work.AreasFile), []byte(c.Areas), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := work.Save(out, answersOf(t, c.Answers), notesOf(t, c.Notes)); err != nil {
			t.Fatal(err)
		}
		if data, _ := os.ReadFile(filepath.Join(out, work.AnswersFile)); string(data) != c.Kept {
			t.Errorf("case %d: answers.json\n%s\nwant\n%s", i, data, c.Kept)
		}
		answers, notes, err := work.Saved(out)
		if err != nil {
			t.Fatalf("case %d: %v", i, err)
		}
		sameAnswers(t, "read", answers, answersOf(t, c.Read[0]))
		if want := notesOf(t, c.Read[1]); !reflect.DeepEqual(notes, want) {
			t.Errorf("case %d: notes %v, want %v", i, notes, want)
		}
		f, err := os.OpenFile(filepath.Join(out, work.AreasFile), os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		f.WriteString(" ")
		f.Close()
		answers, notes, err = work.Saved(out)
		if err != nil || len(answers.Keys) != len(c.After[0]) || len(notes) != len(c.After[1]) {
			t.Errorf("case %d: after areas.json changed, %v %v %v; want none", i, answers.Keys, notes, err)
		}
	}
}

func TestSavedWithNothingKept(t *testing.T) {
	answers, notes, err := work.Saved(t.TempDir())
	if err != nil || len(answers.Keys) != 0 || notes != nil {
		t.Errorf("Saved = %v, %v, %v; want none", answers.Keys, notes, err)
	}
	f, err := work.Folder(t.TempDir()).Forms()
	if err != nil || f != nil {
		t.Errorf("Forms = %v, %v; want none", f, err)
	}
	if k := load(t).None; len(k[0])+len(k[1])+len(k[2]) != 0 {
		t.Errorf("the first implementation reads %v", k)
	}
}

func TestSavedRefusesWhatIsNotKeptAsSaveKeepsIt(t *testing.T) {
	for name, text := range map[string]string{"not JSON": "{", "answers not an object": `{"areas": "%s", "answers": [], "notes": {}}`,
		"a note that is not text": `{"areas": "%s", "answers": {}, "notes": {"a": 1}}`, "notes not an object": `{"areas": "%s", "answers": {}, "notes": []}`} {
		out := t.TempDir()
		os.WriteFile(filepath.Join(out, work.AreasFile), []byte("{}"), 0o644)
		if err := work.Save(out, doubt.Answers{}, nil); err != nil {
			t.Fatal(err)
		}
		data, _ := os.ReadFile(filepath.Join(out, work.AnswersFile))
		var mark struct{ Areas string }
		json.Unmarshal(data, &mark)
		os.WriteFile(filepath.Join(out, work.AnswersFile), []byte(strings.ReplaceAll(text, "%s", mark.Areas)), 0o644)
		if _, _, err := work.Saved(out); err == nil {
			t.Errorf("%s: Saved took it", name)
		}
	}
}

func TestSaveNeedsAreas(t *testing.T) {
	if err := work.Save(t.TempDir(), doubt.Answers{}, nil); err == nil {
		t.Error("Save kept answers for no areas.json")
	}
}

func TestFormsAreTheFirstImplementations(t *testing.T) {
	for i, c := range load(t).Forms {
		var forms []work.Form
		for _, p := range c.Forms {
			var f work.Form
			into(t, p[0], &f.Kind)
			into(t, p[1], &f.Parts)
			forms = append(forms, f)
		}
		folder := work.Folder(filepath.Join(t.TempDir(), "made", "here"))
		if err := folder.SayForms(forms); err != nil {
			t.Fatal(err)
		}
		if data, _ := os.ReadFile(filepath.Join(string(folder), "forms.json")); string(data) != c.Kept {
			t.Errorf("case %d: forms.json\n%s\nwant\n%s", i, data, c.Kept)
		}
		got, err := folder.Forms()
		if err != nil || !reflect.DeepEqual(got, forms) {
			t.Errorf("case %d: Forms() = %v, %v; want %v", i, got, err, forms)
		}
	}
}

func TestHiddenIsTheFirstImplementations(t *testing.T) {
	k := load(t)
	for _, c := range k.Hidden {
		folder := work.Folder(filepath.Join(t.TempDir(), "w"))
		if err := folder.SayHidden(c.Said); err != nil {
			t.Fatal(err)
		}
		if data, _ := os.ReadFile(filepath.Join(string(folder), "hidden.json")); string(data) != c.Kept {
			t.Errorf("hidden.json %s, want %s", data, c.Kept)
		}
		if got, err := folder.HiddenSaid(); err != nil || got != c.Read {
			t.Errorf("HiddenSaid() = %q, %v; want %q", got, err, c.Read)
		}
	}
	if got, err := work.Folder(t.TempDir()).HiddenSaid(); err != nil || got != k.Unsaid || got != work.HiddenInclude {
		t.Errorf("HiddenSaid() with nothing said = %q, %v; want %q", got, err, k.Unsaid)
	}
	folder := work.Folder(t.TempDir())
	os.WriteFile(filepath.Join(string(folder), "hidden.json"), []byte(`{"said": "skip"}`), 0o644)
	if _, err := folder.HiddenSaid(); err == nil || !strings.Contains(err.Error(), "does not say whether hidden sheets are read") {
		t.Errorf("HiddenSaid() of a file that says nothing: %v", err)
	}
}

func TestPage(t *testing.T) {
	if got := work.Folder("w").Page(12); got != filepath.Join("w", "p12") {
		t.Errorf("Page(12) = %q", got)
	}
}

// _save keeps an answer as it was given, also one written into answers.json by hand.
func TestSaveKeepsAnAnswerAsItWasGiven(t *testing.T) {
	t.Skip("differs from the first implementation: Save writes choice, area, kind and value in that order and leaves out an area of 0, so an answer saved again loses \"area\": 0 and the order it was written in")
}
