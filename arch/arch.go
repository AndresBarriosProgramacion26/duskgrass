// Package arch looks into archives, unpacks them and makes zip files.
//
// Unpacking trusts nothing in the archive: a name can't leave the folder, links are left out, and the size is counted
// while writing, whatever the archive claims.
package arch

import (
	"archive/tar"
	"archive/zip"
	"compress/bzip2"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/bodgit/sevenzip"
	"github.com/klauspost/compress/zstd"
	"github.com/nwaples/rardecode/v2"
	"github.com/ulikunitz/xz"
)

var (
	ErrPassword = errors.New("This archive has a password")
	ErrWrong    = errors.New("That is not its password")
	ErrOutside  = errors.New("This archive tries to write outside its own folder. Nothing was extracted")
	ErrSpace    = errors.New("There is not enough room for what is in it")
	ErrBroken   = errors.New("The archive is damaged or not complete")
	ErrMany     = errors.New("There are too many files in it")
	errStop     = errors.New("stop")
)

const mostFiles = 200000

// entry is one thing in an archive. read is valid only until the next entry.
type entry struct {
	name   string
	size   int64 // as the archive claims; -1 when it does not say
	folder bool
	link   bool
	time   time.Time
	read   func() (io.ReadCloser, error)
}

func has(name string, ends ...string) bool {
	for _, e := range ends {
		if strings.HasSuffix(strings.ToLower(name), e) {
			return true
		}
	}
	return false
}

// Base is the name without the ending of the archive.
func Base(name string) string {
	name = filepath.Base(name)
	for _, e := range []string{".tar.gz", ".tar.bz2", ".tar.xz", ".tar.zst"} {
		if has(name, e) && len(name) > len(e) {
			return name[:len(name)-len(e)]
		}
	}
	if b := strings.TrimSuffix(name, filepath.Ext(name)); b != "" {
		return b
	}
	return name
}

// walk calls f for everything in the archive, in its own order.
func walk(ctx context.Context, p, password string, f func(e entry) error) error {
	n := 0
	each := func(e entry) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if n++; n > mostFiles {
			return ErrMany
		}
		return f(e)
	}
	switch {
	case has(p, ".zip", ".cbz", ".jar", ".apk"): // comics and apps are zip files by another name
		return walkZip(p, password, each)
	case has(p, ".7z"):
		return walk7z(p, password, each)
	case has(p, ".rar", ".cbr"):
		return walkRar(p, password, each)
	}
	return walkTar(ctx, p, each)
}

func broken(err error) error {
	for _, e := range []error{ErrPassword, ErrWrong, ErrOutside, ErrSpace, ErrMany, errStop, context.Canceled, context.DeadlineExceeded} {
		if errors.Is(err, e) {
			return e
		}
	}
	var p *fs.PathError
	if err == nil || errors.As(err, &p) {
		return err
	}
	return ErrBroken
}

