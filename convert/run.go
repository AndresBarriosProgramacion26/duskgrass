package convert

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"field/arch"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

/* The engines. PDFs are handled by pdfcpu (Apache 2.0), which is part of this program. Sound and video go through
   FFmpeg and office documents through LibreOffice, both run without a window only while they work. */

// Engines are the programs on this PC that do what this program can't. An empty path means it is not there.
type Engines struct {
	FFmpeg    string
	Office    string          // LibreOffice's soffice
	Tesseract string          // for reading words in pictures
	Signature string          // where the picture of the person's signature is kept
	Prepare   func(*exec.Cmd) // such as hiding its window
}

// Result is what was made.
type Result struct {
	Made []string // full paths, all new
	Note string   // the words for the end
}

var kinds = map[string]string{
	".jpg": "picture", ".jpeg": "picture", ".jfif": "picture", ".png": "picture", ".gif": "picture", ".bmp": "picture", ".tif": "picture", ".tiff": "picture", ".webp": "picture", ".heic": "picture", ".heif": "picture",
	// camera raw, Photoshop and design files give the finished picture they carry
	".dng": "picture", ".cr2": "picture", ".cr3": "picture", ".nef": "picture", ".arw": "picture", ".orf": "picture", ".rw2": "picture", ".raf": "picture", ".pef": "picture", ".srw": "picture",
	".psd": "picture", ".psb": "picture", ".sketch": "picture", ".fig": "picture", ".kra": "picture", ".ora": "picture", ".xd": "picture",
	".stl": "model", ".obj": "model", ".3mf": "model",
	".srt": "subtitles", ".vtt": "subtitles",
	".pdf": "pdf",
	".mp3": "sound", ".wav": "sound", ".flac": "sound", ".m4a": "sound", ".aac": "sound", ".ogg": "sound", ".opus": "sound", ".wma": "sound",
	".aif": "sound", ".aiff": "sound", ".amr": "sound", ".wv": "sound", ".ape": "sound", ".ac3": "sound", ".mka": "sound", ".caf": "sound",
	".mp4": "video", ".mkv": "video", ".mov": "video", ".webm": "video", ".avi": "video", ".m4v": "video", ".wmv": "video",
	".flv": "video", ".3gp": "video", ".ts": "video", ".mts": "video", ".m2ts": "video", ".mpg": "video", ".mpeg": "video", ".ogv": "video", ".vob": "video",
	".doc": "document", ".docx": "document", ".odt": "document", ".rtf": "document", ".txt": "document",
	".xls": "document", ".xlsx": "document", ".ods": "document", ".csv": "document",
	".ppt": "document", ".pptx": "document", ".odp": "document",
}

// Kind says what a file is to this package, or "".
func Kind(name string) string { return kinds[strings.ToLower(filepath.Ext(name))] }

var (
	needFFmpeg = errors.New("That needs FFmpeg, which is not on this PC. Say “install FFmpeg” and you are asked before it is")
	needOffice = errors.New("That needs LibreOffice, which is not on this PC. Say “install LibreOffice” and you are asked before it is. It is a large download")
)

func init() { api.DisableConfigDir() } // or pdfcpu would leave a folder of its own among the person's settings

func config() *model.Configuration {
	c := model.NewDefaultConfiguration()
	c.Offline = true
	return c
}

type maker struct {
	ctx      context.Context
	e        Engines
	dir      string // where the new files go
	tmp      string // where they are made
	n        int
	progress func(done, total int64)
	at, of   int64 // which file of how many, for the progress
}

func (m *maker) temp(ext string) string {
	m.n++
	return filepath.Join(m.tmp, strconv.Itoa(m.n)+ext)
}

func (m *maker) step(share int64) { m.progress(m.at*1000+share, m.of*1000) }

