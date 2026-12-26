// Package askdata answers questions about one spreadsheet. The file is read here, loaded into a database of its own by
// DuckDB (MIT, run with no window), and a model on this PC writes one query for each question. The query runs with
// DuckDB's safe mode on and the database read-only, so it can reach no file, no program and no network, and can change
// nothing. What comes back is the query's own result: the model never retypes a number.
package askdata

import (
	"bytes"
	"encoding/csv"
	"errors"
	"io"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"field/peek"
)

const (
	MostBytes = 50 << 20
	mostRows  = 200000
	mostCols  = 100
)

// Sheet is a spreadsheet as it was read: its column names, its rows, and what was done to them on the way, in plain words.
type Sheet struct {
	Head  []string
	Rows  [][]string
	Notes []string
}

// Reads reports whether a file of this name can be asked about.
func Reads(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".csv", ".tsv", ".xlsx", ".xlsm":
		return true
	}
	return false
}

// Read takes in a CSV, TSV or Excel file.
func Read(name string, f io.ReaderAt, size int64) (*Sheet, error) {
	if !Reads(name) {
		return nil, errors.New("Only CSV, TSV and Excel (.xlsx) files can be asked about")
	}
	if size > MostBytes {
		return nil, errors.New("This file is over 50 MB, which is too large for this yet")
	}
	s := &Sheet{}
	var rows [][]string
	switch e := strings.ToLower(filepath.Ext(name)); e {
	case ".xlsx", ".xlsm":
		v, err := peek.Sheet(f, size, mostRows+1, mostCols)
		if errors.Is(err, peek.ErrTooLarge) {
			return nil, errors.New("This workbook is too large for this yet. Save the sheet as CSV and ask about that")
		}
		if err != nil {
			return nil, errors.New("It could not be read. It may have a password")
		}
		rows = v.Rows
		if v.Sheet != "" {
			s.Notes = append(s.Notes, "Only the sheet "+v.Sheet+" is read")
		}
		if v.Cut {
			s.Notes = append(s.Notes, "It is larger than what is read: up to 200,000 rows and 100 columns")
		}
	default:
		b := make([]byte, size)
		if n, err := f.ReadAt(b, 0); n < len(b) && err != nil {
			return nil, errors.New("It could not be read")
		}
		text, ok := peek.Decode(b, false)
		if !ok {
			return nil, errors.New("It does not look like a table of text")
		}
		var err error
		if rows, err = split(text, e == ".tsv"); err != nil {
			return nil, err
		}
	}
	if err := s.shape(rows); err != nil {
		return nil, err
	}
	return s, nil
}

func split(text string, tab bool) ([][]string, error) {
	line, _, _ := strings.Cut(text, "\n")
	r := csv.NewReader(strings.NewReader(text))
	r.FieldsPerRecord, r.LazyQuotes = -1, true
	if tab || strings.Count(line, "\t") > strings.Count(line, ",") && strings.Count(line, "\t") > strings.Count(line, ";") {
		r.Comma = '\t'
	} else if strings.Count(line, ";") > strings.Count(line, ",") {
		r.Comma = ';'
	}
	rows, err := r.ReadAll()
	if err != nil {
		return nil, errors.New("It could not be read as a table")
	}
	return rows, nil
}

func filled(r []string) (n int) {
	for _, c := range r {
		if strings.TrimSpace(c) != "" {
			n++
		}
	}
	return n
}

