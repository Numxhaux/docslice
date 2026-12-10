// Package steps is what each command does. A step returns what it made and what it found; it prints nothing.
package steps

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/marromugi/docslice/internal/read"
	"github.com/marromugi/docslice/internal/work"
)

// Refusal is a request that cannot be done as asked, in words for the person who asked.
type Refusal struct{ Why string }

func (r Refusal) Error() string { return r.Why }

func refuse(format string, args ...any) error { return Refusal{fmt.Sprintf(format, args...)} }

// HiddenSheet is a sheet the workbook does not show.
type HiddenSheet struct {
	Number int
	Name   string
}

// Pages returns how many pages a file has, and its hidden sheets.
func Pages(file string) (count int, hidden []HiddenSheet, err error) {
	r, err := read.Open(file)
	if err != nil {
		return 0, nil, err
	}
	defer r.Close()
	if count, err = r.Count(); err != nil {
		return 0, nil, err
	}
	numbers, err := r.Hidden()
	if err != nil || len(numbers) == 0 {
		return count, nil, err
	}
	titles, err := r.Titles()
	if err != nil {
		return 0, nil, err
	}
	for _, n := range numbers {
		hidden = append(hidden, HiddenSheet{n, strings.TrimSuffix(titles[n-1], "（非表示）")})
	}
	return count, hidden, nil
}

// leftOut returns the numbers of the hidden sheets that are not read.
func leftOut(r read.Reader, folder work.Folder) ([]int, error) {
	said, err := folder.HiddenSaid()
	if err != nil || said != work.HiddenSkip {
		return nil, err
	}
	return r.Hidden()
}

var pageRange = regexp.MustCompile(`^([0-9]+)(?:-([0-9]+))?$`)

// Chosen is the pages a command works on, and the hidden sheets it leaves out.
type Chosen struct {
	Pages   []int
	LeftOut []int
}

// choose returns the pages asked for ("3,5-8"; "" for all), without the hidden sheets that are not read. A sheet
// keeps its number whether or not the ones before it are read.
func choose(r read.Reader, folder work.Folder, asked string) (Chosen, error) {
	total, err := r.Count()
	if err != nil {
		return Chosen{}, err
	}
	out, err := leftOut(r, folder)
	if err != nil {
		return Chosen{}, err
	}
	skip := map[int]bool{}
	for _, n := range out {
		skip[n] = true
	}
	var named []int
	if asked == "" {
		for n := 1; n <= total; n++ {
			named = append(named, n)
		}
	}
	for _, part := range strings.Split(asked, ",") {
		if asked == "" {
			break
		}
		m := pageRange.FindStringSubmatch(strings.TrimSpace(part))
		if m == nil {
			return Chosen{}, refuse("--pages: %s is not a number or a range", pyQuote(part))
		}
		first, err1 := strconv.Atoi(m[1])
		last, err2 := first, error(nil)
		if m[2] != "" {
			last, err2 = strconv.Atoi(m[2])
		}
		if err1 != nil || err2 != nil {
			return Chosen{}, refuse("--pages: %s is not a number or a range", pyQuote(part))
		}
		for n := first; n <= last; n++ {
			named = append(named, n)
		}
	}
	for _, n := range named {
		if n < 1 || n > total {
			return Chosen{}, refuse("--pages: no page %d; the file has %d", n, total)
		}
	}
	chosen := Chosen{LeftOut: out}
	for _, n := range named {
		if !skip[n] {
			chosen.Pages = append(chosen.Pages, n)
		}
	}
	return chosen, nil
}

// pyQuote writes text in quotes as the first implementation's messages do.
func pyQuote(s string) string {
	if strings.Contains(s, "'") && !strings.Contains(s, `"`) {
		return `"` + s + `"`
	}
	return "'" + strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), "'", `\'`) + "'"
}
