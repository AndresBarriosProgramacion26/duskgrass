package details

import (
	"context"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

/* The sources. Each gives a value only when it is sure which thing is meant: exactly one match, or several that
   agree on that value. */

// look answers a batch of one kind. An error means the site could not be asked.
func (s *Service) look(ctx context.Context, batch []job) ([]*entry, error) {
	out := make([]*entry, len(batch))
	for i := range out {
		out[i] = &entry{}
	}
	var err error
	switch batch[0].kind {
	case "game":
		err = s.games(ctx, batch, out)
	case "music":
		err = s.music(ctx, batch[0].by, out[0])
	case "book":
		err = s.book(ctx, batch[0].by, out[0])
	case "film", "show":
		err = s.screen(ctx, batch[0].kind, batch[0].by, out[0])
	case "device":
		err = s.device(ctx, batch[0].by, out[0])
	}
	if errors.Is(err, errNone) {
		err = nil
	}
	return out, err
}

// tidy makes text from outside safe to show: one line, no characters that turn words around, not too long.
func tidy(v string) string {
	v = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) || r == unicode.ReplacementChar {
			return -1
		}
		return r
	}, v)
	v = strings.Join(strings.Fields(v), " ")
	if r := []rune(v); len(r) > 120 {
		v = string(r[:119]) + "…"
	}
	return v
}

func (e *entry) set(name, value, source, link string) {
	if value = tidy(value); value == "" {
		return
	}
	if e.Fields == nil {
		e.Fields = map[string]Field{}
	}
	e.Fields[name] = Field{value, source, link}
}

// agreed is the value every match gives, or nothing.
func agreed[T any](list []T, value func(T) string) string {
	if len(list) == 0 {
		return ""
	}
	v := value(list[0])
	for _, x := range list[1:] {
		if value(x) != v {
			return ""
		}
	}
	return v
}

func year(date string) string {
	for i := 0; i+4 <= len(date); i++ {
		p := date[i : i+4]
		if strings.Trim(p, "0123456789") == "" && (p[:2] == "19" || p[:2] == "20" || p[:2] == "18") {
			return p
		}
	}
	return ""
}

/* Wikidata, CC0 */

const wikidata = "https://www.wikidata.org/w/api.php?format=json&maxlag=5&"

type claim struct {
	Rank     string `json:"rank"`
	Mainsnak struct {
		Datavalue struct {
			Value any `json:"value"`
		} `json:"datavalue"`
	} `json:"mainsnak"`
}

type thing struct {
	ID     string `json:"id"`
	Labels map[string]struct {
		Value string `json:"value"`
	} `json:"labels"`
	Aliases map[string][]struct {
		Value string `json:"value"`
	} `json:"aliases"`
	Claims map[string][]claim `json:"claims"`
}

// values gives a property's values: the preferred ones when there are any, never the withdrawn ones.
func (t thing) values(property string) []string {
	var all, preferred []string
	for _, c := range t.Claims[property] {
		v := ""
		switch x := c.Mainsnak.Datavalue.Value.(type) {
		case string:
			v = x
		case map[string]any:
			if id, ok := x["id"].(string); ok {
				v = id
			} else if at, ok := x["time"].(string); ok {
				v = at
			}
		}
		if v == "" || c.Rank == "deprecated" {
			continue
		}
		all = append(all, v)
		if c.Rank == "preferred" {
			preferred = append(preferred, v)
		}
	}
	if preferred != nil {
		return preferred
	}
	return all
}

func (t thing) first(property string) string { // the earliest year
	years := []string{}
	for _, v := range t.values(property) {
		if y := year(v); y != "" {
			years = append(years, y)
		}
	}
	if len(years) == 0 {
		return ""
	}
	return slices.Min(years)
}

func item(id string) bool {
	return len(id) > 1 && len(id) < 13 && id[0] == 'Q' && strings.Trim(id[1:], "0123456789") == ""
}

func (s *Service) things(ctx context.Context, ids []string, props string) (map[string]thing, error) {
	all := map[string]thing{}
	for chunk := range slices.Chunk(ids, 50) {
		var r struct {
			Entities map[string]thing `json:"entities"`
			Error    *struct{}        `json:"error"`
		}
		err := s.readJSON(ctx, wikidata+"action=wbgetentities&languages=en%7Cmul&props="+url.QueryEscape(props)+"&ids="+strings.Join(chunk, "%7C"), &r)
		if err != nil {
			return nil, err
		}
		if r.Error != nil {
			return nil, errors.New("Wikidata could not answer")
		}
		for id, t := range r.Entities {
			all[id] = t
		}
	}
	return all, nil
}

