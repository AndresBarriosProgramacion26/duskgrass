// Package secretkey notices text that has the shape of a key, so a question about sending something out can say so.
// It is a warning beside the yes, never a promise: a key of another shape goes unnoticed.
package secretkey

import "regexp"

var shapes = []struct {
	kind string
	re   *regexp.Regexp
}{
	{"a GitHub token", regexp.MustCompile(`gh[pousr]_[A-Za-z0-9]{30,}|github_pat_[A-Za-z0-9_]{30,}`)},
	{"an API key", regexp.MustCompile(`(?:^|[^A-Za-z0-9])sk-[A-Za-z0-9_-]{24,}|AIza[0-9A-Za-z_-]{35}|xox[baprs]-[A-Za-z0-9-]{10,}`)},
	{"an AWS key", regexp.MustCompile(`AKIA[0-9A-Z]{16}`)},
	{"a private key", regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY`)},
}

// In names the first kind of key that text holds, or "".
func In(text []byte) string {
	for _, s := range shapes {
		if s.re.Match(text) {
			return s.kind
		}
	}
	return ""
}
