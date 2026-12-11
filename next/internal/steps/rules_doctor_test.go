package steps

import (
	"os"
	"path/filepath"
	"testing"
)

func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o755); err != nil {
		t.Fatal(err)
	}
}

// The nearest DOCSLICE.md at or above the folder is the rules, stripped as str.strip strips; one that says nothing
// is no rules, also when one further up says something. A folder named DOCSLICE.md is passed over.
func TestRulesAreTheNearestFile(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, RulesFile), "　 上の決まり\n\n")
	writeFile(t, filepath.Join(root, "a", "b", RulesFile), " \n\t")
	writeFile(t, filepath.Join(root, "c", "d", "e", "keep"), "")
	if err := os.MkdirAll(filepath.Join(root, "c", "d", RulesFile), 0o755); err != nil {
		t.Fatal(err)
	}
	for start, want := range map[string][2]string{
		root:                                     {filepath.Join(root, RulesFile), "上の決まり"},
		filepath.Join(root, "a"):                 {filepath.Join(root, RulesFile), "上の決まり"},
		filepath.Join(root, "a", "b"):            {"", ""},
		filepath.Join(root, "c", "d", "e"):       {filepath.Join(root, RulesFile), "上の決まり"},
		filepath.Join(root, "a", "b", "missing"): {"", ""},
	} {
		path, text, err := Rules(start)
		if err != nil || path != want[0] || text != want[1] {
			t.Errorf("Rules(%s) = %q, %q, %v; want %q, %q", start, path, text, err, want[0], want[1])
		}
	}
	rel, err := filepath.Rel(mustGetwd(t), filepath.Join(root, "a"))
	if err != nil {
		t.Skip(err)
	}
	if path, _, err := Rules(rel); err != nil || path != filepath.Join(root, RulesFile) {
		t.Errorf("Rules of a relative folder = %q, %v", path, err)
	}
}

func mustGetwd(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return wd
}

// Doctor finds each program on PATH and the browser $DOCSLICE_BROWSER names, and says what can be drawn with them.
func TestDoctorSaysWhatCanBeDrawn(t *testing.T) {
	for _, c := range []struct {
		name                   string
		tools                  []string
		browser                string
		slides, sheets, office bool
	}{
		{"everything", []string{"soffice", "pdftoppm", "pdftotext", "pdfinfo"}, "/x/chromium", true, true, true},
		{"no office", []string{"pdftoppm", "pdftotext"}, "/x/chromium", false, true, false},
		{"no pdfinfo", []string{"soffice", "pdftoppm", "pdftotext"}, "/x/chromium", false, true, true},
		{"no pdftotext", []string{"soffice", "pdftoppm", "pdfinfo"}, "/x/chromium", false, false, true},
		{"nothing on PATH", nil, "/x/chromium", false, false, false},
	} {
		bin := t.TempDir()
		for _, tool := range c.tools {
			writeFile(t, filepath.Join(bin, tool), "#!/bin/sh\n")
		}
		t.Setenv("PATH", bin)
		t.Setenv("DOCSLICE_BROWSER", c.browser)
		h := Doctor()
		if h.Slides != c.slides || h.Sheets != c.sheets || h.Office != c.office {
			t.Errorf("%s: slides %v sheets %v office %v; want %v %v %v", c.name, h.Slides, h.Sheets, h.Office, c.slides, c.sheets, c.office)
		}
		found := map[string]string{}
		for _, p := range h.Programs {
			found[p.Name] = p.Found
		}
		for name, tool := range map[string]string{"soffice (LibreOffice)": "soffice", "pdftoppm (poppler)": "pdftoppm", "pdftotext (poppler)": "pdftotext", "pdfinfo (poppler)": "pdfinfo"} {
			want := ""
			for _, t := range c.tools {
				if t == tool {
					want = filepath.Join(bin, tool)
				}
			}
			if found[name] != want {
				t.Errorf("%s: %s found at %q, want %q", c.name, name, found[name], want)
			}
		}
		if found["a Chromium browser"] != c.browser {
			t.Errorf("%s: browser %q", c.name, found["a Chromium browser"])
		}
	}
}
