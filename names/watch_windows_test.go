package names

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Windows says what is new, and the next search has it.
func TestWatch(t *testing.T) {
	root := t.TempDir()
	var f Finder
	f.Search([]string{root}, "anything", 1)
	if !f.watched[key(root)] {
		t.Fatal("the folder is not watched")
	}
	os.WriteFile(filepath.Join(root, "Glass order é.pdf"), nil, 0o600)
	for i := 0; i < 50; i++ {
		if l, _ := f.Search([]string{root}, "glass order", 5); len(l) == 1 {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("not found")
}
