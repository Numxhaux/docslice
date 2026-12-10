package draw

import (
	"fmt"
	"html"
	"strconv"
	"strings"
)

// webPicture is a picture in the web page LibreOffice makes of a workbook: the table it lies in (the sheet,
// counted from 1), the cell of that table, its file, and how many pixels it has.
type webPicture struct {
	table, row, col int
	src             string
	size            int
}

// webPictures finds the pictures of such a page, tables in the page's order.
func webPictures(page string) ([]webPicture, error) {
	var found []webPicture
	table, row, col := 0, -1, 0
	atRow, atCol := 0, 0
	taken := map[[2]int]bool{}
	number := func(attrs map[string]string, name string, def int) (int, error) {
		v, ok := attrs[name]
		if !ok {
			return def, nil
		}
		n, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil {
			return 0, fmt.Errorf("the web page of the workbook has %s=%q", name, v)
		}
		return n, nil
	}
	for pos := 0; pos < len(page); {
		lt := strings.IndexByte(page[pos:], '<')
		if lt < 0 {
			break
		}
		pos += lt
		if strings.HasPrefix(page[pos:], "<!--") {
			end := strings.Index(page[pos:], "-->")
			if end < 0 {
				break
			}
			pos += end + 3
			continue
		}
		tag, attrs, next, ok := startTag(page, pos)
		if !ok {
			pos++
			continue
		}
		pos = next
		switch tag {
		case "script", "style": // what they hold is not markup
			end := strings.Index(strings.ToLower(page[pos:]), "</"+tag)
			if end < 0 {
				return found, nil
			}
			pos += end
		case "table":
			table, row, taken = table+1, -1, map[[2]int]bool{}
		case "tr":
			row, col = row+1, 0
		case "td", "th":
			for taken[[2]int{row, col}] {
				col++
			}
			atRow, atCol = row, col
			rows, err := number(attrs, "rowspan", 1)
			if err != nil {
				return nil, err
			}
			cols, err := number(attrs, "colspan", 1)
			if err != nil {
				return nil, err
			}
			for r := 0; r < rows; r++ {
				for c := 0; c < cols; c++ {
					taken[[2]int{row + r, col + c}] = true
				}
			}
		case "img":
			w, err := number(attrs, "width", 0)
			if err != nil {
				return nil, err
			}
			h, err := number(attrs, "height", 0)
			if err != nil {
				return nil, err
			}
			found = append(found, webPicture{table, atRow, atCol, attrs["src"], w * h})
		}
	}
	return found, nil
}

func isLetter(b byte) bool { return 'a' <= b && b <= 'z' || 'A' <= b && b <= 'Z' }

func isBlank(b byte) bool { return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\f' }

// startTag reads the start tag at pos: its name and attributes in lower case, and where it ends.
func startTag(page string, pos int) (tag string, attrs map[string]string, next int, ok bool) {
	i := pos + 1
	if i >= len(page) || !isLetter(page[i]) {
		return "", nil, 0, false
	}
	start := i
	for i < len(page) && !isBlank(page[i]) && page[i] != '/' && page[i] != '>' {
		i++
	}
	tag, attrs = strings.ToLower(page[start:i]), map[string]string{}
	for {
		for i < len(page) && (isBlank(page[i]) || page[i] == '/') {
			i++
		}
		if i >= len(page) {
			return "", nil, 0, false
		}
		if page[i] == '>' {
			return tag, attrs, i + 1, true
		}
		start = i
		for i < len(page) && !isBlank(page[i]) && page[i] != '=' && page[i] != '>' && page[i] != '/' {
			i++
		}
		if i == start { // a stray "="
			i++
			continue
		}
		name, value := strings.ToLower(page[start:i]), ""
		for i < len(page) && isBlank(page[i]) {
			i++
		}
		if i < len(page) && page[i] == '=' {
			i++
			for i < len(page) && isBlank(page[i]) {
				i++
			}
			if i < len(page) && (page[i] == '"' || page[i] == '\'') {
				end := strings.IndexByte(page[i+1:], page[i])
				if end < 0 {
					return "", nil, 0, false
				}
				value, i = page[i+1:i+1+end], i+end+2
			} else {
				start = i
				for i < len(page) && !isBlank(page[i]) && page[i] != '>' {
					i++
				}
				value = page[start:i]
			}
		}
		attrs[name] = html.UnescapeString(value)
	}
}
