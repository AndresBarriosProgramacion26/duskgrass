package convert

import (
	"context"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOwnWords(t *testing.T) {
	for said, want := range map[string]Op{
		"lock this pdf":                 {Do: "lock"},
		"password protect these":        {Do: "lock"},
		"add a password to this":        {Do: "lock"},
		"unlock this pdf":               {Do: "unlock"},
		"remove the password":           {Do: "unlock"},
		"this is my signature":          {Do: "signature"},
		"forget my signature":           {Do: "forget-signature"},
		"sign this":                     {Do: "sign", Corner: "br"},
		"sign page 2":                   {Do: "sign", Corner: "br", Pages: "2"},
		"sign this pdf on every page":   {Do: "sign", Corner: "br", Pages: "1-end"},
		"sign this at the bottom left":  {Do: "sign", Corner: "bl"},
		"sign page 3 at the top centre": {Do: "sign", Corner: "tc", Pages: "3"},
		"add my signature to this pdf":  {Do: "sign", Corner: "br"},
		"convert these to jpg":          {Do: "convert", To: "jpg"},
		"remove page 2":                 {Do: "remove-pages", Pages: "2"},
	} {
		if got, err := Parse(said); err != nil || got != want {
			t.Error(said, got, err)
		}
	}
	// a password is never taken from the words
	for _, other := range []string{"sign", "sign out", "lock", "lock my pc", "lock this with password hunter2", "unlock achievements", "delete this"} {
		if op, err := Parse(other); err == nil {
			t.Error("taken:", other, op)
		}
	}
}

func fails(e Engines, op Op, files ...string) string {
	_, err := Run(context.Background(), e, op, files, func(int64, int64) {})
	if err == nil {
		return ""
	}
	return err.Error()
}

func picturePNG(t *testing.T, file string, img image.Image) string {
	t.Helper()
	f, err := os.Create(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	return file
}

func TestLockAndSign(t *testing.T) {
	d := t.TempDir()
	white := image.NewRGBA(image.Rect(0, 0, 600, 800))
	draw.Draw(white, white.Rect, image.White, image.Point{}, draw.Src)
	one := run(t, Engines{}, "one pdf", picturePNG(t, filepath.Join(d, "a.png"), white), picturePNG(t, filepath.Join(d, "b.png"), white)).Made[0]
	before, _ := os.ReadFile(one)

	if said := fails(Engines{}, Op{Do: "lock"}, one); !strings.Contains(said, "password") {
		t.Fatal("locked without one:", said)
	}
	r, err := Run(context.Background(), Engines{}, Op{Do: "lock", Secret: "open sesame ö"}, []string{one}, func(int64, int64) {})
	if err != nil {
		t.Fatal(err)
	}
	locked := r.Made[0]
	if said := fails(Engines{}, Op{Do: "rotate", Turn: 90}, locked); !strings.Contains(said, "Unlock it first") {
		t.Error("a locked one was read:", said)
	}
	if said := fails(Engines{}, Op{Do: "unlock", Secret: "open says me"}, locked); !strings.Contains(said, "does not open") || strings.Contains(said, "says me") {
		t.Error("wrong password:", said)
	}
	if said := fails(Engines{}, Op{Do: "unlock", Secret: "x"}, one); !strings.Contains(said, "no password") {
		t.Error("unlocked an open one:", said)
	}
	if said := fails(Engines{}, Op{Do: "lock", Secret: "x"}, locked); !strings.Contains(said, "already") {
		t.Error("locked twice:", said)
	}
	r, err = Run(context.Background(), Engines{}, Op{Do: "unlock", Secret: "open sesame ö"}, []string{locked}, func(int64, int64) {})
	if err != nil || pages(t, r.Made[0]) != 2 || !strings.HasSuffix(r.Made[0], "unlocked.pdf") {
		t.Fatal(r, err)
	}
	if after, _ := os.ReadFile(one); string(after) != string(before) {
		t.Error("the original changed")
	}

	e := Engines{Signature: filepath.Join(d, "kept", "signature.png")}
	op, _ := Parse("sign this")
	if said := fails(e, op, one); !strings.Contains(said, "signature yet") {
		t.Fatal(said)
	}
	// a photo of a signature: blue writing on paper that is not quite white
	photo := image.NewRGBA(image.Rect(0, 0, 900, 600))
	draw.Draw(photo, photo.Rect, image.NewUniform(color.RGBA{205, 200, 190, 255}), image.Point{}, draw.Src)
	for x := 200; x < 700; x++ {
		for k := 0; k < 9; k++ {
			photo.Set(x, 300+(x/40%2*2-1)*(x%40)+k, color.RGBA{20, 30, 110, 255})
		}
	}
	if said := fails(e, Op{Do: "signature"}, picturePNG(t, filepath.Join(d, "plain.png"), white)); !strings.Contains(said, "doesn't look like") {
		t.Error("blank paper kept:", said)
	}
	run(t, e, "this is my signature", picturePNG(t, filepath.Join(d, "mine.png"), photo))
	f, err := os.Open(e.Signature)
	if err != nil {
		t.Fatal(err)
	}
	kept, _ := png.Decode(f)
	f.Close()
	if b := kept.Bounds(); b.Dx() < 480 || b.Dx() > 520 || b.Dy() > 110 {
		t.Error("not trimmed to the writing:", b)
	}
	if _, _, _, a := kept.At(kept.Bounds().Dx()/2, 0).RGBA(); a != 0 && kept.Bounds().Dy() > 60 {
		if _, _, _, corner := kept.At(0, kept.Bounds().Dy()-1).RGBA(); corner != 0 {
			t.Error("the paper is still there")
		}
	}
	signed := run(t, e, "sign this", one).Made[0]
	all := run(t, e, "sign this on every page at the top left", one).Made[0]
	if pages(t, signed) != 2 || pages(t, all) != 2 {
		t.Error("pages")
	}
	if said := fails(e, Op{Do: "sign", Corner: "br", Pages: "7"}, one); !strings.Contains(said, "2 pages") {
		t.Error(said)
	}
	if out := os.Getenv("LOOK"); out != "" {
		b, _ := os.ReadFile(signed)
		os.WriteFile(out, b, 0o644)
	}
}

func TestIPhonePhoto(t *testing.T) {
	d := t.TempDir()
	b, err := os.ReadFile("testdata/two.heic") // left half red, right half blue
	if err != nil {
		t.Fatal(err)
	}
	photo := filepath.Join(d, "IMG_0001.HEIC")
	os.WriteFile(photo, b, 0o644)
	made := run(t, Engines{}, "to jpg", photo).Made[0]
	f, _ := os.Open(made)
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil || img.Bounds().Dx() != 320 || img.Bounds().Dy() != 200 {
		t.Fatal(made, err)
	}
	if r, _, blue, _ := img.At(40, 100).RGBA(); r>>8 < 180 || blue>>8 > 80 {
		t.Error("left is not red")
	}
	if r, _, blue, _ := img.At(280, 100).RGBA(); r>>8 > 80 || blue>>8 < 180 {
		t.Error("right is not blue")
	}
	if w, h := dims(t, run(t, Engines{}, "resize to 50%", photo).Made[0]); w != 160 || h != 100 {
		t.Error(w, h)
	}
	run(t, Engines{}, "one pdf", photo, made)
	os.WriteFile(filepath.Join(d, "broken.heic"), b[:len(b)/2], 0o644)
	if said := fails(Engines{}, Op{Do: "convert", To: "jpg"}, filepath.Join(d, "broken.heic")); said == "" {
		t.Error("half a file converted")
	}
}
