package convert

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/oov/psd"
)

/* Pictures inside files that other programs own: camera raw, Photoshop, design and office files. Only the finished
   picture the file carries is taken, so nothing in it is run and no program of its maker is needed. */

const mostFile = 300 << 20 // of a file that is read for the picture in it

// raws are camera files. Each carries a JPEG the camera developed itself, which is what is shown and converted.
var raws = []string{".dng", ".cr2", ".cr3", ".nef", ".arw", ".orf", ".rw2", ".raf", ".pef", ".srw"}

// carried names the finished picture in files that are zips inside, the best one first.
var carried = map[string][]string{
	".sketch":  {"previews/preview.png"},
	".fig":     {"thumbnail.png"},
	".kra":     {"mergedimage.png", "preview.png"},
	".ora":     {"mergedimage.png", "Thumbnails/thumbnail.png"},
	".xd":      {"preview.png", "thumbnail.png"},
	".pages":   {"preview.jpg", "preview-web.jpg"},
	".key":     {"preview.jpg", "preview-web.jpg"},
	".numbers": {"preview.jpg", "preview-web.jpg"},
}

func ending(name string) string { return strings.ToLower(filepath.Ext(name)) }

// pictureOf takes the finished picture out of a file of one of these kinds.
func pictureOf(file string) (p picture, err error) {
	name, e := filepath.Base(file), ending(file)
	none := errors.New(name + " carries no picture that can be read here")
	defer func() { // these readers take files from anywhere
		if recover() != nil {
			err = errors.New(name + " is damaged")
		}
	}()
	if i, err := os.Stat(file); err != nil || i.Size() > mostFile {
		return p, errors.New(name + " is too large to look into, or is not there")
	}
	decode := func(b []byte) (picture, error) {
		c, _, err := image.DecodeConfig(bytes.NewReader(b))
		if err != nil {
			return picture{}, none
		}
		if c.Width < 1 || c.Height < 1 || c.Width > mostPixels/c.Height {
			return picture{}, errBig
		}
		img, kind, err := image.Decode(bytes.NewReader(b))
		if err != nil {
			return picture{}, none
		}
		turn, profile := exif(b)
		return picture{upright(img, turn), kind, turn, profile}, nil
	}
	switch {
	case carried[e] != nil:
		z, err := zip.OpenReader(file)
		if err != nil {
			return p, none
		}
		defer z.Close()
		for _, want := range carried[e] {
			i := slices.IndexFunc(z.File, func(f *zip.File) bool { return strings.EqualFold(strings.TrimPrefix(f.Name, "QuickLook/"), want) })
			if i < 0 {
				continue
			}
			r, err := z.File[i].Open()
			if err != nil {
				return p, none
			}
			b, err := io.ReadAll(io.LimitReader(r, 64<<20))
			r.Close()
			if err != nil {
				return p, none
			}
			return decode(b)
		}
		return p, none
	case e == ".psd" || e == ".psb":
		f, err := os.Open(file)
		if err != nil {
			return p, none
		}
		defer f.Close()
		c, _, err := psd.DecodeConfig(f)
		if err != nil {
			return p, none
		}
		if c.Rect.Dx() < 1 || c.Rect.Dy() < 1 || c.Rect.Dx() > mostPixels/c.Rect.Dy() {
			return p, errBig
		}
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return p, none
		}
		whole, _, err := psd.Decode(f, &psd.DecodeOptions{SkipLayerImage: true})
		if err != nil || whole.Picker == nil {
			return p, none
		}
		return picture{whole.Picker, "psd", 1, nil}, nil
	case slices.Contains(raws, e):
		b, err := os.ReadFile(file)
		if err != nil {
			return p, none
		}
		// the largest JPEG inside is the developed photo; the small ones are its thumbnails
		var best []byte
		most := 0
		for at := 0; ; {
			i := bytes.Index(b[at:], []byte{0xff, 0xd8, 0xff})
			if i < 0 {
				break
			}
			at += i
			if c, err := jpeg.DecodeConfig(bytes.NewReader(b[at:])); err == nil && c.Width*c.Height > most && c.Width <= mostPixels/max(c.Height, 1) {
				best, most = b[at:], c.Width*c.Height
			}
			at += 3
		}
		if best == nil {
			return p, none
		}
		p, err = decode(best)
		if turn := tiffTurn(b); err == nil && p.turn == 1 && turn != 1 { // the way up is noted beside the picture
			p.Image, p.turn = upright(p.Image, turn), turn
		}
		return p, err
	}
	return p, none
}

// tiffTurn reads the way up from the start of a camera file, which is laid out as a TIFF is.
func tiffTurn(t []byte) int {
	if len(t) < 8 || t[0] != t[1] || t[0] != 'I' && t[0] != 'M' {
		return 1
	}
	var o binary.ByteOrder = binary.BigEndian
	if t[0] == 'I' {
		o = binary.LittleEndian
	}
	if at := int(o.Uint32(t[4:])); at >= 8 && at+2 <= len(t) {
		for k, n := 0, int(o.Uint16(t[at:])); k < n; k++ {
			if e := at + 2 + 12*k; e+12 <= len(t) && o.Uint16(t[e:]) == 0x0112 {
				if v := int(o.Uint16(t[e+8:])); v >= 1 && v <= 8 {
					return v
				}
			}
		}
	}
	return 1
}

// CanPreview says whether Preview can make a picture of a file that the page can't show by itself.
func CanPreview(name string) bool {
	e := ending(name)
	return slices.Contains([]string{".heic", ".heif", ".tif", ".tiff", ".psd", ".psb", ".stl", ".obj", ".3mf"}, e) || slices.Contains(raws, e) || carried[e] != nil
}

// Preview is the file as a picture to show: a JPEG, or a PNG where parts are see-through. Nothing is written.
func Preview(file string) (data []byte, kind string, err error) {
	var p picture
	if Kind(file) == "model" {
		var img image.Image
		if img, _, err = renderModel(file, 1200, 900); err == nil {
			p = picture{Image: img}
		}
	} else {
		p, err = readPicture(file)
	}
	if err != nil {
		return nil, "", err
	}
	if w, h, smaller := (Op{Long: 2000}).Fit(p.Bounds().Dx(), p.Bounds().Dy()); smaller {
		p.Image = scaled(p.Image, w, h)
	}
	var b bytes.Buffer
	if opaque(p.Image) {
		err = p.write(&b, "jpg")
		return b.Bytes(), "image/jpeg", err
	}
	err = png.Encode(&b, p.Image)
	return b.Bytes(), "image/png", err
}
