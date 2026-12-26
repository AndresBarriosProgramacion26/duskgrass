package history

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestHistory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "history")
	nov := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	a, _ := Add(dir, Event{At: nov, Kind: "program", Key: "A", From: "1", To: "2"})
	Add(dir, Event{At: nov.Add(time.Hour), Kind: "program", Key: "B", NoWay: "no"})
	f, _ := os.OpenFile(filepath.Join(dir, "2026-11.jsonl"), os.O_APPEND|os.O_WRONLY, 0o600)
	f.WriteString(`{"id":"cut`)
	f.Close()
	Add(dir, Event{At: nov.AddDate(0, 0, 2), Kind: "program", Key: "C", From: "1", To: "2"})
	l := Read(dir)
	if len(l) != 3 || l[0].Key != "C" || len(months(dir)) != 2 {
		t.Fatal(l)
	}
	if o := Open(l); len(o) != 2 || o[1].ID != a {
		t.Fatal(o)
	}
	Add(dir, Event{At: nov.AddDate(0, 0, 3), Kind: "program", Key: "A", Undoes: a})
	if o := Open(Read(dir)); len(o) != 1 || o[0].Key != "C" {
		t.Fatal(o)
	}
	if err := Clear(dir); err != nil || len(Read(dir)) != 0 {
		t.Fatal(err)
	}
}
