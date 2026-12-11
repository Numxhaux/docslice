// Package pyjson writes JSON as Python's json.dump(ensure_ascii=False) does, so the files kept in a work folder
// are the first implementation's to the byte.
package pyjson

import (
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"

	"github.com/marromugi/docslice/internal/pynum"
)

// Member is one key of an object and its value.
type Member struct {
	Key   string
	Value any
}

// Object is a JSON object whose keys are written in the order given.
type Object []Member

// Dump writes a value on one line.
func Dump(v any) string {
	var b strings.Builder
	write(&b, v, -1, 0)
	return b.String()
}

// Indent writes a value over lines, each level set in by indent spaces.
func Indent(v any, indent int) string {
	var b strings.Builder
	write(&b, v, indent, 0)
	return b.String()
}

func write(b *strings.Builder, v any, indent, depth int) {
	switch x := v.(type) {
	case nil:
		b.WriteString("null")
	case bool:
		b.WriteString(strconv.FormatBool(x))
	case int:
		b.WriteString(strconv.Itoa(x))
	case float64:
		switch {
		case math.IsNaN(x):
			b.WriteString("NaN")
		case math.IsInf(x, 1):
			b.WriteString("Infinity")
		case math.IsInf(x, -1):
			b.WriteString("-Infinity")
		default:
			b.WriteString(pynum.Repr(x))
		}
	case string:
		quote(b, x)
	case Object:
		items(b, '{', '}', len(x), indent, depth, func(i int) {
			quote(b, x[i].Key)
			b.WriteString(": ")
			write(b, x[i].Value, indent, depth+1)
		})
	default:
		list := reflect.ValueOf(v)
		if list.Kind() != reflect.Slice && list.Kind() != reflect.Array {
			panic(fmt.Sprintf("pyjson: cannot write a %T", v))
		}
		items(b, '[', ']', list.Len(), indent, depth, func(i int) { write(b, list.Index(i).Interface(), indent, depth+1) })
	}
}

// items writes what an object or a list holds, between its brackets.
func items(b *strings.Builder, open, close byte, n, indent, depth int, item func(i int)) {
	b.WriteByte(open)
	if n == 0 {
		b.WriteByte(close)
		return
	}
	line := func(depth int) {
		if indent >= 0 {
			b.WriteByte('\n')
			b.WriteString(strings.Repeat(" ", indent*depth))
		}
	}
	for i := 0; i < n; i++ {
		if i > 0 {
			b.WriteByte(',')
			if indent < 0 {
				b.WriteByte(' ')
			}
		}
		line(depth + 1)
		item(i)
	}
	line(depth)
	b.WriteByte(close)
}

func quote(b *strings.Builder, s string) {
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		default:
			if r < 0x20 {
				fmt.Fprintf(b, `\u%04x`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
}
