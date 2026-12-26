//go:build windows

package clip

import (
	"slices"
	"testing"
)

func TestFilesThereAndBack(t *testing.T) {
	l := []string{`C:\Example\one.txt`, `C:\Example\two ü.txt`}
	for _, cut := range []bool{false, true} {
		if err := PutFiles(l, cut); err != nil {
			t.Skip("no clipboard here:", err)
		}
		if got, was := Files(); !slices.Equal(got, l) || was != cut {
			t.Fatal(got, was)
		}
	}
}
