package peek

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"path"
	"strconv"
	"strings"
	"unicode/utf8"
)

/* The words in OpenDocument files, e-books, rich text and saved mail. Only words are taken: no pictures are fetched,
   and nothing that a file links to is touched. */

// gather keeps paragraphs until there are enough to show.
type gather struct {
	v       *View
	letters int
}

func (g *gather) add(s string, head bool, slide int) bool {
	if s = strings.TrimSpace(s); s == "" {
		return true
	}
	if len(g.v.Words) >= mostParas || g.letters > mostText {
		g.v.Cut = true
		return false
	}
	if r := []rune(s); len(r) > 4000 {
		s, g.v.Cut = string(r[:4000]), true
	}
	g.letters += len(s)
	g.v.Words = append(g.v.Words, Para{Text: s, Head: head, Slide: slide})
	return true
}

func words(v View, err error) (View, error) {
	if err == nil && len(v.Words) == 0 && len(v.Rows) == 0 {
		return View{Kind: "none", Note: "There are no words in it"}, nil
	}
	return v, err
}

// openDocument reads .odt and .odp, which keep their words in content.xml.
func openDocument(f io.ReaderAt, size int64, slides bool) (View, error) {
	v := View{Kind: "words"}
	if slides {
		v.Kind = "slides"
	}
	z, err := zip.NewReader(f, size)
	if err != nil {
		return v, err
	}
	g := gather{v: &v}
	err = part(z, "content.xml", func(d *xml.Decoder) error {
		var b strings.Builder
		depth, head, page, first := 0, false, 0, false
		for {
			t, err := d.Token()
			if err != nil {
				return err
			}
			switch e := t.(type) {
			case xml.StartElement:
				switch e.Name.Local {
				case "p", "h":
					if depth == 0 {
						b.Reset()
						head = e.Name.Local == "h"
					}
					depth++
				case "page":
					page, first = page+1, true
				case "tab":
					b.WriteByte('\t')
				case "line-break":
					b.WriteByte('\n')
				case "s":
					b.WriteByte(' ')
				}
			case xml.CharData:
				if depth > 0 {
					b.Write(e)
				}
			case xml.EndElement:
				if e.Name.Local != "p" && e.Name.Local != "h" {
					continue
				}
				if depth--; depth > 0 {
					b.WriteByte(' ')
					continue
				}
				slide := 0
				if slides && first && strings.TrimSpace(b.String()) != "" {
					slide, head, first = page, true, false
				}
				if !g.add(b.String(), head, slide) {
					return errStop
				}
			}
		}
	})
	return words(v, err)
}

// openSheet reads the first sheet of an .ods as a table.
func openSheet(f io.ReaderAt, size int64) (View, error) {
	v := View{Kind: "table"}
	z, err := zip.NewReader(f, size)
	if err != nil {
		return v, err
	}
	err = part(z, "content.xml", func(d *xml.Decoder) error {
		var row []string
		var cell strings.Builder
		again, in := 1, false
		for {
			t, err := d.Token()
			if err != nil {
				return err
			}
			switch e := t.(type) {
			case xml.StartElement:
				switch e.Name.Local {
				case "table":
					v.Sheet = attr(e, "name")
				case "table-row":
					row = row[:0]
				case "table-cell", "covered-table-cell":
					cell.Reset()
					in = true
					// a run of equal cells is written once with a count, often a huge one of empty cells
					again, _ = strconv.Atoi(attr(e, "number-columns-repeated"))
					again = min(max(again, 1), mostCells+1)
				}
			case xml.CharData:
				if in && cell.Len() < 2000 {
					cell.Write(e)
				}
			case xml.EndElement:
				switch e.Name.Local {
				case "table-cell", "covered-table-cell":
					in = false
					for range again {
						if len(row) <= mostCells {
							row = append(row, cell.String())
						}
					}
				case "table-row":
					for len(row) > 0 && row[len(row)-1] == "" {
						row = row[:len(row)-1]
					}
					if len(row) == 0 {
						continue
					}
					if len(v.Rows) == mostRows {
						v.Cut = true
						return errStop
					}
					if len(row) > mostCells {
						row, v.Cut = row[:mostCells], true
					}
					v.Rows = append(v.Rows, append([]string(nil), row...))
				case "table":
					return errStop
				}
			}
		}
	})
	return words(v, err)
}

