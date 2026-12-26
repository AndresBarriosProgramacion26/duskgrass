package convert

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/draw"
	_ "image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
)

/* Pictures that need no engine: they are read and written here. A photo keeps the way up it was taken and its colour
   profile; what its camera noted besides, such as the place, stays behind. */

const mostPixels = 120_000_000

var errBig = errors.New("That picture is too large to convert here")

// exif finds the way up a JPEG was taken, 1 to 8, and its colour profile.
func exif(b []byte) (turn int, profile []byte) {
	turn = 1
	if len(b) < 4 || b[0] != 0xff || b[1] != 0xd8 {
		return
	}
	var parts [256][]byte
	n := 0
	for i := 2; i+4 <= len(b) && b[i] == 0xff; {
		kind := b[i+1]
		if kind == 0xda {
			break
		}
		size := int(binary.BigEndian.Uint16(b[i+2:]))
		if size < 2 || i+2+size > len(b) {
			break
		}
		s := b[i+4 : i+2+size]
		if kind == 0xe1 && len(s) > 14 && string(s[:6]) == "Exif\x00\x00" {
			t := s[6:]
			var o binary.ByteOrder = binary.BigEndian
			if t[0] == 'I' {
				o = binary.LittleEndian
			}
			if at := int(o.Uint32(t[4:])); at >= 8 && at+2 <= len(t) {
				for k, count := 0, int(o.Uint16(t[at:])); k < count; k++ {
					if e := at + 2 + 12*k; e+12 <= len(t) && o.Uint16(t[e:]) == 0x0112 {
						if v := int(o.Uint16(t[e+8:])); v >= 1 && v <= 8 {
							turn = v
						}
					}
				}
			}
		}
		if kind == 0xe2 && len(s) > 14 && string(s[:12]) == "ICC_PROFILE\x00" && s[12] > 0 {
			parts[s[12]] = s[14:]
			n = int(s[13])
		}
		i += 2 + size
	}
	for i := 1; i <= n; i++ {
		if parts[i] == nil {
			return turn, nil
		}
		profile = append(profile, parts[i]...)
	}
	return
}

// upright turns and mirrors the picture as its camera said.
func upright(src image.Image, turn int) image.Image {
	if turn == 1 {
		return src
	}
	r := src.Bounds()
	w, h := r.Dx(), r.Dy()
	in := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(in, in.Rect, src, r.Min, draw.Src)
	ow, oh := w, h
	if turn >= 5 {
		ow, oh = h, w
	}
	out := image.NewNRGBA(image.Rect(0, 0, ow, oh))
	for y := 0; y < oh; y++ {
		for x := 0; x < ow; x++ {
			sx, sy := x, y
			switch turn {
			case 2:
				sx = w - 1 - x
			case 3:
				sx, sy = w-1-x, h-1-y
			case 4:
				sy = h - 1 - y
			case 5:
				sx, sy = y, x
			case 6:
				sx, sy = y, h-1-x
			case 7:
				sx, sy = w-1-y, h-1-x
			case 8:
				sx, sy = w-1-y, x
			}
			copy(out.Pix[out.PixOffset(x, y):][:4], in.Pix[in.PixOffset(sx, sy):][:4])
		}
	}
	return out
}

type picture struct {
	image.Image
	kind    string // as image.Decode names it
	turn    int
	profile []byte
}

func readPicture(file string) (picture, error) {
	var p picture
	b, err := os.ReadFile(file)
	if err != nil {
		return p, errors.New(filepath.Base(file) + " could not be read")
	}
	if e := strings.ToLower(filepath.Ext(file)); e == ".heic" || e == ".heif" {
		return iPhonePhoto(file, b)
	}
	if e := ending(file); e == ".psd" || e == ".psb" || slices.Contains(raws, e) || carried[e] != nil {
		return pictureOf(file)
	}
	c, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return p, errors.New(filepath.Base(file) + " is not a picture that can be read here")
	}
	if c.Width < 1 || c.Height < 1 || c.Width > mostPixels/c.Height {
		return p, errBig
	}
	img, kind, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return p, errors.New(filepath.Base(file) + " is damaged")
	}
	turn, profile := exif(b)
	return picture{upright(img, turn), kind, turn, profile}, nil
}

// write saves the picture as jpg or png. JPEG has no see-through, so that becomes white.
func (p picture) write(w io.Writer, to string) error {
	var buf bytes.Buffer
	gray := false
	if _, ok := p.Image.(*image.Gray); ok {
		gray = true
	}
	switch to {
	case "jpg":
		img := p.Image
		if o, ok := img.(interface{ Opaque() bool }); !ok || !o.Opaque() {
			white := image.NewRGBA(img.Bounds())
			draw.Draw(white, white.Rect, image.White, image.Point{}, draw.Src)
			draw.Draw(white, white.Rect, img, img.Bounds().Min, draw.Over)
			img = white
		}
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 92}); err != nil {
			return err
		}
	case "png":
		if err := png.Encode(&buf, p.Image); err != nil {
			return err
		}
	default:
		return errors.New("Pictures are written here as jpg or png")
	}
	b := buf.Bytes()
	if len(p.profile) > 128 && (string(p.profile[16:20]) == "GRAY") == gray { // a profile of the wrong colours would be worse than none
		b = withProfile(b, to, p.profile)
	}
	_, err := w.Write(b)
	return err
}

func withProfile(b []byte, to string, profile []byte) []byte {
	var add bytes.Buffer
	if to == "jpg" {
		const most = 65519
		n := (len(profile) + most - 1) / most
		if n > 255 {
			return b
		}
		for i := 0; i < n; i++ {
			s := profile[i*most : min((i+1)*most, len(profile))]
			add.Write([]byte{0xff, 0xe2, byte((len(s) + 16) >> 8), byte(len(s) + 16)})
			add.WriteString("ICC_PROFILE\x00")
			add.Write([]byte{byte(i + 1), byte(n)})
			add.Write(s)
		}
		return slices.Concat(b[:2], add.Bytes(), b[2:])
	}
	var data bytes.Buffer
	data.WriteString("iCCPprofile\x00\x00")
	z := zlib.NewWriter(&data)
	z.Write(profile)
	z.Close()
	binary.Write(&add, binary.BigEndian, uint32(data.Len()-4))
	add.Write(data.Bytes())
	binary.Write(&add, binary.BigEndian, crc32.ChecksumIEEE(data.Bytes()))
	const after = 8 + 25 // the signature and the header, which must come first
	return slices.Concat(b[:after], add.Bytes(), b[after:])
}
