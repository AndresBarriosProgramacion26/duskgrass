package hearkit

import (
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

func packed(s string) *fstest.MapFile {
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	z.Write([]byte(s))
	z.Close()
	return &fstest.MapFile{Data: b.Bytes()}
}

func TestUnpack(t *testing.T) {
	kit := fstest.MapFS{"files/README.txt": {Data: []byte("x")}, "files/" + Engine + ".gz": packed("engine"), "files/a.dll.gz": packed("library")}
	if !has(kit) || has(fstest.MapFS{"files/README.txt": {}}) {
		t.Fatal("has")
	}
	dir := filepath.Join(t.TempDir(), "hear")
	for _, before := range []string{"", "changed by somebody"} {
		if before != "" {
			os.WriteFile(filepath.Join(dir, Engine), []byte(before), 0o700)
		}
		if err := unpack(kit, dir); err != nil {
			t.Fatal(err)
		}
		for name, want := range map[string]string{Engine: "engine", "a.dll": "library"} {
			if got, _ := os.ReadFile(filepath.Join(dir, name)); string(got) != want {
				t.Errorf("%s is %q", name, got)
			}
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "README.txt")); err == nil {
		t.Error("the note was unpacked too")
	}
}