func walkZip(p, password string, f func(entry) error) error {
	z, err := zip.OpenReader(p)
	if err != nil {
		return err
	}
	defer z.Close()
	for _, x := range z.File {
		m := x.Mode()
		name := x.Name
		if x.NonUTF8 && !utf8.ValidString(name) {
			name = dos(name)
		}
		e := entry{name: name, size: int64(x.UncompressedSize64), folder: m.IsDir() || strings.HasSuffix(name, "/") || strings.HasSuffix(name, `\`), link: m&fs.ModeSymlink != 0, time: x.Modified}
		e.read = x.Open
		if x.Flags&1 != 0 {
			e.read = func() (io.ReadCloser, error) { return openLocked(x, password) }
		}
		if err := f(e); err != nil {
			return err
		}
	}
	return nil
}

func walk7z(p, password string, f func(entry) error) error {
	z, err := sevenzip.OpenReaderWithPassword(p, password)
	locked := func(err error) error {
		var r *sevenzip.ReadError
		if err == nil || !errors.As(err, &r) || !r.Encrypted {
			return err
		}
		if password == "" {
			return ErrPassword
		}
		return ErrWrong
	}
	if err != nil {
		return locked(err)
	}
	defer z.Close()
	for _, x := range z.File {
		m := x.Mode()
		if err := f(entry{name: x.Name, size: int64(x.UncompressedSize), folder: m.IsDir(), link: m&fs.ModeSymlink != 0, time: x.Modified, read: func() (io.ReadCloser, error) {
			r, err := x.Open()
			if err != nil {
				return nil, locked(err)
			}
			return &wrapped{r, locked}, nil
		}}); err != nil {
			return err
		}
	}
	return nil
}

// wrapped gives the errors of a reader their plain meaning.
type wrapped struct {
	io.ReadCloser
	say func(error) error
}

func (w *wrapped) Read(b []byte) (int, error) {
	n, err := w.ReadCloser.Read(b)
	if err != nil && err != io.EOF {
		err = w.say(err)
	}
	return n, err
}

func walkRar(p, password string, f func(entry) error) error {
	opts := []rardecode.Option{rardecode.MaxDictionarySize(512 << 20)}
	if password != "" {
		opts = append(opts, rardecode.Password(password))
	}
	locked := func(err error) error {
		switch {
		case errors.Is(err, rardecode.ErrArchiveEncrypted), errors.Is(err, rardecode.ErrArchivedFileEncrypted):
			return ErrPassword
		case errors.Is(err, rardecode.ErrBadPassword), password != "" && errors.Is(err, rardecode.ErrBadFileChecksum):
			return ErrWrong
		}
		return err
	}
	z, err := rardecode.OpenReader(p, opts...)
	if err != nil {
		return locked(err)
	}
	defer z.Close()
	for {
		h, err := z.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return locked(err)
		}
		size := h.UnPackedSize
		if h.UnKnownSize {
			size = -1
		}
		if err := f(entry{name: h.Name, size: size, folder: h.IsDir, link: h.LinkType != 0, time: h.ModificationTime, read: func() (io.ReadCloser, error) {
			if h.Encrypted && password == "" {
				return nil, ErrPassword
			}
			return &wrapped{io.NopCloser(&z.Reader), locked}, nil
		}}); err != nil {
			return err
		}
	}
}

type stoppable struct {
	io.Reader
	ctx context.Context
}

func (s stoppable) Read(b []byte) (int, error) {
	if s.ctx.Err() != nil {
		return 0, s.ctx.Err()
	}
	return s.Reader.Read(b)
}

func walkTar(ctx context.Context, p string, f func(entry) error) error {
	file, err := os.Open(p)
	if err != nil {
		return err
	}
	defer file.Close()
	var r io.Reader = stoppable{file, ctx}
	switch {
	case has(p, ".gz", ".tgz"):
		r, err = gzip.NewReader(r)
	case has(p, ".bz2", ".tbz2"):
		r = bzip2.NewReader(r)
	case has(p, ".xz", ".txz"):
		r, err = xz.NewReader(r)
	case has(p, ".zst", ".tzst"):
		var z *zstd.Decoder
		// a made-up file may ask for any amount of memory
		if z, err = zstd.NewReader(r, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(256<<20)); err == nil {
			defer z.Close()
			r = z
		}
	}
	if err != nil {
		return err
	}
	t := tar.NewReader(r)
	for {
		h, err := t.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if h.Typeflag == tar.TypeXGlobalHeader {
			continue
		}
		if err := f(entry{name: h.Name, size: h.Size, folder: h.Typeflag == tar.TypeDir, link: h.Typeflag != tar.TypeDir && h.Typeflag != tar.TypeReg, time: h.ModTime, read: func() (io.ReadCloser, error) { return io.NopCloser(t), nil }}); err != nil {
			return err
		}
	}
}

// Item is one file in the list of an archive.
type Item struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

// Listing is what can be said about an archive without unpacking it.
type Listing struct {
	Items  []Item `json:"items"`
	Files  int    `json:"files"`
	Size   int64  `json:"size"`
	More   bool   `json:"more,omitempty"`   // there are others than these
	Locked bool   `json:"locked,omitempty"` // it opens only with its password
}

// List names what is in an archive, at most the first most files.
func List(ctx context.Context, p, password string, most int) (Listing, error) {
	l := Listing{Items: []Item{}}
	tried := false
	err := broken(walk(ctx, p, password, func(e entry) error {
		if e.folder {
			return nil
		}
		l.Files++
		l.Size += max(e.size, 0)
		if len(l.Items) < most {
			l.Items = append(l.Items, Item{strings.ReplaceAll(e.name, `\`, "/"), e.size})
		}
		if !tried && !e.link && e.size != 0 { // the names may be open while the files are not
			tried = true
			r, err := e.read()
			if err == nil {
				_, err = r.Read(make([]byte, 1))
				r.Close()
			}
			if err = broken(err); err == ErrPassword || err == ErrWrong {
				l.Locked = true
			}
		}
		return nil
	}))
	l.More = l.Files > len(l.Items)
	switch err {
	case context.DeadlineExceeded: // a long packed tar has to be read to its end; its beginning is enough here
		l.More, err = true, nil
	case ErrPassword:
		l.Locked, err = true, nil
	}
	return l, err
}

// inside turns a name in an archive into a path below the folder it is unpacked to.
func inside(name string) (string, error) {
	name = strings.ReplaceAll(name, `\`, "/")
	if strings.HasPrefix(name, "/") || len(name) > 1 && name[1] == ':' && (len(name) == 2 || name[2] == '/') {
		return "", ErrOutside
	}
	var l []string
	for _, s := range strings.Split(name, "/") {
		if s == "" || s == "." {
			continue
		}
		if s == ".." {
			return "", ErrOutside
		}
		l = append(l, fits(s))
	}
	return filepath.Join(l...), nil
}

// fits makes one part of a name into one Windows accepts. A colon would hide the data in a stream beside the file.
func fits(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`:*?"<>|`, r) {
			return '_'
		}
		return r
	}, s)
	if t := strings.TrimRight(s, ". "); t != s {
		s = t + "_"
	}
	base, _, _ := strings.Cut(s, ".")
	switch base = strings.ToUpper(strings.TrimSpace(base)); {
	case base == "CON", base == "PRN", base == "AUX", base == "NUL", base == "CONIN$", base == "CONOUT$", len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) && base[3] >= '0' && base[3] <= '9':
		s = "_" + s
	}
	if len(s) > 240 {
		e := path.Ext(s)
		if len(e) > 20 {
			e = ""
		}
		s = strings.ToValidUTF8(s[:240-len(e)], "") + e
	}
	return s
}

