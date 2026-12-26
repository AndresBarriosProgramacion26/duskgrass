package fallback

import (
	"os"
	"path/filepath"
	"strings"
)

// The guard is the process that brings a broken build back. Were it always the build in use, a fault in the guard itself
// would have no way back, so it runs from a copy of the good build where that one knows how to stand guard for another.
// Keep writes that down beside the good copy: a copy kept by an older build has no such note and is never asked.

const note = ".guards"

// GuardFrom is the program to stand guard over exe: a copy of the good build, or exe itself.
func GuardFrom(exe string) string {
	good := Path(exe)
	if !Other(exe) {
		return exe
	}
	b, err := os.ReadFile(good + note)
	if err != nil || string(b) != id(good) {
		return exe
	}
	// a copy of its own: the good copy must stay free to be replaced while the guard runs
	ext := filepath.Ext(good)
	guard := strings.TrimSuffix(strings.TrimSuffix(good, ext), mark) + "-guard" + ext
	if same(guard, good) || copyOver(good, guard) == nil {
		return guard
	}
	return exe
}
