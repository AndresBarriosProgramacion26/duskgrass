// Package holder says which programs have a file open, so that "it is open in a program" can name the program.
package holder

import (
	"slices"
	"strings"
)

const named = 3 // programs named before the rest are only counted

// Words puts the programs after a message about something that could not be done. With none it leaves the message as it was.
func Words(message string, programs []string) string {
	var l []string
	for _, p := range programs {
		if p = strings.TrimSpace(p); p != "" && !slices.Contains(l, p) {
			l = append(l, p)
		}
	}
	if len(l) == 0 {
		return message
	}
	slices.Sort(l)
	who := l[0]
	switch {
	case len(l) > named:
		who = strings.Join(l[:named], ", ") + " and others"
	case len(l) > 1:
		who = strings.Join(l[:len(l)-1], ", ") + " and " + l[len(l)-1]
	}
	have := "has"
	if len(l) > 1 {
		have = "have"
	}
	return strings.TrimSuffix(message, ".") + ". " + who + " " + have + " it open"
}
