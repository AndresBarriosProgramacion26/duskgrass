package main

import (
	"slices"
	"testing"
)

// What could run never opens from an area: only kinds on the list do.
func TestAreaKindsThatRunAreNotOpened(t *testing.T) {
	for _, x := range []string{".exe", ".bat", ".pif", ".msc", ".jse", ".vbe", ".py", ".jar", ".chm", ".lnk", ".url", ".docm", ".xlsm", ".svg", ".html", ""} {
		if slices.Contains(ownFiles, x) {
			t.Error(x + " would be opened")
		}
	}
}
