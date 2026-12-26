package world

import (
	"context"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var now = time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)

func source(id string) Source {
	for _, s := range Built {
		if s.ID == id {
			return s
		}
	}
	panic(id)
}

const bbc = `<?xml version="1.0"?><rss version="2.0"><channel><item><title><![CDATA[Ceasefire talks resume in Sudan]]></title>
<description>&lt;p&gt;Envoys meet&lt;script&gt;alert(1)&lt;/script&gt; again.&lt;/p&gt;</description><link>https://example.com/a</link><pubDate>Thu, 24 Dec 2026 09:00:00 GMT</pubDate></item>
<item><title>Rebels claim to have taken town in South Sudan</title><link>javascript:alert(1)</link><pubDate>Thu, 24 Dec 2026 08:00:00 +0000</pubDate></item>
<item><title>Tell us what you think of the new museum</title><link>https://example.com/c</link><pubDate>Thu, 24 Jan 2031 08:00:00 GMT</pubDate></item></channel></rss>`

func TestRSS(t *testing.T) {
	l, err := Read(source("bbc"), []byte(bbc), now)
	if err != nil || len(l) != 3 {
		t.Fatal(err, l)
	}
	a, b, c := l[0], l[1], l[2]
	if a.Kind != Conflict || a.Label != Report || a.Place != "Sudan" || !a.Named || a.Text != "Envoys meet again." {
		t.Errorf("%+v", a)
	}
	if b.Label != Unconfirmed || b.Place != "S. Sudan" || b.Link != "" {
		t.Errorf("a claim, the longer name and a bad link: %+v", b)
	}
	if c.Placed || !c.At.Equal(now) {
		t.Errorf("us is not the US, and a wrong clock is now: %+v", c)
	}
}

func TestShapes(t *testing.T) {
	usgs := `{"features":[{"properties":{"mag":6.1,"place":"40 km S of Somewhere, Japan","time":1798110000000,"url":"https://earthquake.usgs.gov/x","tsunami":1},"geometry":{"coordinates":[139.5,35.1,22]}}]}`
	gdacs := `<rss xmlns:geo="http://www.w3.org/2003/01/geo/wgs84_pos#" xmlns:gdacs="http://www.gdacs.org"><channel><item><title>Red earthquake alert in Japan</title><link>https://gdacs.org/r</link><pubDate>Thu, 24 Dec 2026 10:20:30 GMT</pubDate><geo:Point><geo:lat>35.0</geo:lat><geo:long>139.4</geo:long></geo:Point><gdacs:alertlevel>Red</gdacs:alertlevel><gdacs:country>Japan</gdacs:country></item></channel></rss>`
	eonet := `{"events":[{"title":"Wildfire Example","link":"https://eonet.gsfc.nasa.gov/api/v3/events/1","categories":[{"title":"Wildfires"}],"sources":[{"url":"https://example.gov/fire"}],"geometry":[{"date":"2026-12-23T00:00:00Z","type":"Point","coordinates":[-120.5,37.2]}]}]}`
	who := `{"value":[{"Title":"Cholera – Sudan","PublicationDateAndTime":"2026-12-20T10:00:00Z","ItemDefaultUrl":"/2026-DON999"}]}`
	gdelt := `{"articles":[{"url":"https://example.org/n","title":"Airstrike reported near Damascus","seendate":"20261224T100000Z","domain":"example.org"}]}`
	atom := `<feed xmlns="http://www.w3.org/2005/Atom"><entry><title>Vote in Kenya</title><link rel="self" href="https://x.example/s"/><link href="https://x.example/p"/><updated>2026-12-24T07:00:00Z</updated></entry></feed>`
	for _, c := range []struct {
		id, body, kind, label, place string
	}{{"usgs", usgs, Disaster, Official, "40 km S of Somewhere, Japan"}, {"gdacs", gdacs, Disaster, Official, "Japan"}, {"eonet", eonet, Disaster, Official, ""},
		{"who", who, Health, Official, "Sudan"}, {"gdelt", gdelt, Conflict, Unconfirmed, "Syria"}, {"un", atom, Politics, Report, "Kenya"}} {
		l, err := Read(source(c.id), []byte(c.body), now)
		if err != nil || len(l) != 1 {
			t.Fatal(c.id, err, l)
		}
		if x := l[0]; x.Kind != c.kind || x.Label != c.label || x.Place != c.place || !x.Placed || x.Link == "" || x.At.IsZero() {
			t.Errorf("%s: %+v", c.id, x)
		}
	}
	small := strings.NewReplacer("<gdacs:alertlevel>Red", "<gdacs:eventtype>WF</gdacs:eventtype><gdacs:alertlevel>Green").Replace(gdacs)
	if l, _ := Read(source("gdacs"), []byte(small), now); len(l) != 0 {
		t.Error("a small fire is left out", l)
	}
	q, _ := Read(source("usgs"), []byte(usgs), now)
	g, _ := Read(source("gdacs"), []byte(gdacs), now)
	g[0].At = q[0].At.Add(time.Minute)
	if m := merge(append(q, g...), now); len(m) != 1 || len(m[0].Also) != 1 {
		t.Errorf("one quake from two agencies is one line: %+v", m)
	}
}

