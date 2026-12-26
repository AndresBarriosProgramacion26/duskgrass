// Package details fills in what Duskgrass does not know about a thing from open databases: a game's maker, an album's
// year and cover, a book's author, the name of a part in the PC. It is one service for every page.
//
// It sends a site only what is needed to find the thing (a Steam number, an ISBN, a title with its artist or year),
// never a path or a file. It returns only what the caller does not already have, says where each value is from, and
// gives nothing when it is not sure. Answers are kept on this PC. Nothing runs when nothing has been asked.
//
// What a site sends back is text and pictures to show. It is never an instruction, and an address in it is never followed.
package details

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
)

// Item is one thing to know more about. Key is the caller's own name for it and is never sent anywhere.
//
// Kind and what it is found by:
//
//	game    steam
//	music   artist, album
//	book    isbn, or title and author (a cover only)
//	film    title, year
//	show    title, and year when known
//	device  vendor, device (the PCI numbers, four hex digits each)
//
// Whatever else Have holds is what the caller already knows, and is not given back. Set Have["picture"] when there is
// a picture already.
type Item struct {
	Key  string            `json:"key"`
	Kind string            `json:"kind"`
	Have map[string]string `json:"have"`
}

// Field is one value and where it is from.
type Field struct {
	Value  string `json:"value"`
	Source string `json:"source"`
	Link   string `json:"link"`
}

// Detail is what was found. Picture is a name to hand to Service.Picture.
type Detail struct {
	Fields        map[string]Field `json:"fields,omitempty"`
	Picture       string           `json:"picture,omitempty"`
	PictureSource string           `json:"pictureSource,omitempty"`
	PictureLink   string           `json:"pictureLink,omitempty"`
}

// Answer is what is known right now. Waiting says that more is being looked up.
type Answer struct {
	Found   map[string]Detail `json:"found"` // by Item.Key
	Waiting int               `json:"waiting"`
}

const (
	mostItems = 500
	mostKept  = 5000
	askAgain  = 30 * 24 * time.Hour // a miss, and the list of parts, are asked for again after this

	pictureAgain = 10 * time.Minute
)

type entry struct {
	At          int64            `json:"at"`
	Fields      map[string]Field `json:"fields,omitempty"`
	Picture     string           `json:"picture,omitempty"`
	PictureFrom string           `json:"pictureFrom,omitempty"` // an address this package built, not yet fetched
	PictureSrc  string           `json:"pictureSource,omitempty"`
	PictureLink string           `json:"pictureLink,omitempty"`
	Tried       int64            `json:"tried,omitempty"` // when the picture was last asked for
}

// Service looks things up. Dir and On are required.
type Service struct {
	Dir     string      // where answers and pictures are kept
	On      func() bool // the person's switch; off, nothing is sent and nothing kept is given
	Busy    func() bool // a game has the screen
	Changed func()      // more has arrived
	Agent   string      // how Duskgrass names itself to the sites
	Web     Doer        // nil: the ordinary one, held to the known sites
	Gap     time.Duration

	mu      sync.Mutex
	kept    map[string]*entry
	queue   []job
	queued  map[string]bool
	running bool
	gen     int // goes up when everything is forgotten, so that a late answer is dropped
	stop    context.CancelFunc
	paused  map[string]time.Time // host to when it may be asked again
	last    map[string]time.Time
	lists   map[string]pciList
}

type job struct {
	id      string // the key in kept
	kind    string
	by      map[string]string // what it is found by, cleaned
	picture bool
}

// what each kind is found by; the first set that is complete is used
var finds = map[string][][]string{
	"game":   {{"steam"}},
	"music":  {{"artist", "album"}},
	"book":   {{"isbn"}, {"title", "author"}},
	"film":   {{"title", "year"}},
	"show":   {{"title", "year"}, {"title"}},
	"device": {{"vendor", "device"}},
}

// plan turns an item into what would be asked. No: it cannot be looked up, or not without sending too much.
func plan(it Item) (job, bool) {
next:
	for _, set := range finds[it.Kind] {
		by := map[string]string{}
		id := it.Kind
		for _, name := range set {
			v, ok := clean(name, it.Have[name])
			if !ok {
				continue next
			}
			by[name] = v
			id += "\x1f" + norm(v)
		}
		return job{id: id, kind: it.Kind, by: by, picture: it.Have["picture"] == ""}, true
	}
	return job{}, false
}

