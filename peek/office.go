package peek

import (
	"archive/zip"
	"encoding/xml"
	"errors"
	"io"
	"math"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
)

/* The words in Word, Excel and PowerPoint files. They are zip files with XML inside; only the parts with words are read. */

const mostXML = 24 << 20 // of one part, unpacked

var errPart = errors.New("a part is missing")

func part(z *zip.Reader, name string, f func(d *xml.Decoder) error) error {
	return partUpTo(z, mostXML, name, f)
}

func partUpTo(z *zip.Reader, most int64, name string, f func(d *xml.Decoder) error) error {
	name = strings.TrimPrefix(name, "/")
	i := slices.IndexFunc(z.File, func(f *zip.File) bool { return strings.EqualFold(f.Name, name) })
	if i < 0 {
		return errPart
	}
	r, err := z.File[i].Open()
	if err != nil {
		return err
	}
	defer r.Close()
	d := xml.NewDecoder(io.LimitReader(r, most))
	if err := f(d); err != nil && err != io.EOF && err != errStop {
		return err
	}
	return nil
}

var errStop = errors.New("enough")

func attr(e xml.StartElement, name string) string {
	for _, a := range e.Attr {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

func document(f io.ReaderAt, size int64) (v View, err error) {
	z, err := zip.NewReader(f, size)
	if err != nil {
		return v, err
	}
	v.Kind = "words"
	var b strings.Builder
	head, letters, in := false, 0, false
	err = part(z, "word/document.xml", func(d *xml.Decoder) error {
		for {
			t, err := d.Token()
			if err != nil {
				return err
			}
			switch e := t.(type) {
			case xml.StartElement:
				switch e.Name.Local {
				case "p":
					b.Reset()
					head = false
				case "pStyle":
					s := strings.ToLower(attr(e, "val"))
					head = strings.HasPrefix(s, "heading") || s == "title"
				case "t":
					in = true
				case "tab":
					b.WriteByte('\t')
				case "br", "cr":
					b.WriteByte('\n')
				}
			case xml.CharData:
				if in {
					b.Write(e)
				}
			case xml.EndElement:
				switch e.Name.Local {
				case "t":
					in = false
				case "p":
					if s := strings.TrimSpace(b.String()); s != "" {
						if len(v.Words) == mostParas || letters > mostText {
							v.Cut = true
							return errStop
						}
						letters += len(s)
						v.Words = append(v.Words, Para{Text: s, Head: head})
					}
					b.Reset()
				}
			}
		}
	})
	if err == nil && len(v.Words) == 0 {
		return View{Kind: "none", Note: "There are no words in it"}, nil
	}
	return v, err
}

func slides(f io.ReaderAt, size int64) (v View, err error) {
	z, err := zip.NewReader(f, size)
	if err != nil {
		return v, err
	}
	v.Kind = "slides"
	links := relations(z, "ppt/_rels/presentation.xml.rels", "ppt")
	var order []string
	err = part(z, "ppt/presentation.xml", func(d *xml.Decoder) error {
		for {
			t, err := d.Token()
			if err != nil {
				return err
			}
			if e, ok := t.(xml.StartElement); ok && e.Name.Local == "sldId" {
				for _, a := range e.Attr {
					if a.Name.Local == "id" && a.Name.Space != "" && links[a.Value] != "" {
						order = append(order, links[a.Value])
					}
				}
			}
		}
	})
	if err != nil {
		return v, err
	}
	for i, name := range order {
		if len(v.Words) >= mostParas {
			v.Cut = true
			break
		}
		first := true
		var b strings.Builder
		in := false
		part(z, name, func(d *xml.Decoder) error {
			for {
				t, err := d.Token()
				if err != nil {
					return err
				}
				switch e := t.(type) {
				case xml.StartElement:
					in = e.Name.Local == "t"
				case xml.CharData:
					if in {
						b.Write(e)
					}
				case xml.EndElement:
					in = false
					if e.Name.Local != "p" {
						continue
					}
					if s := strings.TrimSpace(b.String()); s != "" {
						p := Para{Text: s, Head: first}
						if first {
							p.Slide = i + 1
						}
						v.Words, first = append(v.Words, p), false
					}
					b.Reset()
				}
			}
		})
		if first {
			v.Words = append(v.Words, Para{Text: "No words", Slide: i + 1})
		}
	}
	return v, nil
}

func relations(z *zip.Reader, name, base string) map[string]string {
	m := map[string]string{}
	part(z, name, func(d *xml.Decoder) error {
		for {
			t, err := d.Token()
			if err != nil {
				return err
			}
			if e, ok := t.(xml.StartElement); ok && e.Name.Local == "Relationship" && attr(e, "TargetMode") != "External" {
				to := attr(e, "Target")
				if !strings.HasPrefix(to, "/") {
					to = path.Join(base, to)
				}
				m[attr(e, "Id")] = to
			}
		}
	})
	return m
}

func sheet(f io.ReaderAt, size int64) (View, error) {
	return sheetUpTo(f, size, mostRows, mostCells, "2 Jan 2006", mostXML)
}

// Sheet reads the first sheet of an Excel file that is not hidden, up to so many rows and columns, with dates as
// 2006-01-02 so that they can be sorted and compared. Cut says there was more. A workbook too large to read whole is
// ErrTooLarge: half of its words would otherwise come out empty.
func Sheet(f io.ReaderAt, size int64, rows, cols int) (View, error) {
	z, err := zip.NewReader(f, size)
	if err != nil {
		return View{}, err
	}
	for _, p := range z.File {
		if n := strings.ToLower(p.Name); (n == "xl/sharedstrings.xml" || strings.HasPrefix(n, "xl/worksheets/")) && p.UncompressedSize64 > mostSheetXML {
			return View{}, ErrTooLarge
		}
	}
	return sheetUpTo(f, size, rows, cols, time.DateOnly, mostSheetXML)
}

const mostSheetXML = 100 << 20 // of one part, unpacked, when the whole sheet is read

// ErrTooLarge says a workbook is larger than is read.
var ErrTooLarge = errors.New("the workbook is too large")

func sheetUpTo(f io.ReaderAt, size int64, most, across int, day string, xmlMost int64) (v View, err error) {
	z, err := zip.NewReader(f, size)
	if err != nil {
		return v, err
	}
	v.Kind = "table"
	links, where, old := relations(z, "xl/_rels/workbook.xml.rels", "xl"), "", false
	err = part(z, "xl/workbook.xml", func(d *xml.Decoder) error {
		for {
			t, err := d.Token()
			if err != nil {
				return err
			}
			e, ok := t.(xml.StartElement)
			if !ok {
				continue
			}
			if e.Name.Local == "workbookPr" {
				old = attr(e, "date1904") == "1" || attr(e, "date1904") == "true"
			}
			if e.Name.Local == "sheet" && attr(e, "state") != "hidden" && attr(e, "state") != "veryHidden" {
				for _, a := range e.Attr {
					if a.Name.Local == "id" {
						where = links[a.Value]
					}
				}
				v.Sheet = attr(e, "name")
				return errStop
			}
		}
	})
	if err != nil || where == "" {
		return v, errors.Join(err, errPart)
	}
	dates := dateStyles(z)
	var raw [][]cell
	if err = partUpTo(z, xmlMost, where, func(d *xml.Decoder) error { raw, v.Cut, err = cells(d, most, across); return err }); err != nil {
		return v, err
	}
	need := map[int]string{} // only the shared words the shown cells use
	for _, r := range raw {
		for _, c := range r {
			if n, err := strconv.Atoi(c.v); c.t == "s" && err == nil {
				need[n] = ""
			}
		}
	}
	if len(need) > 0 {
		shared(z, xmlMost, need)
	}
	wide := 0
	for _, r := range raw {
		row := make([]string, len(r))
		for i, c := range r {
			switch {
			case c.t == "s":
				n, _ := strconv.Atoi(c.v)
				row[i] = need[n]
			case c.t == "b":
				row[i] = map[string]string{"1": "Yes", "0": "No"}[c.v]
			case c.t == "" || c.t == "n":
				row[i] = number(c.v, c.s >= 0 && c.s < len(dates) && dates[c.s], old, day)
			default:
				row[i] = c.v
			}
			if row[i] != "" {
				wide = max(wide, i+1)
			}
		}
		v.Rows = append(v.Rows, row)
	}
	for i, r := range v.Rows {
		v.Rows[i] = r[:min(len(r), wide)]
	}
	for len(v.Rows) > 0 && strings.Join(v.Rows[len(v.Rows)-1], "") == "" {
		v.Rows = v.Rows[:len(v.Rows)-1]
	}
	if len(v.Rows) == 0 {
		return View{Kind: "none", Note: "The first sheet is empty"}, nil
	}
	return v, nil
}

type cell struct {
	t, v string
	s    int
}

func cells(d *xml.Decoder, most, across int) (rows [][]cell, cut bool, err error) {
	var c cell
	at, in := 0, false
	var b strings.Builder
	for {
		t, err := d.Token()
		if err != nil {
			return rows, cut, err
		}
		switch e := t.(type) {
		case xml.StartElement:
			switch e.Name.Local {
			case "row":
				n, err := strconv.Atoi(attr(e, "r"))
				if err != nil {
					n = len(rows) + 1
				}
				if n > most {
					return rows, true, errStop
				}
				for len(rows) < n { // empty rows are not in the file, but they are on the sheet
					rows = append(rows, nil)
				}
			case "c":
				if len(rows) == 0 {
					rows = append(rows, nil)
				}
				c = cell{t: attr(e, "t"), s: -1}
				if n, err := strconv.Atoi(attr(e, "s")); err == nil {
					c.s = n
				}
				if at = column(attr(e, "r")); at < 0 {
					at = len(rows[len(rows)-1])
				}
				b.Reset()
			case "v", "t":
				in = true
			}
		case xml.CharData:
			if in {
				b.Write(e)
			}
		case xml.EndElement:
			switch e.Name.Local {
			case "v", "t":
				in = false
			case "c":
				if c.v = b.String(); c.v == "" {
					continue
				}
				if at >= across {
					cut = true
					continue
				}
				r := &rows[len(rows)-1]
				for len(*r) <= at {
					*r = append(*r, cell{t: "str"})
				}
				(*r)[at] = c
			case "sheetData":
				return rows, cut, errStop
			}
		}
	}
}

func column(ref string) int {
	n := 0
	for _, r := range ref {
		if r < 'A' || r > 'Z' || n > 1<<20 {
			break
		}
		n = n*26 + int(r-'A') + 1
	}
	return n - 1
}

func shared(z *zip.Reader, most int64, need map[int]string) {
	partUpTo(z, most, "xl/sharedStrings.xml", func(d *xml.Decoder) error {
		n, left, in, sound := -1, len(need), false, 0
		var b strings.Builder
		for left > 0 {
			t, err := d.Token()
			if err != nil {
				return err
			}
			switch e := t.(type) {
			case xml.StartElement:
				switch e.Name.Local {
				case "si":
					n++
					b.Reset()
				case "rPh": // how a word is said, not the word
					sound++
				case "t":
					in = sound == 0
				}
			case xml.CharData:
				if in {
					b.Write(e)
				}
			case xml.EndElement:
				switch e.Name.Local {
				case "t":
					in = false
				case "rPh":
					sound--
				case "si":
					if _, ok := need[n]; ok {
						need[n] = b.String()
						left--
					}
				}
			}
		}
		return errStop
	})
}

// dateStyles says for each cell style whether it shows a number as a date or a time.
func dateStyles(z *zip.Reader) (l []bool) {
	own, in := map[string]bool{}, false
	part(z, "xl/styles.xml", func(d *xml.Decoder) error {
		for {
			t, err := d.Token()
			if err != nil {
				return err
			}
			switch e := t.(type) {
			case xml.StartElement:
				switch e.Name.Local {
				case "numFmt":
					own[attr(e, "numFmtId")] = dateFormat(attr(e, "formatCode"))
				case "cellXfs":
					in = true
				case "xf":
					if in {
						id := attr(e, "numFmtId")
						n, _ := strconv.Atoi(id)
						date, known := own[id]
						l = append(l, known && date || !known && (n >= 14 && n <= 22 || n >= 45 && n <= 47))
					}
				}
			case xml.EndElement:
				if e.Name.Local == "cellXfs" {
					return errStop
				}
			}
		}
	})
	return l
}

func dateFormat(s string) bool {
	quote, square := false, false
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\\':
			i++
		case c == '"':
			quote = !quote
		case c == '[':
			square = true
		case c == ']':
			square = false
		case !quote && !square && strings.IndexByte("ymdhsYMDHS", c) >= 0:
			return true
		}
	}
	return false
}

