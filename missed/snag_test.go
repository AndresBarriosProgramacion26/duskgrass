package missed

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

func TestSnags(t *testing.T) {
	p, now := filepath.Join(t.TempDir(), "l.json"), time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	Snag(p, "the clock jumps", now)
	Add(p, "book a table", "Nothing here does that", now)
	later := now.AddDate(0, 0, 90)
	for i := range most + 5 {
		Add(p, fmt.Sprint("thing ", i), "", later)
	}
	Add(p, "The clock jumps", "Nothing here does that", later)
	l, err := List(p, later)
	if err != nil || len(l) != most || !l[0].Snag || l[0].At != later {
		t.Fatalf("%v, %d, %+v", err, len(l), l[0])
	}
	Drop(p, "the clock jumps")
	if l, _ = List(p, later); len(l) != most-1 {
		t.Fatal(len(l))
	}
	Snag(p, "a slow corner", later)
	if l, _ = List(p, later.AddDate(1, 0, 0)); len(l) != 1 || l[0].Asked != "a slow corner" {
		t.Fatalf("%+v", l)
	}
}
