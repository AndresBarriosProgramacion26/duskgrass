package scrub

import (
	"bytes"
	"image"
	jp "image/jpeg"
	pn "image/png"
	"strings"
	"testing"
)

func TestPhoto(t *testing.T) {
	pic := image.NewGray(image.Rect(0, 0, 40, 30))
	for i := range pic.Pix {
		pic.Pix[i] = byte(i * 7)
	}
	var j, p bytes.Buffer
	jp.Encode(&j, pic, nil)
	pn.Encode(&p, pic)
	// an Exif block that says "turned" and names a place, a comment, and a video stuck on the end
	exif := "Exif\x00\x00MM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00\x06\x00\x00\x00\x00\x00\x00SECRET-PLACE"
	seg := func(m byte, s string) string {
		return string([]byte{0xff, m, byte((len(s) + 2) >> 8), byte(len(s) + 2)}) + s
	}
	dirty := "\xff\xd8" + seg(0xe1, exif) + seg(0xfe, "SECRET-NOTE") + j.String()[2:] + "SECRET-VIDEO"
	got, err := Photo([]byte(dirty))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(got, []byte("SECRET")) {
		t.Fatal("something of it is left")
	}
	if orientation(got[6:]) != 6 {
		t.Fatal("which way up was lost")
	}
	a, _ := jp.Decode(bytes.NewReader(got))
	b, _ := jp.Decode(bytes.NewReader(j.Bytes()))
	if a == nil || !bytes.Equal(a.(*image.Gray).Pix, b.(*image.Gray).Pix) {
		t.Fatal("the picture changed")
	}
	chunk := func(name, data string) string { return "\x00\x00\x00" + string(rune(len(data))) + name + data + "CRC!" }
	s := p.String()
	got, err = Photo([]byte(s[:33] + chunk("tEXt", "SECRET") + s[33:] + "SECRET"))
	if err != nil || !bytes.Equal(got, p.Bytes()) {
		t.Fatal("the png", err)
	}
	for _, bad := range []string{"", "GIF89a", "\xff\xd8\xff\xe1\xff\xff", "\xff\xd8" + strings.Repeat("\xff", 9), "\x89PNG\r\n\x1a\n\xff\xff\xff\xff tEXt....", dirty[:len(dirty)/2]} {
		if _, err := Photo([]byte(bad)); err == nil {
			t.Errorf("took %q", bad)
		}
	}
}

func TestLink(t *testing.T) {
	for in, want := range map[string]string{
		"https://example.com/a?utm_source=x&id=7&fbclid=y#top": "https://example.com/a?id=7#top",
		"https://youtu.be/abc?si=123":                          "https://youtu.be/abc",
		"https://www.youtube.com/watch?v=abc&si=1&t=30":        "https://www.youtube.com/watch?v=abc&t=30",
		"https://example.com/a?s=search&t=2":                   "https://example.com/a?s=search&t=2",
		"https://example.com/f?X-Sig=a%2Fb&X-Date=1":           "https://example.com/f?X-Sig=a%2Fb&X-Date=1",
		"mailto:a@b.c?utm_source=x":                            "mailto:a@b.c?utm_source=x",
	} {
		if got, cut := Link(in); got != want || cut != (in != want) {
			t.Error(in, "->", got, cut)
		}
	}
}
