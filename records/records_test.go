package records

import (
	"path/filepath"
	"testing"
	"time"
)

func TestLists(t *testing.T) {
	now := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	b := &Book{Path: filepath.Join(t.TempDir(), "l.jsonl")}
	b.Make("shops")
	b.Make("warranties")
	name, f, err := Words("Laptop, ends 1 March, from Harbor Electronics, price: 45,000", now)
	if err != nil || name != "Laptop" || f["ends"] != "2027-03-01" || f["from"] != "Harbor Electronics" || f["price"] != "45,000" {
		t.Fatal(name, f, err)
	}
	b.Put(Record{"warranties", name, f})
	b.Put(Record{"shops", "Harbor Electronics", map[string]string{"phone": "12345"}})
	a, _ := b.Read()
	if l, ok := a.List("my warranty"); !ok || l != "warranties" {
		t.Error("plural")
	}
	if got := a.Linked("harbor electronics"); len(got) != 1 || got[0].Name != "Laptop" {
		t.Error("linked", got)
	}
	if len(a.Links()) != 1 {
		t.Error(a.Links())
	}
	if c := a.Coming(now, 90); len(c) != 1 || c[0].Field != "ends" {
		t.Error("coming", c)
	}
	b.Put(Record{"warranties", "laptop", map[string]string{"ends": "2028-01-01"}})
	a, _ = b.Read()
	if len(a.In("warranties")) != 1 || a.In("warranties")[0].Fields["ends"] != "2028-01-01" || a.In("warranties")[0].Fields["price"] == "" {
		t.Error("change", a.Records)
	}
	b.Drop("warranties", "Laptop")
	b.Undo()
	b.Undo() // the change, too
	a, _ = b.Read()
	if len(a.In("warranties")) != 1 || a.In("warranties")[0].Fields["ends"] != "2027-03-01" {
		t.Error("undo", a.Records)
	}
	b.DropList("shops")
	a, _ = b.Read()
	if len(a.Lists) != 1 || len(a.Records) != 1 {
		t.Error("droplist", a)
	}
}
