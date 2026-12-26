package learn

import (
	"slices"
	"strings"
)

// Named gives the program a name stands for, the way opening finds it: one of the person's own apps by its exact name,
// then an installed program by name, then the only installed one with that in its name. What is learned, and what the
// yes shows, is this name and never the words an AI chose for it.
func Named(want string, own, installed []string) (string, bool) {
	if slices.Contains(own, want) {
		return want, true
	}
	want = strings.ToLower(strings.TrimSpace(want))
	if want == "" {
		return "", false
	}
	found := ""
	for _, n := range installed {
		if strings.ToLower(n) == want {
			return n, true
		}
	}
	for _, n := range installed {
		if strings.Contains(strings.ToLower(n), want) {
			if found != "" {
				return "", false
			}
			found = n
		}
	}
	return found, found != ""
}

// Still says whether the name kept in a saved job is still that very program. One that only holds the name is another.
func Still(name string, own, installed []string) bool {
	got, ok := Named(name, own, installed)
	return ok && got == name
}

// Gone says whether words learned earlier would now open something else: a program they name is not there under that
// very name. Opening takes a part of a name, so "Paint" would open "Paint Shop Pro" once Paint itself is removed.
func Gone(keys []Key, own, installed []string) bool {
	return slices.ContainsFunc(keys, func(k Key) bool { return k.Action == "app" && !Still(k.Name, own, installed) })
}
