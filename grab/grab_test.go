package grab

import (
	"bytes"
	"image/png"
	"slices"
	"testing"
	"time"
)

var all = Rect{0, 0, 100, 80}

func TestMeant(t *testing.T) {
	windows := []Rect{{10, 10, 30, 30}, {0, 0, 200, 60}}
	for _, c := range []struct {
		x0, y0, x, y int32
		want         Rect
		drawn        bool
	}{
		{40, 50, 20, 10, Rect{20, 10, 41, 51}, true}, // drawn up and to the left
		{90, 70, 300, 300, Rect{90, 70, 100, 80}, true},
		{12, 12, 14, 13, Rect{10, 10, 30, 30}, false},
		{50, 20, 50, 20, Rect{0, 0, 100, 60}, false}, // the window hangs over the edge
		{50, 70, 50, 70, all, false},
	} {
		if r, drawn := Meant(c.x0, c.y0, c.x, c.y, windows, all); r != c.want || drawn != c.drawn {
			t.Error(c, r, drawn)
		}
	}
}

func TestPicture(t *testing.T) {
	pix := make([]byte, 4*3*4) // four wide, three high, each point numbered in its blue
	for i := range 12 {
		pix[i*4], pix[i*4+2] = byte(i), 200
	}
	c := Cut(pix, 4, Rect{1, 1, 3, 3})
	if want := []byte{5, 0, 200, 255, 6, 0, 200, 255, 9, 0, 200, 255, 10, 0, 200, 255}; !slices.Equal(c, want) {
		t.Fatal(c)
	}
	b, err := PNG(c, 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	m, err := png.Decode(bytes.NewReader(b))
	if err != nil || m.Bounds().Dx() != 2 {
		t.Fatal(err)
	}
	if r, _, blue, a := m.At(1, 1).RGBA(); r>>8 != 200 || blue>>8 != 10 || a>>8 != 255 {
		t.Fatal(r>>8, blue>>8, a>>8)
	}
	d := DIB(c, 2, 2)
	if len(d) != 56 || d[40] != 9 || d[48] != 5 {
		t.Fatal(d)
	}
	l, w, h, big := Larger(c, 2, 2)
	if !big || w != 4 || h != 4 || len(l) != 64 || l[4] != 5 || l[8] != 6 || l[16] != 5 || l[32] != 9 {
		t.Fatal(l)
	}
}

func TestWords(t *testing.T) {
	if got := Words([]string{" one ", "", "two"}); got != "one\r\ntwo" {
		t.Error(got)
	}
	if got := Name(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)); got != "Screen 2026-01-02 03.04.05.png" {
		t.Error(got)
	}
}
