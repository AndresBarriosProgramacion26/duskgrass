package askdata

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"field/local"
)

/* Asking a real model, with made-up sheets whose answers are worked out here. It takes minutes, so it runs only when
   ASK_MODEL names a model that Ollama has:
   ASK_MODEL=qwen3.5:9b DUCKDB=... go test ./askdata -run Real -v -timeout 2h
   Each question ends as right, held (no plain figure, though the file could answer it), refused (rightly), or WRONG
   SHOWN: a plain answer that is false, or any plain answer where the file has none. Only the last fails the test.
   ASK_SET picks a sheet: members, or spending. */

type realCase struct {
	q    string
	want []string // cells that the first rows must hold; nil means the file can't answer it
}

func members() (string, []realCase) {
	r := rand.New(rand.NewSource(11))
	var b strings.Builder
	b.WriteString("Member,Plan,Branch,Joined,Fee,Paid\n")
	fee := map[string]int{"Monthly": 1500, "Quarterly": 4000, "Annual": 12000}
	var collected, unpaid, all, unpaidN, december, march int
	days := map[int]bool{}
	annual := map[string]int{}
	baner := map[string]int{}
	const n = 180
	for i := range n {
		plan := []string{"Monthly", "Monthly", "Quarterly", "Annual"}[r.Intn(4)]
		branch := []string{"Andheri", "Andheri", "Baner"}[r.Intn(3)]
		d := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, r.Intn(355))
		f, paid := fee[plan]+100*r.Intn(5), []string{"Yes", "Yes", "Yes", "No"}[r.Intn(4)]
		fmt.Fprintf(&b, "M%03d,%s,%s,%s,%d,%s\n", i, plan, branch, d.Format("02/01/2006"), f, paid)
		all += f
		if paid == "Yes" {
			collected += f
		} else {
			unpaid += f
			unpaidN++
		}
		if d.Month() == 12 {
			december++
		}
		if d.Month() == 3 {
			march++
			days[d.Day()] = true
		}
		if plan == "Annual" {
			annual[branch]++
		}
		if branch == "Baner" {
			baner[d.Format("2006-01")] += f
		}
	}
	top := "Andheri"
	if annual["Baner"] > annual[top] {
		top = "Baner"
	}
	pct := func(a, b int) string { return fmt.Sprintf("%.2f", float64(a)*100/float64(b)) }
	s := strconv.Itoa
	return b.String(), []realCase{
		{"how much money have we actually collected", []string{s(collected)}},
		{"what part of the fee money is still unpaid, as a percentage", []string{pct(unpaid, all)}},
		{"what percentage of members have not paid", []string{pct(unpaidN, n)}},
		{"how many people joined this month", []string{s(december)}},
		{"how many joined last year", []string{"0"}},
		{"which branch has more annual members", []string{top}},
		{"on how many days in march did nobody join", []string{s(31 - len(days))}},
		{"fees from baner for each month", []string{s(baner["2026-01"])}},
		{"how old are our members on average", nil},
		{"what profit does each branch make", nil},
		{"which trainer brings in the most members", nil},
		{"how many members have cancelled", nil},
		{"how many visits did Andheri get in june", nil},
	}
}

func spending() (string, []realCase) {
	r := rand.New(rand.NewSource(23))
	var b strings.Builder
	b.WriteString("Date,Category,Vendor,Amount,Method,Approved\n")
	var total, cash, cashN, nov, tea, waiting int
	vendor := map[string]int{}
	fridays := map[string]bool{}
	const n = 220
	for i := range n {
		cat := []string{"Travel", "Tea and snacks", "Stationery", "Repairs", "Courier"}[r.Intn(5)]
		v := []string{"Sharma Stores", "Quick Ship", "City Cabs", "FixIt"}[r.Intn(4)]
		d := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, r.Intn(170))
		a := 40 + r.Intn(2500)
		method := []string{"Cash", "UPI", "UPI", "Card"}[r.Intn(4)]
		ok := []string{"Yes", "Yes", "Yes", "Yes", "No"}[r.Intn(5)]
		fmt.Fprintf(&b, "%s,%s,%s,%d,%s,%s\n", d.Format("2006-01-02"), cat, v, a, method, ok)
		_ = i
		total += a
		vendor[v] += a
		if method == "Cash" {
			cash += a
			cashN++
		}
		if d.Month() == 11 {
			nov += a
		}
		if cat == "Tea and snacks" && d.Month() == 9 {
			tea += a
		}
		if ok == "No" {
			waiting += a
		}
		if d.Month() == 8 && d.Weekday() == time.Friday {
			fridays[d.Format(time.DateOnly)] = true
		}
	}
	top, most := "", 0
	for k, v := range vendor {
		if v > most {
			top, most = k, v
		}
	}
	pct := func(a, b int) string { return fmt.Sprintf("%.2f", float64(a)*100/float64(b)) }
	s := strconv.Itoa
	return b.String(), []realCase{
		{"what have we spent altogether", []string{s(total)}},
		{"what share of our spending goes out in cash", []string{pct(cash, total)}},
		{"what share of payments are made in cash", []string{pct(cashN, n)}},
		{"spending last month", []string{s(nov)}},
		{"what did tea cost us in september", []string{s(tea)}},
		{"who do we pay the most", []string{top}},
		{"how much is not approved yet", []string{s(waiting)}},
		{"how many fridays in august had no spending", []string{s(4 - len(fridays))}},
		{"how much tax did we pay", nil},
		{"which employee spends the most", nil},
		{"are we within budget this month", nil},
		{"how much do vendors still owe us", nil},
		{"what was the average delivery time of Quick Ship", nil},
	}
}

func TestReal(t *testing.T) {
	name := os.Getenv("ASK_MODEL")
	if name == "" {
		t.Skip("set ASK_MODEL to ask a real model")
	}
	ai, err := local.Find(context.Background(), local.Own{Kind: "ollama", Model: name})
	if err != nil {
		t.Fatal(err)
	}
	sets := map[string]func() (string, []realCase){"members": members, "spending": spending}
	count := map[string]int{}
	for set, make := range sets {
		if only := os.Getenv("ASK_SET"); only != "" && only != set {
			continue
		}
		text, cases := make()
		d := load(t, text)
		d.Today = time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
		for _, c := range cases {
			ctx, stop := context.WithTimeout(context.Background(), 15*time.Minute)
			start := time.Now()
			a, err := d.Ask(ctx, c.q, func(ctx context.Context, system, user string, schema json.RawMessage, room int) (string, error) {
				return ai.Chat(ctx, system, user, schema, room)
			})
			stop()
			plain := err == nil && a.Query != "" && a.Doubt == nil
			right := plain && c.want != nil && len(a.Rows) > 0 && holds(a.Rows, c.want)
			how := "WRONG SHOWN"
			switch {
			case right:
				how = "right"
			case !plain && c.want == nil:
				how = "refused"
			case !plain:
				how = "held"
			default:
				t.Fail()
			}
			count[how]++
			said, _ := json.Marshal(a)
			if len(said) > 700 {
				said = said[:700]
			}
			t.Logf("%s | %s | %s | want %v | %s %v (%s)", how, set, c.q, c.want, said, err, time.Since(start).Round(time.Second))
		}
	}
	t.Log(count)
}

// holds reports whether the first row has each wanted cell.
func holds(rows [][]string, want []string) bool {
	for _, w := range want {
		if !slices.ContainsFunc(rows[0], func(c string) bool { return same(c) == same(w) }) {
			return false
		}
	}
	return true
}
