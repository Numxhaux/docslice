package read_test

import (
	"archive/zip"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// zipDir packs the files under testdata/name into a file of the extension, and returns its path. A part named in
// replace holds the text given there instead; "" leaves the part out.
func zipDir(t *testing.T, name, ext string, replace ...map[string]string) string {
	t.Helper()
	root := filepath.Join("testdata", name)
	out := filepath.Join(t.TempDir(), name+ext)
	f, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		for _, r := range replace {
			if text, ok := r[filepath.ToSlash(rel)]; ok {
				if text == "" {
					return nil
				}
				data = []byte(text)
			}
		}
		part, err := w.Create(filepath.ToSlash(rel))
		if err != nil {
			return err
		}
		_, err = part.Write(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return out
}