// keep gives a finished thing its own name beside the files it came from.
func (m *maker) keep(from, base, ext string) (string, error) {
	if r := []rune(base); len(r) > 180 {
		base = string(r[:180])
	}
	var err error
	for i := 0; i < 20; i++ {
		to := arch.Free(m.dir, base, ext)
		if err = os.Rename(from, to); err == nil {
			return to, nil
		}
		time.Sleep(150 * time.Millisecond) // a virus scanner can hold it for a moment
	}
	return "", errors.New("It was made, but could not be given its name")
}

func stem(file string) string {
	n := filepath.Base(file)
	return strings.TrimSuffix(n, filepath.Ext(n))
}

// Run makes what op says from the files, in the order given. New files land beside the first one. When it fails or is
// stopped, what it had finished stays and is named in the result.
func Run(ctx context.Context, e Engines, op Op, files []string, progress func(done, total int64)) (r Result, err error) {
	if len(files) == 0 {
		return r, errors.New("No files are chosen")
	}
	for _, f := range files {
		if i, err := os.Stat(f); err != nil || !i.Mode().IsRegular() {
			return r, errors.New(filepath.Base(f) + " is not a file that is there")
		}
		if Kind(f) == "" {
			return r, errors.New("I can't work with " + filepath.Base(f))
		}
	}
	m := &maker{ctx: ctx, e: e, dir: filepath.Dir(files[0]), progress: progress, of: int64(len(files))}
	if m.tmp, err = os.MkdirTemp(m.dir, "Duskgrass is making "); err != nil {
		return r, errors.New("Windows does not let Duskgrass write into this folder")
	}
	defer os.RemoveAll(m.tmp)
	defer func() { // what comes from a downloaded file is downloaded too, and Windows should know
		for _, f := range files {
			if note, e := os.ReadFile(f + ":Zone.Identifier"); e == nil && len(note) > 0 {
				for _, made := range r.Made {
					filepath.WalkDir(made, func(p string, d fs.DirEntry, e error) error { // a split is a folder of files
						if e == nil && !d.IsDir() {
							os.WriteFile(p+":Zone.Identifier", note, 0o644)
						}
						return nil
					})
				}
				return
			}
		}
	}()
	defer func() { // a damaged PDF must not take the whole program with it
		if x := recover(); x != nil {
			err = errors.New("That file is damaged and could not be read")
		}
	}()

	switch op.Do {
	case "one-pdf":
		return m.onePDF(files)
	case "convert":
		return m.convert(op.To, files)
	case "read", "searchable":
		for _, f := range files {
			if k := Kind(f); k != "picture" && k != "pdf" {
				return r, errors.New("Text is read from pictures and scanned PDFs. " + filepath.Base(f) + " is neither")
			}
		}
		if op.Do == "read" {
			return m.read(files)
		}
		return m.searchable(files)
	case "resize":
		return m.resize(op, files)
	case "lock", "unlock", "sign":
		for _, f := range files {
			if Kind(f) != "pdf" {
				return r, errors.New("That works on PDFs. " + filepath.Base(f) + " is not one")
			}
		}
		if op.Do == "sign" {
			return m.sign(op, files)
		}
		return m.lock(op, files)
	case "signature":
		return m.keepSignature(files)
	case "rotate", "remove-pages", "take-pages", "split", "smaller", "stamp":
		if op.Do == "smaller" && !slices.ContainsFunc(files, func(f string) bool { return Kind(f) == "pdf" }) {
			return m.smaller(op, files)
		}
		if op.Do == "smaller" && op.MaxKB > 0 {
			return r, errors.New("A size in MB works for pictures and videos, not for PDFs")
		}
		for _, f := range files {
			if Kind(f) != "pdf" {
				return r, errors.New("That works on PDFs. " + filepath.Base(f) + " is not one")
			}
		}
		if (op.Do == "remove-pages" || op.Do == "take-pages") && len(files) > 1 {
			return r, errors.New("Choose one PDF for that")
		}
		for i, f := range files {
			m.at = int64(i)
			m.step(0)
			made, note, err := m.pdf(op, f)
			if err != nil {
				return r, err
			}
			if made != "" {
				r.Made = append(r.Made, made)
			}
			r.Note = note
		}
		if len(files) > 1 {
			r.Note = fmt.Sprintf("%d of %d made", len(r.Made), len(files))
		}
		return r, nil
	}
	return r, ErrWords
}

