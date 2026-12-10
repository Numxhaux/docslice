// Package ooxml is what the readers of both formats share: a part's XML as a tree, its relationships,
// and DrawingML's shapes, text and lines.
package ooxml

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"
)

// The namespaces the readers look names up in.
const (
	A = "http://schemas.openxmlformats.org/drawingml/2006/main"
	C = "http://schemas.openxmlformats.org/drawingml/2006/chart"
	P = "http://schemas.openxmlformats.org/presentationml/2006/main"
	R = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	X = "http://schemas.openxmlformats.org/spreadsheetml/2006/main"
)

// Node is an element. Text is the text before its first child element.
type Node struct {
	Space, Local string
	Text         string
	Children     []*Node
	attrs        []xml.Attr
}

// parse reads a part's XML into a tree.
func parse(data []byte) (*Node, error) {
	d := xml.NewDecoder(bytes.NewReader(data))
	var stack []*Node
	var root *Node
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			n := &Node{Space: t.Name.Space, Local: t.Name.Local, attrs: t.Attr}
			if len(stack) > 0 {
				top := stack[len(stack)-1]
				top.Children = append(top.Children, n)
			} else {
				root = n
			}
			stack = append(stack, n)
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		case xml.CharData:
			if len(stack) > 0 {
				if top := stack[len(stack)-1]; len(top.Children) == 0 {
					top.Text += string(t)
				}
			}
		}
	}
	if root == nil {
		return nil, fmt.Errorf("no element")
	}
	return root, nil
}

// Attr returns the attribute that has no namespace, and whether the element has it. A nil node has none.
func (n *Node) Attr(name string) (string, bool) { return n.AttrNS("", name) }

// AttrNS returns the attribute in the namespace.
func (n *Node) AttrNS(space, name string) (string, bool) {
	if n == nil {
		return "", false
	}
	for _, a := range n.attrs {
		if a.Name.Space == space && a.Name.Local == name {
			return a.Value, true
		}
	}
	return "", false
}

// AttrOr returns the attribute that has no namespace, or def when the element lacks it.
func (n *Node) AttrOr(name, def string) string {
	if v, ok := n.Attr(name); ok {
		return v
	}
	return def
}

// Child returns the first child with the local name, in whatever namespace; nil when there is none or n is nil.
func (n *Node) Child(local string) *Node {
	if n == nil {
		return nil
	}
	for _, c := range n.Children {
		if c.Local == local {
			return c
		}
	}
	return nil
}

// Kids returns the child elements; none for a nil node.
func (n *Node) Kids() []*Node {
	if n == nil {
		return nil
	}
	return n.Children
}

// Find returns the first child with the name in the namespace.
func (n *Node) Find(space, local string) *Node {
	if n == nil {
		return nil
	}
	for _, c := range n.Children {
		if c.Space == space && c.Local == local {
			return c
		}
	}
	return nil
}

// FindAll returns the children with the name in the namespace.
func (n *Node) FindAll(space, local string) []*Node {
	var out []*Node
	if n == nil {
		return out
	}
	for _, c := range n.Children {
		if c.Space == space && c.Local == local {
			out = append(out, c)
		}
	}
	return out
}

// Within returns the first element below n with the name in the namespace, in the order the file has them.
func (n *Node) Within(space, local string) *Node {
	if n == nil {
		return nil
	}
	for _, c := range n.Children {
		if c.Space == space && c.Local == local {
			return c
		}
		if got := c.Within(space, local); got != nil {
			return got
		}
	}
	return nil
}

// All returns n itself and every element below it that has the name in the namespace, in the order the file has them.
func (n *Node) All(space, local string) []*Node {
	var out []*Node
	var walk func(*Node)
	walk = func(e *Node) {
		if e.Space == space && e.Local == local {
			out = append(out, e)
		}
		for _, c := range e.Children {
			walk(c)
		}
	}
	if n != nil {
		walk(n)
	}
	return out
}

// Malformed is a file that does not hold what its format says it must.
type Malformed struct{ What string }

func (m Malformed) Error() string { return m.What }

// Fail stops the reading of a file with what is wrong with it. Caught turns it into an error.
func Fail(format string, args ...any) {
	panic(Malformed{fmt.Sprintf(format, args...)})
}

