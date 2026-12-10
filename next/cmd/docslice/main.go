// Command docslice turns an office file into Markdown and structure data for an agent. It reads the arguments,
// has a step do the work, and prints what the step returns.
package main

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/marromugi/docslice/internal/draw"
	"github.com/marromugi/docslice/internal/steps"
	"github.com/marromugi/docslice/internal/work"
)

// command is a command's arguments: the names of the ones given by place, and the options it takes with a value.
type command struct {
	places  []string
	options []string
	run     func(a args) error
}

var commands = map[string]command{
	"pages": {[]string{"file"}, nil, pages},
	"grid":  {[]string{"file", "work"}, []string{"hidden", "pages", "cols"}, grid},
	"crop":  {[]string{"file", "work", "page", "what"}, []string{"cols"}, crop},
	"look":  {[]string{"file", "page", "what"}, []string{"cols"}, look},
	"find":  {[]string{"file", "page", "what"}, []string{"cols"}, look},
}

// args is what a command line said: the command, and each argument by its name.
type args struct {
	command string
	said    map[string]string
}

// usage is a command line that cannot be read.
type usage struct{ why string }

func (u usage) Error() string { return u.why }

func (a args) number(name string, def int) (int, error) {
	v, ok := a.said[name]
	if !ok {
		return def, nil
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil {
		return 0, usage{fmt.Sprintf("argument %s: invalid int value: '%s'", name, v)}
	}
	return n, nil
}

func parse(argv []string) (args, error) {
	a := args{said: map[string]string{}}
	var cmd command
	places := 0
	option := func(name string, allowed []string) bool {
		for _, o := range allowed {
			if o == name {
				return true
			}
		}
		return false
	}
	for i := 0; i < len(argv); i++ {
		arg := argv[i]
		if strings.HasPrefix(arg, "--") && len(arg) > 2 {
			name, value, given := strings.Cut(arg[2:], "=")
			if !(name == "draw" && a.command == "") && !option(name, cmd.options) {
				return a, usage{"unrecognized arguments: " + arg}
			}
			if !given {
				if i++; i >= len(argv) {
					return a, usage{"argument --" + name + ": expected one argument"}
				}
				value = argv[i]
			}
			a.said[name] = value
			continue
		}
		if a.command == "" {
			var ok bool
			if cmd, ok = commands[arg]; !ok {
				return a, usage{"argument command: invalid choice: '" + arg + "'"}
			}
			a.command = arg
			continue
		}
		if places >= len(cmd.places) {
			return a, usage{"unrecognized arguments: " + arg}
		}
		a.said[cmd.places[places]] = arg
		places++
	}
	if a.command == "" {
		return a, usage{"the following arguments are required: command"}
	}
	if places < len(cmd.places) {
		return a, usage{"the following arguments are required: " + strings.Join(cmd.places[places:], ", ")}
	}
	if d, ok := a.said["draw"]; ok && !option(d, draw.Names) {
		return a, usage{"argument --draw: invalid choice: '" + d + "'"}
	}
	if h, ok := a.said["hidden"]; ok && h != work.HiddenInclude && h != work.HiddenSkip {
		return a, usage{"argument --hidden: invalid choice: '" + h + "'"}
	}
	return a, nil
}

func pages(a args) error {
	count, hidden, err := steps.Pages(a.said["file"])
	if err != nil {
		return err
	}
	fmt.Println(count)
	for _, h := range hidden {
		fmt.Printf("hidden p%d %s\n", h.Number, h.Name)
	}
	return nil
}

func grid(a args) error {
	cols, err := a.number("cols", 12)
	if err != nil {
		return err
	}
	ask := steps.GridAsk{File: a.said["file"], Work: work.Folder(a.said["work"]), Pages: a.said["pages"], Cols: cols, Hidden: a.said["hidden"], Draw: a.said["draw"]}
	return steps.Grid(ask, func(c steps.Chosen) {
		if len(c.LeftOut) > 0 {
			names := make([]string, len(c.LeftOut))
			for i, n := range c.LeftOut {
				names[i] = "p" + strconv.Itoa(n)
			}
			fmt.Println("hidden sheets left out:", strings.Join(names, " "))
		}
	}, func(p steps.GridPage) {
		switch {
		case p.ChartOnly:
			fmt.Printf("p%d a chart and nothing else\n", p.Number)
		case p.Sheet:
			hidden := ""
			if p.Hidden {
				hidden = "(hidden)"
			}
			fmt.Printf("p%d %s | %s %s\n", p.Number, strings.Join(p.Files, " "), p.Name, hidden)
		default:
			fmt.Printf("p%d %s\n", p.Number, strings.Join(p.Files, " "))
		}
	})
}

func look(a args) error {
	cols, err := a.number("cols", 12)
	if err != nil {
		return err
	}
	page, err := a.number("page", 0)
	if err != nil {
		return err
	}
	text := ""
	if a.command == "find" {
		text, err = steps.Find(a.said["file"], page, a.said["what"], cols)
	} else {
		text, err = steps.Look(a.said["file"], page, a.said["what"], cols)
	}
	fmt.Print(text)
	return err
}

func crop(a args) error {
	cols, err := a.number("cols", 12)
	if err != nil {
		return err
	}
	page, err := a.number("page", 0)
	if err != nil {
		return err
	}
	path, err := steps.Crop(a.said["file"], work.Folder(a.said["work"]), page, a.said["what"], cols, a.said["draw"])
	if err != nil {
		return err
	}
	fmt.Println(path)
	return nil
}

func main() {
	a, err := parse(os.Args[1:])
	if err == nil {
		err = commands[a.command].run(a)
	}
	var u usage
	switch {
	case err == nil:
	case errors.As(err, &u):
		fmt.Fprintln(os.Stderr, "docslice: error:", u.why)
		os.Exit(2)
	default:
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
