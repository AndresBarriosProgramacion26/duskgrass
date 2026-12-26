package askdata

import (
	"context"
	"strings"
	"testing"
)

func TestTying(t *testing.T) {
	for _, q := range []string{
		`SELECT a FROM sheet`,
		`SELECT a FROM (SELECT a FROM sheet ORDER BY a LIMIT 1) t`,
		`SELECT a FROM sheet LIMIT 3`,
		`SELECT DISTINCT a FROM sheet ORDER BY a LIMIT 3`,
		`SELECT a FROM sheet WHERE b = 'order by x limit 1'`,
	} {
		if got := tying(q); got != "" {
			t.Errorf("%s was rewritten: %s", q, got)
		}
	}
}

func TestTies(t *testing.T) {
	d := load(t, "Name,Fee,Status\nAsha,100,Done\nBen,100,Done\nCara,300,Done\nCara,50,Cancelled\n")
	for q, want := range map[string]int{
		`SELECT "Name", sum("Fee") AS "Total" FROM sheet GROUP BY "Name" ORDER BY "Total" LIMIT 1`:         2,
		`SELECT "Name", sum("Fee") AS "Total" FROM sheet GROUP BY "Name" ORDER BY sum("Fee") ASC LIMIT 1;`: 2,
		`SELECT "Name", sum("Fee") FROM sheet GROUP BY "Name" ORDER BY 2, "Name" LIMIT 1`:                  2,
		`SELECT "Name", count(*) AS n FROM sheet GROUP BY 1 ORDER BY n DESC LIMIT 1`:                       1,
		`WITH t AS (SELECT * FROM sheet) SELECT "Name" FROM t ORDER BY "Fee" DESC LIMIT 2`:                 3,
		`SELECT "Name" FROM sheet ORDER BY "Fee" DESC LIMIT 2`:                                             3,
	} {
		res, err := d.Query(context.Background(), tying(q))
		if err != nil || len(res.Rows) != want {
			t.Errorf("%s gave %v %v, want %d rows\n%s", q, res, err, want, tying(q))
		}
	}
}

func TestCalledOff(t *testing.T) {
	d := load(t, "Name,Fee,Status\nAsha,100,Done\nBen,200,Cancelled\nCara,300,\n")
	for _, c := range []struct{ question, query, without string }{
		{"total billed", `SELECT sum("Fee") AS "Total" FROM sheet`, "400"},
		{"total billed", `WITH t AS (SELECT * FROM sheet) SELECT sum("Fee") AS "Total" FROM t`, "400"},
		{"how much was cancelled", `SELECT sum("Fee") FROM sheet`, ""},
		{"total for done jobs", `SELECT sum("Fee") FROM sheet WHERE "Status" = 'Done'`, ""},
		{"Asha's total", `SELECT sum("Fee") FROM sheet WHERE "Name" = 'Asha'`, ""},
	} {
		res, err := d.Query(context.Background(), c.query)
		if err != nil {
			t.Fatal(err)
		}
		a := &Answer{Query: c.query, Result: *res}
		d.without(context.Background(), c.question, a)
		got := ""
		if a.Without != nil {
			got = a.Without.Rows[0][0]
			if !strings.Contains(a.Counted, "Cancelled") || !strings.Contains(a.Counted, "one such row") {
				t.Error("said:", a.Counted)
			}
		}
		if got != c.without {
			t.Errorf("%s: without them %q, want %q", c.question, got, c.without)
		}
	}
}
