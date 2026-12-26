package draw

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestMark(t *testing.T) {
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, 3, 2))); err != nil {
		t.Fatal(err)
	}
	plain := b.Bytes()
	// as a runner might leave it, with the words asked for after the header
	head := len(pngStart) + 25
	said := append(append(append([]byte{}, plain[:head]...), chunk("tEXt", "parameters\x00a made-up request")...), plain[head:]...)
	path := filepath.Join(t.TempDir(), "p.png")
	os.WriteFile(path, said, 0o644)
	if err := Mark(path); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	if !bytes.Contains(got, []byte("trainedAlgorithmicMedia")) || bytes.Contains(got, []byte("made-up request")) {
		t.Fatal("the note is missing or the words are still there")
	}
	if _, err := png.Decode(bytes.NewReader(got)); err != nil {
		t.Fatal("no longer a picture:", err)
	}
	for _, bad := range [][]byte{[]byte("no picture"), plain[:len(plain)-5]} {
		os.WriteFile(path, bad, 0o644)
		if Mark(path) == nil {
			t.Fatal("took a broken file")
		}
		if after, _ := os.ReadFile(path); !bytes.Equal(after, bad) {
			t.Fatal("changed a file it could not read")
		}
	}
}