// plainly turns an engine's error into words.
func plainly(err error, file string) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, context.Canceled):
		return err
	case strings.Contains(strings.ToLower(err.Error()), "password"):
		return errors.New(filepath.Base(file) + " has a password. Unlock it first: choose it and say “unlock this pdf”")
	}
	return errors.New(filepath.Base(file) + " could not be read. It may be damaged")
}

func (m *maker) onePDF(files []string) (r Result, err error) {
	if len(files) == 1 && Kind(files[0]) == "pdf" {
		return r, errors.New("That is one PDF already. Choose more than one to join them")
	}
	var parts []string
	for i, f := range files {
		m.at = int64(i)
		m.step(0)
		p, err := m.asPDF(f)
		if err != nil {
			return r, err
		}
		parts = append(parts, p)
	}
	out := parts[0]
	if len(parts) > 1 {
		out = m.temp(".pdf")
		if err := api.MergeCreateFile(m.ctx, parts, out, false, config()); err != nil {
			return r, plainly(err, files[0])
		}
	} else if parts[0] == files[0] {
		return r, errors.New("That is one PDF already")
	}
	name := stem(files[0])
	if len(files) > 1 {
		name += fmt.Sprintf(" and %d more", len(files)-1)
	}
	made, err := m.keep(out, name, ".pdf")
	if err != nil {
		return r, err
	}
	note := filepath.Base(made) + " is ready"
	if len(files) > 1 {
		note += ", in the order you chose them"
	}
	return Result{[]string{made}, note}, nil
}

// asPDF gives a PDF of the file: itself, or one made in the temporary folder.
func (m *maker) asPDF(f string) (string, error) {
	switch Kind(f) {
	case "pdf":
		return f, nil
	case "picture":
		return m.picturePDF(f)
	case "document":
		return m.office(f, "pdf")
	}
	return "", errors.New(filepath.Base(f) + " can't become a PDF")
}

// picturePDF puts one picture on one page, upright, on A4 lying the way the picture does.
func (m *maker) picturePDF(f string) (string, error) {
	p, err := readPicture(f)
	if err != nil {
		return "", err
	}
	from := f
	// as it is when it can be, so that nothing is lost
	if !slices.Contains([]string{"jpeg", "png", "tiff", "webp"}, p.kind) || p.turn != 1 {
		to := "png"
		if p.kind == "jpeg" {
			to = "jpg"
		}
		if from, err = m.write(p, to); err != nil {
			return "", err
		}
	}
	size := "A4"
	if b := p.Bounds(); b.Dx() > b.Dy() {
		size = "A4L"
	}
	imp, err := api.Import("formsize:"+size+", position:c, scalefactor:1.0 rel", types.POINTS)
	if err != nil {
		return "", err
	}
	out := m.temp(".pdf")
	if err := api.ImportImagesFile(m.ctx, []string{from}, out, imp, config()); err != nil {
		return "", plainly(err, f)
	}
	return out, nil
}

func (m *maker) write(p picture, to string) (string, error) {
	out := m.temp("." + to)
	f, err := os.Create(out)
	if err == nil {
		err = errors.Join(p.write(f, to), f.Close())
	}
	if err != nil {
		return "", errors.New("The picture could not be written. The drive may be full")
	}
	return out, nil
}

