package names

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"
)

/* How well the search by name finds what was meant, scored the way search engines are compared (NDCG@10 and MRR@10,
   as in Manticore's search-quality benchmark), on made-up files. go test -v -run Score ./names */

// made lists the made-up files, oldest first. A folder is whatever stands before the last /.
var made = strings.Split(`
Clients/Acme/Invoice 2026-03.pdf
Clients/Acme/Invoice 2026-04.pdf
Clients/Acme/Contract signed.pdf
Clients/Borealis/Invoice 2026-03.pdf
Clients/Borealis/Quotation windows.docx
Clients/Borealis/site-photos/IMG_2041.jpg
Shop/PriceList_2026.xlsx
Shop/price list old.xlsx
Shop/stock_count.csv
Shop/supplier contacts.xlsx
Shop/Opening checklist.docx
Shop/returns-policy.md
Home/electricity bill March.pdf
Home/water bill.pdf
Home/passport scan.jpg
Home/Insurance/car insurance renewal.pdf
Home/Insurance/health-policy.pdf
Home/Recipes/Crème brûlée.txt
Home/Recipes/chicken curry.txt
Learn/physics notes.md
Learn/linear_algebra_lecture3.pdf
Learn/TaxReturnGuide.pdf
Learn/syntax highlighting.txt
Projects/garden/plan.md
Projects/garden/budget.xlsx
Projects/website/index.html
Projects/website/logo-final.png
Projects/website/logo-draft.png
Photos/2026/beach holiday.jpg
Photos/2026/birthday video.mp4
Work/meeting minutes January.docx
Work/meeting minutes February.docx
Work/annual report 2025.pdf
Work/employee handbook.pdf
Work/tax/tax return 2025.pdf
Music/rainy evening mix.mp3
Downloads/setup.exe
Downloads/warranty card washing machine.pdf
Downloads/untitled (3).docx
Downloads/aluminium profiles catalogue.pdf
Work/Resume 2026.docx
Work/statement 15.09.2026.pdf
Work/rota_20261005.xlsx
Work/payslip 02-2026.pdf
Home/boiler manual.pdf
Home/fridge warranty.pdf
Home/bike invoice.pdf
Home/bike receipt inv.pdf
`, "\n")

type question struct {
	kind, q string
	want    []string // best first: the first is worth most
}

var questions = []question{
	{"as named", "stock count", []string{"stock_count.csv"}},
	{"as named", "employee handbook", []string{"employee handbook.pdf"}},
	{"as named", "tax return", []string{"tax return 2025.pdf", "TaxReturnGuide.pdf"}},
	{"as named", "tax", []string{"tax", "tax return 2025.pdf", "TaxReturnGuide.pdf"}},
	{"part of a word", "warr wash", []string{"warranty card washing machine.pdf"}},
	{"part of a word", "insur renew", []string{"car insurance renewal.pdf"}},
	{"other order", "bill water", []string{"water bill.pdf"}},
	{"run together", "pricelist", []string{"PriceList_2026.xlsx", "price list old.xlsx"}},
	{"run together", "stockcount", []string{"stock_count.csv"}},
	{"run together", "linearalgebra", []string{"linear_algebra_lecture3.pdf"}},
	{"run together", "checklist opening", []string{"Opening checklist.docx"}},
	{"folder word", "acme invoice", []string{"Acme/Invoice 2026-04.pdf", "Acme/Invoice 2026-03.pdf"}},
	{"folder word", "borealis quotation", []string{"Quotation windows.docx"}},
	{"folder word", "garden budget", []string{"budget.xlsx"}},
	{"folder word", "insurance health", []string{"health-policy.pdf"}},
	{"mistyped", "pasport", []string{"passport scan.jpg"}},
	{"mistyped", "electricty bill", []string{"electricity bill March.pdf"}},
	{"mistyped", "quotaton", []string{"Quotation windows.docx"}},
	{"mistyped", "handbok", []string{"employee handbook.pdf"}},
	{"mistyped", "meetnig minutes", []string{"meeting minutes February.docx", "meeting minutes January.docx"}},
	{"mistyped", "catalouge", []string{"aluminium profiles catalogue.pdf"}},
	{"one or many", "invoices", []string{"bike invoice.pdf", "Borealis/Invoice 2026-03.pdf", "Acme/Invoice 2026-04.pdf", "Acme/Invoice 2026-03.pdf"}},
	{"one or many", "recipes curry", []string{"chicken curry.txt"}},
	{"one or many", "contract", []string{"Contract signed.pdf"}},
	{"one or many", "supplier contact", []string{"supplier contacts.xlsx"}},
	{"one or many", "policies", []string{"health-policy.pdf", "returns-policy.md"}},
	{"accents", "creme brulee", []string{"Crème brûlée.txt"}},
	{"kind of file", "garden spreadsheet", []string{"budget.xlsx"}},
	{"kind of file", "passport photo", []string{"passport scan.jpg"}},
	{"kind of file", "birthday movie", []string{"birthday video.mp4"}},
	{"month", "invoice march acme", []string{"Acme/Invoice 2026-03.pdf"}},
	{"month", "statement september", []string{"statement 15.09.2026.pdf"}},
	{"month", "october rota", []string{"rota_20261005.xlsx"}},
	{"month", "payslip feb", []string{"payslip 02-2026.pdf"}},
	{"other word", "cv", []string{"Resume 2026.docx"}},
	{"other word", "boiler guide", []string{"boiler manual.pdf"}},
	{"other word", "fridge guarantee", []string{"fridge warranty.pdf"}},
	{"other word", "bike bill", []string{"bike receipt inv.pdf", "bike invoice.pdf"}},
	{"as spoken", "where is my passport", []string{"passport scan.jpg"}},
	{"as spoken", "the contract for acme", []string{"Contract signed.pdf"}},
	{"mistyped inside", "pricelsit", []string{"price list old.xlsx", "PriceList_2026.xlsx"}},
	{"mistyped inside", "algebre", []string{"linear_algebra_lecture3.pdf"}},
	{"nothing there", "the zebra file", nil},
	{"nothing there", "submarine manual", nil},
	{"nothing there", "zebra crossing", nil},
	{"nothing there", "48250", nil},
}

