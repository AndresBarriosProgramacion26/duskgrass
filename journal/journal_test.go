package journal

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAfterHalfALine(t *testing.T) {
	p := filepath.Join(t.TempDir(), "j.jsonl")
	os.WriteFile(p, []byte("{\"a\":1}\n{\"a\""), 0o600)
	for _, l := range []string{`{"b":2}`, `{"c":3}`} {
		f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_RDWR, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		if err := Append(f, []byte(l)); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
	if b, _ := os.ReadFile(p); string(b) != "{\"a\":1}\n{\"a\"\n{\"b\":2}\n{\"c\":3}\n" {
		t.Errorf("%q", b)
	}
}
