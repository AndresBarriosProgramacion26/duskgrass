// Package layout says which of the windows open now goes to which of the places that were saved.
package layout

import "strings"

// Window is one window and where it lies. Nothing of what it shows is kept, not even its title.
type Window struct {
	Exe   string `json:"exe"`
	Class string `json:"class"`
	Show  uint32 `json:"show"` // as Windows counts it: 1 in its place, 2 put away, 3 filling the screen
	Rect  [4]int32
}

// Match pairs windows of the same program: first those of the same kind, then what is left, each in the order given.
// The result has, for each open window that has a place, the number of that place.
func Match(saved, open []Window) map[int]int {
	got, used := map[int]int{}, make([]bool, len(saved))
	for _, sameKind := range []bool{true, false} {
		for i, o := range open {
			if _, ok := got[i]; ok {
				continue
			}
			for j, s := range saved {
				if !used[j] && strings.EqualFold(s.Exe, o.Exe) && (!sameKind || s.Class == o.Class) {
					got[i], used[j] = j, true
					break
				}
			}
		}
	}
	return got
}

// Name tidies a layout's name. It is empty when there is none or it is too long to be one.
func Name(s string) string {
	if s = strings.Join(strings.Fields(s), " "); len(s) > 40 {
		return ""
	}
	return s
}
