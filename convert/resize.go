package convert

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	xdraw "golang.org/x/image/draw"
)

/* Smaller photos and videos. Photos are done here; videos by FFmpeg. Nothing is ever made larger. */

// Fit says the size a picture of w by h gets. ok is false when it is that small already.
func (op Op) Fit(w, h int) (int, int, bool) {
	s := 1.0
	switch {
	case op.Percent > 0:
		s = float64(op.Percent) / 100
	case op.Short > 0: // 1080p: the shorter side
		s = float64(op.Short) / float64(min(w, h))
	default:
		if op.Width > 0 {
			s = float64(op.Width) / float64(w)
		}
		if op.Height > 0 {
			t := float64(op.Height) / float64(h)
			if op.Width == 0 || t < s {
				s = t
			}
		}
		if op.Long > 0 {
			s = float64(op.Long) / float64(max(w, h))
		}
	}
	if s >= 1 {
		return w, h, false
	}
	return max(int(math.Round(float64(w)*s)), 1), max(int(math.Round(float64(h)*s)), 1), true
}

func scaled(src image.Image, w, h int) image.Image {
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	xdraw.CatmullRom.Scale(out, out.Rect, src, src.Bounds(), draw.Src, nil)
	return out
}

func opaque(img image.Image) bool {
	o, ok := img.(interface{ Opaque() bool })
	return ok && o.Opaque()
}

// size is how large a file is, or 0.
func size(file string) int64 {
	if i, err := os.Stat(file); err == nil {
		return i.Size()
	}
	return 0
}

// resize makes each picture or video no larger than asked.
func (m *maker) resize(op Op, files []string) (r Result, err error) {
	left := 0
	for i, f := range files {
		m.at = int64(i)
		m.step(0)
		var out, name, ext string
		switch {
		case Kind(f) == "video" || strings.EqualFold(filepath.Ext(f), ".gif"):
			out, name, ext, err = m.resizeVideo(op, f)
		case Kind(f) == "picture":
			out, name, ext, err = m.resizePicture(op, f)
		default:
			return r, errors.New("Only pictures and videos can be resized. " + filepath.Base(f) + " is neither")
		}
		if err != nil {
			return r, err
		}
		if out == "" {
			left++
			continue
		}
		made, err := m.keep(out, name, ext)
		if err != nil {
			return r, err
		}
		r.Made = append(r.Made, made)
	}
	switch {
	case len(r.Made) == 0:
		return r, errors.New("That is no larger than what you asked for already")
	case len(r.Made) == 1:
		r.Note = filepath.Base(r.Made[0]) + " is ready"
	default:
		r.Note = fmt.Sprintf("%d resized files are ready", len(r.Made))
	}
	if left > 0 {
		r.Note += fmt.Sprintf(". %d were that small already", left)
	}
	return r, nil
}

func (m *maker) resizePicture(op Op, f string) (out, name, ext string, err error) {
	p, err := readPicture(f)
	if err != nil {
		return "", "", "", err
	}
	w, h, ok := op.Fit(p.Bounds().Dx(), p.Bounds().Dy())
	if !ok {
		return "", "", "", nil
	}
	to := "png"
	if p.kind == "jpeg" || p.kind != "png" && opaque(p.Image) {
		to = "jpg"
	}
	p.Image = scaled(p.Image, w, h)
	out, err = m.write(p, to)
	return out, fmt.Sprintf("%s %dx%d", stem(f), w, h), "." + to, err
}

// container keeps a video's kind where new pictures can be written into it.
func container(f string) string {
	if e := strings.ToLower(filepath.Ext(f)); slices.Contains([]string{".mp4", ".mkv", ".mov", ".webm", ".gif"}, e) {
		return e
	}
	return ".mp4"
}

