//go:build windows

package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Every message the program sends is one that a page listens for. A page only hears the names it has asked for, and a
// page test that hands a message over itself cannot tell that the name was never asked for.
func TestEveryMessageIsListenedFor(t *testing.T) {
	read := func(p string) string {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Skip("the source is not beside the test: ", err)
		}
		return string(b)
	}
	heard := ""
	for _, p := range []string{"web/page.js", "web/bar.js"} {
		for _, m := range regexp.MustCompile(`for \(const k of \[([^\]]*)\]`).FindAllStringSubmatch(read(p), -1) {
			heard += m[1]
		}
	}
	for _, m := range regexp.MustCompile(`kinds: \[([^\]]*)\]`).FindAllStringSubmatch(read("web/parts.js"), -1) {
		heard += m[1]
	}
	sends := regexp.MustCompile(`\bh\.send\("([a-z]+)"`)
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		for _, m := range sends.FindAllStringSubmatch(read(f), -1) {
			if !strings.Contains(heard, "'"+m[1]+"'") {
				t.Errorf("%s sends %q, which no page listens for", f, m[1])
			}
		}
	}
}
