package peek

import (
	"fmt"
	"strings"
	"testing"
)

func TestWholeTable(t *testing.T) {
	var b strings.Builder
	b.WriteString("Item;Price\n")
	for i := range 450 {
		fmt.Fprintf(&b, "Thing %d;%d\n", i, i)
	}
	r := strings.NewReader(b.String())
	if first := Look("prices.csv", r, r.Size()); len(first.Rows) != mostRows || !first.Cut {
		t.Fatal("the first look changed:", len(first.Rows), first.Cut)
	}
	v, ok := Whole("prices.csv", r, r.Size())
	if !ok || v.Cut || len(v.Rows) != 451 || v.Rows[450][1] != "449" {
		t.Fatal(ok, v.Cut, len(v.Rows))
	}
	if _, ok := Whole("notes.txt", r, r.Size()); ok {
		t.Error("a text is not a table")
	}
}
