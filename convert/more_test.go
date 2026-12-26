package convert

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
)

func TestMoreWords(t *testing.T) {
	for said, want := range map[string]Op{
		"read the text":                        {Do: "read"},
		"Get the text from my last screenshot": {Do: "read"},
		"what does this say?":                  {Do: "read"},
		"read this screenshot":                 {Do: "read"},
		"ocr these":                            {Do: "read"},
		"make this searchable":                 {Do: "searchable"},
		"make this pdf searchable":             {Do: "searchable"},
		"resize to 50%":                        {Do: "resize", Percent: 50},
		"resize these photos to half size":     {Do: "resize", Percent: 50},
		"halve these":                          {Do: "resize", Percent: 50},
		"resize to 1920 wide":                  {Do: "resize", Width: 1920},
		"make these 720 px tall":               {Do: "resize", Height: 720},
		"make this video 720p":                 {Do: "resize", Short: 720},
		"resize this to 1280x720":              {Do: "resize", Width: 1280, Height: 720},
		"resize these to 1600":                 {Do: "resize", Long: 1600},
		"compress this video to 25 MB":         {Do: "smaller", MaxKB: 25600},
		"make these smaller than 2mb":          {Do: "smaller", MaxKB: 2048},
		"shrink it under 0.5 mb":               {Do: "smaller", MaxKB: 512},
		"make these videos smaller":            {Do: "smaller"},
		"compress these photos":                {Do: "smaller"},
	} {
		if got, err := Parse(said); err != nil || got != want {
			t.Error(said, got, err)
		}
	}
	for _, other := range []string{"read my mail", "read me the news", "get the milk", "make this louder", "resize the window", "shrink the taskbar"} {
		if op, err := Parse(other); err == nil {
			t.Error("taken:", other, op)
		}
	}
}

func noisy(t *testing.T, dir, name string, w, h int) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	r := rand.New(rand.NewSource(1))
	for i := range img.Pix {
		img.Pix[i] = uint8(r.Intn(256)) | 3
		if i%4 == 3 {
			img.Pix[i] = 255
		}
	}
	var b bytes.Buffer
	jpeg.Encode(&b, img, &jpeg.Options{Quality: 100})
	p := filepath.Join(dir, name)
	os.WriteFile(p, b.Bytes(), 0o644)
	return p
}

func dims(t *testing.T, file string) (int, int) {
	t.Helper()
	f, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	c, _, err := image.DecodeConfig(f)
	if err != nil {
		t.Fatal(file, err)
	}
	return c.Width, c.Height
}

func TestSmallerPictures(t *testing.T) {
	d := t.TempDir()
	a := noisy(t, d, "a.jpg", 3000, 2000)
	for words, want := range map[string][2]int{"resize to 50%": {1500, 1000}, "resize to 900 wide": {900, 600}, "resize to 500 tall": {750, 500}, "make this 720p": {1080, 720}, "resize these to 600": {600, 400}, "resize this to 800x800": {800, 533}} {
		if w, h := dims(t, run(t, Engines{}, words, a).Made[0]); w != want[0] || h != want[1] {
			t.Error(words, w, h)
		}
	}
	small := run(t, Engines{}, "make this smaller", a).Made[0]
	if w, _ := dims(t, small); w != 2560 || size(small) >= size(a)*9/10 {
		t.Error("not smaller", w, size(small), size(a))
	}
	under := run(t, Engines{}, "make this smaller than 0.2 mb", a).Made[0]
	if size(under) > 205<<10 {
		t.Error("too large", size(under))
	}
	op, _ := Parse("resize to 4000 wide")
	if r, err := Run(context.Background(), Engines{}, op, []string{a}, func(int64, int64) {}); err == nil {
		t.Error("made larger", r)
	}
}

