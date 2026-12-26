package convert

import (
	"archive/zip"
	"bytes"
	"context"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func put(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestModels(t *testing.T) {
	d := t.TempDir()
	// a cube of side 10, as six faces of four corners
	cube := put(t, d, "cube.obj", []byte("v 0 0 0\nv 10 0 0\nv 10 10 0\nv 0 10 0\nv 0 0 10\nv 10 0 10\nv 10 10 10\nv 0 10 10\nf 1 4 3 2\nf 5 6 7 8\nf 1 2 6 5\nf 2 3 7 6\nf 3 4 8 7\nf 4 1 5 8\n"))
	count := func(file string) int {
		tr, err := readModel(file)
		if err != nil {
			t.Fatal(err)
		}
		return len(tr)
	}
	stl := run(t, Engines{}, "to stl", cube).Made[0]
	mf := run(t, Engines{}, "to 3mf", stl).Made[0]
	obj := run(t, Engines{}, "to obj", mf).Made[0]
	if count(cube) != 12 || count(stl) != 12 || count(mf) != 12 || count(obj) != 12 {
		t.Fatal(count(cube), count(stl), count(mf), count(obj))
	}
	img, size, err := renderModel(mf, 400, 300)
	if err != nil || size != [3]float32{10, 10, 10} {
		t.Fatal(size, err)
	}
	if _, _, _, a := img.At(200, 150).RGBA(); a == 0 {
		t.Error("nothing drawn in the middle")
	}
	if _, _, _, a := img.At(5, 5).RGBA(); a != 0 {
		t.Error("the corner is not empty")
	}
	if w, h := dims(t, run(t, Engines{}, "to png", cube).Made[0]); w != 1600 || h != 1200 {
		t.Error(w, h)
	}
	if b, kind, err := Preview(stl); err != nil || kind != "image/png" || len(b) < 100 {
		t.Error(kind, err)
	}
	for name, bad := range map[string]string{
		"a.obj": "v 1 2 3\nf 1 2 3\n", "b.obj": "v nan 0 0\n", "c.stl": "solid x\nvertex 1 2\n", "d.3mf": "PK\x03\x04", "e.stl": strings.Repeat("\xff", 200),
	} {
		if _, err := readModel(put(t, d, name, []byte(bad))); err == nil {
			t.Error("read", name)
		}
	}
	// an object that holds itself must end
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	w, _ := z.Create("3D/3dmodel.model")
	w.Write([]byte(`<model><resources><object id="1"><components><component objectid="1"/><component objectid="1"/></components></object></resources><build><item objectid="1"/></build></model>`))
	z.Close()
	if _, err := readModel(put(t, d, "loop.3mf", b.Bytes())); err == nil {
		t.Error("a model inside itself")
	}
}

func TestSubtitles(t *testing.T) {
	d := t.TempDir()
	srt := put(t, d, "film.srt", []byte("\ufeff1\r\n00:00:01,000 --> 00:00:02,500\r\nHello\r\n\r\n2\r\n00:01:00,000 --> 00:01:01,000\r\nTwo\r\nlines\r\n"))
	vtt := run(t, Engines{}, "to vtt", srt).Made[0]
	got, _ := os.ReadFile(vtt)
	if !strings.HasPrefix(string(got), "WEBVTT\n\n") || !strings.Contains(string(got), "00:00:01.000 --> 00:00:02.500\nHello") {
		t.Fatalf("%q", got)
	}
	back, _ := os.ReadFile(run(t, Engines{}, "to srt", put(t, d, "web.vtt", got)).Made[0])
	if want := "1\n00:00:01,000 --> 00:00:02,500\nHello\n\n2\n00:01:00,000 --> 00:01:01,000\nTwo\nlines\n"; string(back) != want {
		t.Errorf("%q", back)
	}
}

func TestPicturesInside(t *testing.T) {
	d := t.TempDir()
	img := image.NewRGBA(image.Rect(0, 0, 80, 40))
	draw.Draw(img, img.Rect, image.NewUniform(color.RGBA{200, 30, 30, 255}), image.Point{}, draw.Src)
	var j, small, p bytes.Buffer
	jpeg.Encode(&j, img, nil)
	jpeg.Encode(&small, image.NewRGBA(image.Rect(0, 0, 8, 4)), nil)
	png.Encode(&p, img)
	// a camera file: a TIFF start that says it was held on its side, a thumbnail, and the developed photo
	raw := append([]byte("II*\x00\x08\x00\x00\x00\x01\x00\x12\x01\x03\x00\x01\x00\x00\x00\x06\x00\x00\x00\x00\x00\x00\x00"), small.Bytes()...)
	raw = append(append(raw, "between"...), j.Bytes()...)
	if w, h := dims(t, run(t, Engines{}, "to jpg", put(t, d, "shot.dng", raw)).Made[0]); w != 40 || h != 80 {
		t.Error("raw", w, h)
	}
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	w, _ := z.Create("previews/preview.png")
	w.Write(p.Bytes())
	z.Close()
	design := put(t, d, "screen.sketch", b.Bytes())
	if w, h := dims(t, run(t, Engines{}, "to png", design).Made[0]); w != 80 || h != 40 {
		t.Error("design", w, h)
	}
	for _, name := range []string{"x.psd", "x.nef", "x.fig", "x.tif"} {
		if _, _, err := Preview(put(t, d, name, []byte("8BPS\x00\x01 nonsense \xff\xd8\xff"))); err == nil {
			t.Error("showed", name)
		}
	}
}

func TestDocumentKinds(t *testing.T) {
	office, err := exec.LookPath("soffice")
	if err != nil {
		t.Skip("no LibreOffice")
	}
	e := Engines{Office: office}
	d := t.TempDir()
	note := put(t, d, "note.txt", []byte("Quarterly figures for the Harvest project\n"))
	docx := run(t, e, "to word", note).Made[0]
	odt := run(t, e, "to odt", docx).Made[0]
	pdf := run(t, e, "to pdf", odt).Made[0]
	table := put(t, d, "t.csv", []byte("name,sum\nalpha,3\n"))
	xlsx := run(t, e, "to excel", table).Made[0]
	csv, _ := os.ReadFile(run(t, e, "to csv", xlsx).Made[0])
	if !strings.Contains(string(csv), "alpha,3") {
		t.Errorf("%q", csv)
	}
	text, _ := os.ReadFile(run(t, e, "to txt", run(t, e, "to docx", pdf).Made[0]).Made[0])
	if !strings.Contains(string(text), "Harvest") {
		t.Errorf("out of a PDF: %q", text)
	}
	if _, err := Run(context.Background(), e, Op{Do: "convert", To: "xlsx"}, []string{note}, func(int64, int64) {}); err == nil {
		t.Error("a note became a sheet")
	}
}
