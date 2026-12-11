package ooxml_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/marromugi/docslice/internal/ooxml"
)

func body(t *testing.T, paras, styles string) *ooxml.Node {
	t.Helper()
	return tree(t, `<a:txBody `+ns+`><a:bodyPr/><a:lstStyle>`+styles+`</a:lstStyle>`+paras+`</a:txBody>`)
}

func run(text string, attrs ...string) string {
	var a []string
	for i := 0; i+1 < len(attrs); i += 2 {
		a = append(a, fmt.Sprintf("%s=%q", attrs[i], attrs[i+1]))
	}
	return `<a:r><a:rPr ` + strings.Join(a, " ") + `/><a:t xml:space="preserve">` + text + `</a:t></a:r>`
}

func TestParagraphMarks(t *testing.T) {
	for _, c := range []struct {
		name, paras, styles string
		want                []string
	}{
		{"a run says its strike and its baseline",
			"<a:p>" + run("承認者: ") + run("山田", "strike", "dblStrike") + run(" 佐藤") + "</a:p>" +
				"<a:p>" + run("x") + run("2", "baseline", "30000") + run(" H") + run("2", "baseline", "-25000") + run("O") + "</a:p>", "",
			[]string{"承認者: ~~山田~~ 佐藤", "x<sup>2</sup> H<sub>2</sub>O"}},
		{"a run takes the list style of its level unless it says otherwise",
			"<a:p>" + run("消す") + run("残す", "strike", "noStrike") + `</a:p><a:p><a:pPr lvl="1"/>` + run("二段目") + "</a:p>",
			`<a:lvl1pPr><a:defRPr strike="sngStrike"/></a:lvl1pPr>`,
			[]string{"~~消す~~残す", "二段目"}},
		{"a paragraph whose properties name no level is at the first",
			`<a:p><a:pPr algn="l"/>` + run("一段目") + "</a:p>", `<a:lvl1pPr><a:defRPr strike="sngStrike"/></a:lvl1pPr>`,
			[]string{"~~一段目~~"}},
		{"a run without properties takes the list style",
			`<a:p><a:r><a:t>素の run</a:t></a:r></a:p>`, `<a:lvl1pPr><a:defRPr strike="sngStrike"/></a:lvl1pPr>`,
			[]string{"~~素の run~~"}},
		{"a baseline of naught clears an inherited raise",
			"<a:p>" + run("上") + run("並", "baseline", "0") + "</a:p>", `<a:lvl1pPr><a:defRPr baseline="30000"/></a:lvl1pPr>`,
			[]string{"<sup>上</sup>並"}},
		{"a paragraph loses the spaces around it",
			"<a:p>" + run("  前後に空白 ", "strike", "sngStrike") + "</a:p>", "",
			[]string{"~~前後に空白~~"}},
		{"a line break closes a mark",
			"<a:p>" + run("一", "strike", "sngStrike") + "<a:br/>" + run("二", "strike", "sngStrike") + "</a:p>", "",
			[]string{"~~一~~\n~~二~~"}},
	} {
		if got := ooxml.Texts(ooxml.Paragraphs(body(t, c.paras, c.styles))); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
