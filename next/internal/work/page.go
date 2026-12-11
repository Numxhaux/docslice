package work

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/marromugi/docslice/internal/doubt"
	"github.com/marromugi/docslice/internal/pyjson"
)

// The files of a page's folder.
const (
	AreasFile    = "areas.json"   // the areas an agent named
	AnswersFile  = "answers.json" // the answers and notes given to the page's doubts
	ReportFile   = "doubts.json"  // what the build made of the page
	PageFile     = "page.md"
	AreasPicture = "areas.png"
)

// Note is what a person wrote freely beside a doubt.
type Note struct{ Doubt, Said string }

// areasMark tells one areas.json from another: answers hold only for the areas they were given to.
func areasMark(out string) (string, error) {
	data, err := os.ReadFile(filepath.Join(out, AreasFile))
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

// members reads a JSON object's members in the order they are written.
func members(data []byte) ([]string, []json.RawMessage, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil, nil, errors.New("not an object")
	}
	var keys []string
	var values []json.RawMessage
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return nil, nil, err
		}
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return nil, nil, err
		}
		keys, values = append(keys, t.(string)), append(values, v)
	}
	return keys, values, nil
}

// Saved returns the answers and notes given to a page's doubts. Those given to another areas.json are gone.
func Saved(out string) (doubt.Answers, []Note, error) {
	data, err := os.ReadFile(filepath.Join(out, AnswersFile))
	if errors.Is(err, os.ErrNotExist) {
		return doubt.Answers{}, nil, nil
	}
	if err != nil {
		return doubt.Answers{}, nil, err
	}
	var kept struct {
		Areas   string          `json:"areas"`
		Answers json.RawMessage `json:"answers"`
		Notes   json.RawMessage `json:"notes"`
	}
	if err := json.Unmarshal(data, &kept); err != nil {
		return doubt.Answers{}, nil, err
	}
	mark, err := areasMark(out)
	if err != nil || kept.Areas != mark {
		return doubt.Answers{}, nil, err
	}
	answers, err := doubt.ParseAnswers(kept.Answers)
	if err != nil {
		return doubt.Answers{}, nil, err
	}
	var notes []Note
	if len(kept.Notes) > 0 {
		keys, values, err := members(kept.Notes)
		if err != nil {
			return doubt.Answers{}, nil, err
		}
		for i, k := range keys {
			var said string
			if err := json.Unmarshal(values[i], &said); err != nil {
				return doubt.Answers{}, nil, err
			}
			notes = append(notes, Note{k, said})
		}
	}
	return answers, notes, nil
}

// Save keeps the answers and notes given to a page's doubts, for the areas.json the page has now.
func Save(out string, answers doubt.Answers, notes []Note) error {
	mark, err := areasMark(out)
	if err != nil {
		return err
	}
	as, ns := pyjson.Object{}, pyjson.Object{}
	for _, k := range answers.Keys {
		v, _ := answers.Get(k)
		one := pyjson.Object{{Key: "choice", Value: v.Choice}}
		if v.Area != 0 {
			one = append(one, pyjson.Member{Key: "area", Value: v.Area})
		}
		if v.Kind != "" {
			one = append(one, pyjson.Member{Key: "kind", Value: v.Kind})
		}
		if v.Value != "" {
			one = append(one, pyjson.Member{Key: "value", Value: v.Value})
		}
		as = append(as, pyjson.Member{Key: k, Value: one})
	}
	for _, n := range notes {
		ns = append(ns, pyjson.Member{Key: n.Doubt, Value: n.Said})
	}
	return WriteJSON(filepath.Join(out, AnswersFile), pyjson.Object{{Key: "areas", Value: mark}, {Key: "answers", Value: as}, {Key: "notes", Value: ns}})
}

// Form is what the areas of a kind are written as.
type Form struct {
	Kind  string
	Parts []string
}

// Forms returns what the areas of each kind are written as, as build last said, in the order it was said.
func (f Folder) Forms() ([]Form, error) {
	data, err := os.ReadFile(filepath.Join(string(f), "forms.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	keys, values, err := members(data)
	if err != nil {
		return nil, err
	}
	var out []Form
	for i, k := range keys {
		var parts []string
		if err := json.Unmarshal(values[i], &parts); err != nil {
			return nil, err
		}
		out = append(out, Form{k, parts})
	}
	return out, nil
}

// SayForms keeps what the areas of each kind are written as.
func (f Folder) SayForms(forms []Form) error {
	if err := os.MkdirAll(string(f), 0o755); err != nil {
		return err
	}
	kept := pyjson.Object{}
	for _, form := range forms {
		kept = append(kept, pyjson.Member{Key: form.Kind, Value: form.Parts})
	}
	return WriteJSON(filepath.Join(string(f), "forms.json"), kept)
}
