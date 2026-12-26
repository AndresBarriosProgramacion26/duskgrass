package convert

import (
	"bytes"
	"errors"
	"image"
	"image/draw"
	"path/filepath"

	"github.com/gen2brain/h265/heic"
)

/* iPhone photos (HEIC) are read here too, by a decoder written in Go (MIT), so nothing has to be installed. They can be
   converted, shrunk and read like any picture. */

// iPhonePhoto reads a HEIC picture the way up it was taken, with its colour profile.
func iPhonePhoto(file string, b []byte) (p picture, err error) {
	damaged := errors.New(filepath.Base(file) + " is damaged, or a kind of HEIC that can't be read here")
	c, err := heic.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return p, damaged
	}
	if c.Width < 1 || c.Height < 1 || c.Width > mostPixels/c.Height {
		return p, errBig
	}
	defer func() { // the decoder is young, and a bad file must not take the program with it
		if recover() != nil {
			err = damaged
		}
	}()
	img, colour, err := heic.DecodeColor(bytes.NewReader(b), heic.Options{AutoRotate: true})
	if err != nil {
		return p, damaged
	}
	if _, deep := img.(*image.NRGBA64); deep { // 10-bit photos, such as HDR ones, are written as ordinary ones
		out := image.NewNRGBA(img.Bounds())
		draw.Draw(out, out.Rect, img, out.Rect.Min, draw.Src)
		img = out
	}
	profile := bytes.Clone(colour.ICCP)
	if len(profile) == 0 && colour.Primaries == 12 {
		profile = displayP3()
	}
	return picture{img, "heic", 1, profile}, nil
}
