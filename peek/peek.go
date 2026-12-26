// Package peek reads just enough of a file to show what is in it: the start of a text, the words of an Office file,
// the first rows of a table. It never changes a file, never runs anything in it and never reads more than it needs.
package peek

import (
	"bytes"
	"encoding/csv"
	"io"
	"path/filepath"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// View is what can be shown of one file.
type View struct {
	Kind  string     `json:"kind"`            // picture, video, sound, pdf, text, words, table, slides, archive, or none
	Text  string     `json:"text,omitempty"`  // text
	Mark  bool       `json:"mark,omitempty"`  // the text is Markdown
	Words []Para     `json:"words,omitempty"` // words and slides
	Rows  [][]string `json:"rows,omitempty"`  // table
	Sheet string     `json:"sheet,omitempty"` // the name of the sheet the rows are from
	Cut   bool       `json:"cut,omitempty"`   // there is more than is shown
	Note  string     `json:"note,omitempty"`  // why there is nothing to show
	Made  bool       `json:"made,omitempty"`  // a picture drawn from the file, so its size is not the file's
}

// Para is one paragraph, or the start of a slide.
type Para struct {
	Text  string `json:"text"`
	Head  bool   `json:"head,omitempty"`
	Slide int    `json:"slide,omitempty"`
}

const (
	mostText  = 200 << 10
	mostRows  = 200
	mostCells = 30
	mostParas = 500
)

// Types are the files the web view shows by itself, with the type each is served as. Nothing else is ever served raw.
var Types = map[string]string{
	".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".jfif": "image/jpeg", ".png": "image/png", ".gif": "image/gif", ".webp": "image/webp", ".avif": "image/avif", ".bmp": "image/bmp", ".ico": "image/x-icon", ".svg": "image/svg+xml",
	".mp4": "video/mp4", ".m4v": "video/mp4", ".mov": "video/mp4", ".webm": "video/webm", ".mkv": "video/x-matroska", ".ogv": "video/ogg",
	".mp3": "audio/mpeg", ".m4a": "audio/mp4", ".aac": "audio/aac", ".wav": "audio/wav", ".flac": "audio/flac", ".ogg": "audio/ogg", ".oga": "audio/ogg", ".opus": "audio/ogg",
	".pdf": "application/pdf", ".ai": "application/pdf", // Illustrator saves a PDF inside
}

func ext(name string) string { return strings.ToLower(filepath.Ext(name)) }

// Raw says how a file is served as it is, or "" when it may not be.
func Raw(name string) string { return Types[ext(name)] }

// Archive reports whether Duskgrass can look into the file as an archive.
func Archive(name string) bool {
	n := strings.ToLower(name)
	for _, e := range []string{".zip", ".7z", ".rar", ".tar", ".tar.gz", ".tgz", ".tar.bz2", ".tbz2", ".tar.xz", ".txz", ".tar.zst", ".tzst", ".cbz", ".cbr", ".jar", ".apk"} {
		if strings.HasSuffix(n, e) {
			return true
		}
	}
	return false
}

// Look says what can be shown of the file called name.
func Look(name string, f io.ReaderAt, size int64) View {
	switch t := Raw(name); {
	case strings.HasPrefix(t, "image/"):
		return View{Kind: "picture"}
	case strings.HasPrefix(t, "video/"):
		return View{Kind: "video"}
	case strings.HasPrefix(t, "audio/"):
		return View{Kind: "sound"}
	case t != "":
		return View{Kind: "pdf"}
	}
	if size == 0 {
		return View{Kind: "none", Note: "This file is empty"}
	}
	if Archive(name) {
		return View{Kind: "archive"}
	}
	var v View
	var err error
	switch ext(name) {
	case ".docx", ".docm", ".dotx":
		v, err = document(f, size)
	case ".xlsx", ".xlsm":
		v, err = sheet(f, size)
	case ".pptx", ".ppsx", ".pptm":
		v, err = slides(f, size)
	case ".odt":
		v, err = openDocument(f, size, false)
	case ".odp":
		v, err = openDocument(f, size, true)
	case ".ods":
		v, err = openSheet(f, size)
	case ".epub":
		v, err = book(f, size)
	case ".rtf":
		v, err = richText(f, size)
	case ".eml":
		v, err = letter(f, size)
	default:
		return text(name, f, size)
	}
	if err != nil {
		return View{Kind: "none", Note: "It could not be read. It may have a password"}
	}
	return v
}

func text(name string, f io.ReaderAt, size int64) View {
	b := make([]byte, min(size, mostText))
	n, err := f.ReadAt(b, 0)
	if b = b[:n]; n == 0 && err != nil {
		return View{Kind: "none", Note: "It could not be read"}
	}
	cut := size > int64(n)
	s, ok := Decode(b, cut)
	if !ok {
		return View{Kind: "none"}
	}
	if e := ext(name); e == ".csv" || e == ".tsv" {
		if rows, more := table(s, e == ".tsv", cut); len(rows) > 0 {
			return View{Kind: "table", Rows: rows, Cut: more}
		}
	}
	return View{Kind: "text", Text: s, Cut: cut, Mark: ext(name) == ".md" || ext(name) == ".markdown"}
}

// High are the letters 0x80 to 0x9f of an older Windows file.
const High = "€\u0081‚ƒ„…†‡ˆ‰Š‹Œ\u008dŽ\u008f\u0090‘’“”•–—˜™š›œ\u009džŸ"

// Decode turns the start of a file into text, or says that it is not text. cut means that b may end inside a letter.
func Decode(b []byte, cut bool) (string, bool) {
	wide := func(little bool) (string, bool) {
		u := make([]uint16, 0, len(b)/2)
		for i := 2; i+1 < len(b); i += 2 {
			if little {
				u = append(u, uint16(b[i])|uint16(b[i+1])<<8)
			} else {
				u = append(u, uint16(b[i+1])|uint16(b[i])<<8)
			}
		}
		return string(utf16.Decode(u)), true
	}
	switch {
	case bytes.HasPrefix(b, []byte{0xff, 0xfe}):
		return wide(true)
	case bytes.HasPrefix(b, []byte{0xfe, 0xff}):
		return wide(false)
	}
	b = bytes.TrimPrefix(b, []byte{0xef, 0xbb, 0xbf})
	odd := 0
	for _, c := range b {
		if c == 0 {
			return "", false
		}
		if c < 32 && c != '\n' && c != '\r' && c != '\t' && c != '\f' && c != 27 {
			odd++
		}
	}
	if odd*50 > len(b) {
		return "", false
	}
	if cut { // leave out half a letter at the end
		for i := 0; i < 3 && len(b) > 0 && !utf8.Valid(b[max(0, len(b)-4):]); i++ {
			if r, n := utf8.DecodeLastRune(b); r == utf8.RuneError && n <= 1 {
				b = b[:len(b)-1]
			} else {
				break
			}
		}
	}
	if utf8.Valid(b) {
		return string(b), true
	}
	high := 0
	r := make([]rune, len(b)) // an older Windows file
	for i, c := range b {
		if r[i] = rune(c); c >= 0x80 {
			high++
			if c < 0xa0 {
				r[i] = []rune(High)[c-0x80]
			}
		}
	}
	return string(r), high*3 < len(b)
}

func table(s string, tab, cut bool) ([][]string, bool) {
	return tableUpTo(s, tab, cut, mostRows, mostCells)
}

const (
	wholeRows  = 20000
	wholeCells = 60
	wholeText  = 8 << 20
)

// Whole reads a table far past what the first look shows, so that it can be sorted and added up without its program.
// Cut still says when there is more. ok is false for anything that is not a table, or too large.
func Whole(name string, f io.ReaderAt, size int64) (v View, ok bool) {
	switch e := ext(name); e {
	case ".xlsx", ".xlsm":
		v, err := Sheet(f, size, wholeRows+1, wholeCells)
		return v, err == nil && len(v.Rows) > 0
	case ".csv", ".tsv":
		b := make([]byte, min(size, wholeText))
		n, _ := f.ReadAt(b, 0)
		cut := size > int64(n)
		s, readable := Decode(b[:n], cut)
		if !readable {
			return View{}, false
		}
		rows, cut := tableUpTo(s, e == ".tsv", cut, wholeRows+1, wholeCells)
		return View{Kind: "table", Rows: rows, Cut: cut}, len(rows) > 0
	}
	return View{}, false
}

func tableUpTo(s string, tab, cut bool, most, across int) ([][]string, bool) {
	line, _, _ := strings.Cut(s, "\n")
	r := csv.NewReader(strings.NewReader(s))
	r.FieldsPerRecord, r.LazyQuotes = -1, true
	if tab || strings.Count(line, "\t") > strings.Count(line, ",") {
		r.Comma = '\t'
	} else if strings.Count(line, ";") > strings.Count(line, ",") {
		r.Comma = ';'
	}
	var rows [][]string
	for {
		row, err := r.Read()
		if err == io.EOF {
			return rows, cut
		}
		if err != nil {
			return rows, true
		}
		if len(rows) == most {
			return rows, true
		}
		if len(row) > across {
			row, cut = row[:across], true
		}
		rows = append(rows, row)
	}
}
