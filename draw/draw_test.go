package draw

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"field/fetch"
)

func TestGet(t *testing.T) {
	var z bytes.Buffer
	w := zip.NewWriter(&z)
	for _, n := range []string{"sd-cli.exe", "../../escaped.dll"} {
		f, _ := w.Create(n)
		f.Write([]byte("program"))
	}
	w.Close()
	served := map[string][]byte{"/r.zip": z.Bytes(), "/m.gguf": []byte("model"), "/bad": []byte("other")}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(served[r.URL.Path]) }))
	defer s.Close()
	file := func(name, path, holds string) File {
		sum := sha256.Sum256([]byte(holds))
		return File{name, s.URL + path, hex.EncodeToString(sum[:]), int64(len(holds))}
	}
	dir := filepath.Join(t.TempDir(), "picture")
	m := &fetch.Manager{Dir: dir, State: filepath.Join(t.TempDir(), "state.json")}
	good := []File{file("runner.zip", "/r.zip", z.String()), file("picture.gguf", "/m.gguf", "model")}
	if err := Get(context.Background(), m, good, func(int64, int64) {}); err != nil {
		t.Fatal(err)
	}
	if l, size := Missing(dir, good); len(l) != 0 || size != 0 {
		t.Error("still missing", l)
	}
	if _, err := os.Stat(filepath.Join(dir, "runner", "escaped.dll")); err != nil {
		t.Error("a file of the runner is not in its folder", err)
	}
	bad := []File{file("words.gguf", "/bad", "words")}
	if err := Get(context.Background(), m, bad, func(int64, int64) {}); err != ErrWrong {
		t.Error("a wrong download was taken:", err)
	}
	left, _ := filepath.Glob(filepath.Join(dir, "*"))
	if len(left) != 2 {
		t.Error("left behind", left)
	}
}

func TestName(t *testing.T) {
	for words, want := range map[string]string{"a logo: grass, at dusk!": "a logo grass at dusk", `..\..\x`: "x", "***": "Picture"} {
		if got := Name(words); got != want {
			t.Error(words, "gave", got)
		}
	}
}