// html adds the paragraphs of a page. It reads loosely, as pages are written.
func html(g *gather, r io.Reader) bool {
	d := xml.NewDecoder(io.LimitReader(r, mostXML))
	d.Strict, d.AutoClose, d.Entity = false, xml.HTMLAutoClose, xml.HTMLEntity
	var b strings.Builder
	head, skip := false, 0
	flush := func() bool {
		ok := g.add(strings.Join(strings.Fields(b.String()), " "), head, 0)
		b.Reset()
		return ok
	}
	for {
		t, err := d.Token()
		if err != nil {
			return flush()
		}
		switch e := t.(type) {
		case xml.StartElement:
			switch n := strings.ToLower(e.Name.Local); n {
			case "script", "style", "head":
				skip++
			case "p", "div", "li", "br", "tr", "h1", "h2", "h3", "h4", "h5", "h6", "blockquote":
				if !flush() {
					return false
				}
				head = len(n) == 2 && n[0] == 'h'
			}
		case xml.EndElement:
			switch n := strings.ToLower(e.Name.Local); n {
			case "script", "style", "head":
				skip--
			case "p", "div", "li", "tr", "h1", "h2", "h3", "h4", "h5", "h6", "blockquote":
				if !flush() {
					return false
				}
				head = false
			}
		case xml.CharData:
			if skip <= 0 && b.Len() < 16000 {
				b.Write(e)
			}
		}
	}
}

// book reads an EPUB: its chapters, in the order the book gives them.
func book(f io.ReaderAt, size int64) (View, error) {
	v := View{Kind: "words"}
	z, err := zip.NewReader(f, size)
	if err != nil {
		return v, err
	}
	opf := ""
	err = part(z, "META-INF/container.xml", func(d *xml.Decoder) error {
		for {
			t, err := d.Token()
			if err != nil {
				return err
			}
			if e, ok := t.(xml.StartElement); ok && e.Name.Local == "rootfile" && opf == "" {
				opf = attr(e, "full-path")
			}
		}
	})
	if err != nil {
		return v, err
	}
	items, order := map[string]string{}, []string{}
	err = part(z, opf, func(d *xml.Decoder) error {
		for {
			t, err := d.Token()
			if err != nil {
				return err
			}
			if e, ok := t.(xml.StartElement); ok {
				switch e.Name.Local {
				case "item":
					items[attr(e, "id")] = path.Join(path.Dir(opf), attr(e, "href"))
				case "itemref":
					if len(order) < 2000 {
						order = append(order, attr(e, "idref"))
					}
				}
			}
		}
	})
	if err != nil {
		return v, err
	}
	byName := map[string]*zip.File{}
	for _, x := range z.File {
		byName[x.Name] = x
	}
	g := gather{v: &v}
	for _, id := range order {
		x := byName[items[id]]
		if x == nil {
			continue
		}
		r, err := x.Open()
		if err != nil {
			continue
		}
		more := html(&g, r)
		r.Close()
		if !more {
			break
		}
	}
	// a book that is locked to its shop has its chapters scrambled
	if _, locked := byName["META-INF/rights.xml"]; locked {
		return View{Kind: "none", Note: "This book is locked to the shop it came from"}, nil
	}
	return words(v, nil)
}