// Job is one unpacking.
type Job struct {
	From, Password string
	Room           int64                   // bytes that may be written
	Mark           func(file string)       // called for each finished file
	Progress       func(done, total int64) // total is 0 when the archive does not say
}

// Result says what came out.
type Result struct {
	Files int
	Links int // left out
}

// Extract unpacks into the empty folder to. After an error the folder holds a part, for the caller to remove.
func (j Job) Extract(ctx context.Context, to string) (r Result, err error) {
	var total, done int64
	if !has(j.From, ".gz", ".tgz", ".bz2", ".tbz2", ".xz", ".txz", ".zst", ".tzst") { // these would have to be read twice
		if err := broken(walk(ctx, j.From, j.Password, func(e entry) error { total += max(e.size, 0); return nil })); err != nil {
			return r, err
		}
		if total > j.Room {
			return r, ErrSpace
		}
	}
	buf := make([]byte, 256<<10)
	err = walk(ctx, j.From, j.Password, func(e entry) error {
		if e.link {
			r.Links++
			return nil
		}
		name, err := inside(e.name)
		if err != nil {
			return err
		}
		if name == "" {
			return nil
		}
		p := filepath.Join(to, name)
		if e.folder {
			return os.MkdirAll(p, 0o755)
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		in, err := e.read()
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := create(p)
		if err != nil {
			return err
		}
		for {
			n, rerr := in.Read(buf)
			if done += int64(n); done > j.Room {
				out.Close()
				return ErrSpace
			}
			if _, err := out.Write(buf[:n]); err != nil {
				out.Close()
				return err
			}
			if j.Progress != nil && n > 0 {
				j.Progress(done, total)
			}
			if rerr == io.EOF {
				break
			}
			if rerr == nil {
				rerr = ctx.Err()
			}
			if rerr != nil {
				out.Close()
				return rerr
			}
		}
		if err := out.Close(); err != nil {
			return err
		}
		if j.Mark != nil {
			j.Mark(out.Name())
		}
		if !e.time.IsZero() && e.time.Year() > 1980 { // last, because marking a file changes its time
			os.Chtimes(out.Name(), e.time, e.time)
		}
		r.Files++
		return nil
	})
	return r, broken(err)
}

// create makes a new file and never writes into one that is there: two names can become the same on Windows.
func create(p string) (*os.File, error) {
	e := filepath.Ext(p)
	for i := 1; ; i++ {
		at := p
		if i > 1 {
			at = fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(p, e), i, e)
		}
		f, err := os.OpenFile(at, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if !errors.Is(err, fs.ErrExist) || i > 999 {
			return f, err
		}
	}
}

// Free gives the first name in dir that nothing has yet: "Photos", "Photos (2)".
func Free(dir, base, ext string) string {
	for i := 1; ; i++ {
		p := filepath.Join(dir, base+ext)
		if i > 1 {
			p = filepath.Join(dir, fmt.Sprintf("%s (%d)%s", base, i, ext))
		}
		if _, err := os.Lstat(p); errors.Is(err, fs.ErrNotExist) || i > 9999 {
			return p
		}
	}
}

// Lift gives what should be kept: the one thing in it when there is just one, else to itself.
func Lift(to string) string {
	l, err := os.ReadDir(to)
	if err == nil && len(l) == 1 {
		return filepath.Join(to, l[0].Name())
	}
	return to
}

// Zip packs the named files and folders of dir into the new file to. Links are left out.
func Zip(ctx context.Context, to, dir string, names []string, progress func(done, total int64)) (r Result, err error) {
	var total, done int64
	type one struct {
		path, name string
		info       fs.FileInfo
	}
	var l []one
	for _, n := range names {
		err := filepath.WalkDir(filepath.Join(dir, n), func(p string, d fs.DirEntry, err error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err != nil {
				return err
			}
			i, err := d.Info()
			if err != nil {
				return err
			}
			if !d.IsDir() && !i.Mode().IsRegular() {
				r.Links++
				return nil
			}
			rel, err := filepath.Rel(dir, p)
			if err != nil {
				return err
			}
			if len(l) == mostFiles {
				return ErrMany
			}
			l = append(l, one{p, filepath.ToSlash(rel), i})
			if !d.IsDir() {
				total += i.Size() / cost(d.Name())
			}
			return nil
		})
		if err != nil {
			return r, err
		}
	}
	out, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return r, err
	}
	defer func() {
		if e := out.Close(); err == nil {
			err = e
		}
	}()
	z := zip.NewWriter(out)
	buf := make([]byte, 256<<10)
	for _, x := range l {
		h, err := zip.FileInfoHeader(x.info)
		if err != nil {
			return r, err
		}
		if h.Name = x.name; x.info.IsDir() {
			h.Name += "/"
			if _, err := z.CreateHeader(h); err != nil {
				return r, err
			}
			continue
		}
		if h.Method = zip.Deflate; packed(x.name) {
			h.Method = zip.Store
		}
		w, err := z.CreateHeader(h)
		if err != nil {
			return r, err
		}
		in, err := os.Open(x.path)
		if err != nil {
			return r, err
		}
		var read, told int64
		for {
			n, rerr := in.Read(buf)
			if _, err := w.Write(buf[:n]); err != nil {
				in.Close()
				return r, err
			}
			read += int64(n)
			part := read / cost(x.name)
			done, told = done+part-told, part
			if progress != nil {
				progress(done, total)
			}
			if rerr == io.EOF {
				break
			}
			if rerr == nil {
				rerr = ctx.Err()
			}
			if rerr != nil {
				in.Close()
				return r, rerr
			}
		}
		in.Close()
		r.Files++
	}
	return r, z.Close()
}

