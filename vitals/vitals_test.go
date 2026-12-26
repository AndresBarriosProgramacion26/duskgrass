package vitals

import (
	"field/eta"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestKeepsCountsOfCodeNamesOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "health.json")
	today := time.Now().Format(time.DateOnly)
	Took("do.lock", 20*time.Millisecond)
	Took("do.lock", 900*time.Millisecond)
	Failed("page:page.js:12")
	Failed(`C:\Users\Someone\secret plan.pdf`)
	Took("Quotation for a customer", time.Second)
	if err := Save(path, true); err != nil {
		t.Fatal(err)
	}
	Took("do.lock", 10*time.Millisecond) // a second write adds to the first
	Save(path, true)
	d := read(path).Days[today]
	if x := d.Times["do.lock"]; x.N != 3 || x.Max != 900 || x.Slow != 1 || x.Total != 930 {
		t.Error(x)
	}
	if len(d.Times) != 1 || len(d.Errors) != 1 {
		t.Error(d)
	}
	b, _ := os.ReadFile(path)
	if strings.Contains(string(b), "secret") || strings.Contains(string(b), "Quotation") {
		t.Error(string(b))
	}
}

func TestOldDaysGoAndOffKeepsNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "health.json")
	old := `{"days":{`
	for i := 1; i <= Days+3; i++ {
		old += `"2000-01-` + time.Date(2000, 1, i, 0, 0, 0, 0, time.UTC).Format("02") + `":{},`
	}
	os.WriteFile(path, []byte(strings.TrimSuffix(old, ",")+"}}"), 0o600)
	Took("start.page", time.Second)
	Save(path, true)
	if n := len(read(path).Days); n != Days {
		t.Error(n)
	}
	Clear(path)
	Took("start.page", time.Second)
	Save(path, false)
	if _, err := os.Stat(path); err == nil {
		t.Error("written while off")
	}
}

func TestRunsKeepTheLastFewAndClear(t *testing.T) {
	path := filepath.Join(t.TempDir(), "health.json")
	for i := 1; i <= Last+5; i++ {
		Ran("extract", eta.Run{Secs: float64(i), Units: 10})
	}
	Ran("Not A Code Name", eta.Run{Secs: 1})
	if got := Runs(path, "extract"); len(got) != Last || got[0].Secs != 6 {
		t.Fatalf("before writing: %v", got)
	}
	if err := Save(path, true); err != nil {
		t.Fatal(err)
	}
	if got := Runs(path, "extract"); len(got) != Last {
		t.Fatalf("after writing: %v", got)
	}
	Ran("zip", eta.Run{Secs: 2})
	Save(path, false) // the record is switched off
	if got := Runs(path, "zip"); len(got) != 0 {
		t.Fatalf("kept while off: %v", got)
	}
	Clear(path)
	if got := Runs(path, "extract"); len(got) != 0 {
		t.Fatalf("after clearing: %v", got)
	}
}
