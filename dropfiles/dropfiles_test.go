package dropfiles

import (
	"slices"
	"testing"
)

func TestThereAndBack(t *testing.T) {
	l := []string{`C:\Example\one.txt`, `C:\Example\two, ü 𝄞.pdf`}
	if got := Paths(Pack(l)); !slices.Equal(got, l) {
		t.Fatal(got)
	}
	b := Pack(l)
	for _, bad := range [][]byte{nil, b[:10], b[:len(b)-4], append([]byte{200, 200}, b[2:]...)} {
		if got := Paths(bad); len(got) != 0 {
			t.Fatal("read from a broken list:", got)
		}
	}
}
