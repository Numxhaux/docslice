package steps

import (
	"os"
	"path/filepath"

	"github.com/marromugi/docslice/internal/pytext"
)

// RulesFile holds the user's standing rules, in the folder the command runs in or the nearest one above it.
const RulesFile = "DOCSLICE.md"

// Rules returns the path and the text of the nearest rules file at or above start; "" and "" when there is none or
// it says nothing.
func Rules(start string) (path, text string, err error) {
	folder, err := filepath.Abs(start)
	if err != nil {
		return "", "", err
	}
	for {
		path := filepath.Join(folder, RulesFile)
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			data, err := os.ReadFile(path)
			if err != nil {
				return "", "", err
			}
			if text := pytext.Strip(string(data)); text != "" {
				return path, text, nil
			}
			return "", "", nil
		}
		above := filepath.Dir(folder)
		if above == folder {
			return "", "", nil
		}
		folder = above
	}
}