func (t thing) label() string {
	if l := t.Labels["en"].Value; l != "" {
		return l
	}
	return t.Labels["mul"].Value
}

func (t thing) named(name string) bool {
	want := norm(name)
	if norm(t.label()) == want {
		return true
	}
	for _, list := range t.Aliases {
		for _, a := range list {
			if norm(a.Value) == want {
				return true
			}
		}
	}
	return false
}

// credit fills fields whose values are other Wikidata items, by their English names.
func (s *Service) credit(ctx context.Context, found []thing, out []*entry, want map[string]string) error {
	ids := []string{}
	for _, t := range found {
		for _, p := range want {
			for i, v := range t.values(p) {
				if i < 3 && item(v) && !slices.Contains(ids, v) {
					ids = append(ids, v)
				}
			}
		}
	}
	names, err := s.things(ctx, ids, "labels")
	if err != nil {
		return err
	}
	for i, t := range found {
		if t.ID == "" {
			continue
		}
		for field, p := range want {
			list := []string{}
			for n, v := range t.values(p) {
				if l := names[v].label(); n < 3 && l != "" && !slices.Contains(list, l) {
					list = append(list, l)
				}
			}
			out[i].set(field, strings.Join(list, ", "), "Wikidata", "https://www.wikidata.org/wiki/"+t.ID)
		}
	}
	return nil
}

func (s *Service) search(ctx context.Context, address string) ([]string, error) {
	var r struct {
		Query struct {
			Search []struct {
				Title string `json:"title"`
			} `json:"search"`
		} `json:"query"`
		Search []struct {
			ID string `json:"id"`
		} `json:"search"`
		Error *struct{} `json:"error"`
	}
	if err := s.readJSON(ctx, address, &r); err != nil {
		return nil, err
	}
	if r.Error != nil {
		return nil, errors.New("Wikidata could not answer")
	}
	ids := []string{}
	for _, x := range r.Query.Search {
		if item(x.Title) {
			ids = append(ids, x.Title)
		}
	}
	for _, x := range r.Search {
		if item(x.ID) {
			ids = append(ids, x.ID)
		}
	}
	return ids, nil
}

// games are found by their Steam number (property P1733), so only that is sent.
func (s *Service) games(ctx context.Context, batch []job, out []*entry) error {
	ask := []string{}
	for _, j := range batch {
		ask = append(ask, "P1733="+j.by["steam"])
	}
	ids, err := s.search(ctx, wikidata+"action=query&list=search&srlimit=50&srsearch="+url.QueryEscape("haswbstatement:"+strings.Join(ask, "|")))
	if err != nil || len(ids) == 0 {
		return err
	}
	all, err := s.things(ctx, ids, "claims")
	if err != nil {
		return err
	}
	found := make([]thing, len(batch))
	for i, j := range batch {
		var is []thing
		for id, t := range all {
			if slices.Contains(t.values("P1733"), j.by["steam"]) {
				t.ID = id
				is = append(is, t)
			}
		}
		if len(is) != 1 || !item(is[0].ID) { // two items with one number: not sure which
			continue
		}
		found[i] = is[0]
		out[i].set("year", is[0].first("P577"), "Wikidata", "https://www.wikidata.org/wiki/"+is[0].ID)
	}
	return s.credit(ctx, found, out, map[string]string{"developer": "P178", "publisher": "P123", "genre": "P136", "series": "P179"})
}

// what Wikidata calls the kinds of film and of show
var sorts = map[string][]string{
	"film": {"Q11424", "Q24869", "Q202866", "Q29168811", "Q506240", "Q93204", "Q24862", "Q20650540"},
	"show": {"Q5398426", "Q581714", "Q63952888", "Q117467246", "Q1259759"},
}

