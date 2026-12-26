// Package within looks for words inside files: text, Word, Excel, PowerPoint, OpenDocument and PDF. It keeps no list of
// what is in them, neither in memory nor on disk; each search reads the files again, the newest first.
package within

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"html"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"field/peek"
)

const (
	mostText  = 4 << 20  // of a text file
	mostOther = 60 << 20 // the largest document that is opened
	mostWords = 8 << 20  // letters taken from one document
	mostPart  = 40 << 20 // one part of a document, unpacked
)

var kinds = map[string]func(io.ReaderAt, int64) (string, error){
	".docx": office, ".docm": office, ".dotx": office, ".xlsx": office, ".xlsm": office, ".pptx": office, ".pptm": office, ".ppsx": office,
	".odt": office, ".ods": office, ".odp": office, ".pdf": printed,
}

var plain = map[string]bool{}

func init() {
	for _, e := range strings.Fields(`.txt .md .markdown .csv .tsv .log .ini .cfg .conf .toml .yaml .yml .json .xml .html .htm .css .js .mjs .ts .tsx .jsx
		.py .go .rs .c .h .cpp .hpp .cs .java .kt .swift .rb .php .lua .sql .sh .ps1 .bat .cmd .ahk .tex .srt .vtt .eml .ics .vcf .rst .org .url .reg .vue .svelte`) {
		plain[e] = true
	}
}

// Can says whether a file with this name may have words that can be read.
func Can(name string) bool {
	e := strings.ToLower(filepath.Ext(name))
	return (plain[e] || kinds[e] != nil) && !strings.HasPrefix(name, "~$") // Office's own note that a file is open
}

// Text gives the words in a file. A damaged file, or one with a password, is an error and never more than that.
func Text(name string, f io.ReaderAt, size int64) (s string, err error) {
	defer func() {
		if x := recover(); x != nil {
			s, err = "", fmt.Errorf("it is damaged: %v", x)
		}
	}()
	if read := kinds[strings.ToLower(filepath.Ext(name))]; read != nil {
		if size > mostOther {
			return "", errors.New("it is too large")
		}
		return read(f, size)
	}
	b := make([]byte, min(size, mostText))
	n, err := f.ReadAt(b, 0)
	if n == 0 && err != nil && err != io.EOF {
		return "", err
	}
	s, ok := peek.Decode(b[:n], size > int64(n))
	if !ok {
		return "", errors.New("it is not text")
	}
	return s, nil
}

/* Office and OpenDocument files are zips with XML inside. */

func office(f io.ReaderAt, size int64) (string, error) {
	z, err := zip.NewReader(f, size)
	if err != nil {
		return "", err
	}
	var out strings.Builder
	for _, p := range z.File {
		n := strings.ToLower(p.Name)
		if !strings.HasSuffix(n, ".xml") || !slices.ContainsFunc([]string{"word/document", "word/header", "word/footer", "word/footnotes", "word/endnotes", "word/comments",
			"xl/sharedstrings", "xl/worksheets/sheet", "xl/comments", "ppt/slides/slide", "ppt/notesslides/notesslide", "content.xml"}, func(s string) bool { return strings.HasPrefix(n, s) }) {
			continue
		}
		r, err := p.Open()
		if err != nil {
			return "", err
		}
		b, err := io.ReadAll(io.LimitReader(r, mostPart))
		r.Close()
		if err != nil {
			return "", err
		}
		if words(&out, b, n == "content.xml"); out.Len() > mostWords {
			break
		}
	}
	return out.String(), nil
}

// words takes the text out of one part. In Microsoft's files it stands in t elements, and a number in a v; in OpenDocument
// every letter outside a tag is text. It goes through the letters itself, because a sheet can have a million cells.
func words(out *strings.Builder, b []byte, all bool) {
	take, index := all, false // index: the cell's v is a place in the shared texts, not a number
	for len(b) > 0 && out.Len() <= mostWords {
		i := bytes.IndexByte(b, '<')
		if i < 0 {
			return
		}
		if take && i > 0 {
			out.WriteString(html.UnescapeString(string(b[:i])))
		}
		b = b[i+1:]
		if i = bytes.IndexByte(b, '>'); i < 0 {
			return
		}
		tag := b[:i]
		b = b[i+1:]
		end, empty := bytes.HasPrefix(tag, []byte("/")), bytes.HasSuffix(tag, []byte("/"))
		name := bytes.Trim(tag, "/")
		if j := bytes.IndexAny(name, " \t\r\n"); j >= 0 {
			name = name[:j]
		}
		if j := bytes.IndexByte(name, ':'); j >= 0 {
			name = name[j+1:]
		}
		switch string(name) {
		case "t", "v":
			if !all {
				take = !end && !empty && !(index && string(name) == "v")
				if end && string(name) == "v" && !index {
					out.WriteByte('\n')
				}
			}
		case "c":
			index = bytes.Contains(tag, []byte(`t="s"`))
		case "p", "si", "h", "table-cell", "br":
			if end || empty {
				out.WriteByte('\n')
			}
		case "tab", "s":
			if empty {
				out.WriteByte(' ')
			}
		}
	}
}
