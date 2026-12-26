package keep

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func put(t *testing.T, path, text string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(path), 0o700)
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func read(path string) string { b, _ := os.ReadFile(path); return string(b) }

func TestKeepAndBringBack(t *testing.T) {
	root, store := t.TempDir(), t.TempDir()
	dir := filepath.Join(root, "Maker", "Editor")
	put(t, filepath.Join(dir, "settings.json"), "old")
	put(t, filepath.Join(dir, "Cache", "big"), "cache")
	found := Find([]string{root, ""}, "Editor", "Maker")
	if len(found) != 1 || found[0] != dir {
		t.Fatal(found)
	}
	for _, bad := range []string{"", "..", "a/b"} {
		if l := Find([]string{root}, bad, ""); l != nil {
			t.Fatal(bad, l)
		}
	}
	z, size, sum, err := Save(store, found)
	if err != nil || size == 0 || filepath.Base(z) != sum+".zip" {
		t.Fatal(z, err)
	}
	if again, _, _, _ := Save(store, found); again != z {
		t.Fatal("the same settings were kept twice")
	}
	if l, _ := os.ReadDir(store); len(l) != 1 {
		t.Fatal(l)
	}
	put(t, filepath.Join(dir, "settings.json"), "new")
	put(t, filepath.Join(dir, "new-format"), "x")
	if err := Restore(z, found); err != nil {
		t.Fatal(err)
	}
	if read(filepath.Join(dir, "settings.json")) != "old" || read(filepath.Join(dir, "new-format")) != "" || read(filepath.Join(dir, "Cache", "big")) != "" {
		t.Fatal("not as it was")
	}
	if read(filepath.Join(dir+".before-going-back", "settings.json")) != "new" {
		t.Fatal("the newer settings are not set aside")
	}
	if err := Restore(filepath.Join(store, "none.zip"), found); err == nil || read(filepath.Join(dir, "settings.json")) != "old" {
		t.Fatal("a missing copy must change nothing")
	}
}

func TestOldestGoFirst(t *testing.T) {
	dir := t.TempDir()
	for i, n := range []string{"a.zip", "b.zip", "c.zip"} {
		put(t, filepath.Join(dir, n), "12345")
		at := time.Now().Add(time.Duration(i-5) * time.Hour)
		os.Chtimes(filepath.Join(dir, n), at, at)
	}
	Prune(dir, 10)
	l, _ := os.ReadDir(dir)
	if len(l) != 2 || l[0].Name() != "b.zip" {
		t.Fatal(l)
	}
}
