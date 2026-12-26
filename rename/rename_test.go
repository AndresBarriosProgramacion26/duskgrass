package rename

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRename(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"a.txt", "b.txt", "kept.txt"} {
		os.WriteFile(filepath.Join(dir, n), []byte(n), 0o600)
	}
	names := []string{"a.txt", "b.txt"}
	for name, tos := range map[string][]string{
		"over another file": {"kept.txt", "c.txt"}, "a swap": {"b.txt", "a.txt"}, "two alike": {"c.txt", "C.TXT"},
		"outside": {"../c.txt", "d.txt"}, "too few": {"c.txt"}, "not allowed": {"c?.txt", "d.txt"},
	} {
		if Check(dir, names, tos) == nil {
			t.Errorf("%s was allowed", name)
		}
	}
	tos := []string{"A.txt", "Trip 2.txt"}
	if err := Check(dir, names, tos); err != nil {
		t.Fatal(err)
	}
	if err := Do(dir, names, tos); err != nil {
		t.Fatal(err)
	}
	for i, n := range names {
		if !Done(filepath.Join(dir, n), filepath.Join(dir, tos[i])) {
			t.Errorf("%s was not renamed", n)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "kept.txt")); string(b) != "kept.txt" {
		t.Error("another file changed")
	}
}
