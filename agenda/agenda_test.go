package agenda

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func cal(lines ...string) []byte {
	return []byte("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:made up\r\n" + strings.Join(lines, "\r\n") + "\r\nEND:VCALENDAR\r\n")
}

func event(lines ...string) string {
	return "BEGIN:VEVENT\r\nUID:1\r\nDTSTAMP:20260101T000000Z\r\n" + strings.Join(lines, "\r\n") + "\r\nEND:VEVENT"
}

func TestWhatOutlookAndOthersWrite(t *testing.T) {
	here, _ := time.LoadLocation("Asia/Kolkata")
	from, to := time.Date(2026, 12, 1, 0, 0, 0, 0, here), time.Date(2027, 1, 1, 0, 0, 0, 0, here)
	for name, c := range map[string]struct {
		lines []string
		want  string
		left  int
	}{
		"Windows zone name":  {[]string{"SUMMARY:A", `DTSTART;TZID=India Standard Time:20261224T100000`}, "A 24 10:00", 0},
		"zone behind a path": {[]string{"SUMMARY:A", "DTSTART;TZID=/made.up/x/Europe/London:20261224T100000"}, "A 24 15:30", 0},
		"no zone":            {[]string{"SUMMARY:A", "DTSTART:20261224T100000"}, "A 24 10:00", 0},
		"unknown zone":       {[]string{"SUMMARY:A", "DTSTART;TZID=Made Up Time:20261224T100000"}, "", 1},
		"by the second":      {[]string{"SUMMARY:A", "DTSTART:20261224T100000Z", "RRULE:FREQ=SECONDLY"}, "", 1},
		"folded, escaped":    {[]string{"SUMMARY:Tea\\, then\r\n  cake", "DTSTART:20261224T043000Z"}, "Tea, then cake 24 10:00", 0},
		"hidden characters":  {[]string{"SUMMARY:A\u202eB\\nC", "DTSTART:20261224T043000Z"}, "AB C 24 10:00", 0},
		"no title":           {[]string{"DTSTART:20261224T043000Z"}, "Busy 24 10:00", 0},
		"cancelled":          {[]string{"SUMMARY:A", "DTSTART:20261224T043000Z", "STATUS:CANCELLED"}, "", 0},
	} {
		r, err := Between(cal(event(c.lines...)), from, to, here)
		var got []string
		for _, e := range r.Events {
			got = append(got, e.Title+" "+e.Start.In(here).Format("2 15:04"))
		}
		if err != nil || strings.Join(got, ";") != c.want || r.Left != c.left {
			t.Errorf("%s: got %q, %d left, %v; want %q, %d left", name, got, r.Left, err, c.want, c.left)
		}
	}
	for _, not := range []string{"", "<html>", "BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\n"} {
		if _, err := Between([]byte(not), from, to, here); err == nil {
			t.Errorf("%q was read as a calendar", not)
		}
	}
}

func TestFetchNeverRepeatsTheAddressOrLeavesHTTPS(t *testing.T) {
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("the insecure address was asked") }))
	defer plain.Close()
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/away" {
			http.Redirect(w, r, plain.URL, http.StatusFound)
			return
		}
		http.Error(w, "no", http.StatusNotFound)
	}))
	for _, address := range []string{s.URL + "/away", s.URL + "/secret-token", "https://127.0.0.1:1/secret-token"} {
		_, err := Fetch(context.Background(), s.Client(), address)
		if err == nil || strings.Contains(err.Error(), "secret-token") || strings.Contains(err.Error(), "127.0.0.1") {
			t.Errorf("%s: %v", address, err)
		}
	}
	for _, bad := range []string{"http://example.invalid/a.ics", "file:///etc/passwd", "https://someone:word@example.invalid/a", "", "a.ics"} {
		if _, err := Address(bad); err == nil {
			t.Errorf("%q was taken", bad)
		}
	}
	s.Close()
}

func TestStoreKeepsOldWhenAReadFails(t *testing.T) {
	now := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)
	fail := false
	s := &Store{Path: t.TempDir() + "/c.json",
		Seal:   func(b []byte) ([]byte, error) { return append([]byte("sealed:"), b...), nil },
		Unseal: func(b []byte) ([]byte, error) { return b[len("sealed:"):], nil },
		Get: func(context.Context, string) ([]byte, error) {
			if fail {
				return nil, errors.New("The calendar could not be reached")
			}
			return cal(event("SUMMARY:A", "DTSTART:20261224T100000Z")), nil
		}}
	if err := s.Add(context.Background(), "https://example.invalid/a", "", "", now); err != nil {
		t.Fatal(err)
	}
	fail = true
	s.Refresh(context.Background(), now.Add(time.Minute), 0)
	l, err := s.List(now)
	if err != nil || len(l) != 1 || l[0].Count != 1 || l[0].Problem == "" || l[0].Name != "Calendar" || l[0].Area != "personal" {
		t.Fatalf("%+v %v", l, err)
	}
	if got := string(s.Day([]byte(`{"events":[{"title":"from the brief"}]}`), now)); !strings.Contains(got, "from the brief") || !strings.Contains(got, `"title":"A"`) {
		t.Fatal(got)
	}
	s.Forget()
	if got := string(s.Day(nil, now)); got != "" {
		t.Fatal(got)
	}
}