func (m *maker) convert(to string, files []string) (r Result, err error) {
	same := 0
	for i, f := range files {
		m.at = int64(i)
		m.step(0)
		ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(f)), ".")
		if endings[ext] == to {
			same++
			continue
		}
		out, err := m.one(to, f)
		if err != nil {
			return r, err
		}
		made, err := m.keep(out, stem(f), "."+to)
		if err != nil {
			return r, err
		}
		r.Made = append(r.Made, made)
	}
	switch {
	case len(r.Made) == 0:
		return r, errors.New("Already " + strings.ToUpper(to))
	case len(r.Made) == 1:
		r.Note = filepath.Base(r.Made[0]) + " is ready"
	default:
		r.Note = fmt.Sprintf("%d %s files are ready", len(r.Made), strings.ToUpper(to))
	}
	if same > 0 {
		r.Note += fmt.Sprintf(". %d already were", same)
	}
	return r, nil
}

// one makes one file of the kind to from f, in the temporary folder.
func (m *maker) one(to, f string) (string, error) {
	kind := Kind(f)
	cant := errors.New(filepath.Base(f) + " can't become " + strings.ToUpper(to))
	switch to {
	case "pdf":
		return m.asPDF(f)
	case "docx", "odt", "xlsx", "ods", "txt", "csv":
		if from := officeFrom(to); !slices.Contains(from, ending(f)) {
			return "", cant
		}
		return m.office(f, to)
	case "srt", "vtt":
		if kind != "subtitles" {
			return "", cant
		}
		text, err := subtitles(f, to)
		if err != nil {
			return "", err
		}
		out := m.temp("." + to)
		return out, m.put(out, []byte(text))
	case "stl", "obj", "3mf":
		if kind != "model" {
			return "", cant
		}
		t, err := readModel(f)
		if err != nil {
			return "", err
		}
		var b bytes.Buffer
		if err := writeModel(&b, t, to); err != nil {
			return "", err
		}
		out := m.temp("." + to)
		return out, m.put(out, b.Bytes())
	case "jpg", "png":
		if kind == "pdf" {
			return "", errors.New("Turning PDF pages into pictures is not built yet")
		}
		var p picture
		var err error
		switch kind {
		case "picture":
			p, err = readPicture(f)
		case "model": // a still picture of it
			var img *image.NRGBA
			if img, _, err = renderModel(f, 1600, 1200); err == nil {
				p = picture{Image: img}
			}
		default:
			return "", cant
		}
		if err != nil {
			return "", err
		}
		return m.write(p, to)
	case "webp", "gif":
		if kind == "video" && to == "gif" {
			return m.ffmpeg(f, to, "-vf", "fps=12,scale='min(640,iw)':-1:flags=lanczos,split[a][b];[a]palettegen[p];[b][p]paletteuse")
		}
		if kind != "picture" {
			return "", cant
		}
		p, err := readPicture(f) // FFmpeg would not turn a photo the right way up
		if err != nil {
			return "", err
		}
		up, err := m.write(p, "png")
		if err != nil {
			return "", err
		}
		return m.ffmpeg(up, to)
	case "mp3", "wav", "flac", "m4a":
		if kind != "sound" && kind != "video" {
			return "", cant
		}
		args := []string{"-vn"}
		if to == "mp3" {
			args = append(args, "-q:a", "2")
		}
		if to == "m4a" {
			args = append(args, "-c:a", "aac", "-b:a", "192k")
		}
		return m.ffmpeg(f, to, args...)
	case "mp4", "webm":
		if kind != "video" {
			return "", cant
		}
		if to == "webm" {
			return m.ffmpeg(f, to)
		}
		// most videos only need a new wrapper, which takes seconds and loses nothing
		out, err := m.ffmpeg(f, to, "-c", "copy", "-movflags", "+faststart")
		if err != nil && m.ctx.Err() == nil && m.e.FFmpeg != "" {
			return m.ffmpeg(f, to, "-pix_fmt", "yuv420p", "-movflags", "+faststart")
		}
		return out, err
	}
	return "", cant
}

var duration = regexp.MustCompile(`Duration: (\d+):(\d\d):(\d\d)`)

