// Command factsdump answers many look and find questions about a file in one run, as JSON, for checks/cli_same.py
// to hold against the first implementation's answers.
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/marromugi/docslice/internal/steps"
)

type question struct {
	Page int    `json:"page"`
	Kind string `json:"kind"` // "look" or "find"
	What string `json:"what"`
	Cols int    `json:"cols"`
}

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: factsdump FILE QUESTIONS.json")
		os.Exit(2)
	}
	data, err := os.ReadFile(os.Args[2])
	var questions []question
	if err == nil {
		err = json.Unmarshal(data, &questions)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	answers := []string{}
	for _, q := range questions {
		text, err := "", error(nil)
		if q.Kind == "find" {
			text, err = steps.Find(os.Args[1], q.Page, q.What, q.Cols)
		} else {
			text, err = steps.Look(os.Args[1], q.Page, q.What, q.Cols)
		}
		if err != nil {
			text = "error: " + err.Error()
		}
		answers = append(answers, text)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(answers); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
