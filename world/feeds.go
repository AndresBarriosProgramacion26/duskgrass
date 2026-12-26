package world

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Source is one feed.
type Source struct {
	StartsOff bool   `json:"-"` // its terms are for personal use, so the person chooses it
	ID        string `json:"id"`
	Name      string `json:"name"`
	Label     string `json:"label"`
	Terms     string `json:"terms"` // on what terms it is used, in plain words
	URL       string `json:"url"`
	Home      string `json:"home,omitempty"`
	Own       bool   `json:"own,omitempty"` // added by the person
	read      func(Source, []byte) ([]Item, error)
}

// Built is the feeds Duskgrass comes with. All are free and ask for no account or key.
var Built = []Source{
	{ID: "usgs", Name: "USGS", Label: Official, Terms: "US government work, public domain", Home: "https://earthquake.usgs.gov", URL: "https://earthquake.usgs.gov/earthquakes/feed/v1.0/summary/4.5_week.geojson", read: readUSGS},
	{ID: "gdacs", Name: "GDACS", Label: Official, Terms: "Global Disaster Alert and Coordination System (UN and European Commission), shown with its name", Home: "https://gdacs.org", URL: "https://gdacs.org/xml/rss.xml", read: readRSS},
	{ID: "eonet", Name: "NASA EONET", Label: Official, Terms: "US government work, for reference", Home: "https://eonet.gsfc.nasa.gov", URL: "https://eonet.gsfc.nasa.gov/api/v3/events?status=open&days=14&limit=200", read: readEONET},
	{ID: "who", Name: "WHO", Label: Official, Terms: "WHO Disease Outbreak News: titles and links", Home: "https://www.who.int/emergencies/disease-outbreak-news", URL: "https://www.who.int/api/news/diseaseoutbreaknews?$orderby=PublicationDateAndTime%20desc&$top=30&$select=Title,OverrideTitle,UseOverrideTitle,PublicationDateAndTime,ItemDefaultUrl", read: readWHO},
	{ID: "un", Name: "UN News", Label: Report, Terms: "Headlines and links", Home: "https://news.un.org", URL: "https://news.un.org/feed/subscribe/en/news/all/rss.xml", read: readRSS},
	{ID: "gv", Name: "Global Voices", Label: Report, Terms: "Creative Commons Attribution 3.0", Home: "https://globalvoices.org", URL: "https://globalvoices.org/feed/", read: readRSS},
	{ID: "bbc", Name: "BBC News", Label: Report, StartsOff: true, Terms: "Headlines and links, for personal use. Off until you switch it on", Home: "https://www.bbc.com/news", URL: "https://feeds.bbci.co.uk/news/world/rss.xml", read: readRSS},
	{ID: "aljazeera", Name: "Al Jazeera", Label: Report, StartsOff: true, Terms: "Headlines and links, for personal use. Off until you switch it on", Home: "https://www.aljazeera.com", URL: "https://www.aljazeera.com/xml/rss/all.xml", read: readRSS},
	{ID: "gdelt", Name: "GDELT", Label: Unconfirmed, Terms: "The GDELT Project (gdeltproject.org), free with that credit. A machine gathers it from news sites", Home: "https://www.gdeltproject.org", URL: "https://api.gdeltproject.org/api/v2/doc/doc?query=(airstrike%20OR%20ceasefire%20OR%20shelling%20OR%20%22missile%20strike%22%20OR%20%22armed%20clashes%22)%20sourcelang:english&mode=artlist&format=json&maxrecords=75&timespan=1d&sort=datedesc", read: readGDELT},
}

// Read turns what a source answered into its lines: cleaned, placed, sorted into kinds and labelled.
func Read(s Source, b []byte, now time.Time) ([]Item, error) {
	if s.read == nil {
		s.read = readRSS
	}
	got, err := s.read(s, b)
	if err != nil {
		return nil, err
	}
	out := got[:0]
	for _, it := range got {
		it.Title, it.Text = clip(plain(it.Title), 200), clip(plain(it.Text), 400)
		if it.Title == "" {
			continue
		}
		if u, err := url.Parse(strings.TrimSpace(it.Link)); err != nil || u.Scheme != "https" && u.Scheme != "http" || u.Host == "" || u.User != nil || len(it.Link) > 2000 {
			it.Link = ""
		} else {
			it.Link = u.String()
		}
		if it.At.IsZero() || it.At.After(now.Add(2*time.Hour)) { // a feed with a wrong clock does not stay on top
			it.At = now
		}
		it.source, it.Source = s.ID, s.Name
		if it.Label == "" {
			it.Label = s.Label
		}
		if it.Kind == "" {
			it.Kind = about(it.Title, it.Text)
		}
		if it.Label == Report && hedged.MatchString(it.Title) {
			it.Label = Unconfirmed
		}
		if it.Placed && (math.Abs(it.Lat) > 90 || math.Abs(it.Lon) > 180 || math.IsNaN(it.Lat+it.Lon)) {
			it.Placed = false
		}
		if !it.Placed {
			if name, at, ok := where(it.Title, it.Text); ok {
				it.Place, it.Lat, it.Lon, it.Placed, it.Named = name, at[0], at[1], true, true
			}
		}
		if it.Weight == 0 {
			it.Weight = .25
		}
		key := it.Link
		if key == "" {
			key = it.Title
		}
		it.ID = id(s.ID, key)
		out = append(out, it)
		if len(out) == 250 {
			break
		}
	}
	return out, nil
}

