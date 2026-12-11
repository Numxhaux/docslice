// Package redraw draws a flow again from its structure alone, as SVG, for a person to hold against the file's
// picture.
//
// Every box stands where the file has it and every line runs where the file's line runs, so what was read wrongly
// shows as a difference. What position settled is drawn in orange and what is not settled in red; what the file
// records is black.
package redraw

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/marromugi/docslice/internal/model"
	"github.com/marromugi/docslice/internal/pynum"
)

// Structure is a flow as flow_K.json keeps it.
type Structure struct {
	Lanes []struct {
		ID     string  `json:"id"`
		Name   string  `json:"name"`
		Within *string `json:"within"`
		Start  float64 `json:"start"`
		End    float64 `json:"end"`
		Runs   string  `json:"runs"`
	} `json:"lanes"`
	LaneLines [][2][2]float64 `json:"lane_lines"`
	Nodes     []Node          `json:"nodes"`
	Lines     []Line          `json:"lines"`
}

// Node is a box of the flow.
type Node struct {
	ID        string      `json:"id"`
	Name      string      `json:"name"`
	Shape     string      `json:"shape"`
	Box       [4]float64  `json:"box"`
	Basis     string      `json:"basis"`
	NameBox   *[4]float64 `json:"name_box"`
	DrawnWith struct {
		Shapes []string `json:"shapes"`
		Images []Image  `json:"images"`
	} `json:"drawn_with"`
}

// Image is an image file a box is drawn with, and where.
type Image struct {
	Name string     `json:"name"`
	Box  [4]float64 `json:"box"`
}

// Line is a line of the flow.
type Line struct {
	From       *string      `json:"from"`
	To         *string      `json:"to"`
	FromBasis  string       `json:"from_basis"`
	ToBasis    string       `json:"to_basis"`
	Label      string       `json:"label"`
	LabelBasis string       `json:"label_basis"`
	Dashed     bool         `json:"dashed"`
	Arrow      bool         `json:"arrow"`
	Points     [][2]float64 `json:"points"`
}

// Read reads a structure from the JSON it is kept as.
func Read(data []byte) (*Structure, error) {
	var s Structure
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

// How a name, an end or a label was found.
const (
	File      = "file"
	Position  = "position"
	Unsettled = "unsettled"
)

var bases = []string{File, Position, Unsettled}

var color = map[string]string{File: "#111827", Position: "#B45309", Unsettled: "#DC2626"}

const (
	laneFill = "#F3F4F6"
	wide     = 0x2E7F // a letter past this is one size wide; one before it, 0.55 of a size
)

// times multiplies without the product being fused into a sum after it.
func times(a, b float64) float64 { return float64(a * b) }

func escape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#x27;").Replace(s)
}

// rows breaks a name to a width: at its own breaks first, then by length.
func rows(name string, width, size float64) []string {
	var out []string
	for _, part := range strings.Split(name, " ") {
		row, used := "", 0.0
		for _, ch := range part {
			w := size
			if ch <= wide {
				w = times(size, 0.55)
			}
			if row != "" && used+w > width {
				out = append(out, row)
				row, used = "", 0.0
			}
			row, used = row+string(ch), used+w
		}
		if row != "" {
			out = append(out, row)
		}
	}
	if len(out) == 0 {
		return []string{""}
	}
	return out
}

func text(x, y float64, rows []string, size int, fill, anchor string) string {
	top := y - times(float64((len(rows)-1)*size), 0.6)
	var b strings.Builder
	for k, r := range rows {
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" font-size="%d" fill="%s" text-anchor="%s" dominant-baseline="middle">%s</text>`,
			x, top+times(float64(k*size), 1.2), size, fill, anchor, escape(r))
	}
	return b.String()
}

func worst(a, b string) string {
	switch {
	case a == Unsettled || b == Unsettled:
		return Unsettled
	case a == Position || b == Position:
		return Position
	}
	return File
}

func bracket(shapes []string) string {
	for _, g := range shapes {
		switch g {
		case "leftBracket", "rightBracket", "leftBrace", "rightBrace":
			return g
		}
	}
	return ""
}