// Caught sets *err to a Malformed raised by Fail; it is deferred by each function a reader offers.
func Caught(err *error) {
	if r := recover(); r != nil {
		m, ok := r.(Malformed)
		if !ok {
			panic(r)
		}
		*err = m
	}
}

// Int reads a whole number the format requires.
func Int(s string) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		Fail("%q is not a whole number", s)
	}
	return n
}

// Float reads a number the format requires.
func Float(s string) float64 {
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		Fail("%q is not a number", s)
	}
	return f
}

// Must returns the attribute that has no namespace, which the format requires.
func (n *Node) Must(name string) string {
	v, ok := n.Attr(name)
	if !ok {
		Fail("<%s> has no %s", n.localName(), name)
	}
	return v
}

// MustChild returns the first child with the local name, which the format requires.
func (n *Node) MustChild(local string) *Node {
	c := n.Child(local)
	if c == nil {
		Fail("<%s> has no <%s>", n.localName(), local)
	}
	return c
}

func (n *Node) localName() string {
	if n == nil {
		return "a missing element"
	}
	return n.Local
}

// Zip is an opened file of either format.
type Zip struct {
	files map[string]*zip.File
	close func() error
}

// Open opens the file at path.
func Open(file string) (*Zip, error) {
	r, err := zip.OpenReader(file)
	if err != nil {
		return nil, err
	}
	z := &Zip{files: map[string]*zip.File{}, close: r.Close}
	for _, f := range r.File {
		if _, seen := z.files[f.Name]; !seen {
			z.files[f.Name] = f
		}
	}
	return z, nil
}

// Close closes the file.
func (z *Zip) Close() error { return z.close() }

// Names returns the names of the parts the file holds, in no order.
func (z *Zip) Names() []string {
	names := make([]string, 0, len(z.files))
	for name := range z.files {
		names = append(names, name)
	}
	return names
}

// Has reports whether the file holds the part.
func (z *Zip) Has(part string) bool {
	_, ok := z.files[part]
	return ok
}

// Read returns a part's bytes.
func (z *Zip) Read(part string) []byte {
	f, ok := z.files[part]
	if !ok {
		Fail("the file has no %s", part)
	}
	r, err := f.Open()
	if err != nil {
		Fail("%s: %v", part, err)
	}
	defer r.Close()
	data, err := io.ReadAll(r)
	if err != nil {
		Fail("%s: %v", part, err)
	}
	return data
}

// Tree returns a part's XML as a tree.
func (z *Zip) Tree(part string) *Node {
	n, err := parse(z.Read(part))
	if err != nil {
		Fail("%s: %v", part, err)
	}
	return n
}

// Rel is one relationship of a part: what kind of thing it points to, and the part it is.
type Rel struct{ ID, Kind, Target string }

// Rels is a part's relationships to other parts of the file, in the order the file lists them.
type Rels []Rel

// ByID returns the relationship with the id.
func (rs Rels) ByID(id string) (Rel, bool) {
	for _, r := range rs {
		if r.ID == id {
			return r, true
		}
	}
	return Rel{}, false
}

// First returns the part the first relationship of the kind points to, or "".
func (rs Rels) First(kind string) string {
	for _, r := range rs {
		if r.Kind == kind {
			return r.Target
		}
	}
	return ""
}

// RelsOf returns the relationships of a part; none when the part has no relationships file.
func (z *Zip) RelsOf(part string) Rels {
	folder, name := path.Split(part)
	folder = strings.TrimSuffix(folder, "/")
	file := folder + "/_rels/" + name + ".rels"
	var out Rels
	if !z.Has(file) {
		return out
	}
	for _, r := range z.Tree(file).Children {
		if mode, _ := r.Attr("TargetMode"); mode == "External" {
			continue
		}
		t, kind := r.Must("Target"), r.Must("Type")
		if strings.HasPrefix(t, "/") {
			t = t[1:]
		} else {
			t = path.Clean(path.Join(folder, t))
		}
		rel := Rel{ID: r.Must("Id"), Kind: kind[strings.LastIndex(kind, "/")+1:], Target: t}
		replaced := false
		for i := range out {
			if out[i].ID == rel.ID {
				out[i].Kind, out[i].Target, replaced = rel.Kind, rel.Target, true
			}
		}
		if !replaced {
			out = append(out, rel)
		}
	}
	return out
}