func readUSGS(_ Source, b []byte) ([]Item, error) {
	var f struct {
		Features []struct {
			Properties struct {
				Mag        float64
				Place      string
				Time       int64
				URL, Alert string
				Tsunami    int
			}
			Geometry struct{ Coordinates []float64 }
		}
	}
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, err
	}
	var l []Item
	for _, x := range f.Features {
		p, c := x.Properties, x.Geometry.Coordinates
		it := Item{Kind: Disaster, Title: fmt.Sprintf("Magnitude %.1f earthquake, %s", p.Mag, p.Place), Link: p.URL,
			At: time.UnixMilli(p.Time).UTC(), Weight: clamp((p.Mag - 4) / 4)}
		if len(c) >= 2 {
			it.Lon, it.Lat, it.Placed, it.Place = c[0], c[1], true, p.Place
		}
		if len(c) >= 3 {
			it.Text = fmt.Sprintf("%.0f km deep", c[2])
		}
		if p.Tsunami == 1 {
			it.Text += ". Look for tsunami messages from the authorities there"
		}
		l = append(l, it)
	}
	return l, nil
}

func readEONET(_ Source, b []byte) ([]Item, error) {
	var f struct {
		Events []struct {
			Title, Link string
			Categories  []struct{ Title string }
			Sources     []struct{ URL string }
			Geometry    []struct {
				Date        time.Time
				Type        string
				Coordinates json.RawMessage
			}
		}
	}
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, err
	}
	var l []Item
	for _, e := range f.Events {
		it := Item{Kind: Disaster, Title: e.Title, Link: e.Link, Weight: .3}
		it.Link = ""
		for _, s := range e.Sources { // a page a person can read, not a file for a machine
			if u := strings.ToLower(s.URL); !strings.HasSuffix(u, ".tcw") && !strings.HasSuffix(u, ".json") && !strings.HasSuffix(u, ".txt") && !strings.Contains(u, "/api/") {
				it.Link = s.URL
				break
			}
		}
		if len(e.Categories) > 0 {
			it.Text = e.Categories[0].Title
		}
		if n := len(e.Geometry); n > 0 { // the newest position
			g := e.Geometry[n-1]
			it.At = g.Date
			var p []float64
			if g.Type == "Point" && json.Unmarshal(g.Coordinates, &p) == nil && len(p) >= 2 {
				it.Lon, it.Lat, it.Placed = p[0], p[1], true
			}
		}
		l = append(l, it)
	}
	return l, nil
}

func readWHO(s Source, b []byte) ([]Item, error) {
	var f struct {
		Value []struct {
			Title, OverrideTitle, ItemDefaultUrl string
			UseOverrideTitle                     bool
			PublicationDateAndTime               time.Time
		}
	}
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, err
	}
	var l []Item
	for _, v := range f.Value {
		t := v.Title
		if v.UseOverrideTitle && v.OverrideTitle != "" {
			t = v.OverrideTitle
		}
		l = append(l, Item{Kind: Health, Title: t, At: v.PublicationDateAndTime, Weight: .5,
			Link: "https://www.who.int/emergencies/disease-outbreak-news/item/" + strings.TrimPrefix(v.ItemDefaultUrl, "/")})
	}
	return l, nil
}

// GDELT sets punctuation apart from its word.
var unspace = strings.NewReplacer(" ,", ",", " .", ".", " :", ":", " '", "'", " ?", "?", " %", "%", "( ", "(", " )", ")")

func readGDELT(_ Source, b []byte) ([]Item, error) {
	var f struct {
		Articles []struct{ URL, Title, Seendate, Domain string }
	}
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, err
	}
	var l []Item
	for _, a := range f.Articles {
		at, _ := time.Parse("20060102T150405Z", a.Seendate)
		l = append(l, Item{Kind: Conflict, Title: unspace.Replace(a.Title), Text: "Seen at " + a.Domain, Link: a.URL, At: at, Weight: .2})
	}
	return l, nil
}

