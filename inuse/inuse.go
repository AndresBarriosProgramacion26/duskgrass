// Package inuse says which programs are using the camera, the microphone or the location right now, from the record Windows
// keeps for its own privacy page. It reads names and two times, and nothing else.
package inuse

import (
	"slices"
	"strings"
)

// Use is one line of Windows' record. Stop is 0 while the program still has it.
type Use struct {
	Key         string // the program, as the record names it
	Start, Stop uint64 // Windows file times
}

// Now gives the names of the programs that have it now. A line from before this start of Windows was left behind by a
// crash or a cut of power, so it does not count.
func Now(uses []Use, boot uint64) []string {
	l := []string{}
	for _, u := range uses {
		if u.Stop == 0 && u.Start != 0 && u.Start >= boot {
			if n := Name(u.Key); n != "" {
				l = append(l, n)
			}
		}
	}
	slices.Sort(l)
	return slices.Compact(l)
}

// Name makes a program's name from how the record has it: a full path with # for \, or a Store app's package name.
func Name(key string) string {
	if i := strings.LastIndexByte(key, '#'); i >= 0 {
		n := key[i+1:]
		if strings.HasSuffix(strings.ToLower(n), ".exe") {
			n = n[:len(n)-4]
		}
		if n != "" {
			n = strings.ToUpper(n[:1]) + n[1:]
		}
		return n
	}
	key, _, _ = strings.Cut(key, "_")
	return key[strings.LastIndexByte(key, '.')+1:]
}
