package changes

import (
	"path/filepath"
	"testing"
	"time"
)

func TestForget(t *testing.T) {
	path, now := filepath.Join(t.TempDir(), "changes.json"), time.Now()
	Look(path, now, []Item{{"driver", "g", "Graphics", "1", "", ""}})
	if l, _ := Look(path, now, []Item{{"driver", "g", "Graphics", "2", "", ""}}); len(l) != 1 {
		t.Fatal(l)
	}
	if err := Forget(path); err != nil {
		t.Fatal(err)
	}
	if l, err := Look(path, now, []Item{{"driver", "g", "Graphics", "3", "", ""}}); err != nil || len(l) != 0 {
		t.Fatal("the next look is a new start:", l, err)
	}
	if Forget(filepath.Join(t.TempDir(), "none")) != nil {
		t.Fatal("forgetting nothing")
	}
}
