package space

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestScan(t *testing.T) {
	root := t.TempDir()
	put := func(name string, n int) {
		p := filepath.Join(root, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(p), 0o700)
		if err := os.WriteFile(p, make([]byte, n), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	put("big/deep/er/a.bin", 5000)
	put("big/b.bin", 1000)
	put("small/c.txt", 10)
	put("own.bin", 2000)
	other := t.TempDir()
	os.WriteFile(filepath.Join(other, "not-mine"), make([]byte, 9999), 0o600)
	os.Symlink(other, filepath.Join(root, "link")) // not allowed everywhere; the test holds either way

	s := Start(root)
	defer s.Stop()
	var v View
	for i := 0; !v.Done; i++ {
		if i > 500 {
			t.Fatal("never done")
		}
		time.Sleep(10 * time.Millisecond)
		v, _ = s.View(root)
	}
	want := []Item{{"big", 6000, true}, {"own.bin", 2000, false}, {"small", 10, true}}
	if v.Size != 8010 || v.Files != 4 || len(v.Items) != len(want) {
		t.Fatalf("%+v", v)
	}
	for i, w := range want {
		if v.Items[i] != w {
			t.Errorf("line %d: %+v, want %+v", i, v.Items[i], w)
		}
	}
	if d, ok := s.View(filepath.Join(root, "big", "deep")); !ok || d.Size != 5000 || len(d.Items) != 1 {
		t.Errorf("deeper: %+v %v", d, ok)
	}
	for _, p := range []string{filepath.Dir(root), other, filepath.Join(root, "none"), filepath.Join(root, "link")} {
		if _, ok := s.View(p); ok {
			t.Errorf("%s is not part of the reading", p)
		}
	}
}