// shape finds the header, makes every row as wide, and writes numbers and dates the one way a database reads them.
func (s *Sheet) shape(rows [][]string) error {
	wide := 0
	for _, r := range rows {
		wide = max(wide, filled(r))
	}
	start := 0
	for start < len(rows) && (filled(rows[start]) == 0 || wide > 2 && filled(rows[start]) == 1) { // a title above the table
		if filled(rows[start]) > 0 {
			s.Notes = append(s.Notes, "A title line above the table is left out: "+strings.TrimSpace(strings.Join(rows[start], " ")))
		}
		start++
	}
	rows = slices.DeleteFunc(rows[start:], func(r []string) bool { return filled(r) == 0 })
	if len(rows) < 2 {
		return errors.New("There is no table in it: it needs a row of names and at least one row under it")
	}
	wide = 0
	for _, r := range rows {
		for i := len(r); i > wide; i-- {
			if strings.TrimSpace(r[i-1]) != "" {
				wide = i
				break
			}
		}
	}
	if wide > mostCols {
		wide = mostCols
		s.Notes = append(s.Notes, "Only the first 100 columns are read")
	}
	if len(rows)-1 > mostRows {
		rows = rows[:mostRows+1]
		s.Notes = append(s.Notes, "Only the first 200,000 rows are read")
	}
	for i, r := range rows {
		row := make([]string, wide)
		for j := range min(wide, len(r)) {
			row[j] = strings.TrimSpace(r[j])
		}
		rows[i] = row
	}
	seen := map[string]bool{}
	for i, name := range rows[0] {
		name = strings.Join(strings.Fields(name), " ")
		if name == "" {
			name = "column " + strconv.Itoa(i+1)
		}
		for base, n := name, 2; seen[strings.ToLower(name)]; n++ {
			name = base + " " + strconv.Itoa(n)
		}
		seen[strings.ToLower(name)] = true
		s.Head = append(s.Head, name)
	}
	s.Rows = rows[1:]
	kept := len(s.Rows)
	s.Rows = slices.DeleteFunc(s.Rows, totals)
	if len(s.Rows) == 0 {
		return errors.New("There is no table in it: it needs a row of names and at least one row under it")
	}
	if n := kept - len(s.Rows); n == 1 {
		s.Notes = append(s.Notes, "A total row is left out, so that nothing is counted twice")
	} else if n > 1 {
		s.Notes = append(s.Notes, strconv.Itoa(n)+" total rows are left out, so that nothing is counted twice")
	}
	for i := range s.Head {
		s.numbers(i)
		s.dates(i)
	}
	return nil
}

// totals reports whether a row is one that adds up the others: its first word is Total or the like.
func totals(r []string) bool {
	for _, c := range r {
		if c != "" {
			switch strings.TrimSuffix(strings.ToLower(c), ":") {
			case "total", "totals", "grand total", "subtotal", "sub total":
				return true
			}
			return false
		}
	}
	return false
}

// grouped is a number written with commas, in threes or the Indian way.
var grouped = regexp.MustCompile(`^-?(\d{1,3}(,\d{3})+|\d{1,2}(,\d{2})*,\d{3})(\.\d+)?$`)
var plain = regexp.MustCompile(`^-?\d+(\.\d+)?$`)

// numbers takes the commas out of a column in which every filled cell is a number.
func (s *Sheet) numbers(i int) {
	commas := false
	for _, r := range s.Rows {
		switch c := r[i]; {
		case c == "" || plain.MatchString(c):
		case grouped.MatchString(c):
			commas = true
		default:
			return
		}
	}
	if !commas {
		return
	}
	for _, r := range s.Rows {
		r[i] = strings.ReplaceAll(r[i], ",", "")
	}
	s.Notes = append(s.Notes, "Read as numbers: "+s.Head[i])
}

var slashed = regexp.MustCompile(`^(\d{1,2})([/.-])(\d{1,2})[/.-](\d{4})$`)

// dates rewrites a column of dates such as 03/04/2026 as 2026-04-03. Which number is the day is told by any date in the
// column that can only be read one way. If none can, the day is taken to come first, and that is said.
func (s *Sheet) dates(i int) {
	var found [][]string
	dayFirst, monthFirst := false, false
	for _, r := range s.Rows {
		if r[i] == "" {
			continue
		}
		m := slashed.FindStringSubmatch(r[i])
		if m == nil {
			return
		}
		a, _ := strconv.Atoi(m[1])
		b, _ := strconv.Atoi(m[3])
		dayFirst, monthFirst = dayFirst || a > 12, monthFirst || b > 12
		found = append(found, m)
	}
	if len(found) == 0 || dayFirst && monthFirst {
		return
	}
	layout := "2/1/2006"
	if monthFirst {
		layout = "1/2/2006"
	}
	out := make([]string, 0, len(found))
	for _, m := range found {
		t, err := time.Parse(layout, m[1]+"/"+m[3]+"/"+m[4])
		if err != nil {
			return // not all real dates: left as they are
		}
		out = append(out, t.Format(time.DateOnly))
	}
	n := 0
	for _, r := range s.Rows {
		if r[i] != "" {
			r[i], n = out[n], n+1
		}
	}
	if !dayFirst && !monthFirst {
		s.Notes = append(s.Notes, "In "+s.Head[i]+" the day is taken to come first, as in 3/4 for 3 April")
	}
}

// CSV is the sheet written one way, for the database to load.
func (s *Sheet) CSV() []byte {
	var b bytes.Buffer
	w := csv.NewWriter(&b)
	w.Write(s.Head)
	w.WriteAll(s.Rows)
	return b.Bytes()
}