func number(s string, date, old bool, day string) string {
	n, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return s
	}
	if !date || n < 0 || n > 2958466 {
		if n == math.Trunc(n) && math.Abs(n) < 1e15 {
			return strconv.FormatFloat(n, 'f', -1, 64)
		}
		r, _ := strconv.ParseFloat(strconv.FormatFloat(n, 'g', 12, 64), 64) // 12.3, not 12.300000000000001
		if a := math.Abs(r); a >= 1e-6 && a < 1e15 {
			return strconv.FormatFloat(r, 'f', -1, 64)
		}
		return strconv.FormatFloat(r, 'g', -1, 64)
	}
	start := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
	if old {
		start = time.Date(1904, 1, 1, 0, 0, 0, 0, time.UTC)
	} else if n < 60 { // Excel counts a 29 February 1900 that never was
		start = start.AddDate(0, 0, 1)
	}
	days := math.Floor(n)
	t := start.AddDate(0, 0, int(days)).Add(time.Duration(math.Round((n-days)*86400)) * time.Second)
	clock := t.Format("3:04 PM")
	switch {
	case n < 1:
		return clock
	case t.Hour()+t.Minute()+t.Second() == 0:
		return t.Format(day)
	}
	if day == time.DateOnly {
		return t.Format("2006-01-02 15:04:05")
	}
	return t.Format(day) + ", " + clock
}