// screen finds a film or a show by its exact name and year.
func (s *Service) screen(ctx context.Context, kind string, by map[string]string, out *entry) error {
	ids, err := s.search(ctx, wikidata+"action=wbsearchentities&type=item&language=en&limit=20&search="+url.QueryEscape(by["title"]))
	if err != nil || len(ids) == 0 {
		return err
	}
	all, err := s.things(ctx, ids, "claims|labels|aliases")
	if err != nil {
		return err
	}
	began := "P577"
	if kind == "show" {
		began = "P580"
	}
	var is []thing
	for _, id := range ids {
		t := all[id]
		t.ID = id
		when := t.first(began)
		if when == "" {
			when = t.first("P577")
		}
		if t.named(by["title"]) && (by["year"] == "" || when == by["year"]) && slices.ContainsFunc(t.values("P31"), func(v string) bool { return slices.Contains(sorts[kind], v) }) {
			is = append(is, t)
		}
	}
	if len(is) != 1 {
		return nil
	}
	t := is[0]
	when := t.first(began)
	if when == "" {
		when = t.first("P577")
	}
	out.set("year", when, "Wikidata", "https://www.wikidata.org/wiki/"+t.ID)
	want := map[string]string{"genre": "P136", "director": "P57"}
	if kind == "show" {
		want = map[string]string{"genre": "P136", "creator": "P170"}
	}
	return s.credit(ctx, is, []*entry{out}, want)
}

/* MusicBrainz (its core data is CC0) and the Cover Art Archive */

type releaseGroup struct {
	ID     string   `json:"id"`
	Title  string   `json:"title"`
	Date   string   `json:"first-release-date"`
	Type   string   `json:"primary-type"`
	Also   []string `json:"secondary-types"`
	Credit []struct {
		Name string `json:"name"`
		Join string `json:"joinphrase"`
	} `json:"artist-credit"`
}

func (g releaseGroup) artist() string {
	v := ""
	for _, c := range g.Credit {
		v += c.Name + c.Join
	}
	return v
}

func uuid(id string) bool {
	return len(id) == 36 && strings.Trim(id, "0123456789abcdef-") == ""
}

func (s *Service) music(ctx context.Context, by map[string]string, out *entry) error {
	phrase := func(v string) string { return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(v) + `"` }
	var r struct {
		Groups []releaseGroup `json:"release-groups"`
	}
	err := s.readJSON(ctx, "https://musicbrainz.org/ws/2/release-group?fmt=json&limit=50&query="+url.QueryEscape("releasegroup:"+phrase(by["album"])+" AND artist:"+phrase(by["artist"])), &r)
	if err != nil {
		return err
	}
	is := slices.DeleteFunc(r.Groups, func(g releaseGroup) bool {
		return !uuid(g.ID) || norm(g.Title) != norm(by["album"]) || norm(g.artist()) != norm(by["artist"])
	})
	// a single or a live record often has the album's name; the plain album is meant when there is just one
	if albums := slices.DeleteFunc(slices.Clone(is), func(g releaseGroup) bool { return g.Type != "Album" || len(g.Also) > 0 }); len(albums) == 1 {
		is = albums
	}
	if len(is) == 0 {
		return nil
	}
	link := "https://musicbrainz.org/search?type=release_group&query=" + url.QueryEscape(by["album"])
	if len(is) == 1 {
		link = "https://musicbrainz.org/release-group/" + is[0].ID
		out.PictureFrom = "https://coverartarchive.org/release-group/" + is[0].ID + "/front-500"
		out.PictureSrc, out.PictureLink = "Cover Art Archive", link
	}
	out.set("year", agreed(is, func(g releaseGroup) string { return year(g.Date) }), "MusicBrainz", link)
	return nil
}

/* Open Library */

type doc struct {
	Key     string   `json:"key"`
	Title   string   `json:"title"`
	Authors []string `json:"author_name"`
	Cover   int      `json:"cover_i"`
	Count   int      `json:"edition_count"`
}

