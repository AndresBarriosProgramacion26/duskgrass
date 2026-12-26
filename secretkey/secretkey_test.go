package secretkey

import (
	"strings"
	"testing"
)

// The keys are put together here, so this file holds nothing that looks like one.
func TestIn(t *testing.T) {
	for text, want := range map[string]string{
		"token ghp_" + strings.Repeat("A1b2", 9):                     "a GitHub token",
		`{"key":"sk-` + strings.Repeat("x9", 16) + `"}`:              "an API key",
		"AKIA" + strings.Repeat("Q7", 8):                             "an AWS key",
		"-----BEGIN RSA " + "PRIVATE KEY-----":                       "a private key",
		"ask the desk about risk-" + strings.Repeat("management", 4): "",
		"the price list for March":                                   "",
	} {
		if got := In([]byte(text)); got != want {
			t.Errorf("%q: got %q, want %q", text, got, want)
		}
	}
}