func TestSmallerVideos(t *testing.T) {
	ff, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("no ffmpeg")
	}
	d := t.TempDir()
	v := filepath.Join(d, "clip.mkv")
	if out, err := exec.Command(ff, "-f", "lavfi", "-i", "testsrc2=size=1920x1080:rate=30", "-f", "lavfi", "-i", "sine", "-t", "6", "-shortest", "-c:v", "libx264", "-crf", "12", v).CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
	e := Engines{FFmpeg: ff}
	m := &maker{ctx: context.Background(), e: e}
	size720 := run(t, e, "make this video 720p", v).Made[0]
	if w, h, _, err := m.probe(size720); err != nil || w != 1280 || h != 720 || filepath.Ext(size720) != ".mkv" {
		t.Error("720p", w, h, err, size720)
	}
	half := run(t, e, "resize to 50%", v).Made[0]
	if w, h, _, _ := m.probe(half); w != 960 || h != 540 {
		t.Error("half", w, h)
	}
	wide := run(t, e, "resize to 640 wide", v).Made[0]
	if w, h, _, _ := m.probe(wide); w != 640 || h != 360 {
		t.Error("wide", w, h)
	}
	if s := run(t, e, "make this smaller", v).Made[0]; size(s) >= size(v)*9/10 {
		t.Error("not smaller", size(s), size(v))
	}
	if s := run(t, e, "compress this video to 1 mb", v).Made[0]; size(s) > 1<<20 {
		t.Error("over", size(s))
	}
}

// page draws lines of words large enough to be read.
func page(t *testing.T, file string, dark bool, lines ...string) {
	t.Helper()
	small := image.NewRGBA(image.Rect(0, 0, 300, 424))
	back, ink := color.Color(color.White), color.Color(color.Black)
	if dark {
		back, ink = color.RGBA{20, 20, 24, 255}, color.RGBA{230, 230, 230, 255}
	}
	draw.Draw(small, small.Rect, image.NewUniform(back), image.Point{}, draw.Src)
	d := &font.Drawer{Dst: small, Src: image.NewUniform(ink), Face: basicfont.Face7x13}
	for i, l := range lines {
		d.Dot = fixed.P(20, 40+i*22)
		d.DrawString(l)
	}
	var b bytes.Buffer
	if strings.HasSuffix(file, ".png") {
		(picture{Image: scaled(small, 600, 848)}).write(&b, "png")
	} else {
		(picture{Image: scaled(small, 1200, 1696)}).write(&b, "jpg")
	}
	os.WriteFile(file, b.Bytes(), 0o644)
}

func TestReading(t *testing.T) {
	tess, err := exec.LookPath("tesseract")
	if err != nil {
		t.Skip("no tesseract")
	}
	e := Engines{Tesseract: tess}
	d := filepath.Join(t.TempDir(), "ගිණුම් été") // letters that Tesseract on Windows can't open by path
	if err := os.Mkdir(d, 0o755); err != nil {
		t.Fatal(err)
	}
	scanned := filepath.Join(d, "scan one.jpg")
	page(t, scanned, false, "Invoice number 4821", "Please pay before Friday")
	screen := filepath.Join(d, "screen.png")
	page(t, screen, true, "Meeting moved to Tuesday")
	text := func(file string) string { b, _ := os.ReadFile(file); return string(b) }

	r := run(t, e, "read the text", scanned, screen)
	if len(r.Made) != 2 || !strings.Contains(text(r.Made[0]), "4821") || !strings.Contains(text(r.Made[1]), "Tuesday") {
		t.Fatal(r, text(r.Made[0]), text(r.Made[1]))
	}
	// a scanned PDF, and the same one turned on its side
	pdf := run(t, e, "one pdf", scanned, screen).Made[0]
	for _, f := range []string{pdf, run(t, e, "rotate right", pdf).Made[0]} {
		r := run(t, e, "read the text", f)
		if got := text(r.Made[0]); !strings.Contains(got, "Friday") || !strings.Contains(got, "Tuesday") {
			t.Error(filepath.Base(f), r.Note, got)
		}
	}
	s := run(t, e, "make this searchable", pdf).Made[0]
	if pages(t, s) != 2 {
		t.Error("pages", pages(t, s))
	}
	both := run(t, e, "make these searchable", scanned, screen).Made[0]
	if pages(t, both) != 2 {
		t.Error("pages", pages(t, both))
	}
	if pt, err := exec.LookPath("pdftotext"); err == nil {
		if out, _ := exec.Command(pt, s, "-").Output(); !strings.Contains(string(out), "4821") {
			t.Error("not searchable", string(out))
		}
	}
	blank := filepath.Join(d, "blank.png")
	page(t, blank, false)
	op, _ := Parse("read this")
	if r, err := Run(context.Background(), e, op, []string{blank}, func(int64, int64) {}); err == nil {
		t.Error("words in a blank page", r)
	}
	if _, err := Run(context.Background(), Engines{}, op, []string{scanned}, func(int64, int64) {}); err != needTesseract {
		t.Error(err)
	}
}
