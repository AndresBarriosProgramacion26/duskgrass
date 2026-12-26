package shop

import (
	"slices"
	"testing"
)

func TestVersions(t *testing.T) {
	got := Versions("Found Zen Browser [Zen-Team.Zen-Browser]\nVersion\n-------\n1.18\n1.17.1\n\n")
	if !slices.Equal(got, []string{"1.18", "1.17.1"}) || Versions("No package found") != nil {
		t.Fatal(got)
	}
}
