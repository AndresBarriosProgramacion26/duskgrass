package shop

import (
	"strings"
	"testing"
)

func TestGoodIDLength(t *testing.T) {
	for n, want := range map[int]bool{1: false, 2: true, 128: true, 129: false} {
		if GoodID(strings.Repeat("é", n)) != want {
			t.Errorf("%d letters: want %v", n, want)
		}
	}
}