// richText reads the words of an .rtf file.
func richText(f io.ReaderAt, size int64) (View, error) {
	v := View{Kind: "words"}
	b := make([]byte, min(size, 4<<20))
	n, _ := f.ReadAt(b, 0)
	v.Cut = size > int64(n)
	if b = b[:n]; !bytes.HasPrefix(b, []byte(`{\rtf`)) {
		return View{Kind: "none", Note: "It could not be read"}, nil
	}
	g := gather{v: &v}
	var out strings.Builder
	depth, hidden, after := 0, 0, 0 // hidden is the depth of a group that holds no words
	put := func(r rune) {
		if after > 0 { // what follows \u is for programs that don't know it
			after--
		} else if hidden == 0 && out.Len() < 16000 {
			out.WriteRune(r)
		}
	}
	for i := 0; i < len(b); i++ {
		switch c := b[i]; c {
		case '{':
			depth++
		case '}':
			if depth == hidden {
				hidden = 0
			}
			depth--
		case '\r', '\n':
		case '\\':
			if i+1 >= len(b) {
				break
			}
			i++
			switch d := b[i]; {
			case d == '\'' && i+2 < len(b):
				if x, err := strconv.ParseUint(string(b[i+1:i+3]), 16, 8); err == nil {
					r := rune(x)
					if x >= 0x80 && x < 0xa0 {
						r = []rune(High)[x-0x80]
					}
					put(r)
				}
				i += 2
			case d == '*':
				if hidden == 0 {
					hidden = depth
				}
			case d >= 'a' && d <= 'z' || d >= 'A' && d <= 'Z':
				from := i
				for i < len(b) && (b[i] >= 'a' && b[i] <= 'z' || b[i] >= 'A' && b[i] <= 'Z') {
					i++
				}
				word := string(b[from:i])
				from = i
				if i < len(b) && b[i] == '-' {
					i++
				}
				for i < len(b) && b[i] >= '0' && b[i] <= '9' {
					i++
				}
				num, _ := strconv.Atoi(string(b[from:i]))
				if i >= len(b) || b[i] != ' ' {
					i--
				}
				switch word {
				case "par", "sect", "page", "line", "row":
					if hidden == 0 {
						if !g.add(out.String(), false, 0) {
							return v, nil
						}
						out.Reset()
					}
				case "tab", "cell":
					put('\t')
				case "u":
					if num < 0 {
						num += 65536
					}
					after = 0
					put(rune(num))
					after = 1
				case "fonttbl", "colortbl", "stylesheet", "info", "pict", "object", "header", "footer", "footnote":
					if hidden == 0 {
						hidden = depth
					}
				}
			default:
				put(rune(d))
			}
		default:
			put(rune(c))
		}
	}
	g.add(out.String(), false, 0)
	return words(v, nil)
}

// letter reads a saved message (.eml): who, about what, and its words.
func letter(f io.ReaderAt, size int64) (View, error) {
	v := View{Kind: "words"}
	m, err := mail.ReadMessage(io.NewSectionReader(f, 0, min(size, 16<<20)))
	if err != nil {
		return View{Kind: "none", Note: "It could not be read"}, nil
	}
	g := gather{v: &v}
	var dec mime.WordDecoder
	for _, h := range []string{"Subject", "From", "To", "Date"} {
		s, err := dec.DecodeHeader(m.Header.Get(h))
		if err != nil {
			s = m.Header.Get(h)
		}
		if s != "" && h == "Subject" {
			g.add(s, true, 0)
		} else if s != "" {
			g.add(h+": "+s, false, 0)
		}
	}
	var plain, page []byte
	var files []string
	var walk func(kind, coding, name string, body io.Reader, deep int)
	walk = func(kind, coding, name string, body io.Reader, deep int) {
		t, params, err := mime.ParseMediaType(kind)
		if err != nil {
			t = "text/plain"
		}
		switch strings.ToLower(coding) {
		case "base64":
			body = base64.NewDecoder(base64.StdEncoding, body)
		case "quoted-printable":
			body = quotedprintable.NewReader(body)
		}
		switch {
		case name != "":
			if len(files) < 100 {
				files = append(files, name)
			}
		case strings.HasPrefix(t, "multipart/") && deep < 8:
			r := multipart.NewReader(body, params["boundary"])
			for range 200 {
				p, err := r.NextRawPart()
				if err != nil {
					return
				}
				walk(p.Header.Get("Content-Type"), p.Header.Get("Content-Transfer-Encoding"), p.FileName(), p, deep+1)
			}
		case t == "text/plain" && plain == nil, t == "text/html" && page == nil:
			b, _ := io.ReadAll(io.LimitReader(body, mostText))
			if !utf8.Valid(b) { // an older one, written one byte to a letter
				r := make([]rune, len(b))
				for i, c := range b {
					r[i] = rune(c)
				}
				b = []byte(string(r))
			}
			if t == "text/plain" {
				plain = b
			} else {
				page = b
			}
		}
	}
	walk(m.Header.Get("Content-Type"), m.Header.Get("Content-Transfer-Encoding"), "", m.Body, 0)
	if plain != nil {
		for _, p := range strings.Split(strings.ReplaceAll(string(plain), "\r\n", "\n"), "\n\n") {
			if !g.add(p, false, 0) {
				break
			}
		}
	} else if page != nil {
		html(&g, bytes.NewReader(page))
	}
	if len(files) > 0 {
		g.add("Attached: "+strings.Join(files, ", "), false, 0)
	}
	return words(v, nil)
}
