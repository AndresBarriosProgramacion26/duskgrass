package missed

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTheListKeeps30Days(t *testing.T) {
	path, now := filepath.Join(t.TempDir(), "me", "couldnt.json"), time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	for _, a := range []struct {
		words string
		ago   int
	}{{"print this", 40}, {"Send the mail", 2}, {"book a table", 1}, {"send the mail", 0}, {"  ", 0}} {
		if err := Add(path, a.words, "why", now.AddDate(0, 0, -a.ago)); err != nil {
			t.Fatal(err)
		}
	}
	l, err := List(path, now)
	if err != nil || len(l) != 2 || l[0].Asked != "send the mail" || l[1].Asked != "book a table" {
		t.Fatalf("%v %v", l, err)
	}
	if l, _ := List(path, now.AddDate(0, 0, 31)); len(l) != 0 {
		t.Fatal(l)
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("old words stayed on the disk")
	}
}

func TestLongAndDamaged(t *testing.T) {
	path, now := filepath.Join(t.TempDir(), "couldnt.json"), time.Now()
	for i := range most + 5 {
		if err := Add(path, strings.Repeat("é", longest)+string(rune('a'+i%26))+strings.Repeat("x", i), "", now); err != nil {
			t.Fatal(err)
		}
	}
	l, _ := List(path, now)
	if len(l) != 1 || len([]rune(l[0].Asked)) != longest {
		t.Fatal(len(l))
	}
	for i := range most + 5 {
		Add(path, "request "+strings.Repeat("x", i), "", now)
	}
	if l, _ := List(path, now); len(l) != most {
		t.Fatal(len(l))
	}
	os.WriteFile(path, []byte("{"), 0o600)
	if Add(path, "x", "", now) == nil {
		t.Fatal("wrote over a damaged list")
	}
	if Clear(path) != nil {
		t.Fatal("a damaged list can't be cleared")
	}
	if l, err := List(path, now); err != nil || len(l) != 0 {
		t.Fatal(l, err)
	}
}