func (m *maker) ffmpeg(from, to string, args ...string) (string, error) {
	if m.e.FFmpeg == "" {
		return "", needFFmpeg
	}
	out := m.temp("." + to)
	// only files: a playlist must not make it fetch anything
	all := append([]string{"-hide_banner", "-nostdin", "-nostats", "-protocol_whitelist", "file,pipe", "-i", from}, args...)
	c := exec.CommandContext(m.ctx, m.e.FFmpeg, append(all, "-progress", "pipe:1", out)...)
	if m.e.Prepare != nil {
		m.e.Prepare(c)
	}
	said, err := c.StdoutPipe()
	if err != nil {
		return "", err
	}
	info, err := c.StderrPipe()
	if err != nil {
		return "", err
	}
	if err := c.Start(); err != nil {
		return "", errors.New("FFmpeg could not start")
	}
	length := make(chan int64, 1)
	read := make(chan struct{})
	go func() {
		defer close(read)
		s := bufio.NewScanner(info)
		for s.Scan() {
			if d := duration.FindStringSubmatch(s.Text()); d != nil && len(length) == 0 {
				h, _ := strconv.ParseInt(d[1], 10, 64)
				min, _ := strconv.ParseInt(d[2], 10, 64)
				sec, _ := strconv.ParseInt(d[3], 10, 64)
				length <- (h*3600 + min*60 + sec) * 1e6
			}
		}
		io.Copy(io.Discard, info)
	}()
	s, total := bufio.NewScanner(said), int64(0)
	for s.Scan() {
		if v, ok := strings.CutPrefix(s.Text(), "out_time_us="); ok {
			select {
			case total = <-length:
			default:
			}
			if at, err := strconv.ParseInt(v, 10, 64); err == nil && total > 0 && at > 0 {
				m.step(min(at*1000/total, 999))
			}
		}
	}
	<-read
	if err := c.Wait(); err != nil {
		if m.ctx.Err() != nil {
			return "", m.ctx.Err()
		}
		return "", errors.New(filepath.Base(from) + " could not be converted. It may be damaged or have no sound or picture")
	}
	return out, nil
}

// office makes a PDF of a document with LibreOffice, with settings of its own that are gone afterwards, so that it
// neither waits for an open LibreOffice nor leaves anything behind.
func (m *maker) office(f, to string) (string, error) {
	if m.e.Office == "" {
		return "", needOffice
	}
	own, err := os.MkdirTemp("", "duskgrass-office-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(own)
	out := m.temp("")
	if err := os.Mkdir(out, 0o755); err != nil {
		return "", err
	}
	// a document from a stranger: its macros stay off and it may not fetch what it links to
	if err := os.MkdirAll(filepath.Join(own, "user"), 0o700); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(own, "user", "registrymodifications.xcu"), []byte(officeSafe), 0o600); err != nil {
		return "", err
	}
	profile := filepath.ToSlash(own)
	if !strings.HasPrefix(profile, "/") {
		profile = "/" + profile
	}
	ctx, stop := context.WithTimeout(m.ctx, 5*time.Minute)
	defer stop()
	args := []string{"-env:UserInstallation=file://" + strings.ReplaceAll(profile, " ", "%20"), "--headless", "--norestore"}
	if Kind(f) == "pdf" {
		args = append(args, "--infilter=writer_pdf_import")
	}
	as := to
	switch to {
	case "txt":
		as = "txt:Text (encoded):UTF8"
	case "csv":
		as = "csv:Text - txt - csv (StarCalc):44,34,76"
	}
	c := exec.CommandContext(ctx, m.e.Office, append(args, "--convert-to", as, "--outdir", out, f)...)
	if m.e.Prepare != nil {
		m.e.Prepare(c)
	}
	c.WaitDelay = 5 * time.Second
	err = c.Run()
	made := filepath.Join(out, stem(f)+"."+to)
	if _, gone := os.Stat(made); err != nil || gone != nil {
		if m.ctx.Err() != nil {
			return "", m.ctx.Err()
		}
		return "", errors.New("LibreOffice could not make a " + strings.ToUpper(to) + " of " + filepath.Base(f))
	}
	return made, nil
}

