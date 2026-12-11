package steps

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/marromugi/docslice/internal/pyjson"
	"github.com/marromugi/docslice/internal/work"
)

// pieceTexts are the page.md of the book's three sheets: a title, a table, and lines with a picture.
var pieceTexts = map[string]string{
	"p1/page.md": "# 申請の手引き\n",
	"p2/page.md": "| a | b |\n|---|---|\n| 1 | 2 |\n",
	"p3/page.md": "\n手順は次の通り。  \n二行目\n\n![図](area_1.png)\n",
}

var oneLine = map[string]string{"p1/page.md": "## 概要  \n", "p2/page.md": "本文の一行\n", "p3/page.md": "![グラフ](chart.png)\n"}

func madeUpOutline(r *rand.Rand, ids []string) pyjson.Object {
	pick := func(list []string) string { return list[r.IntN(len(list))] }
	var entries []any
	for range r.IntN(10) {
		switch p := r.Float64(); {
		case p < 0.3:
			entries = append(entries, pyjson.Object{{Key: "heading", Value: pick([]string{"はじめに", " 前後 ", "Plan"})}, {Key: "level", Value: r.IntN(8)}})
		case p < 0.45:
			entries = append(entries, pyjson.Object{{Key: "block", Value: pick(ids)}, {Key: "as", Value: "heading"}, {Key: "level", Value: 1 + r.IntN(4)}})
		case p < 0.5:
			entries = append(entries, pyjson.Object{{Key: "block", Value: pick([]string{"p9-1", "p1-2"})}})
		default:
			entries = append(entries, pyjson.Object{{Key: "block", Value: pick(ids)}})
		}
	}
	var omit []any
	for range r.IntN(3) {
		omit = append(omit, pick(append([]string{"p7-1"}, ids...)))
	}
	return pyjson.Object{{Key: "outline", Value: entries}, {Key: "omit", Value: omit}}
}

var (
	pieceMark   = regexp.MustCompile(`^<!-- (p[0-9]+-[0-9a-z]+) -->$`)
	headingLine = regexp.MustCompile(`^(#+) `)
)

// The rules of arranging hold over outlines made up at random: every piece is placed once or omitted; one neither
// placed nor omitted is written at the end and named; no piece's text is changed, besides a piece of one line made a
// heading; with no problem said, a heading is at most one level deeper than the one before it.
func TestArrangeKeepsItsRules(t *testing.T) {
	needDrawer(t, testFile(t, "book.xlsx"))
	r := rand.New(rand.NewPCG(20261211, 1))
	ids := []string{"p1-1", "p2-1", "p3-1"}
	for k := range 150 {
		pieces := pieceTexts
		if k%2 == 1 {
			pieces = oneLine
		}
		said := madeUpOutline(r, ids)
		files := map[string]string{"outline.json": pyjson.Dump(said)}
		texts := map[string]string{}
		for path, text := range pieces {
			files[path] = text
			texts[strings.TrimSuffix(path, "/page.md")+"-1"] = strings.Trim(text, "\n")
		}
		dir := lay(t, files, nil)
		got, err := Arrange(testFile(t, "book.xlsx"), work.Folder(dir))
		if err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(dir, "arranged.md"))
		if err != nil {
			t.Fatal(err)
		}
		what := fmt.Sprintf("outline %s", pyjson.Dump(said))
		lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
		seen, placed, left, atEnd := map[string]int{}, []string{}, []string{}, false
		level, levels := 0, []int{}
		for i := 0; i < len(lines); i++ {
			ln := lines[i]
			if ln == "<!-- 並べ方に無かったもの -->" {
				atEnd = true
				continue
			}
			m := pieceMark.FindStringSubmatch(ln)
			if m == nil {
				if h := headingLine.FindStringSubmatch(ln); h != nil && !atEnd {
					levels = append(levels, len(h[1]))
				}
				continue
			}
			id := m[1]
			seen[id]++
			if atEnd {
				left = append(left, id)
			} else {
				placed = append(placed, id)
			}
			text := texts[id]
			n := strings.Count(text, "\n") + 1
			body := strings.Join(lines[i+1:min(len(lines), i+1+n)], "\n")
			if body != text {
				h := headingLine.FindStringSubmatch(lines[i+1])
				one := headingLine.ReplaceAllString(strings.TrimSpace(text), "")
				if h == nil || strings.Count(strings.TrimSpace(text), "\n") > 0 || strings.TrimPrefix(lines[i+1], h[0]) != one {
					t.Errorf("%s: %s is written as %q, not as its text %q", what, id, body, text)
				}
				levels = append(levels, len(h[1]))
				i++
				continue
			}
			if !atEnd && strings.HasPrefix(text, "# ") {
				levels = append(levels, -1) // a title placed as it is: the level is 1 after it
			}
			i += n
		}
		for id, n := range seen {
			if n > 1 {
				t.Errorf("%s: %s is written %d times", what, id, n)
			}
		}
		for _, id := range got.Omitted {
			if seen[id] > 0 {
				t.Errorf("%s: %s is omitted and written", what, id)
			}
		}
		for _, id := range ids {
			if seen[id] == 0 && !among(got.Omitted, id) {
				t.Errorf("%s: %s is neither written nor omitted", what, id)
			}
		}
		if strings.Join(left, " ") != strings.Join(got.NotInTheOutline, " ") || strings.Join(placed, " ") != strings.Join(placedIn(said, got), " ") {
			t.Errorf("%s: placed %v and left %v; the report says %d placed and %v left", what, placed, left, got.Placed, got.NotInTheOutline)
		}
		if got.Placed != len(placed) || got.Pieces != len(ids) {
			t.Errorf("%s: report %+v", what, got)
		}
		if len(got.PiecesChanged) > 0 {
			t.Errorf("%s: pieces changed %v", what, got.PiecesChanged)
		}
		if len(got.Problems) == 0 {
			for _, l := range levels {
				if l > level+1 {
					t.Errorf("%s: a heading of level %d follows level %d with no problem said", what, l, level)
				}
				if level = l; l < 0 {
					level = 1
				}
			}
		}
		level = 0
	}
}

