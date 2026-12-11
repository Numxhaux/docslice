package steps

import (
	"os/exec"

	"github.com/marromugi/docslice/internal/draw"
)

// Program is an outside program the drawing needs.
type Program struct {
	Name  string
	Found string // where it is; "" when it is not here
	Want  string
	Use   string
}

// Health says which outside programs are here. Nothing is installed or changed.
type Health struct {
	Programs       []Program
	Slides, Sheets bool // every program their pictures need is here
	Office         bool // without it a sheet's charts and EMF images are not drawn
}

func onPath(tool string) string {
	path, err := exec.LookPath(tool)
	if err != nil {
		return ""
	}
	return path
}

// Doctor looks for the outside programs.
func Doctor() Health {
	office, toppm, totext, info, browser := onPath("soffice"), onPath("pdftoppm"), onPath("pdftotext"), onPath("pdfinfo"), draw.Browser()
	return Health{
		Programs: []Program{
			{"soffice (LibreOffice)", office, "on PATH", "pictures of slides; pictures of a sheet's charts and EMF images"},
			{"pdftoppm (poppler)", toppm, "on PATH", "every picture"},
			{"pdftotext (poppler)", totext, "on PATH", "where the drawn text lies"},
			{"pdfinfo (poppler)", info, "on PATH", "pictures of slides"},
			{"a Chromium browser", browser, "Chrome or Chromium, or DOCSLICE_BROWSER set to its program", "pictures of sheets"},
		},
		Slides: office != "" && toppm != "" && totext != "" && info != "",
		Sheets: toppm != "" && totext != "" && browser != "",
		Office: office != "",
	}
}
