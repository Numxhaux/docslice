// Package work is the work folder: the names of the files a run keeps in it, and how each is read and written.
package work

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/marromugi/docslice/internal/pyjson"
)

// Folder is a work folder.
type Folder string

// Page returns the folder of a page's files.
func (f Folder) Page(number int) string {
	return filepath.Join(string(f), fmt.Sprintf("p%d", number))
}

// WriteJSON keeps a value as a JSON file.
func WriteJSON(path string, v any) error {
	return os.WriteFile(path, []byte(pyjson.Indent(v, 1)), 0o644)
}

// What can be said of the sheets a workbook does not show.
const (
	HiddenInclude = "include"
	HiddenSkip    = "skip"
)

// SayHidden keeps whether the sheets the workbook does not show are read.
func (f Folder) SayHidden(said string) error {
	if err := os.MkdirAll(string(f), 0o755); err != nil {
		return err
	}
	return WriteJSON(filepath.Join(string(f), "hidden.json"), pyjson.Object{{Key: "hidden", Value: said}})
}

// HiddenSaid returns whether the sheets the workbook does not show are read, as last said. They are read when nothing was said.
func (f Folder) HiddenSaid() (string, error) {
	data, err := os.ReadFile(filepath.Join(string(f), "hidden.json"))
	if errors.Is(err, os.ErrNotExist) {
		return HiddenInclude, nil
	}
	if err != nil {
		return "", err
	}
	var kept struct {
		Hidden *string `json:"hidden"`
	}
	if err := json.Unmarshal(data, &kept); err != nil || kept.Hidden == nil {
		return "", fmt.Errorf("%s does not say whether hidden sheets are read", filepath.Join(string(f), "hidden.json"))
	}
	return *kept.Hidden, nil
}