// feed is RSS 2.0, RSS 1.0 (RDF) and Atom at once.
type feed struct {
	Channel struct {
		Items []entry `xml:"item"`
	} `xml:"channel"`
	Items   []entry `xml:"item"`
	Entries []entry `xml:"entry"`
}

type entry struct {
	Title string `xml:"title"`
	Links []struct {
		Href string `xml:"href,attr"`
		Rel  string `xml:"rel,attr"`
		Text string `xml:",chardata"`
	} `xml:"link"`
	Description string `xml:"description"`
	Summary     string `xml:"summary"`
	PubDate     string `xml:"pubDate"`
	Date        string `xml:"date"`
	Updated     string `xml:"updated"`
	Published   string `xml:"published"`
	Point       string `xml:"point"` // georss: latitude longitude
	Lat         string `xml:"lat"`
	Long        string `xml:"long"`
	Level       string `xml:"alertlevel"` // GDACS
	Country     string `xml:"country"`
	Event       string `xml:"eventtype"`
	From        string `xml:"fromdate"`
	Geo         struct {
		Lat  string `xml:"lat"`
		Long string `xml:"long"`
	} `xml:"Point"` // geo:Point
}

var dates = []string{time.RFC1123Z, time.RFC1123, time.RFC3339, "Mon, 2 Jan 2006 15:04:05 -0700", "Mon, 2 Jan 2006 15:04:05 MST", "2 Jan 2006 15:04:05 -0700", "2006-01-02T15:04:05", "2006-01-02"}

func when(l ...string) time.Time {
	for _, s := range l {
		if s = strings.TrimSpace(s); s == "" {
			continue
		}
		for _, f := range dates {
			if t, err := time.Parse(f, s); err == nil {
				return t.UTC()
			}
		}
	}
	return time.Time{}
}

func readRSS(s Source, b []byte) ([]Item, error) {
	var f feed
	d := xml.NewDecoder(bytes.NewReader(b))
	d.Strict = false
	d.Entity = xml.HTMLEntity
	d.CharsetReader = charset
	if err := d.Decode(&f); err != nil {
		return nil, errors.New("that is not a feed")
	}
	all := append(append(f.Channel.Items, f.Items...), f.Entries...)
	var l []Item
	for _, e := range all {
		it := Item{Title: e.Title, Text: e.Description, At: when(e.PubDate, e.Published, e.Updated, e.Date)}
		if it.Text == "" {
			it.Text = e.Summary
		}
		for _, k := range e.Links {
			if k.Rel != "" && k.Rel != "alternate" {
				continue
			}
			if it.Link = strings.TrimSpace(k.Href); it.Link == "" {
				it.Link = strings.TrimSpace(k.Text)
			}
			if it.Link != "" {
				break
			}
		}
		lat, lon := e.Geo.Lat, e.Geo.Long
		if lat == "" {
			lat, lon = e.Lat, e.Long
		}
		if p := strings.Fields(e.Point); lat == "" && len(p) == 2 {
			lat, lon = p[0], p[1]
		}
		y, err1 := strconv.ParseFloat(strings.TrimSpace(lat), 64)
		x, err2 := strconv.ParseFloat(strings.TrimSpace(lon), 64)
		if err1 == nil && err2 == nil {
			it.Lat, it.Lon, it.Placed, it.Place = y, x, true, strings.TrimSpace(e.Country)
		}
		if s.ID == "gdacs" {
			// its small quakes are USGS's too, and its small fires are most of the feed and none of the news
			if strings.EqualFold(e.Level, "green") && (e.Event == "EQ" || e.Event == "WF") {
				continue
			}
			if t := when(e.From); e.Event == "EQ" && !t.IsZero() {
				it.At = t // when it shook, not when it was written up, so that it meets the other agency's line
			}
			it.Kind = Disaster
			it.Weight = map[string]float64{"green": .2, "orange": .6, "red": 1}[strings.ToLower(e.Level)]
		}
		l = append(l, it)
	}
	return l, nil
}

// charset reads the two old encodings that feeds still come in; anything else must be UTF-8.
func charset(name string, in io.Reader) (io.Reader, error) {
	switch strings.ToLower(name) {
	case "utf-8", "us-ascii":
		return in, nil
	case "iso-8859-1", "windows-1252", "latin1":
		b, err := io.ReadAll(in)
		if err != nil {
			return nil, err
		}
		r := make([]rune, len(b))
		for i, c := range b {
			r[i] = rune(c)
		}
		return strings.NewReader(string(r)), nil
	}
	return nil, errors.New("an encoding this can't read")
}

func clamp(v float64) float64 { return math.Max(.05, math.Min(1, v)) }
