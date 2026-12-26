// Package grab is what a picture of a part of the screen needs apart from Windows: which part was meant, and the picture
// in the forms that the clipboard and a file want. Points are blue, green, red and one more byte, as Windows gives them.
package grab

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
	"strings"
	"time"
)

// Rect is a part of the screen; R and B lie just outside it, as with Windows.
type Rect struct{ L, T, R, B int32 }

func (r Rect) W() int { return int(r.R - r.L) }
func (r Rect) H() int { return int(r.B - r.T) }

func (r Rect) Has(x, y int32) bool { return x >= r.L && x < r.R && y >= r.T && y < r.B }

// Within is the part of r that lies in all.
func (r Rect) Within(all Rect) Rect {
	r = Rect{max(r.L, all.L), max(r.T, all.T), min(r.R, all.R), min(r.B, all.B)}
	if r.R <= r.L || r.B <= r.T {
		return Rect{}
	}
	return r
}

// Meant is the part between where the button went down and where the pointer is. A hand that hardly moved meant a click,
// and then it is the first of the windows, which come with the front one first, that lies there.
func Meant(x0, y0, x, y int32, windows []Rect, all Rect) (r Rect, drawn bool) {
	const still = 4
	if dx, dy := x-x0, y-y0; dx > still || dx < -still || dy > still || dy < -still {
		return Rect{min(x0, x), min(y0, y), max(x0, x) + 1, max(y0, y) + 1}.Within(all), true
	}
	for _, w := range windows {
		if w.Has(x, y) {
			return w.Within(all), false
		}
	}
	return all, false
}

// Cut takes one part out of a picture that is wide points wide, top row first. Windows leaves the fourth byte empty,
// which some programs would read as see-through, so it is filled.
func Cut(pix []byte, wide int, r Rect) []byte {
	w, h := r.W(), r.H()
	out := make([]byte, 0, w*h*4)
	for y := range h {
		at := ((int(r.T)+y)*wide + int(r.L)) * 4
		out = append(out, pix[at:at+w*4]...)
	}
	for i := 3; i < len(out); i += 4 {
		out[i] = 255
	}
	return out
}

// Dim is the picture with little light, for what is not chosen.
func Dim(to, pix []byte) {
	for i, b := range pix {
		to[i] = b * 2 / 5
	}
}

// PNG is the picture as a file.
func PNG(pix []byte, w, h int) ([]byte, error) {
	m := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i+3 < len(pix); i += 4 {
		m.Pix[i], m.Pix[i+1], m.Pix[i+2], m.Pix[i+3] = pix[i+2], pix[i+1], pix[i], pix[i+3]
	}
	var b bytes.Buffer
	err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&b, m)
	return b.Bytes(), err
}

// DIB is the picture as older programs take it from the clipboard: a header, then the rows from the bottom up.
func DIB(pix []byte, w, h int) []byte {
	b := make([]byte, 40, 40+len(pix))
	binary.LittleEndian.PutUint32(b, 40)
	binary.LittleEndian.PutUint32(b[4:], uint32(w))
	binary.LittleEndian.PutUint32(b[8:], uint32(h))
	binary.LittleEndian.PutUint16(b[12:], 1)
	binary.LittleEndian.PutUint16(b[14:], 32)
	binary.LittleEndian.PutUint32(b[20:], uint32(len(pix)))
	for y := h - 1; y >= 0; y-- {
		b = append(b, pix[y*w*4:(y+1)*w*4]...)
	}
	return b
}

// Larger makes small letters large enough to be read: every point becomes four. big says it was done.
func Larger(pix []byte, w, h int) (out []byte, W, H int, big bool) {
	if w > 1300 || h > 1300 {
		return pix, w, h, false
	}
	out = make([]byte, 0, len(pix)*4)
	for y := range h {
		at := len(out)
		for x := range w {
			p := pix[(y*w+x)*4 : (y*w+x)*4+4]
			out = append(append(out, p...), p...)
		}
		out = append(out, out[at:at+w*8]...)
	}
	return out, w * 2, h * 2, true
}

// Name is what the file is called.
func Name(at time.Time) string { return "Screen " + at.Format("2006-01-02 15.04.05") + ".png" }

// Words joins the lines that were read, without empty ones.
func Words(lines []string) string {
	l := lines[:0:0]
	for _, s := range lines {
		if s = strings.TrimSpace(s); s != "" {
			l = append(l, s)
		}
	}
	return strings.Join(l, "\r\n")
}
