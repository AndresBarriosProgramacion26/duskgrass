package convert

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
)

func TestWords(t *testing.T) {
	for said, want := range map[string]Op{
		"turn these into one PDF":          {Do: "one-pdf"},
		"Please merge these PDFs.":         {Do: "one-pdf"},
		"combine":                          {Do: "one-pdf"},
		"put them all together into a pdf": {Do: "one-pdf"},
		"convert these to jpg":             {Do: "convert", To: "jpg"},
		"make this an mp3":                 {Do: "convert", To: "mp3"},
		"to png":                           {Do: "convert", To: "png"},
		"convert to pdf":                   {Do: "convert", To: "pdf"},
		"save as jpeg":                     {Do: "convert", To: "jpg"},
		"rotate left":                      {Do: "rotate", Turn: 270},
		"rotate this pdf":                  {Do: "rotate", Turn: 90},
		"rotate page 2 upside down":        {Do: "rotate", Pages: "2", Turn: 180},
		"remove page 3":                    {Do: "remove-pages", Pages: "3"},
		"delete pages 2 to 4 and 7":        {Do: "remove-pages", Pages: "2-4,7"},
		"take out pages 1-3":               {Do: "take-pages", Pages: "1-3"},
		"split this pdf":                   {Do: "split"},
		"make this smaller":                {Do: "smaller"},
		"compress these pdfs":              {Do: "smaller"},
		`add text "Draft Only"`:            {Do: "stamp", Text: "Draft Only"},
		"watermark COPY on every page":     {Do: "stamp", Text: "COPY"},
	} {
		if got, err := Parse(said); err != nil || got != want {
			t.Error(said, got, err)
		}
	}
	for _, other := range []string{"delete these files", "open the pdf", "make a folder", "turn the sound down", "remove this program", "what is in these", "make me a sandwich", ""} {
		if op, err := Parse(other); err == nil {
			t.Error("taken:", other, op)
		}
	}
}

func TestPageSpans(t *testing.T) {
	for span, want := range map[string][]int{"2": {2}, "1-3,5": {1, 2, 3, 5}, "4-end": {4, 5, 6}, "3,1,2": {3, 1, 2}, "3-1": {3, 2, 1}} {
		if got, err := Pages(span, 6); err != nil || !slices.Equal(got, want) {
			t.Error(span, got, err)
		}
	}
	for _, bad := range []string{"0", "7", "1-9", "x", ""} {
		if _, err := Pages(bad, 6); err == nil {
			t.Error("taken", bad)
		}
	}
}

func picFile(t *testing.T, dir, name string, w, h int) string {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.NRGBA{uint8(x), uint8(y), 90, 255})
		}
	}
	var b bytes.Buffer
	if strings.HasSuffix(name, ".png") {
		png.Encode(&b, img)
	} else {
		jpeg.Encode(&b, img, nil)
	}
	p := filepath.Join(dir, name)
	os.WriteFile(p, b.Bytes(), 0o644)
	return p
}

// turned adds what a phone writes when it was held upright.
func turned(t *testing.T, file string) {
	b, _ := os.ReadFile(file)
	app1 := []byte{0xff, 0xe1, 0, 34, 'E', 'x', 'i', 'f', 0, 0, 'M', 'M', 0, 42, 0, 0, 0, 8, 0, 1, 0x01, 0x12, 0, 3, 0, 0, 0, 1, 0, 6, 0, 0, 0, 0, 0, 0}
	os.WriteFile(file, slices.Concat(b[:2], app1, b[2:]), 0o644)
}

func run(t *testing.T, e Engines, words string, files ...string) Result {
	t.Helper()
	op, err := Parse(words)
	if err != nil {
		t.Fatal(words, err)
	}
	r, err := Run(context.Background(), e, op, files, func(int64, int64) {})
	if err != nil {
		t.Fatal(words, err)
	}
	return r
}

func pages(t *testing.T, file string) int {
	t.Helper()
	n, err := api.PageCountFile(context.Background(), file)
	if err != nil {
		t.Fatal(file, err)
	}
	return n
}

func TestPDFs(t *testing.T) {
	d := t.TempDir()
	a, b, c := picFile(t, d, "a.jpg", 300, 200), picFile(t, d, "b.png", 100, 200), picFile(t, d, "c.jpg", 300, 200)
	turned(t, c)
	before, _ := os.ReadFile(c)

	one := run(t, Engines{}, "turn these into one PDF", a, b, c).Made[0]
	if filepath.Base(one) != "a and 2 more.pdf" || pages(t, one) != 3 {
		t.Fatal(one, pages(t, one))
	}
	if now, _ := os.ReadFile(c); !bytes.Equal(now, before) {
		t.Error("an original changed")
	}
	dims, err := api.PageDimsFile(context.Background(), one)
	if err != nil || dims[0].Width < dims[0].Height || dims[2].Width > dims[2].Height {
		t.Error("pages lie the wrong way", dims, err)
	}
	two := run(t, Engines{}, "merge these", one, one).Made[0]
	if pages(t, two) != 6 {
		t.Error("joined", pages(t, two))
	}
	if r := run(t, Engines{}, "take out pages 6, 1-2", two); pages(t, r.Made[0]) != 3 {
		t.Error("taken", pages(t, r.Made[0]))
	}
	if r := run(t, Engines{}, "remove page 1", two); pages(t, r.Made[0]) != 5 {
		t.Error("removed", pages(t, r.Made[0]))
	}
	if r := run(t, Engines{}, "rotate left", one); pages(t, r.Made[0]) != 3 {
		t.Error("turned")
	}
	if r := run(t, Engines{}, `add text "Draft"`, one); pages(t, r.Made[0]) != 3 {
		t.Error("stamped")
	}
	run(t, Engines{}, "make this smaller", two)
	split := run(t, Engines{}, "split this pdf", one).Made[0]
	if l, _ := os.ReadDir(split); len(l) != 3 {
		t.Error("split", l)
	}
	l, _ := os.ReadDir(d)
	for _, f := range l {
		if strings.HasPrefix(f.Name(), "Duskgrass is") {
			t.Error("left behind", f.Name())
		}
	}
}

