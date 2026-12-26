package icons

import (
	"image"
	"strings"
	"testing"
)

func TestGlyph(t *testing.T) {
	for _, name := range []string{"Discord", "OBS Studio", "obs studio (64bit)", "Audacity 3.4.2", "Steam"} {
		if svg, ok := Glyph(name); !ok || !strings.Contains(string(svg), `fill="#e3d7db"`) {
			t.Error("no logo for", name)
		}
	}
	for _, name := range []string{"", "x", "Discord Helper Tool", "My Own Program", "(64-bit)"} {
		if _, ok := Glyph(name); ok {
			t.Error("a logo for", name)
		}
	}
}

func TestOneInk(t *testing.T) {
	m := image.NewNRGBA(image.Rect(0, 0, 3, 1))
	copy(m.Pix, []uint8{0, 0, 0, 255, 255, 255, 255, 255, 9, 9, 9, 0})
	OneInk(m)
	dark, lit, clear := m.Pix[0:4], m.Pix[4:8], m.Pix[8:12]
	if dark[0] != Ink.R || lit[0] != Ink.R {
		t.Error("not the ink", m.Pix)
	}
	if lit[3] != 255 || dark[3] < 80 || dark[3] > 120 || clear[3] != 0 {
		t.Error("strengths", dark[3], lit[3], clear[3])
	}
	flat := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	copy(flat.Pix, []uint8{20, 20, 20, 255})
	OneInk(flat)
	if flat.Pix[3] != 255 {
		t.Error("an icon of one tone must be all ink", flat.Pix[3])
	}
}