func packed(name string) bool {
	return has(name, ".jpg", ".jpeg", ".png", ".webp", ".avif", ".heic", ".gif", ".mp4", ".mkv", ".mov", ".webm", ".mp3", ".m4a", ".aac", ".ogg", ".opus", ".flac", ".zip", ".7z", ".rar", ".gz", ".xz", ".bz2", ".zst", ".docx", ".xlsx", ".pptx", ".apk", ".jar", ".gguf")
}

// cost is how many bytes of a file count as one in the progress of packing. One that is packed already is only copied
// in, many times faster than squeezing the others, and counting it in full would make the time left jump.
func cost(name string) int64 {
	if packed(name) {
		return 8
	}
	return 1
}

// dos reads a name written by an old zip program.
func dos(s string) string {
	const high = "ÇüéâäàåçêëèïîìÄÅÉæÆôöòûùÿÖÜ¢£¥₧ƒáíóúñÑªº¿⌐¬½¼¡«»░▒▓│┤╡╢╖╕╣║╗╝╜╛┐└┴┬├─┼╞╟╚╔╩╦╠═╬╧╨╤╥╙╘╒╓╫╪┘┌█▄▌▐▀αßΓπΣσµτΦΘΩδ∞φε∩≡±≥≤⌠⌡÷≈°∙·√ⁿ²■\u00a0"
	h := []rune(high)
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] < 0x80 {
			b.WriteByte(s[i])
		} else {
			b.WriteRune(h[s[i]-0x80])
		}
	}
	return b.String()
}