// scaleFilter says it to FFmpeg, which wants even numbers and never enlarges here.
func scaleFilter(op Op) string {
	even := func(n int) string { return strconv.Itoa(n &^ 1) }
	switch {
	case op.Percent > 0:
		p := strconv.Itoa(min(op.Percent, 100))
		return "scale=trunc(iw*" + p + "/200)*2:trunc(ih*" + p + "/200)*2"
	case op.Short > 0:
		n := even(op.Short)
		return "scale='if(gt(iw,ih),-2,trunc(min(iw," + n + ")/2)*2)':'if(gt(iw,ih),trunc(min(ih," + n + ")/2)*2,-2)'"
	case op.Long > 0:
		n := even(op.Long)
		return "scale='if(gt(iw,ih),trunc(min(iw," + n + ")/2)*2,-2)':'if(gt(iw,ih),-2,trunc(min(ih," + n + ")/2)*2)'"
	case op.Width > 0 && op.Height > 0:
		return "scale='min(iw," + even(op.Width) + ")':'min(ih," + even(op.Height) + ")':force_original_aspect_ratio=decrease:force_divisible_by=2"
	case op.Width > 0:
		return "scale='trunc(min(iw," + even(op.Width) + ")/2)*2':-2"
	}
	return "scale=-2:'trunc(min(ih," + even(op.Height) + ")/2)*2'"
}

var (
	frameSize = regexp.MustCompile(`Video: .*?[ ,](\d{2,5})x(\d{2,5})`)
	rotated   = regexp.MustCompile(`rotation of -?(?:90|270)\.00 degrees|rotate\s*:\s*(?:90|270)`)
)

func (m *maker) resizeVideo(op Op, f string) (out, name, ext string, err error) {
	w, h, _, err := m.probe(f)
	if err != nil {
		return "", "", "", err
	}
	nw, nh, ok := op.Fit(w, h)
	if !ok {
		return "", "", "", nil
	}
	ext = container(f)
	args := []string{"-vf", scaleFilter(op)}
	if ext != ".gif" {
		args = append(args, "-c:a", "copy")
		if ext == ".mp4" && !strings.EqualFold(filepath.Ext(f), ".mp4") { // such as WMA, which MP4 can't carry
			args = append(args[:len(args)-2], "-c:a", "aac")
		}
	}
	out, err = m.ffmpeg(f, ext[1:], args...)
	return out, fmt.Sprintf("%s %dx%d", stem(f), nw&^1, nh&^1), ext, err
}

// probe asks FFmpeg how large and how long a video is.
func (m *maker) probe(f string) (w, h int, seconds float64, err error) {
	if m.e.FFmpeg == "" {
		return 0, 0, 0, needFFmpeg
	}
	c := exec.CommandContext(m.ctx, m.e.FFmpeg, "-hide_banner", "-nostdin", "-protocol_whitelist", "file,pipe", "-i", f)
	if m.e.Prepare != nil {
		m.e.Prepare(c)
	}
	said, _ := c.CombinedOutput() // it ends with a complaint that no output was named
	if d := duration.FindSubmatch(said); d != nil {
		hh, _ := strconv.Atoi(string(d[1]))
		mm, _ := strconv.Atoi(string(d[2]))
		ss, _ := strconv.Atoi(string(d[3]))
		seconds = float64(hh*3600 + mm*60 + ss)
	}
	v := frameSize.FindSubmatch(said)
	if v == nil {
		return 0, 0, 0, errors.New(filepath.Base(f) + " has no picture that can be read")
	}
	w, _ = strconv.Atoi(string(v[1]))
	h, _ = strconv.Atoi(string(v[2]))
	if rotated.Match(said) { // a phone's video is stored lying down
		w, h = h, w
	}
	return w, h, seconds, nil
}

// smaller makes pictures and videos take less room, or no more than op.MaxKB each.
func (m *maker) smaller(op Op, files []string) (r Result, err error) {
	var already []string
	for i, f := range files {
		m.at = int64(i)
		m.step(0)
		limit := int64(op.MaxKB) << 10
		if limit > 0 && size(f) <= limit {
			already = append(already, filepath.Base(f))
			continue
		}
		var out, ext string
		switch Kind(f) {
		case "picture":
			out, ext, err = m.smallerPicture(f, limit)
		case "video":
			out, ext, err = m.smallerVideo(f, limit)
		default:
			return r, errors.New("Pictures, videos and PDFs can be made smaller. " + filepath.Base(f) + " is none of them")
		}
		if err != nil {
			return r, err
		}
		if limit == 0 && size(out) > size(f)*9/10 {
			already = append(already, filepath.Base(f))
			continue
		}
		made, err := m.keep(out, stem(f)+" smaller", ext)
		if err != nil {
			return r, err
		}
		r.Made = append(r.Made, made)
	}
	switch {
	case len(r.Made) == 0:
		r.Note = strings.Join(already, ", ") + " is already about as small as asked"
		return r, nil
	case len(r.Made) == 1:
		r.Note = filepath.Base(r.Made[0]) + " is ready"
	default:
		r.Note = fmt.Sprintf("%d smaller files are ready", len(r.Made))
	}
	return r, nil
}

