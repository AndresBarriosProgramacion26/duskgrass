//go:build windows

package main

import (
	"testing"

	"field/icons"
)

func TestKnownMark(t *testing.T) {
	for name, want := range knownMark {
		if _, ok := icons.Glyph(name); ok {
			t.Errorf("%q already resolves directly; alias is stale", name)
		}
		if _, ok := icons.Glyph(want); !ok {
			t.Errorf("alias target %q for %q has no glyph", want, name)
		}
	}
	if len(knownMark) == 0 {
		t.Error("knownMark table is empty")
	}
}