func TestPictures(t *testing.T) {
	d := t.TempDir()
	a := picFile(t, d, "a.jpg", 300, 200)
	turned(t, a)
	r := run(t, Engines{}, "to png", a)
	f, _ := os.Open(r.Made[0])
	defer f.Close()
	got, err := png.DecodeConfig(f)
	if err != nil || got.Width != 200 || got.Height != 300 {
		t.Error("not upright", got, err)
	}
	// nothing is written over
	again := run(t, Engines{}, "to png", a)
	if again.Made[0] == r.Made[0] {
		t.Error("written over")
	}
	// see-through becomes white
	clear := filepath.Join(d, "clear.png")
	var b bytes.Buffer
	png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, 8, 8)))
	os.WriteFile(clear, b.Bytes(), 0o644)
	j, _ := os.Open(run(t, Engines{}, "to jpg", clear).Made[0])
	defer j.Close()
	img, err := jpeg.Decode(j)
	if err != nil {
		t.Fatal(err)
	}
	if r, g, bl, _ := img.At(4, 4).RGBA(); r>>8 < 250 || g>>8 < 250 || bl>>8 < 250 {
		t.Error("not white", r>>8, g>>8, bl>>8)
	}
}

func TestProfileIsKept(t *testing.T) {
	profile := bytes.Repeat([]byte("colour"), 20000) // large enough for two parts in a JPEG
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for _, to := range []string{"jpg", "png"} {
		var b bytes.Buffer
		if err := (picture{Image: img, profile: profile}).write(&b, to); err != nil {
			t.Fatal(err)
		}
		if _, _, err := image.Decode(bytes.NewReader(b.Bytes())); err != nil {
			t.Fatal(to, err)
		}
		if to == "jpg" {
			if _, got := exif(b.Bytes()); !bytes.Equal(got, profile) {
				t.Error("profile lost", len(got))
			}
		} else if !bytes.Contains(b.Bytes(), []byte("iCCP")) {
			t.Error("no profile in the png")
		}
	}
}

func TestRefusals(t *testing.T) {
	d := t.TempDir()
	a := picFile(t, d, "a.jpg", 30, 20)
	bad := filepath.Join(d, "bad.pdf")
	os.WriteFile(bad, []byte("%PDF-1.7 nothing"), 0o644)
	exe := filepath.Join(d, "x.exe")
	os.WriteFile(exe, []byte("MZ"), 0o644)
	doc := filepath.Join(d, "x.docx")
	os.WriteFile(doc, []byte("PK"), 0o644)
	for words, files := range map[string][]string{
		"split": {bad}, "to mp3": {a}, "to webp": {a}, "one pdf": {a, exe}, "merge these": {doc, a}, "to jpg": {a},
	} {
		op, _ := Parse(words)
		if r, err := Run(context.Background(), Engines{}, op, files, func(int64, int64) {}); err == nil {
			t.Error(words, "was done", r)
		}
	}
	if l, _ := os.ReadDir(d); len(l) != 4 {
		t.Error("left behind", l)
	}
}

// With the real engines, where this machine has them.
func TestEngines(t *testing.T) {
	d := t.TempDir()
	e := Engines{}
	e.FFmpeg, _ = exec.LookPath("ffmpeg")
	e.Office, _ = exec.LookPath("soffice")
	if e.FFmpeg != "" {
		video := filepath.Join(d, "clip.mkv")
		if out, err := exec.Command(e.FFmpeg, "-f", "lavfi", "-i", "testsrc=size=160x120:rate=10", "-f", "lavfi", "-i", "sine", "-t", "2", "-shortest", video).CombinedOutput(); err != nil {
			t.Fatal(string(out))
		}
		for _, to := range []string{"mp4", "mp3", "wav", "gif", "m4a", "flac", "webm"} {
			r := run(t, e, "to "+to, video)
			if i, err := os.Stat(r.Made[0]); err != nil || i.Size() == 0 {
				t.Error(to, err)
			}
		}
		run(t, e, "to webp", picFile(t, d, "p.jpg", 64, 48))
	}
	if e.Office != "" {
		text := filepath.Join(d, "letter of mine.txt")
		os.WriteFile(text, []byte("Hello\n"), 0o644)
		r := run(t, e, "one pdf", text, picFile(t, d, "q.jpg", 64, 48))
		if pages(t, r.Made[0]) != 2 {
			t.Error("pages", pages(t, r.Made[0]))
		}
	}
}