// placedIn returns the pieces an outline places, in its order: each once, none omitted, none that is not there.
func placedIn(said pyjson.Object, got *Arranged) []string {
	var out []string
	for _, v := range said.List("outline") {
		e := v.(pyjson.Object)
		id, _ := e.Lookup("block").(string)
		if _, heading := e.Get("heading"); heading || !among([]string{"p1-1", "p2-1", "p3-1"}, id) || among(out, id) || among(got.Omitted, id) {
			continue
		}
		out = append(out, id)
	}
	return out
}

// An answer that does not fit its doubt is not kept: answers.json is as it was before.
func TestAnAnswerRefusedIsNotKept(t *testing.T) {
	needDrawer(t, testFile(t, "book.xlsx"))
	var cases []answerCase
	load(t, "answer.json", &cases)
	refusals := 0
	for _, c := range cases {
		dir := lay(t, c.Files, nil)
		_, err := Answer(AnswerAsk{File: testFile(t, c.File), Work: work.Folder(dir), Page: 1, Doubt: c.Doubt, Choice: c.Choice})
		if err == nil || strings.Contains(err.Error(), "areas.json: kind bogus") { // the answer was taken; building the page again stopped
			continue
		}
		refusals++
		data, _ := os.ReadFile(filepath.Join(dir, "p1", work.AnswersFile))
		if string(data) != c.Files["p1/answers.json"] {
			t.Errorf("%s %q refused (%v), and answers.json changed:\n%s", c.Doubt, c.Choice, err, data)
		}
	}
	if refusals < 10 {
		t.Errorf("only %d answers were refused", refusals)
	}
}

// Answering a doubt that was answered before takes that answer back first.
func TestAnsweringAgainTakesTheAnswerBack(t *testing.T) {
	needDrawer(t, testFile(t, "book.xlsx"))
	var cases []answerCase
	load(t, "answer.json", &cases)
	for _, c := range cases {
		if c.Doubt != "para-9" {
			continue
		}
		dir := lay(t, c.Files, nil)
		before, _, _ := work.Saved(filepath.Join(dir, "p1"))
		if _, had := before.Get("para-9"); !had {
			t.Fatal("para-9 was not answered before")
		}
		Answer(AnswerAsk{File: testFile(t, c.File), Work: work.Folder(dir), Page: 1, Doubt: c.Doubt, Choice: c.Choice})
		after, notes, err := work.Saved(filepath.Join(dir, "p1"))
		if _, has := after.Get("para-9"); has || err != nil || len(after.Keys) != len(before.Keys)-1 || len(notes) != 1 {
			t.Errorf("after answering para-9 again: %v %v %v", after.Keys, notes, err)
		}
		return
	}
	t.Fatal("no case answers para-9 again")
}

// What a person writes freely beside a doubt is kept as a note, not read as an answer, and the doubt stays open.
func TestWordsWrittenFreelyAreNotAnAnswer(t *testing.T) {
	needDrawer(t, testFile(t, "book.xlsx"))
	var cases []repliesCase
	load(t, "replies.json", &cases)
	c := cases[2]
	dir := lay(t, c.Files, nil)
	if _, err := TakeReplies(testFile(t, c.File), work.Folder(dir), "", c.Replies); err != nil {
		t.Fatal(err)
	}
	answers, notes, err := work.Saved(filepath.Join(dir, "p1"))
	if err != nil || len(answers.Keys) != 0 || len(notes) != 1 || notes[0] != (work.Note{Doubt: "loose-4", Said: "この文字は表の注記"}) {
		t.Errorf("kept %v and notes %v, %v", answers.Keys, notes, err)
	}
	data, _ := os.ReadFile(filepath.Join(dir, "doubts.json"))
	if !strings.Contains(string(data), `"id": "loose-4"`) {
		t.Errorf("loose-4 is no longer open:\n%s", data)
	}
}
