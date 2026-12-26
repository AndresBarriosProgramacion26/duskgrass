package moving

import (
	"archive/zip"
	"encoding/csv"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func put(t *testing.T, dir, name, s string) string {
	p := filepath.Join(dir, filepath.FromSlash(name))
	os.MkdirAll(filepath.Dir(p), 0o700)
	if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

const chrome = `{"roots":{"bookmark_bar":{"type":"folder","children":[{"type":"url","name":"Example","url":"https://example.com/"},
{"type":"folder","children":[{"type":"url","name":"","url":"https://user:secret@example.org/a"}]},{"type":"url","name":"script","url":"javascript:alert(1)"}]},
"other":{"type":"folder","children":[{"type":"url","name":"Again","url":"https://example.com/"}]},"sync_transaction_version":"1"}}`

const exported = `<!DOCTYPE NETSCAPE-Bookmark-file-1>
<DL><p><DT><H3>Folder</H3><DL><p><DT><A HREF="https://example.net/?a=1&amp;b=2" ADD_DATE="1">Fish &amp; chips</A>
<DT><A HREF="file:///C:/x">local</A></DL></DL>`

func TestBringsInBookmarks(t *testing.T) {
	d := t.TempDir()
	a := put(t, d, "local/Google/Chrome/User Data/Default/Bookmarks", chrome)
	b := put(t, d, "bookmarks.html", "\ufeff"+exported)
	c := put(t, d, "desk/Weather.url", "[InternetShortcut]\r\nURL=https://example.com/weather\r\n")
	bad := put(t, d, "bad", "{not json")
	found := Find(Folders{Local: filepath.Join(d, "local"), Desktop: filepath.Join(d, "desk")})
	if len(found) != 2 || found[0].Name != "Chrome" || found[0].Files[0] != a || found[1].Files[0] != c {
		t.Fatal(found)
	}
	got, unread := Gather([]string{a, b, c, bad}, func(u string) bool { return u == "https://example.org/a" })
	want := []Link{{"https://example.com/", "Example"}, {"https://example.net/?a=1&b=2", "Fish & chips"}, {"https://example.com/weather", "Weather"}}
	if !slices.Equal(got, want) || !slices.Equal(unread, []string{"bad"}) {
		t.Fatal(got, unread)
	}
	if one, _ := Bookmarks(a); len(one) != 3 || one[1].URL != "https://example.org/a" || one[1].Title != "example.org" {
		t.Fatal("a password stayed in an address", one)
	}
}

func TestLeavesInOrdinaryFiles(t *testing.T) {
	d, now := t.TempDir(), time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	put(t, d, "browser-favourites.json", `[{"url":"https://example.net/?a=1&b=2","title":"<Fish>"}]`)
	put(t, d, "browser-history.json", `[{"url":"https://example.com/","title":"=HYPERLINK(\"x\")","at":1798106400,"times":2}]`)
	put(t, d, "me/flow.json", `{"reminders":[{"id":"r1","text":"Call, then; write `+strings.Repeat("é", 80)+`","at":"2026-12-25T09:00:00Z","every":"weekday"},{"id":"r2","text":"Read"},{"id":"r3","text":"Gone","at":"2026-12-01T09:00:00Z","done":"2026-12-02T09:00:00Z"}]}`)
	put(t, d, "year.json", `{"days":{"2026-12-24":{"here":600,"did":[{"text":"a"},{"text":"b"}]}}}`)
	put(t, d, "browser/Default/Cookies", "secret")
	put(t, d, "plug.json", "key")
	file := filepath.Join(t.TempDir(), "out.zip")
	n, err := Export(d, file, now)
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.OpenReader(file)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	got := map[string]string{}
	for _, f := range z.File {
		r, _ := f.Open()
		b, _ := io.ReadAll(r)
		r.Close()
		got[f.Name] = string(b)
	}
	if n != len(got) || got["everything/plug.json"] != "" || got["everything/browser/Default/Cookies"] != "" || got["everything/me/flow.json"] == "" {
		t.Fatal(n, len(got))
	}
	back, _ := Bookmarks(put(t, d, "back.html", got["favourites.html"]))
	if !slices.Equal(back, []Link{{"https://example.net/?a=1&b=2", "<Fish>"}}) {
		t.Fatal("favourites don't come back in:", back)
	}
	rows, err := csv.NewReader(strings.NewReader(got["history.csv"])).ReadAll()
	if err != nil || rows[1][2] != `'=HYPERLINK("x")` || rows[1][0] != "2026-12-24 10:00" {
		t.Fatal(rows, err)
	}
	ics := got["reminders.ics"]
	if strings.Count(ics, "BEGIN:VEVENT") != 1 || !strings.Contains(ics, "DTSTART:20261225T090000\r\n") || !strings.Contains(ics, "BYDAY=MO,TU,WE,TH,FR") {
		t.Fatal(ics)
	}
	for _, l := range strings.Split(ics, "\r\n") {
		if len(l) > 75 {
			t.Error("line too long:", len(l))
		}
	}
	if !strings.Contains(strings.ReplaceAll(ics, "\r\n ", ""), `Call\, then\; write `+strings.Repeat("é", 80)) {
		t.Error("the words did not survive folding")
	}
	if !strings.Contains(got["year.csv"], "2026-12-24,10,a; b") {
		t.Error(got["year.csv"])
	}
	if _, err := Export(d, file, now); err == nil {
		t.Error("wrote over an export")
	}
}
