package convert

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	xdraw "golang.org/x/image/draw"
)

/* Reading the words in scans, photos and screenshots, with Tesseract (Apache 2.0), which runs only while it reads.
   A scanned PDF is a picture on each page, so the picture is taken out and read; no page has to be drawn. */

var needTesseract = errors.New("That needs Tesseract, which is not on this PC. Say “install Tesseract” and you are asked before it is")

// scan is one page to read: a picture that stands upright, and how wide its page is in inches, 0 when not known.
type scan struct {
	picture
	file   string // the file it can be read from as it is, or ""
	inches float64
}

// dimensions is 0, 0 for a picture of a kind that can't be opened here.
func dimensions(file string) (int, int) {
	f, err := os.Open(file)
	if err != nil {
		return 0, 0
	}
	defer f.Close()
	c, _, err := image.DecodeConfig(f)
	if err != nil {
		return 0, 0
	}
	return c.Width, c.Height
}

// scans gives the pages of a picture or a scanned PDF. missed counts the PDF pages that hold no readable scan.
func (m *maker) scans(f string) (pages []func() (scan, error), missed int, err error) {
	if Kind(f) == "picture" {
		return []func() (scan, error){func() (scan, error) {
			p, err := readPicture(f)
			s := scan{picture: p}
			if p.turn == 1 && (p.kind == "jpeg" || p.kind == "png") {
				s.file = f
			}
			return s, err
		}}, 0, nil
	}
	c, err := api.ReadContextFile(m.ctx, f)
	if err == nil {
		err = c.EnsurePageCount()
	}
	if err != nil {
		return nil, 0, plainly(err, f)
	}
	count := c.PageCount
	for n := 1; n <= count; n++ {
		_, _, attrs, err := c.PageDict(m.ctx, n, false)
		if err != nil || attrs == nil || attrs.MediaBox == nil {
			missed++
			continue
		}
		in, err := os.Open(f)
		if err != nil {
			return nil, 0, plainly(err, f)
		}
		found, err := api.ExtractImagesRaw(m.ctx, in, []string{strconv.Itoa(n)}, config())
		if err != nil {
			in.Close()
			return nil, 0, plainly(err, f)
		}
		w, h := attrs.MediaBox.Width(), attrs.MediaBox.Height()
		file, most := "", 0
		for _, set := range found {
			for _, img := range set {
				if img.Thumb || img.Reader == nil {
					continue
				}
				out := m.temp("." + img.FileType)
				o, err := os.Create(out)
				if err == nil {
					_, err = io.Copy(o, img)
					err = errors.Join(err, o.Close())
				}
				if err != nil {
					in.Close()
					return nil, 0, errors.New("A page could not be taken out. The drive may be full")
				}
				// a scan is large and shaped like its page; a logo or a photo set into a page of text is not
				iw, ih := dimensions(out)
				long, short := float64(max(iw, ih)), float64(min(iw, ih))
				if long >= 800 && short > 0 && math.Abs(long/short/(max(w, h)/min(w, h))-1) <= 0.15 && iw*ih > most {
					file, most = out, iw*ih
				}
			}
		}
		in.Close()
		turn := map[int]int{90: 6, 180: 3, 270: 8}[((attrs.Rotate%360)+360)%360]
		if file == "" {
			missed++
			continue
		}
		pages = append(pages, func() (scan, error) {
			p, err := readPicture(file)
			s := scan{picture: p, inches: w / 72, file: file}
			if turn != 0 {
				s.Image, s.file = upright(p.Image, turn), ""
				if turn != 3 {
					s.inches = h / 72
				}
			}
			return s, err
		})
	}
	if len(pages) == 0 {
		return nil, 0, errors.New(filepath.Base(f) + " has no scanned pages. If it was made on a computer, its words can be selected and copied as it is")
	}
	return pages, missed, nil
}

func (m *maker) tesseract(args ...string) ([]byte, error) {
	if m.e.Tesseract == "" {
		return nil, needTesseract
	}
	ctx, stop := context.WithTimeout(m.ctx, 5*time.Minute)
	defer stop()
	c := exec.CommandContext(ctx, m.e.Tesseract, args...)
	// it is given bare names inside the working folder, because on Windows it can't open a path with other letters in it
	c.Dir = m.tmp
	if m.e.Prepare != nil {
		m.e.Prepare(c)
	}
	c.WaitDelay = 5 * time.Second
	out, err := c.Output()
	if err != nil {
		if m.ctx.Err() != nil {
			return nil, m.ctx.Err()
		}
		return nil, errors.New("Tesseract could not read it")
	}
	return out, nil
}

// forReading flattens a picture onto white, and doubles a small one, because the letters of a screenshot are only a few
// dots high.
func forReading(src image.Image) image.Image {
	b := src.Bounds()
	times := 1
	if max(b.Dx(), b.Dy()) < 2600 {
		times = 2
	}
	out := image.NewRGBA(image.Rect(0, 0, b.Dx()*times, b.Dy()*times))
	draw.Draw(out, out.Rect, image.White, image.Point{}, draw.Src)
	if times == 1 {
		draw.Draw(out, out.Rect, src, b.Min, draw.Over)
	} else {
		xdraw.CatmullRom.Scale(out, out.Rect, src, b, xdraw.Over, nil)
	}
	return out
}