// SVG draws the structure. box is the area it was read in; images are the image files the boxes are drawn with, by
// name, each drawn where the file has it.
func SVG(s *Structure, box model.Box, title string, images map[string][]byte) string {
	xs, ys := []float64{box.X, box.X + box.W}, []float64{box.Y, box.Y + box.H}
	for _, n := range s.Nodes {
		for _, b := range []*[4]float64{&n.Box, n.NameBox} {
			if b != nil {
				xs, ys = append(xs, b[0], b[0]+b[2]), append(ys, b[1], b[1]+b[3])
			}
		}
	}
	for _, ln := range s.Lines {
		for _, p := range ln.Points {
			xs, ys = append(xs, p[0]), append(ys, p[1])
		}
	}
	x0, y0, x1, y1 := xs[0], ys[0], xs[0], ys[0]
	for i := range xs {
		x0, x1 = min(x0, xs[i]), max(x1, xs[i])
	}
	for i := range ys {
		y0, y1 = min(y0, ys[i]), max(y1, ys[i])
	}
	x0, y0 = x0-4, y0-4 // everything that was read is in view, also what reaches out of the area
	w, h := x1+4-x0, y1+14-y0
	const size, foot = 8, 26.0
	var markers strings.Builder
	for _, k := range bases {
		fmt.Fprintf(&markers, `<marker id="a-%s" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="6" markerHeight="6" orient="auto-start-reverse"><path d="M0,0 L10,5 L0,10 z" fill="%s"/></marker>`, k, color[k])
	}
	out := []string{
		fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="%.1f %.1f %.1f %.1f" width="%.0f" height="%.0f" font-family="Hiragino Sans, Noto Sans CJK JP, Yu Gothic, sans-serif">`,
			x0, y0, w, h+foot, w*2, (h+foot)*2),
		"<defs>" + markers.String() + "</defs>",
		fmt.Sprintf(`<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="#ffffff"/>`, x0, y0, w, h+foot),
	}
	add := func(format string, a ...any) { out = append(out, fmt.Sprintf(format, a...)) }

	full := func(k int) string { // a lane's name, after the names of the lanes it is within
		name := s.Lanes[k].Name
		for at := s.Lanes[k].Within; at != nil; {
			next := (*string)(nil)
			for _, o := range s.Lanes {
				if o.ID == *at {
					name, next = o.Name+" / "+name, o.Within
					break
				}
			}
			at = next
		}
		return name
	}
	for k, ln := range s.Lanes {
		holds := false
		for _, o := range s.Lanes {
			holds = holds || o.Within != nil && *o.Within == ln.ID
		}
		if holds { // drawn through the lanes within it, each named with it
			continue
		}
		a, b := ln.Start, ln.End
		if ln.Runs == "across" {
			add(`<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="%s" stroke="#9CA3AF" stroke-width="0.6"/>`, x0+2, a, w-4, b-a, laneFill)
			out = append(out, text(x0+6, a+8, []string{full(k)}, 9, "#374151", "start"))
		} else {
			add(`<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="%s" stroke="#9CA3AF" stroke-width="0.6"/>`, a, y0+2, b-a, h-4, laneFill)
			out = append(out, text((a+b)/2, y0+9, []string{full(k)}, 9, "#374151", "middle"))
		}
	}
	for _, l := range s.LaneLines {
		add(`<line x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" stroke="#9CA3AF" stroke-width="0.6"/>`, l[0][0], l[0][1], l[1][0], l[1][1])
	}

	picture := func(im Image) string {
		kind := strings.ToLower(im.Name[strings.LastIndex(im.Name, ".")+1:])
		if lower := strings.ToLower(im.Name); strings.HasSuffix(lower, ".jpg") || strings.HasSuffix(lower, ".jpeg") {
			kind = "jpeg"
		}
		return fmt.Sprintf(`<image x="%.1f" y="%.1f" width="%.1f" height="%.1f" href="data:image/%s;base64,%s"/>`,
			im.Box[0], im.Box[1], im.Box[2], im.Box[3], kind, base64.StdEncoding.EncodeToString(images[im.Name]))
	}
	tied := map[string]bool{}
	for _, ln := range s.Lines {
		for _, id := range []*string{ln.From, ln.To} {
			if id != nil && *id != "" {
				tied[*id] = true
			}
		}
	}
	for _, ln := range s.Lines {
		pts := ln.Points
		if len(pts) < 2 {
			continue
		}
		basis := worst(ln.FromBasis, ln.ToBasis)
		at := make([]string, len(pts))
		for i, p := range pts {
			at[i] = fmt.Sprintf("%.1f,%.1f", p[0], p[1])
		}
		dash, head := "", ""
		if ln.Dashed {
			dash = ` stroke-dasharray="3 2"`
		}
		if ln.Arrow {
			head = fmt.Sprintf(` marker-end="url(#a-%s)"`, basis)
		}
		add(`<polyline points="%s" fill="none" stroke="%s" stroke-width="1"%s%s/>`, strings.Join(at, " "), color[basis], dash, head)
		ends := []struct {
			at    [2]float64
			basis string
			tie   *string
		}{{pts[0], ln.FromBasis, ln.From}, {pts[len(pts)-1], ln.ToBasis, ln.To}}
		for _, e := range ends {
			if e.basis != File { // the end the file does not tie: a dot, and for an end that is not settled a ？
				add(`<circle cx="%.1f" cy="%.1f" r="2.2" fill="%s"/>`, e.at[0], e.at[1], color[e.basis])
				if e.tie == nil {
					out = append(out, text(e.at[0]+6, e.at[1]-5, []string{"？"}, 9, color[Unsettled], "middle"))
				}
			}
		}
		if ln.Label != "" {
			k := len(pts) / 2
			mx, my := (pts[k-1][0]+pts[k][0])/2, (pts[k-1][1]+pts[k][1])/2
			broken := rows(ln.Label, 90, 7)
			widest := 0.0
			for i, r := range broken {
				var ws []float64
				for _, c := range r {
					if c > wide {
						ws = append(ws, 7)
					} else {
						ws = append(ws, 3.9)
					}
				}
				if got := pynum.Sum(ws); i == 0 || got > widest {
					widest = got
				}
			}
			n := float64(len(broken))
			add(`<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="#ffffff" fill-opacity="0.85"/>`, mx-widest/2-1, my-times(n, 4.4), widest+2, n*8.8)
			basis := ln.LabelBasis
			if basis == "" {
				basis = File
			}
			out = append(out, text(mx, my, broken, 7, color[basis], "middle"))
		}
	}

	var over []string // drawn last: a mark laid on a box shows on it
	for _, n := range s.Nodes {
		var shown []Image
		for _, im := range n.DrawnWith.Images {
			if len(images[im.Name]) > 0 {
				shown = append(shown, im)
			}
		}
		if n.Name == "" && !tied[n.ID] { // nothing says what it is: only its images are drawn, where the file has them
			for _, im := range shown {
				over = append(over, picture(im))
			}
			continue
		}
		bx, by, bw, bh := n.Box[0], n.Box[1], max(n.Box[2], 4), max(n.Box[3], 4)
		cx, cy, shape := bx+bw/2, by+bh/2, n.Shape
		thin := min(n.Box[2], n.Box[3]) < 6 // a bracket or a rule: only its name is drawn
		frame := fmt.Sprintf(`fill="#ffffff" stroke="%s" stroke-width="0.9"`, color[File])
		open := bracket(n.DrawnWith.Shapes)
		switch {
		case thin:
		case open != "": // open on the side it brackets
			ax, zx := bx, bx+bw
			if strings.HasPrefix(open, "left") {
				ax, zx = bx+bw, bx
			}
			add(`<path d="M%.1f,%.1f H%.1f V%.1f H%.1f" fill="none" stroke="%s" stroke-width="0.9"/>`, ax, by, zx, by+bh, ax, color[File])
		case shape == "絵" && len(shown) == len(n.DrawnWith.Images) && len(shown) > 0: // its images are drawn: they are the box
		case shape == "分岐":
			add(`<polygon points="%.1f,%.1f %.1f,%.1f %.1f,%.1f %.1f,%.1f" %s/>`, cx, by, bx+bw, cy, cx, by+bh, bx, cy, frame)
		case shape == "丸":
			add(`<ellipse cx="%.1f" cy="%.1f" rx="%.1f" ry="%.1f" %s/>`, cx, cy, bw/2, bh/2, frame)
		case shape == "データ":
			r := min(6, bh/4)
			side := bh - times(2, r)
			add(`<path d="M%.1f,%.1f v%.1f a%.1f,%.1f 0 0 0 %.1f,0 v%.1f a%.1f,%.1f 0 0 0 %.1f,0 a%.1f,%.1f 0 0 0 %.1f,0" %s/>`,
				bx, by+r, side, bw/2, r, bw, -side, bw/2, r, -bw, bw/2, r, bw, frame)
		case shape != "文字":
			add(`<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="3" %s/>`, bx, by, bw, bh, frame)
		}
		for _, im := range shown {
			out = append(out, picture(im))
		}
		name := n.Name
		if name == "" && len(shown) == 0 && open == "" && shape != "丸" { // a round mark needs no name
			name = "（名前なし）"
		}
		inside := (shape == "図形" || shape == "データ") && bw >= 40 && bh >= 16 && !thin || shape == "文字"
		at := n.NameBox
		switch {
		case at != nil && !(inside && at[0] >= bx-2 && at[1] >= by-2 && at[0]+at[2] <= bx+bw+2 && at[1]+at[3] <= by+bh+2):
			out = append(out, text(at[0]+at[2]/2, at[1]+at[3]/2, rows(name, max(at[2], 30), 7), 7, color[n.Basis], "middle"))
		case inside:
			down := 0.0
			if shape == "データ" {
				down = 2
			}
			out = append(out, text(cx, cy+down, rows(name, max(bw-4, 30), size), size, color[n.Basis], "middle"))
		default: // a small mark (a start, an end, a branch, a sheet of paper): its name goes under it
			broken := rows(name, 80, 7)
			out = append(out, text(cx, by+bh+6+times(float64(len(broken)-1), 4.2), broken, 7, color[n.Basis], "middle"))
		}
	}
	out = append(out, over...)
	ly := y0 + h + foot/2
	out = append(out, text(x0+8, ly, []string{title}, 8, "#374151", "start"))
	for k, says := range []string{"ファイルに記録がある", "位置から決めた", "決めきれていない"} {
		lx := x0 + w - 330 + float64(k*110)
		out = append(out, fmt.Sprintf(`<circle cx="%.1f" cy="%.1f" r="3" fill="%s"/>`, lx, ly, color[bases[k]])+text(lx+7, ly, []string{says}, 8, "#374151", "start"))
	}
	return strings.Join(out, "\n") + "\n</svg>\n"
}
