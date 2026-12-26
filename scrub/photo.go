// Package scrub takes out of a thing what says more about the person than they meant to hand over: where a photo was
// taken and on what, and the tags in a link that follow them around.
package scrub

import (
	"bytes"
	"encoding/binary"
	"errors"
)

var (
	errKind   = errors.New("Only JPEG and PNG pictures can be cleaned")
	errBroken = errors.New("That picture is broken, so it was left alone")
)

// Photo gives the same picture without what was written about it: place, time, camera, names. The pixels are not touched,
// and which way up it is stays.
func Photo(b []byte) ([]byte, error) {
	switch {
	case bytes.HasPrefix(b, []byte{0xff, 0xd8}):
		return jpeg(b)
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		return png(b)
	}
	return nil, errKind
}

// jpeg keeps only the parts that draw the picture and give its colours. Whatever follows the picture's end is left
// behind: phones put videos and second copies there, with their own notes of the place.
func jpeg(b []byte) ([]byte, error) {
	out := []byte{0xff, 0xd8}
	i, turned := 2, false
	for i+1 < len(b) {
		if b[i] != 0xff {
			return nil, errBroken
		}
		m := b[i+1]
		switch {
		case m == 0xff: // a filler byte
			i++
			continue
		case m == 0xd9:
			return append(out, 0xff, 0xd9), nil
		case m == 0x01 || m >= 0xd0 && m <= 0xd7:
			out = append(out, 0xff, m)
			i += 2
			continue
		}
		if i+4 > len(b) {
			return nil, errBroken
		}
		n := int(binary.BigEndian.Uint16(b[i+2:]))
		end := i + 2 + n
		if n < 2 || end > len(b) {
			return nil, errBroken
		}
		seg := b[i+4 : end]
		keep := true
		switch {
		case m == 0xe1: // Exif and XMP
			keep = false
			if o := orientation(seg); o > 1 && !turned {
				turned = true
				out = append(out, orientationOnly(o)...)
			}
		case m == 0xe2:
			keep = bytes.HasPrefix(seg, []byte("ICC_PROFILE\x00"))
		case m >= 0xe3 && m <= 0xed || m == 0xef || m == 0xfe: // notes of other programs, and comments
			keep = false
		}
		if keep {
			out = append(out, b[i:end]...)
		}
		i = end
		if m == 0xda { // the picture itself runs to the next marker that is not part of it
			j := i
			for j+1 < len(b) && !(b[j] == 0xff && b[j+1] != 0 && b[j+1] != 0xff && (b[j+1] < 0xd0 || b[j+1] > 0xd7)) {
				j++
			}
			if j+1 >= len(b) {
				return nil, errBroken
			}
			out = append(out, b[i:j]...)
			i = j
		}
	}
	return nil, errBroken
}

// orientation reads which way up an Exif block says the picture is, 1 to 8, or 0.
func orientation(seg []byte) int {
	if !bytes.HasPrefix(seg, []byte("Exif\x00\x00")) {
		return 0
	}
	t := seg[6:]
	if len(t) < 8 {
		return 0
	}
	var o binary.ByteOrder = binary.BigEndian
	if t[0] == 'I' {
		o = binary.LittleEndian
	}
	at := int(o.Uint32(t[4:]))
	if at < 8 || at+2 > len(t) {
		return 0
	}
	for k := range int(o.Uint16(t[at:])) {
		e := at + 2 + 12*k
		if e+12 > len(t) {
			break
		}
		if o.Uint16(t[e:]) == 0x0112 {
			if v := int(o.Uint16(t[e+8:])); v >= 1 && v <= 8 {
				return v
			}
		}
	}
	return 0
}

// orientationOnly is an Exif block that says which way up and nothing else.
func orientationOnly(v int) []byte {
	return append([]byte{0xff, 0xe1, 0, 34}, []byte("Exif\x00\x00MM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00"+string(rune(v))+"\x00\x00\x00\x00\x00\x00")...)
}

// png keeps the chunks that draw the picture.
func png(b []byte) ([]byte, error) {
	keep := map[string]bool{"IHDR": true, "PLTE": true, "IDAT": true, "IEND": true, "tRNS": true, "gAMA": true, "cHRM": true, "sRGB": true, "iCCP": true, "sBIT": true, "pHYs": true, "bKGD": true, "acTL": true, "fcTL": true, "fdAT": true, "cICP": true}
	out := append([]byte{}, b[:8]...)
	for i := 8; i+12 <= len(b); {
		n := int(binary.BigEndian.Uint32(b[i:]))
		end := i + 12 + n
		if n < 0 || end > len(b) || end < i {
			return nil, errBroken
		}
		name := string(b[i+4 : i+8])
		if keep[name] {
			out = append(out, b[i:end]...)
		}
		if name == "IEND" {
			return out, nil
		}
		i = end
	}
	return nil, errBroken
}
