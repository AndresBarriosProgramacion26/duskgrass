// Package icons gives a program a mark in the OS's own look: its logo from Simple Icons when the name is known,
// else its own icon redrawn in one ink. No AI and nothing from the network, so a new program has its mark at once.
package icons

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"image"
	"math"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode"
)

// Ink is the colour of every mark: the theme's text colour. The warm white is kept for what needs the person.
var Ink = struct{ R, G, B uint8 }{0xe3, 0xd7, 0xdb}

// simple.json.gz is made by make.py from Simple Icons 16.41.0 (CC0 1.0). The logos stay their owners' trademarks.
//
//go:embed simple.json.gz
var packed []byte

var table = sync.OnceValue(func() map[string]string {
	m := map[string]string{}
	if z, err := gzip.NewReader(bytes.NewReader(packed)); err == nil {
		json.NewDecoder(z).Decode(&m)
	}
	return m
})

// trail is what programs add to their name: a build, a version, an edition in brackets.
var trail = regexp.MustCompile(`(?i)\s*(\([^)]*\)|\b(32|64)[- ]?bit\b|\bx(64|86)\b|\bv?\d+(\.\d+)+\b)\s*$`)

func key(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

// Glyph is the logo for a program of exactly this name, as SVG. A part of a name is never enough,
// because a wrong logo is worse than the program's own icon.
func Glyph(name string) ([]byte, bool) {
	for {
		shorter := trail.ReplaceAllString(name, "")
		if shorter == name {
			break
		}
		name = shorter
	}
	d, ok := table()[key(name)]
	if !ok {
		return nil, false
	}
	return []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="#` + hex() + `"><path d="` + d + `"/></svg>`), true
}

func hex() string {
	const h = "0123456789abcdef"
	out := []byte{}
	for _, v := range []uint8{Ink.R, Ink.G, Ink.B} {
		out = append(out, h[v>>4], h[v&15])
	}
	return string(out)
}

// OneInk redraws an icon in the one ink. Its shape and shading stay: light parts are full, dark parts faint.
func OneInk(m *image.NRGBA) {
	light := func(p []uint8) float64 { return .2126*float64(p[0]) + .7152*float64(p[1]) + .0722*float64(p[2]) }
	seen := []float64{}
	for i := 0; i+3 < len(m.Pix); i += 4 {
		if m.Pix[i+3] > 128 {
			seen = append(seen, light(m.Pix[i:]))
		}
	}
	if len(seen) == 0 {
		return
	}
	slices.Sort(seen)
	lo, span := seen[len(seen)*4/100], seen[len(seen)*96/100]-seen[len(seen)*4/100]
	const faint = .38 // the darkest part still reads on the dark ground
	for i := 0; i+3 < len(m.Pix); i += 4 {
		p, t := m.Pix[i:i+4], 1.0
		if span >= 24 { // an icon of one tone is all ink
			t = min(1, max(0, (light(p)-lo)/span))
		}
		a := float64(p[3]) * (faint + (1-faint)*t*t*(3-2*t))
		p[0], p[1], p[2], p[3] = Ink.R, Ink.G, Ink.B, uint8(math.Round(a))
	}
}