func madeList() *list {
	l := &list{}
	folders := map[string]int32{"": l.add("C:", -1, 0, true)}
	when := int64(1_700_000_000)
	for _, p := range made {
		if p == "" {
			continue
		}
		parts, at := strings.Split(p, "/"), ""
		for i, name := range parts {
			in := folders[at]
			at += "/" + name
			if i == len(parts)-1 {
				when += 86400
				l.add(name, in, when, false)
			} else if _, ok := folders[at]; !ok {
				folders[at] = l.add(name, in, 1_600_000_000, true)
			}
		}
	}
	return l
}

// is says whether f is the wanted one: its name, or the end of its path where two have one name.
func is(f File, want string) bool {
	p := "/" + strings.ReplaceAll(f.Dir, `\`, "/") + "/" + f.Name
	return strings.HasSuffix(p, "/"+want)
}

// score gives NDCG@10 and MRR@10 of one answer. A question with nothing to find is right only when nothing is given.
func score(got []File, want []string) (ndcg, mrr float64) {
	if want == nil {
		if len(got) == 0 {
			return 1, 1
		}
		return 0, 0
	}
	var dcg, ideal float64
	for i, w := range want {
		ideal += float64(len(want)-i) / math.Log2(float64(i)+2)
		if at := slices.IndexFunc(got, func(f File) bool { return is(f, w) }); at >= 0 && at < 10 {
			dcg += float64(len(want)-i) / math.Log2(float64(at)+2)
		}
	}
	for i, f := range got[:min(10, len(got))] {
		if slices.ContainsFunc(want, func(w string) bool { return is(f, w) }) {
			mrr = 1 / float64(i+1)
			break
		}
	}
	return dcg / ideal, mrr
}

func TestScore(t *testing.T) {
	l := madeList()
	type sum struct{ n, ndcg, mrr float64 }
	all, kinds, order := sum{}, map[string]*sum{}, []string{}
	for _, q := range questions {
		got := match([]*list{l}, q.q, 10)
		n, m := score(got, q.want)
		if kinds[q.kind] == nil {
			kinds[q.kind], order = &sum{}, append(order, q.kind)
		}
		for _, s := range []*sum{&all, kinds[q.kind]} {
			s.n, s.ndcg, s.mrr = s.n+1, s.ndcg+n, s.mrr+m
		}
		if n < 1 {
			var names []string
			for _, f := range got[:min(3, len(got))] {
				names = append(names, f.Name)
			}
			t.Logf("%.2f  %-15s %q gave %q", n, q.kind, q.q, names)
		}
	}
	for _, k := range order {
		s := kinds[k]
		t.Logf("%-15s NDCG@10 %5.1f%%  MRR@10 %5.1f%%  (%v)", k, 100*s.ndcg/s.n, 100*s.mrr/s.n, s.n)
	}
	t.Logf("%-15s NDCG@10 %5.1f%%  MRR@10 %5.1f%%  (%v)", "all", 100*all.ndcg/all.n, 100*all.mrr/all.n, all.n)
	// every kind is held on its own, so none can be lost under a good average, and so is the order
	for _, k := range order {
		if s := kinds[k]; s.ndcg/s.n < 0.95 || s.mrr/s.n < 1 {
			t.Errorf("%s: the search finds less than it did, or puts it lower: NDCG@10 %.3f, MRR@10 %.3f", k, s.ndcg/s.n, s.mrr/s.n)
		}
	}
}

// A whole drive can have a million and a half names, and the box asks again with every letter.
func BenchmarkMatch(b *testing.B) {
	l := &list{}
	top := l.add("D:", -1, 0, true)
	words := []string{"report", "holiday", "invoice", "setup", "data", "photo", "notes", "final"}
	for i, in := 0, top; i < mostWide-1; i++ {
		name := words[i%len(words)] + "_" + words[(i/7)%len(words)] + " " + strconv.Itoa(i) + ".txt"
		if i%40 == 0 {
			in = l.add("folder "+strconv.Itoa(i), top, 1, true)
		} else {
			l.add(name, in, int64(i), false)
		}
	}
	for _, q := range []struct{ kind, q string }{{"found at once", "holiday report"}, {"looked for more widely", "holidayreport 17"}, {"mistyped", "hollidya"}, {"nothing there", "zebra crossing"}} {
		b.Run(q.kind, func(b *testing.B) {
			for b.Loop() {
				match([]*list{l}, q.q, 6)
			}
		})
	}
}
