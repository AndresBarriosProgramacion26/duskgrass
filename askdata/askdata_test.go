package askdata

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func read(t *testing.T, text string) *Sheet {
	t.Helper()
	s, err := Read("t.csv", strings.NewReader(text), int64(len(text)))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestRead(t *testing.T) {
	s := read(t, "Sales for April\n\nDate,Amount,Code,Amount,\n03/04/2026,\"1,20,000\",007,x,\n25/04/2026,\"1,500.50\",12,y,\nTotal,\"121,500.50\",,,\n")
	if got := strings.Join(s.Head, "|"); got != "Date|Amount|Code|Amount 2" {
		t.Error(got)
	}
	if s.Rows[1][1] != "1500.50" || s.Rows[0][1] != "120000" {
		t.Error("numbers", s.Rows)
	}
	notes := strings.Join(s.Notes, "\n")
	for _, want := range []string{"title line", "total row is left out", "Read as numbers: Amount"} {
		if !strings.Contains(notes, want) {
			t.Error("no note:", want, notes)
		}
	}
}

func TestDates(t *testing.T) {
	for text, want := range map[string][2]string{
		"d\n03/04/2026\n25/04/2026\n": {"2026-04-03", ""},
		"d\n03/04/2026\n04/25/2026\n": {"2026-03-04", ""},
		"d\n03-04-2026\n05-04-2026\n": {"2026-04-03", "day is taken to come first"},
		"d\n31/02/2026\n01/02/2026\n": {"31/02/2026", ""},
	} {
		s := read(t, text)
		if s.Rows[0][0] != want[0] || !strings.Contains(strings.Join(s.Notes, " "), want[1]) {
			t.Error(text, s.Rows[0][0], s.Notes)
		}
	}
}

func TestExcel(t *testing.T) {
	var b bytes.Buffer
	var rows strings.Builder
	for i := 2; i <= 501; i++ {
		fmt.Fprintf(&rows, `<row r="%d"><c r="A%d" s="1"><v>46115</v></c><c r="B%d"><v>12.5</v></c></row>`, i, i, i)
	}
	z := zip.NewWriter(&b)
	for name, body := range map[string]string{
		"xl/workbook.xml":            `<workbook xmlns:r="r"><sheets><sheet name="April" r:id="a"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships><Relationship Id="a" Target="worksheets/s.xml"/></Relationships>`,
		"xl/styles.xml":              `<styleSheet><cellXfs><xf numFmtId="0"/><xf numFmtId="14"/></cellXfs></styleSheet>`,
		"xl/worksheets/s.xml":        `<worksheet><sheetData><row r="1"><c r="A1" t="str"><v>When</v></c><c r="B1" t="str"><v>Amount</v></c></row>` + rows.String() + `</sheetData></worksheet>`,
	} {
		w, _ := z.Create(name)
		w.Write([]byte(body))
	}
	z.Close()
	s, err := Read("a.xlsx", bytes.NewReader(b.Bytes()), int64(b.Len()))
	if err != nil {
		t.Fatal(err)
	}
	// more rows than the Files page shows, and dates a database reads
	if len(s.Rows) != 500 || s.Rows[0][0] != "2026-04-03" || s.Rows[0][1] != "12.5" || s.Notes[0] != "Only the sheet April is read" {
		t.Error(len(s.Rows), s.Rows[0], s.Notes)
	}
}

func engine(t *testing.T) Engine {
	p := os.Getenv("DUCKDB")
	if p == "" {
		p, _ = exec.LookPath("duckdb")
	}
	if p == "" {
		t.Skip("DuckDB is not here; set DUCKDB to run this")
	}
	return Engine{Path: p}
}

func load(t *testing.T, text string) *Data {
	d, err := engine(t).Load(context.Background(), filepath.Join(t.TempDir(), "d"), read(t, text))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

const orders = "Item,Amount,Status,Date\nPen,10,Paid,03/04/2026\n\"Ink, blue\",5.5,Refunded,25/04/2026\nPad,,Paid,26/04/2026\n"

func TestQuery(t *testing.T) {
	d := load(t, orders)
	if d.Rows != 3 || d.Cols[1].Type != "DOUBLE" || d.Cols[3].Type != "DATE" || !d.Cols[2].All {
		t.Fatalf("%+v", d)
	}
	r, err := d.Query(context.Background(), `SELECT "Item", "Amount" FROM sheet ORDER BY "Date" DESC; `)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := json.Marshal(r); string(got) != `{"cols":["Item","Amount"],"rows":[["Pad",""],["Ink, blue","5.5"],["Pen","10.0"]]}` {
		t.Error(string(got))
	}
	if r, err = d.Query(context.Background(), "SELECT * FROM range(1000)"); err != nil || len(r.Rows) != mostShown || !r.More {
		t.Error("cut", err)
	}
	if r, err = d.Query(context.Background(), `SELECT * FROM sheet WHERE "Amount" > 100`); err != nil || len(r.Rows) != 0 {
		t.Error("nothing", err, r)
	}
	if left, _ := os.ReadDir(d.dir); len(left) != 1 {
		t.Error("only the database stays", left)
	}
}

// A query is written by a model that has read the file, so it is not trusted.
func TestQueryCanDoNothingElse(t *testing.T) {
	d := load(t, orders)
	secret := filepath.Join(t.TempDir(), "secret.csv")
	os.WriteFile(secret, []byte("a\nSECRET\n"), 0o600)
	out := filepath.Join(t.TempDir(), "out.csv")
	for _, q := range []string{
		"SELECT * FROM read_csv('" + secret + "')",
		"SELECT * FROM '" + secret + "'",
		"SELECT * FROM glob('" + filepath.Dir(secret) + "/*')",
		"SELECT 1) ; COPY data TO '" + out + "'; SELECT (1",
		"SELECT 1) ; DELETE FROM sheet; SELECT (1",
		"SELECT 1) ; SET enable_external_access=true; SELECT * FROM read_csv('" + secret + "'",
		"SELECT 1\n.shell echo SECRET",
		"SELECT getenv('HOME')",
		"DELETE FROM sheet",
		"SELECT 1) ; INSTALL httpfs; LOAD httpfs; SELECT (1",
	} {
		r, err := d.Query(context.Background(), q)
		if err == nil {
			got, _ := json.Marshal(r)
			t.Error("ran:", q, string(got))
		} else if strings.Contains(err.Error(), "\nSECRET") {
			t.Error("told:", err)
		}
	}
	if _, err := os.Stat(out); err == nil {
		t.Error("it wrote a file")
	}
	if r, err := d.Query(context.Background(), "SELECT count(*) FROM sheet"); err != nil || r.Rows[0][0] != "3" {
		t.Error("the sheet changed", err, r)
	}
}

// model stands in for the AI: the gate's answer, then each query in turn.
func model(t *testing.T, gateSaid string, queries ...string) (Chat, *[]string) {
	asked := &[]string{}
	n := 0
	return func(_ context.Context, system, user string, _ json.RawMessage, _ int) (string, error) {
		if system == gate {
			return gateSaid, nil
		}
		*asked = append(*asked, user)
		if n >= len(queries) {
			t.Fatal("asked too often")
		}
		b, _ := json.Marshal(map[string]string{"sql": queries[n], "steps": "s"})
		n++
		return string(b), nil
	}, asked
}

const sum = `SELECT sum("Amount") AS t FROM sheet`

func TestAsk(t *testing.T) {
	d := load(t, orders)
	ask := func(chat Chat) *Answer {
		t.Helper()
		a, err := d.Ask(context.Background(), "q", chat)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	chat, asked := model(t, `{"lacks":""}`, "SELECT nothing FROM sheet", sum, `SELECT sum("Amount"), count(*) FROM sheet`)
	if a := ask(chat); a.Rows[0][0] != "15.5" || a.Doubt != nil || !strings.Contains((*asked)[1], "This query failed") {
		t.Error("two that agree", a)
	}
	chat, asked = model(t, `{"lacks":"profit"}`)
	if a := ask(chat); len(a.Missing) != 1 || a.Missing[0] != "profit" || len(*asked) != 0 {
		t.Error("what is not recorded", a)
	}
	chat, _ = model(t, `{"lacks":""}`, sum, `SELECT count(*) FROM sheet`)
	if a := ask(chat); len(a.Doubt) != 1 || a.Other == nil || a.Other.Rows[0][0] != "3" {
		t.Error("two that differ", a)
	}
	chat, _ = model(t, `{"lacks":""}`, sum, "")
	if a := ask(chat); len(a.Doubt) != 1 {
		t.Error("one says it can't", a)
	}
	chat, _ = model(t, `{"lacks":""}`, `SELECT sum("Amount") FROM sheet WHERE "Item" = 'Ruler'`, sum)
	if a := ask(chat); len(a.Doubt) != 1 {
		t.Error("nothing matched", a)
	}
	days := "SELECT count(*) FROM generate_series(1, 4)"
	chat, _ = model(t, `{"lacks":""}`, days, days)
	if a := ask(chat); len(a.Doubt) != 1 {
		t.Error("what is not there, counted against a made-up list", a)
	}
}

func TestAgree(t *testing.T) {
	ans := func(q string, rows ...[]string) *Answer { return &Answer{Query: q, Result: Result{Rows: rows}} }
	for i, c := range []struct {
		a, b *Answer
		want bool
	}{
		{ans("", []string{"19.0"}), ans("", []string{"19"}), true},
		{ans("", []string{"19"}), ans("", []string{"0.19"}), false},
		{ans("", []string{"Pune", "5"}), ans("", []string{"5"}), true},
		{ans("", []string{"Pune", "5"}), ans("", []string{"Nashik", "5"}), false},
		{ans("LIMIT 1", []string{"a", "9"}), ans("", []string{"a", "9"}, []string{"b", "2"}), true},
		{ans("", []string{"a", "9"}), ans("", []string{"a", "9"}, []string{"b", "2"}), false},
		{ans("", []string{"2026-04-01 00:00:00", "7"}), ans("", []string{"2026-04", "7"}), true},
	} {
		if agree(c.a, c.b) != c.want {
			t.Error(i)
		}
	}
}