// officeFrom says which files LibreOffice can make into to.
func officeFrom(to string) []string {
	text := []string{".doc", ".docx", ".odt", ".rtf", ".txt", ".pdf"}
	switch to {
	case "xlsx", "ods", "csv":
		return []string{".xls", ".xlsx", ".ods", ".csv"}
	}
	return text
}

const officeSafe = `<?xml version="1.0" encoding="UTF-8"?>
<oor:items xmlns:oor="http://openoffice.org/2001/registry">
<item oor:path="/org.openoffice.Office.Common/Security/Scripting"><prop oor:name="MacroSecurityLevel" oor:op="fuse"><value>3</value></prop></item>
<item oor:path="/org.openoffice.Office.Common/Security/Scripting"><prop oor:name="DisableMacrosExecution" oor:op="fuse"><value>true</value></prop></item>
<item oor:path="/org.openoffice.Office.Common/Security/Scripting"><prop oor:name="BlockUntrustedRefererLinks" oor:op="fuse"><value>true</value></prop></item>
</oor:items>
`

func (m *maker) put(file string, data []byte) error {
	if err := os.WriteFile(file, data, 0o644); err != nil {
		return errors.New("It could not be written. The drive may be full")
	}
	return nil
}

// pdf does one of the changes to one PDF. made is "" when there was nothing to gain.
func (m *maker) pdf(op Op, f string) (made, note string, err error) {
	count, err := api.PageCountFile(m.ctx, f)
	if err != nil {
		return "", "", plainly(err, f)
	}
	var pages []string
	var picked []int
	if op.Pages != "" {
		if picked, err = Pages(op.Pages, count); err != nil {
			return "", "", err
		}
		for _, n := range picked {
			pages = append(pages, strconv.Itoa(n))
		}
	}
	out, name, c := m.temp(".pdf"), stem(f), config()
	switch op.Do {
	case "rotate":
		err, name = api.RotateFile(m.ctx, f, out, op.Turn, pages, c), name+" turned"
	case "take-pages":
		err, name = api.CollectFile(m.ctx, f, out, pages, c), name+" pages "+op.Pages
	case "remove-pages":
		if len(picked) == count {
			return "", "", errors.New("That would remove every page")
		}
		err, name = api.RemovePagesFile(m.ctx, f, out, pages, c), name+" without pages "+op.Pages
	case "stamp":
		for _, r := range op.Text {
			if r > 0xff {
				return "", "", errors.New("Stamps can only be written in Latin letters")
			}
		}
		if len(op.Text) > 80 {
			return "", "", errors.New("A stamp has to be short")
		}
		err, name = api.AddTextWatermarksFile(m.ctx, f, out, nil, true, op.Text, "fontname:Helvetica, points:48, scalefactor:0.8 rel, rotation:45, opacity:0.35, fillcolor:#808080", c), name+" stamped"
	case "smaller":
		if err = api.OptimizeFile(m.ctx, f, out, c, nil); err == nil {
			before, e1 := os.Stat(f)
			after, e2 := os.Stat(out)
			if e1 != nil || e2 != nil {
				return "", "", errors.New("It could not be made")
			}
			if after.Size() > before.Size()*95/100 {
				return "", filepath.Base(f) + " is already about as small as it gets without losing quality", nil
			}
			name += " smaller"
		}
	case "split":
		if count < 2 {
			return "", "", errors.New(filepath.Base(f) + " has only one page")
		}
		folder := m.temp("")
		if err := os.Mkdir(folder, 0o755); err != nil {
			return "", "", err
		}
		if err := api.SplitFile(m.ctx, f, folder, 1, c); err != nil {
			return "", "", plainly(err, f)
		}
		made, err = m.keep(folder, name+" pages", "")
		return made, fmt.Sprintf("%d pages are in %s", count, filepath.Base(made)), err
	}
	if err != nil {
		return "", "", plainly(err, f)
	}
	if made, err = m.keep(out, name, ".pdf"); err != nil {
		return "", "", err
	}
	return made, filepath.Base(made) + " is ready", nil
}
