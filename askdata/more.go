package askdata

import (
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

/* What a figure would leave unsaid: that others tie with the one shown, and that it counts rows the file marks as
   called off. */

// depths gives how deep in brackets each byte of a query is. Bytes inside quotes or a comment are -1.
func depths(q string) []int {
	at := make([]int, len(q))
	depth, until := 0, ""
	for i := 0; i < len(q); i++ {
		switch {
		case until != "":
			at[i] = -1
			if strings.HasPrefix(q[i:], until) {
				for j := 1; j < len(until); j++ {
					i++
					at[i] = -1
				}
				until = ""
			}
			continue
		case q[i] == '\'' || q[i] == '"':
			until, at[i] = q[i:i+1], -1
			continue
		case strings.HasPrefix(q[i:], "--"):
			until, at[i] = "\n", -1
			continue
		case strings.HasPrefix(q[i:], "/*"):
			until, at[i] = "*/", -1
			continue
		case q[i] == ')':
			depth--
		}
		at[i] = depth
		if q[i] == '(' {
			depth++
		}
	}
	return at
}

// outer finds where pattern matches q outside every bracket, quote and comment.
func outer(q string, pattern *regexp.Regexp) [][]int {
	at := depths(q)
	var found [][]int
	for _, m := range pattern.FindAllStringSubmatchIndex(q, -1) {
		if at[m[0]] == 0 {
			found = append(found, m)
		}
	}
	return found
}

var (
	orderBy  = regexp.MustCompile(`(?i)\border\s+by\s+`)
	lastRows = regexp.MustCompile(`(?i)\s+limit\s+(\d+)[\s;]*$`)
	comma    = regexp.MustCompile(`,`)
	unranked = regexp.MustCompile(`(?i)\b(union|intersect|except|qualify|distinct)\b`)
	position = regexp.MustCompile(`^(\d+)\b(.*)$`)
)

// tying rewrites a query that stops at the first few in some order so that whatever ties with the last of them comes
// too. It gives an empty text for any other query.
func tying(q string) string {
	end := outer(q, lastRows)
	by := outer(q, orderBy)
	if len(end) != 1 || len(by) == 0 {
		return ""
	}
	last := by[len(by)-1]
	if last[1] > end[0][0] {
		return ""
	}
	head, keys, n := strings.TrimSpace(q[:last[0]]), strings.TrimSpace(q[last[1]:end[0][0]]), q[end[0][2]:end[0][3]]
	if len(outer(head, unranked)) > 0 {
		return ""
	}
	key := keys // only the first: what follows it only settles which of a tie comes first
	if c := outer(keys, comma); len(c) > 0 {
		key = strings.TrimSpace(keys[:c[0][0]])
	}
	if p := position.FindStringSubmatch(key); p != nil { // "ORDER BY 2" means the second column, which a rank does not
		head, key = "SELECT * FROM (\n"+head+"\n)", "#"+p[1]+p[2]
		keys = key
	}
	return head + "\nQUALIFY rank() OVER (ORDER BY " + key + ") <= " + n + "\nORDER BY " + keys + ", 1"
}

// calledOff are the words that mark a row as not having happened after all.
var calledOff = []string{"cancelled", "canceled", "refunded", "void", "voided", "rejected", "failed", "returned", "reversed", "declined"}

type mark struct {
	column string
	words  []string // as the file writes them
	rows   int
}

// marks finds the columns that call rows off.
func marks(head []string, rows [][]string) []mark {
	var all []mark
	for i, name := range head {
		m := mark{column: name}
		for _, r := range rows {
			if v := strings.TrimSpace(r[i]); slices.Contains(calledOff, strings.ToLower(v)) {
				m.rows++
				if !slices.Contains(m.words, v) {
					m.words = append(m.words, v)
				}
			}
		}
		if m.rows > 0 {
			all = append(all, m)
		}
	}
	return all
}

var withFirst = regexp.MustCompile(`(?i)^with\s+(recursive\s+)?`)

// without reruns an answer's query as if the called off rows were not in the file. When that changes the figure, it says
// that they are counted, and keeps the other figure to offer. A question or a query that speaks of them is left alone.
func (d *Data) without(ctx context.Context, question string, a *Answer) {
	var keep, said []string
	rows := 0
	lq, asked := strings.ToLower(a.Query), strings.ToLower(question)
	for _, m := range d.marks {
		if strings.Contains(lq, strings.ToLower(m.column)) || slices.ContainsFunc(m.words, func(w string) bool {
			w = strings.ToLower(w)
			return strings.Contains(asked, strings.TrimSuffix(strings.TrimSuffix(w, "ed"), "l")) // "cancel" for "Cancelled"
		}) {
			return
		}
		var quoted []string
		for _, w := range m.words {
			quoted = append(quoted, "'"+strings.ToLower(w)+"'")
		}
		column := `"` + strings.ReplaceAll(m.column, `"`, `""`) + `"`
		keep = append(keep, "coalesce(lower(trim("+column+")) NOT IN ("+strings.Join(quoted, ", ")+"), true)")
		said = append(said, m.words...)
		rows += m.rows
	}
	if len(keep) == 0 {
		return
	}
	only := "sheet AS (SELECT * FROM main.sheet WHERE " + strings.Join(keep, " AND ") + ")"
	q := "WITH " + only + "\n" + a.Query
	if m := withFirst.FindStringSubmatch(a.Query); m != nil {
		q = "WITH " + m[1] + only + ",\n" + a.Query[len(m[0]):]
	}
	res, err := d.Query(ctx, q)
	if err != nil || sameRows(res.Rows, a.Rows) {
		return
	}
	has := strconv.Itoa(rows) + " such rows"
	if rows == 1 {
		has = "one such row"
	}
	a.Counted, a.Without = "This counts rows marked "+strings.Join(said, " or ")+". The file has "+has+" in all", res
}

// sameRows reports whether two results hold the same rows, in whatever order.
func sameRows(a, b [][]string) bool {
	plain := func(rows [][]string) []string {
		var all []string
		for _, r := range rows {
			var b strings.Builder
			for _, c := range r {
				b.WriteString(same(c) + "\x00")
			}
			all = append(all, b.String())
		}
		slices.Sort(all)
		return all
	}
	return slices.Equal(plain(a), plain(b))
}