// copyIn puts a file among the working ones.
func (m *maker) copyIn(f string) (string, error) {
	b, err := os.ReadFile(f)
	if err != nil {
		return "", plainly(err, f)
	}
	out := m.temp(strings.ToLower(filepath.Ext(f)))
	if err := os.WriteFile(out, b, 0o644); err != nil {
		return "", errors.New("It could not be written. The drive may be full")
	}
	return out, nil
}

// read writes the words of each file into a text file beside them.
func (m *maker) read(files []string) (r Result, err error) {
	if m.e.Tesseract == "" {
		return r, needTesseract
	}
	missed := 0
	var empty []string
	for i, f := range files {
		m.at = int64(i)
		m.step(0)
		pages, lost, err := m.scans(f)
		if err != nil {
			return r, err
		}
		missed += lost
		var all []string
		for k, page := range pages {
			m.step(int64(k) * 1000 / int64(len(pages)))
			s, err := page()
			if err != nil {
				return r, err
			}
			in, err := m.write(picture{Image: forReading(s.Image)}, "png")
			if err != nil {
				return r, err
			}
			said, err := m.tesseract(filepath.Base(in), "stdout")
			os.Remove(in)
			if err != nil {
				return r, err
			}
			if t := strings.TrimSpace(strings.ReplaceAll(string(said), "\f", "")); t != "" {
				all = append(all, t)
			}
		}
		if len(all) == 0 {
			empty = append(empty, filepath.Base(f))
			continue
		}
		out := m.temp(".txt")
		if err := os.WriteFile(out, []byte(strings.Join(all, "\n\n")+"\n"), 0o644); err != nil {
			return r, errors.New("The text could not be written. The drive may be full")
		}
		made, err := m.keep(out, stem(f)+" text", ".txt")
		if err != nil {
			return r, err
		}
		r.Made = append(r.Made, made)
	}
	switch {
	case len(r.Made) == 0:
		return r, errors.New("I found no words in " + strings.Join(empty, ", "))
	case len(r.Made) == 1:
		r.Note = "The words are in " + filepath.Base(r.Made[0])
	default:
		r.Note = fmt.Sprintf("%d text files are ready", len(r.Made))
	}
	if missed > 0 {
		r.Note += fmt.Sprintf(". %d pages had no scan to read", missed)
	}
	if len(empty) > 0 && len(r.Made) > 0 {
		r.Note += ". No words in " + strings.Join(empty, ", ")
	}
	return r, nil
}

// searchable makes PDFs that look like the scans and can be searched and copied from. Several pictures become one.
func (m *maker) searchable(files []string) (r Result, err error) {
	if m.e.Tesseract == "" {
		return r, needTesseract
	}
	var groups [][]string
	pictures := true
	for _, f := range files {
		pictures = pictures && Kind(f) == "picture"
		groups = append(groups, []string{f})
	}
	if pictures {
		groups = [][]string{files}
		m.of = 1
	}
	for i, group := range groups {
		m.at = int64(i)
		m.step(0)
		var list []string
		dpi := 0
		for _, f := range group {
			pages, lost, err := m.scans(f)
			if err != nil {
				return r, err
			}
			if lost > 0 { // the new file would be missing those pages
				return r, fmt.Errorf("%d pages of %s are not scans, so they would be lost. Nothing was made", lost, filepath.Base(f))
			}
			for _, page := range pages {
				s, err := page()
				if err != nil {
					return r, err
				}
				if s.file == "" {
					to := "png"
					if s.kind == "jpeg" {
						to = "jpg"
					}
					if s.file, err = m.write(s.picture, to); err != nil {
						return r, err
					}
				}
				if dpi == 0 { // so that the page comes out the size of the paper, or of A4
					b := s.Bounds()
					if s.inches > 0 {
						dpi = int(float64(b.Dx()) / s.inches)
					} else {
						dpi = int(float64(max(b.Dx(), b.Dy())) / 11.7)
					}
					dpi = min(max(dpi, 70), 2400)
				}
				if filepath.Dir(s.file) != m.tmp {
					if s.file, err = m.copyIn(s.file); err != nil {
						return r, err
					}
				}
				list = append(list, filepath.Base(s.file))
			}
		}
		names := m.temp(".list")
		if err := os.WriteFile(names, []byte(strings.Join(list, "\n")+"\n"), 0o644); err != nil {
			return r, errors.New("It could not be written. The drive may be full")
		}
		out := m.temp("")
		if _, err := m.tesseract(filepath.Base(names), filepath.Base(out), "--dpi", strconv.Itoa(dpi), "pdf"); err != nil {
			return r, err
		}
		name := stem(group[0])
		if len(group) > 1 {
			name += fmt.Sprintf(" and %d more", len(group)-1)
		}
		made, err := m.keep(out+".pdf", name+" searchable", ".pdf")
		if err != nil {
			return r, err
		}
		r.Made = append(r.Made, made)
		r.Note = filepath.Base(made) + " can be searched and copied from"
	}
	if len(r.Made) > 1 {
		r.Note = fmt.Sprintf("%d searchable PDFs are ready", len(r.Made))
	}
	return r, nil
}
