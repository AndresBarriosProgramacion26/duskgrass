package handoff

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHead(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.txt")
	os.WriteFile(p, []byte("abcdef"), 0o600)
	d := &Desk{Dir: t.TempDir()}
	files, err := d.Files([]string{p})
	if err != nil {
		t.Fatal(err)
	}
	if got := string(files[0].Head(4)); got != "abcd" {
		t.Fatal(got)
	}
}