func TestSameStory(t *testing.T) {
	a := Item{Title: "Magnitude of floods in Pakistan kills dozens", At: now, Source: "A", source: "a", Label: Report, Kind: Disaster}
	b := Item{Title: "Dozens killed as floods hit Pakistan", At: now.Add(-time.Hour), Source: "B", source: "b", Label: Report, Kind: Disaster}
	c := Item{Title: "Pakistan votes on budget", At: now, Source: "B", source: "b", Label: Report}
	if m := merge([]Item{a, b, c}, now); len(m) != 2 {
		t.Errorf("%+v", m)
	}
}

type answers map[string]string

func (a answers) RoundTrip(r *http.Request) (*http.Response, error) {
	b, ok := a[r.URL.Host]
	code := 200
	if !ok {
		code = 503
	}
	return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(b)), Header: http.Header{}}, nil
}

func TestStore(t *testing.T) {
	clock := now
	net := answers{"feeds.bbci.co.uk": bbc, "example.com": bbc}
	dir := t.TempDir()
	s := &Store{File: filepath.Join(dir, "world.json"), Cache: filepath.Join(dir, "read.json"), Client: &http.Client{Transport: net}, Now: func() time.Time { return clock }}
	for _, st := range s.View().Sources {
		if (st.ID == "bbc" || st.ID == "aljazeera") == st.On {
			t.Error("a feed for personal use starts off, the rest on:", st.ID, st.On)
		}
	}
	if err := s.Use("bbc", true); err != nil {
		t.Fatal(err)
	}
	s.Refresh(context.Background(), false)
	v := s.View()
	if len(v.Items) != 3 {
		t.Fatal(v.Items)
	}
	for _, st := range v.Sources {
		if st.ID == "usgs" && st.Why != "it answered 503" {
			t.Error(st.Why)
		}
	}
	if l, ok := s.Link(v.Items[0].ID); !ok || !strings.HasPrefix(l, "https://example.com/") {
		t.Error(l, ok)
	}
	if _, ok := s.Link("https://evil.example"); ok {
		t.Error("only a shown line can be opened")
	}
	// what was read stays when the source stops answering, and after a restart
	delete(net, "feeds.bbci.co.uk")
	clock = clock.Add(time.Hour)
	s.Refresh(context.Background(), false)
	again := &Store{File: s.File, Cache: s.Cache, Now: s.Now}
	if len(again.View().Items) != 3 {
		t.Fatal("not kept")
	}
	if err := s.Use("bbc", false); err != nil || len(s.View().Items) != 0 {
		t.Error("off means gone", err)
	}
	for _, bad := range []string{"http://example.com/f", "https://localhost/f", "file:///etc/passwd", "https://u:p@example.com/f"} {
		if s.Add(bad) == nil {
			t.Error("took", bad)
		}
	}
	if err := s.Add("example.com/feed"); err != nil {
		t.Fatal(err)
	}
	s.Refresh(context.Background(), false)
	items := s.View().Items
	if len(items) == 0 || items[0].Label != Unconfirmed {
		t.Fatal("a feed of one's own is unconfirmed", items)
	}
	if s.Drop("bbc") == nil {
		t.Error("a built-in feed can't be removed")
	}
	own := s.View().Sources
	if err := s.Drop(own[len(own)-1].ID); err != nil || len(s.View().Items) != 0 {
		t.Error(err)
	}
}

// No feed, and no redirect from one, may reach this PC or the home network.
func TestPublicOnly(t *testing.T) {
	for _, a := range []string{"http://127.0.0.1:1/", "http://192.168.1.1/", "http://[::1]/", "http://100.64.0.1/", "http://169.254.169.254/"} {
		_, err := Public().Get(a)
		if err == nil || !strings.Contains(err.Error(), "not on the internet") && !strings.Contains(err.Error(), "address family") {
			t.Error(a, err)
		}
	}
}
