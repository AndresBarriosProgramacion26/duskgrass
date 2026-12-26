package me

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func sample(t *testing.T) (Profile, string, *Area) {
	t.Helper()
	p, err := Load("sample/me")
	if err != nil {
		t.Fatal(err)
	}
	return p, p.Root("sample/drive"), p.Area("shop")
}

func TestReadsOnlyWhatTheAreaMay(t *testing.T) {
	_, root, a := sample(t)
	l := Pages(root, a)
	if len(l) != 4 {
		t.Fatalf("pages: %d", len(l))
	}
	for _, p := range l {
		if strings.HasPrefix(p.ID, "people/") || strings.Contains(p.ID, "_hub") {
			t.Fatal("read ", p.ID)
		}
	}
	for _, id := range []string{"people/someone", "../me/areas", "shop/../people/someone", "shop/..", "infra/x", "shop", `shop/..\people\someone`} {
		if Open(root, a, id) != nil {
			t.Fatal("opened ", id)
		}
	}
	if Open(root, a, "shop/payments") == nil {
		t.Fatal("a page it may read did not open")
	}
}

func TestLinkOutOfTheFolder(t *testing.T) {
	d := t.TempDir()
	os.MkdirAll(filepath.Join(d, "shop"), 0o700)
	os.WriteFile(filepath.Join(d, "secret.md"), []byte("secret"), 0o600)
	if os.Symlink(filepath.Join(d, "secret.md"), filepath.Join(d, "shop", "x.md")) != nil {
		t.Skip()
	}
	if len(Pages(d, &Area{Notes: []string{"shop"}})) != 0 {
		t.Fatal("followed a link")
	}
}

func TestMissingAndBroken(t *testing.T) {
	p, root, a := sample(t)
	if p.Root("") != "" || p.Root("nowhere") != "" || Pages("", a) != nil {
		t.Fatal("no drive must give nothing")
	}
	b := Open(root, a, "shop/broken")
	if b == nil || !strings.Contains(b.Text, "never ends") {
		t.Fatal("a broken page is still a page")
	}
	if q, err := Load(t.TempDir()); err != nil || len(q.Areas) != 0 {
		t.Fatal("no profile must be an empty one")
	}
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "areas.json"), []byte("{"), 0o600)
	if _, err := Load(d); err == nil {
		t.Fatal("a damaged profile must say so")
	}
}

func TestCheck(t *testing.T) {
	_, root, a := sample(t)
	l := Pages(root, a)
	ok := func(r Reply) bool { return Check(l, r, "") != nil }
	good := Reply{true, "They pay 1,207.", "shop/payments", "1,200 becomes 1,207"}
	if !ok(good) {
		t.Fatal("a right answer was refused")
	}
	for _, page := range []string{"shop/other", "decisions/0003-new-price-list"} { // the quote decides which page is shown
		if p := Check(l, Reply{true, "12 days.", page, "paid within 12 days"}, ""); p == nil || p.ID != "shop/payments" {
			t.Error("wrong page for a quote that is in the notes: ", page)
		}
	}
	for _, quote := range []string{"**1,200** becomes, 1,207!", "1,200 ... 1,207"} {
		if !ok(Reply{true, "They pay 1,207.", "shop/payments", quote}) {
			t.Error("refused: ", quote)
		}
	}
	for name, r := range map[string]Reply{
		"parts in the wrong order": {true, "1,207.", "shop/payments", "1,207 ... 1,200 becomes"},
		"part of a word":           {true, "12 days.", "shop/payments", "aid within 12 day"},
		"quote that is not there":  {true, "12 days.", "shop/payments", "paid within 45 days"},
		"number that is not there": {true, "They pay 1,907.", "shop/payments", "1,200 becomes 1,207"},
		"no quote":                 {true, "12 days.", "shop/payments", ""},
		"not found":                {false, "12 days.", "shop/payments", "paid within 12 days"},
	} {
		if ok(r) {
			t.Error("shown: ", name)
		}
	}
}

func TestChosen(t *testing.T) {
	_, root, a := sample(t)
	l := Pages(root, a)
	c := Chosen(l, `{"pages":["people/someone","shop/payments","shop/payments"]}`, "how do customers pay")
	if len(c) == 0 || c[0].ID != "shop/payments" {
		t.Fatal(c)
	}
	if c = Chosen(l, "not json", "when does the price list start"); len(c) == 0 || c[0].ID != "decisions/0003-new-price-list" {
		t.Fatal("the word search did not fill in")
	}
	if _, u, s := Ask(c, nil, "x"); !strings.Contains(u, "14 March 2031") || !strings.Contains(string(s), "0003") {
		t.Fatal("the page is not in the question")
	}
}

func TestHistory(t *testing.T) {
	d, now := t.TempDir(), time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	h := ReadHistory(d, now)
	if h.Keep([]Window{{"A", "B"}}, now) {
		t.Fatal("kept windows outside every area")
	}
	h.Enter("shop", now)
	if !h.Keep([]Window{{"Quotation", "Zen"}, {"Private window", "Zen"}}, now) || h.Save() != nil {
		t.Fatal("not kept")
	}
	if h = ReadHistory(d, now.Add(24*time.Hour)); len(h.Windows("shop")) != 1 || h.Windows("shop")[0].Title != "Quotation" {
		t.Fatal(h.Windows("shop"))
	}
	if s := h.Enter("shop", now.Add(24*time.Hour)); !s.Equal(now) {
		t.Fatal("since ", s)
	}
	if s := h.Enter("shop", now.Add(24*time.Hour+time.Minute)); !s.Equal(now) {
		t.Fatal("opening it again soon is the same visit")
	}
	if h = ReadHistory(d, now.Add(9*24*time.Hour)); len(h.Windows("shop")) != 0 {
		t.Fatal("titles older than a week stayed")
	}
}

func TestChanged(t *testing.T) {
	_, root, a := sample(t)
	if c := Changed(Pages(root, a), time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)); len(c) != 2 {
		t.Fatal(len(c))
	}
}
