package report

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"field/vitals"
)

func TestScrub(t *testing.T) {
	for _, private := range []string{
		"kim@example.com", `C:\Users\Someone\Tax papers\2026 return.pdf`, `\\server\share\payroll.xlsx`, "/home/kim/secret plan.txt",
		"https://example.com/reset?token=abc", "192.168.1.20", "AA:BB:CC:DD:EE:FF", "+91 98765 43210", "sk-" + "ant-api03-abcdefghijklmnopqrstuvwxyz0123",
		"Kimberly", "KIM-DESKTOP",
	} {
		got := Scrub("it broke when I opened "+private, "Kimberly", "KIM-DESKTOP")
		for _, part := range []string{private, "Tax papers", "return.pdf", "payroll", "secret plan", "token=", "98765"} {
			if strings.Contains(got, part) {
				t.Errorf("%q was left in %q", part, got)
			}
		}
		if !strings.HasPrefix(got, "it broke when I opened") {
			t.Errorf("the words themselves went: %q", got)
		}
	}
	plain := "The map stops after 5 minutes on version 2.1, and Esc does nothing"
	if got := Scrub(plain, "Al"); got != plain {
		t.Errorf("plain words changed: %q", got)
	}
}

func days() map[string]*vitals.Day {
	return map[string]*vitals.Day{
		"2026-12-01": {Times: map[string]vitals.Seen{"open.old": {N: 9}}},
		"2026-12-23": {
			Times:  map[string]vitals.Seen{"open.settings": {N: 2}, "do.lock": {N: 1, Total: 900, Max: 900, Slow: 1}, "page.stall": {N: 3, Total: 600, Max: 300}, "my.secret.file": {N: 1}},
			Errors: map[string]vitals.Seen{"page:page.js:12": {N: 4}, "page:kim": {N: 1}, "ai.log": {N: 1}},
		},
	}
}

func TestSumKeepsOnlyCodeNames(t *testing.T) {
	s := Sum(days(), "2026-12-10")
	if s.Days != 1 || len(s.Used) != 2 || s.Used[0].Name != "open.settings" || s.Used[1].Name != "do.lock" {
		t.Errorf("used: %+v", s)
	}
	if len(s.Faults) != 1 || s.Faults[0].Name != "page:page.js:12" || len(s.Times) != 2 {
		t.Errorf("faults and times: %+v", s)
	}
}

func TestText(t *testing.T) {
	s := Sum(days(), "2026-12-10")
	got, err := Text(About{"abc12345", "Windows 11, build 26100"}, Bug{Words: "Kimberly's map froze", Place: "drive", Record: &s, Machine: &Machine{"Example CPU", []string{"Example GPU"}, 32, 2}}, "Kimberly")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"[name]'s map froze", "a drive", "Example GPU", "32 GB", "page:page.js:12: 4", "slow: do.lock, 1 of 1"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}
	got, _ = Text(About{}, Bug{Idea: true, Words: "a dark mode", Place: `vol:C (Kim's)`})
	if strings.Contains(got, "Kim") || strings.Contains(got, "Hardware") || strings.Contains(got, "Faults") || !strings.Contains(got, "Idea") {
		t.Errorf("left out things are in:\n%s", got)
	}
	if _, err := Text(About{}, Bug{Words: "  "}); err == nil {
		t.Error("an empty report was made")
	}
}

func TestSend(t *testing.T) {
	var got, cookie string
	status := 204
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got, cookie = string(b), r.Header.Get("Cookie")
		w.WriteHeader(status)
	}))
	defer s.Close()
	last := filepath.Join(t.TempDir(), "shared.json")
	defer func() { To = "" }()
	now := time.Now()
	if To = ""; Due(last, now) || Send(s.Client(), []byte("x"), last) == nil || got != "" {
		t.Fatal("sent with nowhere to send to")
	}
	if To = "http://example.com"; Send(s.Client(), []byte("x"), last) == nil {
		t.Fatal("sent without https")
	}
	To = s.URL
	if status = 500; Send(s.Client(), []byte("x"), last) == nil {
		t.Fatal("a refusal counted as sent")
	}
	if _, err := os.Stat(last); err == nil || !Due(last, now) {
		t.Fatal("what did not arrive was kept as sent")
	}
	status = 204
	if err := Send(s.Client(), []byte(`{"days":1}`), last); err != nil {
		t.Fatal(err)
	}
	kept, _ := os.ReadFile(last)
	if got != `{"days":1}` || string(kept) != got || cookie != "" || Due(last, now) || !Due(last, now.Add(Every+time.Hour)) {
		t.Errorf("sent %q, kept %q", got, kept)
	}
}