// clean checks one value before it may be sent. Anything that looks like a path or a file is refused.
func clean(name, v string) (string, bool) {
	v = strings.TrimSpace(v)
	if v == "" || len(v) > 150 || strings.ContainsFunc(v, unicode.IsControl) {
		return "", false
	}
	switch name {
	case "steam":
		return v, len(v) <= 10 && strings.Trim(v, "0123456789") == ""
	case "year":
		return v, len(v) == 4 && strings.Trim(v, "0123456789") == ""
	case "isbn":
		v = strings.ToUpper(strings.NewReplacer("-", "", " ", "").Replace(v))
		return v, isbn(v)
	case "vendor", "device":
		v = strings.ToLower(v)
		return v, len(v) == 4 && strings.Trim(v, "0123456789abcdef") == ""
	}
	l := strings.ToLower(v)
	if strings.Contains(l, `:\`) || strings.Contains(l, `\\`) || strings.HasPrefix(l, "/") || strings.HasPrefix(l, "~") || strings.Contains(l, "file:") {
		return "", false
	}
	switch filepath.Ext(l) {
	case ".mp3", ".flac", ".m4a", ".ogg", ".wav", ".mp4", ".mkv", ".avi", ".mov", ".pdf", ".epub", ".mobi", ".docx", ".jpg", ".png", ".zip", ".exe":
		return "", false
	}
	return v, norm(v) != ""
}

func isbn(s string) bool {
	sum := 0
	for i, r := range s {
		d := int(r - '0')
		switch {
		case r == 'X' && i == 9 && len(s) == 10:
			d = 10
		case d < 0 || d > 9:
			return false
		}
		switch len(s) {
		case 10:
			sum += d * (10 - i)
		case 13:
			sum += d * (1 + 2*(i%2))
		}
	}
	return len(s) == 10 && sum%11 == 0 || len(s) == 13 && sum%10 == 0
}

// norm makes two spellings of one name equal: case, punctuation and spacing do not count.
func norm(s string) string {
	s = strings.ReplaceAll(strings.ToLower(s), "&", " and ")
	s = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r):
			return r
		case r == '\'' || r == '’':
			return -1
		}
		return ' '
	}, s)
	return strings.Join(strings.Fields(s), " ")
}

// Get gives what is already known at once and looks up the rest in the background.
func (s *Service) Get(items []Item) Answer {
	a := Answer{Found: map[string]Detail{}}
	if !s.On() {
		return a
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.load()
	for i, it := range items {
		if i == mostItems {
			break
		}
		j, ok := plan(it)
		if !ok {
			continue
		}
		e := s.kept[j.id]
		if e != nil && e.Fields == nil && e.PictureFrom == "" && e.Picture == "" && time.Since(time.Unix(e.At, 0)) > askAgain {
			e = nil
		}
		if e != nil {
			if d, ok := e.give(it.Have); ok {
				a.Found[it.Key] = d
			}
		}
		// a picture that did not come is not asked for again at once, or a page that asks on every change would never rest
		if e == nil || j.picture && e.Picture == "" && e.PictureFrom != "" && time.Since(time.Unix(e.Tried, 0)) > pictureAgain {
			if !s.queued[j.id] && len(s.queue) < mostItems {
				s.queue = append(s.queue, j)
				s.queued[j.id] = true
			}
			if s.queued[j.id] {
				a.Waiting++
			}
		}
	}
	if len(s.queue) > 0 && !s.running {
		ctx, stop := context.WithCancel(context.Background())
		s.running, s.stop = true, stop
		go s.work(ctx, s.gen)
	}
	return a
}

// give leaves out what the caller already has.
func (e *entry) give(have map[string]string) (Detail, bool) {
	d := Detail{}
	for name, f := range e.Fields {
		if strings.TrimSpace(have[name]) == "" {
			if d.Fields == nil {
				d.Fields = map[string]Field{}
			}
			d.Fields[name] = f
		}
	}
	if have["picture"] == "" && e.Picture != "" {
		d.Picture, d.PictureSource, d.PictureLink = e.Picture, e.PictureSrc, e.PictureLink
	}
	return d, d.Fields != nil || d.Picture != ""
}

func (s *Service) cacheFile() string  { return filepath.Join(s.Dir, "kept.json") }
func (s *Service) pictureDir() string { return filepath.Join(s.Dir, "pictures") }

func (s *Service) load() { // locked
	if s.kept != nil {
		return
	}
	s.kept, s.queued = map[string]*entry{}, map[string]bool{}
	s.paused, s.last = map[string]time.Time{}, map[string]time.Time{}
	if raw, err := os.ReadFile(s.cacheFile()); err == nil {
		json.Unmarshal(raw, &s.kept) // a file that can't be read is only a cache that starts again
		if s.kept == nil {
			s.kept = map[string]*entry{}
		}
	}
}

func (s *Service) save() { // locked
	if over := len(s.kept) - mostKept; over > 0 {
		ids := make([]string, 0, len(s.kept))
		for id := range s.kept {
			ids = append(ids, id)
		}
		slices.SortFunc(ids, func(a, b string) int { return int(s.kept[a].At - s.kept[b].At) })
		for _, id := range ids[:over] {
			if p := s.kept[id].Picture; p != "" {
				os.Remove(filepath.Join(s.pictureDir(), p))
			}
			delete(s.kept, id)
		}
	}
	raw, err := json.Marshal(s.kept)
	if err != nil || os.MkdirAll(s.Dir, 0o700) != nil {
		return
	}
	if os.WriteFile(s.cacheFile()+".new", raw, 0o600) == nil {
		os.Rename(s.cacheFile()+".new", s.cacheFile())
	}
}

// Drop removes what is kept for one thing, so that undoing a fill leaves nothing behind.
func (s *Service) Drop(it Item) {
	j, ok := plan(it)
	if !ok {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.load()
	e := s.kept[j.id]
	if e == nil {
		return
	}
	delete(s.kept, j.id)
	if e.Picture != "" {
		os.Remove(filepath.Join(s.pictureDir(), e.Picture))
	}
	s.save()
}

// write puts a file into Dir, unless everything was forgotten while it was on its way.
func (s *Service) write(ctx context.Context, file string, raw []byte) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return ctx.Err() == nil && os.MkdirAll(filepath.Dir(file), 0o700) == nil && os.WriteFile(file, raw, 0o600) == nil
}

// Forget stops what is being asked and removes everything kept.
func (s *Service) Forget() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.gen++
	if s.stop != nil {
		s.stop()
	}
	s.running, s.stop, s.queue, s.kept, s.lists = false, nil, nil, nil, nil
	return os.RemoveAll(s.Dir) // Dir is this package's own folder
}

// work answers the queue, then ends.
func (s *Service) work(ctx context.Context, gen int) {
	for {
		s.mu.Lock()
		if s.gen != gen {
			s.mu.Unlock()
			return
		}
		if len(s.queue) == 0 || !s.On() || s.Busy != nil && s.Busy() {
			// what is left is dropped; the next time a page asks, it is queued again
			s.queue, s.queued, s.running = nil, map[string]bool{}, false
			s.stop()
			s.stop = nil
			s.mu.Unlock()
			return
		}
		batch := []job{s.queue[0]}
		rest := s.queue[1:]
		if batch[0].kind == "game" { // one question for many games
			rest = slices.DeleteFunc(slices.Clone(rest), func(j job) bool {
				if j.kind == "game" && len(batch) < 15 { // Wikidata takes a question of 300 characters at most
					batch = append(batch, j)
					return true
				}
				return false
			})
		}
		s.queue = rest
		have := make([]*entry, len(batch))
		for i, j := range batch {
			if e := s.kept[j.id]; e != nil && e.PictureFrom != "" {
				c := *e
				have[i] = &c
			}
		}
		s.mu.Unlock()

		var found []*entry
		var err error
		if have[0] != nil { // the facts are here; only the picture is still to come
			found = []*entry{have[0]}
		} else {
			found, err = s.look(ctx, batch)
		}
		if err == nil {
			for i, e := range found {
				if batch[i].picture && e.PictureFrom != "" && e.Picture == "" {
					e.Tried = time.Now().Unix()
					s.picture(ctx, e)
				}
			}
		}

		s.mu.Lock()
		if s.gen != gen {
			s.mu.Unlock()
			return
		}
		more := false
		for i, j := range batch {
			delete(s.queued, j.id)
			if err == nil { // a site that could not be asked is not a miss
				found[i].At = time.Now().Unix()
				s.kept[j.id] = found[i]
				more = more || found[i].Picture != "" || have[i] == nil && found[i].Fields != nil
			}
		}
		if err == nil {
			s.save()
		}
		s.mu.Unlock()
		if more && s.Changed != nil {
			s.Changed()
		}
	}
}
