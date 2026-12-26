package flow

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestClear(t *testing.T) {
	b := &Book{Path: filepath.Join(t.TempDir(), "flow.json")}
	if err := b.Clear(); err != nil {
		t.Fatal("clearing nothing:", err)
	}
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	if err := b.Add(Reminder{Text: "tea"}, now); err != nil {
		t.Fatal(err)
	}
	if err := b.Clear(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(b.Path); !os.IsNotExist(err) {
		t.Fatal("the file is still there")
	}
	if len(b.Reminders) != 0 {
		t.Fatal("still remembered")
	}
}