func (m *maker) smallerPicture(f string, limit int64) (out, ext string, err error) {
	if strings.EqualFold(filepath.Ext(f), ".gif") {
		return "", "", errors.New("A GIF is made smaller by resizing it, such as resize to 50%")
	}
	p, err := readPicture(f)
	if err != nil {
		return "", "", err
	}
	whole := p.Image
	w, h := whole.Bounds().Dx(), whole.Bounds().Dy()
	to := "jpg"
	if !opaque(whole) {
		to = "png"
	}
	long := min(max(w, h), 2560)
	for quality := 80; ; {
		p.Image = whole
		if nw, nh, ok := (Op{Long: long}).Fit(w, h); ok {
			p.Image = scaled(whole, nw, nh)
		}
		if out, err = m.writeAt(p, to, quality); err != nil {
			return "", "", err
		}
		if limit == 0 || size(out) <= limit {
			return out, "." + to, nil
		}
		if quality > 60 && to == "jpg" {
			quality -= 10
		} else if long = long * 3 / 4; long < 200 {
			return "", "", errors.New(filepath.Base(f) + " can't be made that small and still be seen")
		}
	}
}

// writeAt is write with a say in how much a JPEG may lose.
func (m *maker) writeAt(p picture, to string, quality int) (string, error) {
	if to != "jpg" {
		return m.write(p, to)
	}
	var b bytes.Buffer
	img := p.Image
	if !opaque(img) {
		white := image.NewRGBA(img.Bounds())
		draw.Draw(white, white.Rect, image.White, image.Point{}, draw.Src)
		draw.Draw(white, white.Rect, img, img.Bounds().Min, draw.Over)
		img = white
	}
	if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: quality}); err != nil {
		return "", err
	}
	data := b.Bytes()
	if _, gray := p.Image.(*image.Gray); len(p.profile) > 128 && (string(p.profile[16:20]) == "GRAY") == gray {
		data = withProfile(data, "jpg", p.profile)
	}
	out := m.temp(".jpg")
	if err := os.WriteFile(out, data, 0o644); err != nil {
		return "", errors.New("The picture could not be written. The drive may be full")
	}
	return out, nil
}

func (m *maker) smallerVideo(f string, limit int64) (out, ext string, err error) {
	w, h, seconds, err := m.probe(f)
	if err != nil {
		return "", "", err
	}
	short := 1080
	var rate []string
	var kbit int64
	if limit > 0 {
		if seconds < 1 {
			seconds = 1
		}
		kbit = int64(float64(limit)*8/1000*0.93/seconds) - 96 // what is left for the picture beside the sound
		if kbit < 80 {
			return "", "", errors.New(filepath.Base(f) + " is too long to fit in that size")
		}
		switch {
		case kbit < 600:
			short = 480
		case kbit < 1500:
			short = 720
		}
	}
	for try := 0; try < 3; try++ {
		rate = []string{"-crf", "28"}
		sound := "128k"
		if limit > 0 {
			k := strconv.FormatInt(kbit, 10) + "k"
			rate = []string{"-b:v", k, "-maxrate", k, "-bufsize", strconv.FormatInt(kbit*2, 10) + "k"}
			sound = "96k"
		}
		args := []string{"-movflags", "+faststart", "-pix_fmt", "yuv420p", "-c:a", "aac", "-b:a", sound}
		if min(w, h) > short || w%2 != 0 || h%2 != 0 {
			args = append(args, "-vf", scaleFilter(Op{Short: short}))
		}
		out, err = m.ffmpeg(f, "mp4", slices.Concat(args, []string{"-c:v", "libx264"}, rate)...)
		if err != nil && m.ctx.Err() == nil { // a build of FFmpeg without x264
			if limit == 0 {
				rate = []string{"-q:v", "6"}
			}
			out, err = m.ffmpeg(f, "mp4", slices.Concat(args, rate)...)
		}
		if err != nil || limit == 0 || size(out) <= limit {
			return out, ".mp4", err
		}
		kbit = kbit * 8 / 10
	}
	return "", "", errors.New(filepath.Base(f) + " could not be brought under that size")
}
