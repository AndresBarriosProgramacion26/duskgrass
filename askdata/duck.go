package askdata

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

/* Running DuckDB: once to load the sheet, with words that are all ours, and once for each query, locked in. */

// Engine is the DuckDB program. Prepare, if set, is given each run before it starts, to keep it without a window.
type Engine struct {
	Path    string
	Prepare func(*exec.Cmd)
}

// Data is one loaded sheet.
type Data struct {
	engine Engine
	dir    string
	Rows   int
	Cols   []Column
	Notes  []string
	Today  time.Time // what "this month" is counted from; now, if not set
	marks  []mark    // the columns that call rows off
}

// Column is one column: its name, its type as DuckDB read it, and a few of the values in it. All says these are all of them.
type Column struct {
	Name, Type string
	Values     []string
	All        bool
	From, To   string // the first and last day of a column of dates
}

// Result is what a query gave. More says there were more rows than are kept.
type Result struct {
	Cols []string   `json:"cols"`
	Rows [][]string `json:"rows"`
	More bool       `json:"more,omitempty"`
}

const (
	mostShown = 200
	mostOut   = 4 << 20
	nothing   = "␀" // stands for an empty value in what DuckDB writes
)

type capped struct {
	bytes.Buffer
	full bool
}

func (c *capped) Write(p []byte) (int, error) {
	if room := mostOut - c.Len(); len(p) > room {
		c.full = true
		c.Buffer.Write(p[:room])
		return len(p), nil
	}
	return c.Buffer.Write(p)
}

func (e Engine) run(ctx context.Context, dir, script string, args ...string) (string, error) {
	c := exec.CommandContext(ctx, e.Path, args...)
	c.Dir = dir
	c.Env = append(os.Environ(), "DUCKDB_AGENT_MODE=0")
	c.Stdin = strings.NewReader(script)
	var out capped
	var wrong bytes.Buffer
	c.Stdout, c.Stderr = &out, &wrong
	c.WaitDelay = 2 * time.Second
	if e.Prepare != nil {
		e.Prepare(c)
	}
	err := c.Run()
	switch {
	case ctx.Err() != nil:
		return "", errors.New("That took too long to work out")
	case out.full:
		return "", errors.New("The answer is too large to show")
	case err != nil:
		if line := strings.TrimSpace(wrong.String()); line != "" {
			return "", &QueryError{line}
		}
		return "", errors.New("DuckDB did not run")
	}
	return out.String(), nil
}

// QueryError is what DuckDB said was wrong with a query.
type QueryError struct{ Said string }

func (e *QueryError) Error() string { return "The query did not work: " + e.Said }

// locked are the arguments every query runs under. The limits come first, because safe mode locks the settings.
var locked = []string{"-no-init", "-bail", "-readonly", "-csv", "-header", "-nullvalue", nothing,
	"-cmd", "SET memory_limit='512MB'", "-cmd", "SET threads=2", "-cmd", ".safe_mode", "data.duckdb"}

// Load puts the sheet in a database in dir, which it makes anew, and describes its columns.
func (e Engine) Load(ctx context.Context, dir string, s *Sheet) (*Data, error) {
	if err := os.RemoveAll(dir); err != nil {
		return nil, errors.New("The last spreadsheet is still in use")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	d := &Data{engine: e, dir: dir, Rows: len(s.Rows), Notes: s.Notes, marks: marks(s.Head, s.Rows)}
	file := filepath.Join(dir, "data.csv")
	if err := os.WriteFile(file, s.CSV(), 0o600); err != nil {
		d.Close()
		return nil, err
	}
	defer os.Remove(file)
	load := "SET autoinstall_known_extensions=false;\nSET autoload_known_extensions=false;\n" +
		"CREATE TABLE sheet AS SELECT * FROM read_csv('data.csv', header=true, delim=',', quote='\"', escape='\"', sample_size=-1, strict_mode=false, null_padding=true, parallel=false);\n"
	if _, err := e.run(ctx, dir, load, "-no-init", "-bail", "data.duckdb"); err != nil {
		d.Close()
		return nil, errors.New("DuckDB could not load it")
	}
	types, err := d.Query(ctx, "SELECT column_type FROM (DESCRIBE sheet)")
	if err != nil || len(types.Rows) != len(s.Head) {
		d.Close()
		return nil, errors.New("DuckDB could not load it")
	}
	for i, name := range s.Head {
		c := column(name, types.Rows[i][0], s.Rows, i)
		if c.Type == "DATE" || strings.HasPrefix(c.Type, "TIMESTAMP") {
			for _, r := range s.Rows {
				if v := r[i]; v != "" {
					if c.From == "" || v < c.From {
						c.From = v
					}
					c.To = max(c.To, v)
				}
			}
		}
		d.Cols = append(d.Cols, c)
	}
	return d, nil
}

// column picks what the model is told of one column: every value if there are few, or else the first few.
func column(name, kind string, rows [][]string, i int) Column {
	c := Column{Name: name, Type: kind, All: true}
	seen := map[string]bool{}
	for _, r := range rows {
		v := r[i]
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		if len(c.Values) == 12 {
			c.All = false
			break
		}
		c.Values = append(c.Values, v)
	}
	if !c.All || kind != "VARCHAR" {
		c.Values, c.All = c.Values[:min(3, len(c.Values))], false
	}
	for j, v := range c.Values {
		if l := []rune(v); len(l) > 40 {
			c.Values[j] = string(l[:40]) + "…"
		}
	}
	return c
}

var selects = regexp.MustCompile(`(?i)^(select|with)\b`)

// Query runs one SELECT.
func (d *Data) Query(ctx context.Context, query string) (*Result, error) {
	q := strings.TrimSpace(query)
	q = strings.TrimSpace(strings.TrimRight(q, "; \t\r\n"))
	if !selects.MatchString(q) {
		return nil, &QueryError{"only a SELECT is allowed"}
	}
	for _, line := range strings.Split(q, "\n") { // a line that starts with a dot is a command to DuckDB's shell, not SQL
		if strings.HasPrefix(strings.TrimSpace(line), ".") {
			return nil, &QueryError{"a line may not start with a dot"}
		}
	}
	ctx, stop := context.WithTimeout(ctx, 20*time.Second)
	defer stop()
	// inside another SELECT it can only be one query
	out, err := d.engine.run(ctx, d.dir, "SELECT * FROM (\n"+q+"\n) LIMIT "+strconv.Itoa(mostShown+1)+";\n", locked...)
	if err != nil {
		return nil, err
	}
	r := csv.NewReader(strings.NewReader(out))
	r.FieldsPerRecord = -1
	all, err := r.ReadAll()
	if err != nil && err != io.EOF {
		return nil, errors.New("The answer could not be read")
	}
	res := &Result{Rows: [][]string{}}
	if len(all) == 0 {
		return res, nil
	}
	res.Cols, res.Rows = all[0], all[1:]
	if len(res.Rows) > mostShown {
		res.Rows, res.More = res.Rows[:mostShown], true
	}
	for _, row := range res.Rows {
		for i := range row {
			if row[i] == nothing {
				row[i] = ""
			}
		}
	}
	return res, nil
}

// Close forgets the sheet.
func (d *Data) Close() error { return os.RemoveAll(d.dir) }
