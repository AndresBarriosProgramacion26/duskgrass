package audit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAChangeShows(t *testing.T) {
	now := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)
	fresh := func() (*Log, []string) {
		l := &Log{Path: filepath.Join(t.TempDir(), "ai.log")}
		if _, whole := l.Read(); !whole {
			t.Fatal("no list yet is whole")
		}
		for _, w := range []string{"app", "web", "lock"} {
			if err := l.Add("Example AI", w, "done", now); err != nil {
				t.Fatal(err)
			}
		}
		b, err := os.ReadFile(l.Path)
		if err != nil {
			t.Fatal(err)
		}
		return l, strings.SplitAfter(string(b), "\n")[:3]
	}
	l, _ := fresh()
	if list, whole := l.Read(); !whole || len(list) != 3 {
		t.Fatal(list, whole)
	}
	for name, change := range map[string]func([]string) []string{
		"a line edited":    func(x []string) []string { x[1] = strings.Replace(x[1], `"web"`, `"app"`, 1); return x },
		"a line taken out": func(x []string) []string { return []string{x[0], x[2]} },
		"the end cut off":  func(x []string) []string { return x[:2] },
		"lines moved":      func(x []string) []string { return []string{x[1], x[0], x[2]} },
		"all emptied":      func([]string) []string { return nil },
	} {
		l, x := fresh()
		os.WriteFile(l.Path, []byte(strings.Join(change(x), "")), 0o600)
		if _, whole := l.Read(); whole {
			t.Error(name, "does not show")
		}
	}
	l, _ = fresh()
	os.Remove(l.Path)
	if _, whole := l.Read(); whole {
		t.Error("a removed list does not show")
	}
	l.Add("Example AI", "app", "done", now)
	if _, whole := l.Read(); whole {
		t.Error("writing more hides the break")
	}
	if err := l.Clear(); err != nil {
		t.Fatal(err)
	}
	if _, whole := l.Read(); !whole {
		t.Error("cleared by the person")
	}
}

func TestOlderPartIsPutAway(t *testing.T) {
	l := &Log{Path: filepath.Join(t.TempDir(), "ai.log")}
	who := strings.Repeat("x", 40<<10)
	for range 40 {
		if err := l.Add(who, "app", "done", time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	list, whole := l.Read()
	if !whole || len(list) >= 40 {
		t.Fatal(len(list), whole)
	}
	if _, err := os.Stat(l.Path + ".old"); err != nil {
		t.Fatal(err)
	}
}