func (s *Service) book(ctx context.Context, by map[string]string, out *entry) error {
	const source = "Open Library"
	if n := by["isbn"]; n != "" {
		var r map[string]struct {
			Title   string `json:"title"`
			Authors []struct {
				Name string `json:"name"`
			} `json:"authors"`
			Publishers []struct {
				Name string `json:"name"`
			} `json:"publishers"`
			Date  string    `json:"publish_date"`
			Pages int       `json:"number_of_pages"`
			Cover *struct{} `json:"cover"`
		}
		if err := s.readJSON(ctx, "https://openlibrary.org/api/books?format=json&jscmd=data&bibkeys=ISBN:"+n, &r); err != nil {
			return err
		}
		b, ok := r["ISBN:"+n]
		if !ok {
			return nil
		}
		link := "https://openlibrary.org/isbn/" + n
		names := []string{}
		for _, a := range b.Authors {
			names = append(names, a.Name)
		}
		out.set("title", b.Title, source, link)
		out.set("author", strings.Join(names, ", "), source, link)
		out.set("year", year(b.Date), source, link) // of this edition
		if len(b.Publishers) > 0 {
			out.set("publisher", b.Publishers[0].Name, source, link)
		}
		if b.Pages > 0 {
			out.set("pages", strconv.Itoa(b.Pages), source, link)
		}
		if b.Cover != nil {
			out.PictureFrom = "https://covers.openlibrary.org/b/isbn/" + n + "-L.jpg?default=false"
			out.PictureSrc, out.PictureLink = source, link
		}
		return nil
	}
	var r struct {
		Docs []doc `json:"docs"`
	}
	err := s.readJSON(ctx, "https://openlibrary.org/search.json?limit=20&fields=key,title,author_name,cover_i,edition_count&title="+url.QueryEscape(by["title"])+"&author="+url.QueryEscape(by["author"]), &r)
	if err != nil {
		return err
	}
	is := r.Docs[:0]
	for _, d := range r.Docs {
		if norm(d.Title) == norm(by["title"]) && slices.ContainsFunc(d.Authors, func(a string) bool { return norm(a) == norm(by["author"]) }) &&
			strings.HasPrefix(d.Key, "/works/OL") && strings.Trim(d.Key[len("/works/OL"):], "0123456789W") == "" {
			is = append(is, d)
		}
	}
	// Open Library often holds a second, near-empty record of one book. One with five times the editions of any other is
	// the book; otherwise there is no telling which is meant.
	slices.SortStableFunc(is, func(a, b doc) int { return b.Count - a.Count })
	if len(is) == 0 || len(is) > 1 && is[0].Count < 5*max(is[1].Count, 1) {
		return nil
	}
	link := "https://openlibrary.org" + is[0].Key
	// no year from here: Open Library's "first published" is taken from its editions, and one wrong date there makes it wrong
	if is[0].Cover > 0 {
		out.PictureFrom = "https://covers.openlibrary.org/b/id/" + strconv.Itoa(is[0].Cover) + "-L.jpg?default=false"
		out.PictureSrc, out.PictureLink = source, link
	}
	return nil
}

/* The PCI ID list, GPL or 3-clause BSD. The whole list is fetched, so nothing about this PC is sent. */

type pciList map[string]string // "vendor" and "vendor:device" to a name

func readPCI(raw []byte) pciList {
	l, vendor := pciList{}, ""
	for line := range strings.Lines(string(raw)) {
		line = strings.TrimRight(line, "\r\n")
		if strings.HasPrefix(line, "C ") {
			break // the classes come after the parts
		}
		tabs := len(line) - len(strings.TrimLeft(line, "\t"))
		id, name, ok := strings.Cut(line[tabs:], "  ")
		switch {
		case !ok || strings.HasPrefix(line, "#") || len(id) != 4:
		case tabs == 0:
			vendor = id
			l[id] = name
		case tabs == 1 && vendor != "":
			l[vendor+":"+id] = name
		}
	}
	return l
}

func (s *Service) device(ctx context.Context, by map[string]string, out *entry) error {
	s.mu.Lock()
	list := s.lists["pci"]
	s.mu.Unlock()
	if list == nil {
		file := filepath.Join(s.Dir, "pci.ids")
		info, statErr := os.Stat(file)
		raw, err := os.ReadFile(file)
		if statErr != nil || err != nil || time.Since(info.ModTime()) > askAgain {
			got, gotErr := s.read(ctx, "https://pci-ids.ucw.cz/v2.2/pci.ids", 8<<20)
			switch {
			case gotErr == nil && len(readPCI(got)) > 0:
				raw = got
				s.write(ctx, file, got)
			case err != nil: // nothing older to go by
				return errors.New("the list of parts could not be fetched")
			}
		}
		list = readPCI(raw)
		s.mu.Lock()
		if s.lists == nil {
			s.lists = map[string]pciList{}
		}
		s.lists["pci"] = list
		s.mu.Unlock()
	}
	const source, link = "PCI ID list", "https://pci-ids.ucw.cz/"
	out.set("maker", list[by["vendor"]], source, link)
	out.set("name", list[by["vendor"]+":"+by["device"]], source, link)
	return nil
}
