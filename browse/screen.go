package browse

import (
	_ "embed"
	"strings"
)

// Screen is the browser screen's own page. It tells the program what the person did, as a Command in a web message,
// and is drawn by calling draw with a State. Only this page may be in the view that shows it.
//
//go:embed ui.html
var screen string

// Screen is that page. grass is the script that draws the desktop's grass behind the start page, or nothing.
func Screen(grass string) string {
	if grass != "" {
		grass = "<script>" + grass + "</script>"
	}
	return strings.Replace(screen, "<!--grass-->", grass, 1)
}
