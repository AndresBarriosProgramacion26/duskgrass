package convert

import (
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/pdfcpu/pdfcpu/pkg/api"
)

/* Signing a PDF with a picture of the person's signature. It is how a signed paper looks, not a certificate that proves
   who signed. The picture is kept in Duskgrass's own data and goes nowhere else. */

var errNoSignature = errors.New("I don't have your signature yet. Sign on white paper, take a photo, choose it and say “this is my signature”")

// ink leaves only the writing of a photo of a signature: the paper becomes see-through.
func ink(src image.Image) (image.Image, error) {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Rect, src, b.Min, draw.Src)
	light := func(i int) int { return (299*int(img.Pix[i]) + 587*int(img.Pix[i+1]) + 114*int(img.Pix[i+2])) / 1000 }
	bad := errors.New("That doesn't look like a signature on plain white paper. Try a closer photo in even light, without shadows")
	if img.Opaque() {
		var count [256]int
		for i := 0; i < len(img.Pix); i += 4 {
			count[light(i)]++
		}
		paper, seen := 255, 0 // the lightness of the paper: a quarter of the picture is at least this light
		for ; paper > 0; paper-- {
			if seen += count[paper]; seen >= w*h/4 {
				break
			}
		}
		if paper < 100 {
			return nil, bad
		}
		soft, hard := paper*85/100, paper*60/100 // lighter than soft is paper, darker than hard is ink
		for i := 0; i < len(img.Pix); i += 4 {
			img.Pix[i+3] = uint8(min(max((soft-light(i))*255/(soft-hard), 0), 255))
		}
	}
	box, inked := image.Rectangle{}, 0
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if img.NRGBAAt(x, y).A > 128 {
				box = box.Union(image.Rect(x, y, x+1, y+1))
				inked++
			}
		}
	}
	if inked < 20 || box.Dx() < 20 || box.Dy() < 5 || inked > w*h*35/100 {
		return nil, bad
	}
	out := image.NewNRGBA(image.Rect(0, 0, box.Dx(), box.Dy()))
	draw.Draw(out, out.Rect, img, box.Min, draw.Src)
	for i := 0; i < len(out.Pix); i += 4 { // nothing of the paper stays in the see-through parts
		if out.Pix[i+3] == 0 {
			copy(out.Pix[i:i+3], []byte{255, 255, 255})
		}
	}
	if long := max(box.Dx(), box.Dy()); long > 1200 {
		return scaled(out, box.Dx()*1200/long, max(box.Dy()*1200/long, 1)), nil
	}
	return out, nil
}

func (m *maker) keepSignature(files []string) (r Result, err error) {
	if len(files) != 1 || Kind(files[0]) != "picture" {
		return r, errors.New("Choose one picture of your signature")
	}
	p, err := readPicture(files[0])
	if err != nil {
		return r, err
	}
	img, err := ink(p.Image)
	if err != nil {
		return r, err
	}
	failed := errors.New("Your signature could not be saved")
	if m.e.Signature == "" || os.MkdirAll(filepath.Dir(m.e.Signature), 0o755) != nil {
		return r, failed
	}
	f, err := os.Create(m.e.Signature)
	if err != nil {
		return r, failed
	}
	if err := errors.Join(png.Encode(f, img), f.Close()); err != nil {
		os.Remove(m.e.Signature)
		return r, failed
	}
	r.Note = "Your signature is kept on this PC. Say “sign this” on a PDF, or “forget my signature”"
	return r, nil
}

func (m *maker) sign(op Op, files []string) (r Result, err error) {
	if _, err := os.Stat(m.e.Signature); err != nil {
		return r, errNoSignature
	}
	where, ok := map[string]string{"br": "pos:br, off:-40 40", "bl": "pos:bl, off:40 40", "bc": "pos:bc, off:0 40", "tr": "pos:tr, off:-40 -40", "tl": "pos:tl, off:40 -40", "tc": "pos:tc, off:0 -40"}[op.Corner]
	if !ok {
		return r, ErrWords
	}
	if op.Pages != "" && len(files) > 1 && op.Pages != "1-end" {
		return r, errors.New("Choose one PDF to sign a page of it")
	}
	for i, f := range files {
		m.at = int64(i)
		m.step(0)
		count, err := api.PageCountFile(m.ctx, f)
		if err != nil {
			return r, plainly(err, f)
		}
		span := op.Pages
		if span == "" {
			span = "end"
		}
		picked, err := Pages(span, count)
		if err != nil {
			return r, err
		}
		var pages []string
		for _, n := range picked {
			pages = append(pages, strconv.Itoa(n))
		}
		slices.Sort(pages)
		out := m.temp(".pdf")
		if err := api.AddImageWatermarksFile(m.ctx, f, out, pages, true, m.e.Signature, where+", scalefactor:0.28 rel, rotation:0", config()); err != nil {
			return r, plainly(err, f)
		}
		made, err := m.keep(out, stem(f)+" signed", ".pdf")
		if err != nil {
			return r, err
		}
		r.Made = append(r.Made, made)
		r.Note = filepath.Base(made) + " is signed. It is a picture of your signature, not a certificate"
	}
	if len(r.Made) > 1 {
		r.Note = fmt.Sprintf("%d signed PDFs are ready", len(r.Made))
	}
	return r, nil
}
