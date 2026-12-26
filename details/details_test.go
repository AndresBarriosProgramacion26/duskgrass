package details

import (
	"bytes"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// fake answers by the first piece of the address it finds, and keeps every address asked.
type fake struct {
	mu      sync.Mutex
	answers map[string]string
	status  map[string]int
	retry   string // Retry-After on a refusal
	asked   []string
}

func (f *fake) Do(r *http.Request) (*http.Response, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	a, _ := url.QueryUnescape(r.URL.String())
	f.asked = append(f.asked, a)
	for part, code := range f.status {
		if strings.Contains(a, part) {
			return &http.Response{StatusCode: code, Header: http.Header{"Retry-After": {f.retry}}, Body: io.NopCloser(strings.NewReader(""))}, nil
		}
	}
	for part, body := range f.answers {
		if strings.Contains(a, part) {
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
		}
	}
	return &http.Response{StatusCode: 404, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(""))}, nil
}

func (f *fake) count() int { f.mu.Lock(); defer f.mu.Unlock(); return len(f.asked) }

func newService(t *testing.T, f *fake) *Service {
	return &Service{Dir: filepath.Join(t.TempDir(), "details"), On: func() bool { return true }, Web: f, Gap: time.Millisecond}
}

func settle(t *testing.T, s *Service) {
	t.Helper()
	for range 500 {
		s.mu.Lock()
		busy := s.running
		s.mu.Unlock()
		if !busy {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("still looking")
}

// ask asks, waits, and asks again.
func ask(t *testing.T, s *Service, items ...Item) map[string]Detail {
	t.Helper()
	s.Get(items)
	settle(t, s)
	a := s.Get(items)
	settle(t, s)
	return a.Found
}

func pngBytes() string {
	var b bytes.Buffer
	png.Encode(&b, image.NewGray(image.Rect(0, 0, 3, 4)))
	return b.String()
}

const (
	album   = "11111111-1111-1111-1111-111111111111"
	single  = "22222222-2222-2222-2222-222222222222"
	another = "33333333-3333-3333-3333-333333333333"
)

func group(id, title, date, kind, artist string) string {
	return `{"id":"` + id + `","title":"` + title + `","first-release-date":"` + date + `","primary-type":"` + kind + `","artist-credit":[{"name":"` + artist + `"}]}`
}

func claims(p ...string) string { // property, value pairs; a value starting with + is a date
	by := map[string][]string{}
	for i := 0; i < len(p); i += 2 {
		v := `"` + p[i+1] + `"`
		if strings.HasPrefix(p[i+1], "+") {
			v = `{"time":"` + p[i+1] + `"}`
		} else if item(p[i+1]) {
			v = `{"id":"` + p[i+1] + `"}`
		}
		by[p[i]] = append(by[p[i]], `{"rank":"normal","mainsnak":{"datavalue":{"value":`+v+`}}}`)
	}
	all := []string{}
	for k, v := range by {
		all = append(all, `"`+k+`":[`+strings.Join(v, ",")+`]`)
	}
	return "{" + strings.Join(all, ",") + "}"
}

func TestGamesAreAskedByNumberTogether(t *testing.T) {
	f := &fake{answers: map[string]string{
		"list=search":       `{"query":{"search":[{"title":"Q1"},{"title":"Q2"},{"title":"Q3"}]}}`,
		"ids=Q1|Q2|Q3":      `{"entities":{"Q1":{"claims":` + claims("P1733", "620", "P577", "+2011-04-18T00:00:00Z", "P178", "Q9") + `},"Q2":{"claims":` + claims("P1733", "730", "P577", "+2012-01-01T00:00:00Z") + `},"Q3":{"claims":` + claims("P1733", "730") + `}}}`,
		"props=labels&ids=": `{"entities":{"Q9":{"labels":{"en":{"value":"Valve\u202e\n Corporation"}}}}}`,
	}}
	s := newService(t, f)
	got := ask(t, s, Item{"game:620", "game", map[string]string{"steam": "620", "title": "C:\\secret"}}, Item{"game:730", "game", map[string]string{"steam": "730"}})
	d := got["game:620"]
	if d.Fields["year"].Value != "2011" || d.Fields["developer"].Value != "Valve Corporation" || d.Fields["developer"].Link != "https://www.wikidata.org/wiki/Q1" {
		t.Fatalf("%+v", d)
	}
	if _, ok := got["game:730"]; ok {
		t.Fatal("two items share a number, so nothing may be said")
	}
	if f.count() != 3 {
		t.Fatal("asked", f.asked)
	}
	for _, a := range f.asked {
		if strings.Contains(a, "secret") || strings.Contains(a, "game:") {
			t.Fatal("sent too much:", a)
		}
	}
}

func TestWhatIsKnownStays(t *testing.T) {
	f := &fake{answers: map[string]string{"release-group?": `{"release-groups":[` + group(album, "Blue Record", "1999-02-01", "Album", "The Test") + `,` + group(single, "Blue Record", "1998", "Single", "The Test") + `,` + group(another, "Blue Record", "2005", "Album", "Another") + `]}`,
		"coverartarchive.org/release-group/" + album: pngBytes()}}
	s := newService(t, f)
	it := Item{"m", "music", map[string]string{"artist": "the test", "album": "Blue record"}}
	d := ask(t, s, it)["m"]
	if d.Fields["year"].Value != "1999" || d.Picture == "" || d.PictureSource != "Cover Art Archive" {
		t.Fatalf("%+v", d)
	}
	if p, ok := s.Picture(d.Picture); !ok || p == "" {
		t.Fatal("no picture file")
	}
	it.Have["year"], it.Have["picture"] = "2001", "yes"
	if _, ok := s.Get([]Item{it}).Found["m"]; ok {
		t.Fatal("gave what the caller already had")
	}
	// and it is kept: a new service on the same folder asks nobody
	n := f.count()
	again := &Service{Dir: s.Dir, On: s.On, Web: f, Gap: time.Millisecond}
	delete(it.Have, "year")
	if a := again.Get([]Item{it}); a.Found["m"].Fields["year"].Value != "1999" || a.Waiting != 0 || f.count() != n {
		t.Fatalf("%+v %d", a, f.count())
	}
}

func TestUnsureSaysNothing(t *testing.T) {
	f := &fake{answers: map[string]string{
		"release-group?": `{"release-groups":[` + group(album, "Blue Record", "1999", "Album", "The Test") + `,` + group(another, "Blue Record", "2005", "Album", "The Test") + `]}`,
		"search.json":    `{"docs":[{"key":"/works/OL1W","title":"Dune: Messiah","author_name":["Frank Herbert"],"first_publish_year":1969}]}`,
	}}
	s := newService(t, f)
	got := ask(t, s,
		Item{"m", "music", map[string]string{"artist": "The Test", "album": "Blue Record"}},
		Item{"b", "book", map[string]string{"title": "Dune", "author": "Frank Herbert"}})
	if len(got) != 0 {
		t.Fatalf("%+v", got)
	}
	n := f.count()
	s.Get([]Item{{"m", "music", map[string]string{"artist": "The Test", "album": "Blue Record"}}})
	settle(t, s)
	if f.count() != n {
		t.Fatal("a miss was asked twice")
	}
}

func TestTheBookWithFarMoreEditionsIsMeant(t *testing.T) {
	d := func(key, cover, editions string) string {
		return `{"key":"/works/` + key + `","title":"Tale","author_name":["An Author"],"first_publish_year":1900,"cover_i":` + cover + `,"edition_count":` + editions + `}`
	}
	f := &fake{answers: map[string]string{"search.json": `{"docs":[` + d("OL2W", "2", "2") + `,` + d("OL1W", "1", "90") + `]}`, "b/id/1-L": pngBytes()}}
	got := ask(t, newService(t, f), Item{"b", "book", map[string]string{"title": "Tale", "author": "An Author"}})["b"]
	if got.Picture == "" || got.PictureLink != "https://openlibrary.org/works/OL1W" || len(got.Fields) != 0 {
		t.Fatalf("%+v", got)
	}
}

func TestFilmNeedsNameAndYear(t *testing.T) {
	f := &fake{answers: map[string]string{
		"wbsearchentities":      `{"search":[{"id":"Q5"},{"id":"Q6"}]}`,
		"claims|labels|aliases": `{"entities":{"Q5":{"labels":{"en":{"value":"Heat"}},"claims":` + claims("P31", "Q11424", "P577", "+1995-12-15T00:00:00Z", "P57", "Q7") + `},"Q6":{"labels":{"en":{"value":"Heat"}},"claims":` + claims("P31", "Q11424", "P577", "+1986-01-01T00:00:00Z") + `}}}`,
		"props=labels&ids=Q7":   `{"entities":{"Q7":{"labels":{"en":{"value":"Michael Mann"}}}}}`,
	}}
	s := newService(t, f)
	if a := s.Get([]Item{{"f", "film", map[string]string{"title": "Heat"}}}); a.Waiting != 0 {
		t.Fatal("asked without a year")
	}
	d := ask(t, s, Item{"f", "film", map[string]string{"title": "Heat", "year": "1995"}})["f"]
	if d.Fields["director"].Value != "Michael Mann" {
		t.Fatalf("%+v %v", d, f.asked)
	}
}

func TestBookByNumber(t *testing.T) {
	f := &fake{answers: map[string]string{"bibkeys=ISBN:9780306406157": `{"ISBN:9780306406157":{"title":"A Book","authors":[{"name":"A. Writer"}],"publish_date":"March 3, 1980","number_of_pages":200}}`}}
	d := ask(t, newService(t, f), Item{"b", "book", map[string]string{"isbn": "978-0-306-40615-7", "title": "mine"}})["b"]
	if d.Fields["author"].Value != "A. Writer" || d.Fields["year"].Value != "1980" || d.Fields["title"].Value != "" || d.Picture != "" {
		t.Fatalf("%+v", d)
	}
}

func TestPartsAreLookedUpHere(t *testing.T) {
	f := &fake{answers: map[string]string{"pci.ids": "# list\n10de  NVIDIA Corporation\n\t2684  GA-test [Card]\n\t\t10de 16a1  a maker's own\nC 00  Unclassified\n\t00  Non-VGA\n"}}
	s := newService(t, f)
	got := ask(t, s, Item{"a", "device", map[string]string{"vendor": "10DE", "device": "2684"}})
	ask(t, s, Item{"b", "device", map[string]string{"vendor": "10de", "device": "ffff"}})
	if got["a"].Fields["name"].Value != "GA-test [Card]" || f.count() != 1 || strings.Contains(f.asked[0], "2684") {
		t.Fatalf("%+v %v", got, f.asked)
	}
}

func TestNeverSendsPathsOrFiles(t *testing.T) {
	f := &fake{}
	s := newService(t, f)
	for _, bad := range []string{`C:\Users\x\Music`, `\\nas\share`, "/home/x/y", "~/y", "holiday.mp4", "file:x", "a\nb", "...", strings.Repeat("x", 200)} {
		if a := s.Get([]Item{{"k", "music", map[string]string{"artist": "A", "album": bad}}}); a.Waiting != 0 {
			t.Fatal("would send", bad)
		}
	}
	if _, ok := plan(Item{"k", "music", map[string]string{"artist": "AC/DC", "album": "Back in Black"}}); !ok {
		t.Fatal("a band's name is not a path")
	}
	for _, kind := range []string{"app", "file", "website", ""} {
		if _, ok := plan(Item{"k", kind, map[string]string{"title": "x"}}); ok {
			t.Fatal("looks up", kind)
		}
	}
}

func TestOffAndGameAndForget(t *testing.T) {
	f := &fake{answers: map[string]string{"pci.ids": "10de  NVIDIA\n"}}
	s := newService(t, f)
	on, playing := false, false
	s.On, s.Busy = func() bool { return on }, func() bool { return playing }
	it := Item{"a", "device", map[string]string{"vendor": "10de", "device": "2684"}}
	if a := s.Get([]Item{it}); a.Waiting != 0 || f.count() != 0 {
		t.Fatal("asked while off")
	}
	on, playing = true, true
	s.Get([]Item{it})
	settle(t, s)
	if f.count() != 0 {
		t.Fatal("asked while a game had the screen")
	}
	playing = false
	if ask(t, s, it)["a"].Fields["maker"].Value != "NVIDIA" {
		t.Fatal("nothing")
	}
	if err := s.Forget(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.Dir); !os.IsNotExist(err) {
		t.Fatal("something is left")
	}
}

func TestASiteThatFailsIsLeftAlone(t *testing.T) {
	f := &fake{status: map[string]int{"musicbrainz.org": 503}}
	s := newService(t, f)
	items := []Item{{"a", "music", map[string]string{"artist": "A", "album": "One"}}, {"b", "music", map[string]string{"artist": "A", "album": "Two"}}}
	ask(t, s, items...)
	ask(t, s, items...)
	if f.count() != 1 {
		t.Fatal("asked", f.count(), "times")
	}
}

func TestABusySiteThatSaysSoonIsAskedOnceMore(t *testing.T) {
	f := &fake{status: map[string]int{"musicbrainz.org": 429}, retry: "1"}
	s := newService(t, f)
	ask(t, s, Item{"a", "music", map[string]string{"artist": "A", "album": "One"}})
	if f.count() != 2 {
		t.Fatal("asked", f.count(), "times")
	}
}

func TestAMissingPictureDoesNotGoRound(t *testing.T) {
	f := &fake{answers: map[string]string{"release-group?": `{"release-groups":[` + group(album, "One", "1999", "Album", "A") + `]}`}, status: map[string]int{"coverartarchive": 503}}
	s := newService(t, f)
	pokes := 0
	s.Changed = func() { pokes++ }
	items := []Item{{"a", "music", map[string]string{"artist": "A", "album": "One"}}}
	for range 4 {
		ask(t, s, items...)
	}
	if pokes != 1 || f.count() != 2 {
		t.Fatal(pokes, f.asked)
	}
}

func TestDroppedIsAskedAgain(t *testing.T) {
	f := &fake{answers: map[string]string{"release-group?": `{"release-groups":[` + group(album, "One", "1999", "Album", "A") + `]}`}}
	s := newService(t, f)
	it := Item{"a", "music", map[string]string{"artist": "A", "album": "One", "picture": "yes"}}
	ask(t, s, it)
	s.Drop(it)
	n := f.count()
	if a := s.Get([]Item{it}); len(a.Found) != 0 || a.Waiting != 1 {
		t.Fatalf("still kept: %+v", a)
	}
	settle(t, s)
	if f.count() != n+1 {
		t.Fatal(f.asked)
	}
	if !Source("https://www.wikidata.org/wiki/Q1") || Source("https://example.com/") || Source("file:///c:/x") || Source("https://a@www.wikidata.org/") {
		t.Fatal("which pages may be opened")
	}
}

func TestOnlyKnownSites(t *testing.T) {
	s := newService(t, &fake{})
	s.Get(nil)
	for _, a := range []string{"https://example.com/x", "http://musicbrainz.org/x", "https://musicbrainz.org.evil.test/", "https://evilarchive.org/"} {
		if _, err := s.read(t.Context(), a, 10); err == nil || s.Web.(*fake).count() != 0 {
			t.Fatal("asked", a)
		}
	}
	if _, ok := s.Picture("../kept.json"); ok {
		t.Fatal("a way out of the folder")
	}
}
