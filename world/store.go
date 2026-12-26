package world

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	fresh    = 10 * time.Minute // a reading younger than this is not asked for again
	mostByte = 4 << 20          // of one answer
	mostOwn  = 20               // feeds the person adds
	oldest   = 14 * 24 * time.Hour
	mostView = 600
)

// State is how one source is doing.
type State struct {
	Source
	On    bool      `json:"on"`
	Read  time.Time `json:"read,omitzero"` // the last time it answered
	Tried time.Time `json:"-"`
	Why   string    `json:"why,omitempty"` // why it did not, the last time
	Items []Item    `json:"-"`
}

// kept is what the person chose: the sources switched off and the feeds of their own.
type kept struct {
	Off []string `json:"off,omitempty"`
	On  []string `json:"on,omitempty"` // of those that start off, the ones switched on
	Own []Source `json:"own,omitempty"`
}

type cached struct {
	Read  time.Time `json:"read"`
	Items []Item    `json:"items"`
}

// Store holds what the person chose and, apart from it, what was last read, so that the map opens at once and works
// without a connection.
type Store struct {
	File   string // the choices, which are worth a backup
	Cache  string // what was read, which can be read again
	Agent  string // what a feed is told is asking: the program, never the person
	Client *http.Client
	Now    func() time.Time

	mu      sync.Mutex
	loaded  bool
	k       kept
	last    map[string]cached
	tried   map[string]time.Time
	why     map[string]string
	reading bool
}

// Public is a client that only reaches addresses out on the internet, so that no feed, and no redirect from one, can be
// used to talk to this PC or to a machine at home.
func Public() *http.Client {
	d := &net.Dialer{Timeout: 10 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		h, _, err := net.SplitHostPort(address)
		if ip := net.ParseIP(h); err != nil || ip == nil || !public(ip) {
			return errors.New("that address is not on the internet")
		}
		return nil
	}}
	return &http.Client{Timeout: 25 * time.Second, Transport: &http.Transport{DialContext: d.DialContext, ForceAttemptHTTP2: true, TLSHandshakeTimeout: 10 * time.Second, IdleConnTimeout: 30 * time.Second}}
}

var shared = &net.IPNet{IP: net.IPv4(100, 64, 0, 0), Mask: net.CIDRMask(10, 32)} // carrier and Tailscale addresses

func public(ip net.IP) bool {
	return !(ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() || ip.IsMulticast() || shared.Contains(ip))
}

func (s *Store) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Store) load() { // the store is locked
	if s.loaded {
		return
	}
	s.loaded, s.tried, s.why = true, map[string]time.Time{}, map[string]string{}
	read := func(file string, into any) {
		if b, err := os.ReadFile(file); err == nil {
			json.Unmarshal(b, into)
		}
	}
	read(s.File, &s.k)
	read(s.Cache, &s.last)
	if s.last == nil {
		s.last = map[string]cached{}
	}
	for id, c := range s.last {
		for i := range c.Items {
			c.Items[i].source = id
		}
	}
}

func write(file string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(file+".new", b, 0o600); err != nil {
		return err
	}
	return os.Rename(file+".new", file)
}

func (s *Store) save() error { // the store is locked
	return errors.Join(write(s.File, s.k), write(s.Cache, s.last))
}

func (s *Store) all() []Source { return append(slices.Clone(Built), s.k.Own...) }

// Refresh asks every source that is due, at once, and keeps what each answers. One that fails keeps what it said before.
func (s *Store) Refresh(ctx context.Context, again bool) {
	s.mu.Lock()
	s.load()
	if s.reading {
		s.mu.Unlock()
		return
	}
	var due []Source
	for _, src := range s.all() {
		since := s.now().Sub(s.tried[src.ID])
		if !again && s.tried[src.ID].IsZero() {
			since = s.now().Sub(s.last[src.ID].Read)
		}
		if s.used(src) && (since >= fresh || again && since >= time.Minute) {
			due = append(due, src)
		}
	}
	if len(due) == 0 {
		s.mu.Unlock()
		return
	}
	s.reading = true
	s.mu.Unlock()

	var wg sync.WaitGroup
	for _, src := range due {
		wg.Go(func() {
			items, err := s.ask(ctx, src)
			s.mu.Lock()
			defer s.mu.Unlock()
			s.tried[src.ID] = s.now()
			if err != nil {
				s.why[src.ID] = err.Error()
				return
			}
			delete(s.why, src.ID)
			if src.Own && !slices.ContainsFunc(s.k.Own, func(o Source) bool { return o.ID == src.ID }) {
				return // taken away while it was being read
			}
			s.last[src.ID] = cached{s.now().UTC(), items}
		})
	}
	wg.Wait()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reading = false
	s.save()
}

func (s *Store) ask(ctx context.Context, src Source) ([]Item, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, src.URL, nil)
	if err != nil {
		return nil, errors.New("its address can't be read")
	}
	req.Header.Set("User-Agent", cmp.Or(s.Agent, "Duskgrass"))
	req.Header.Set("Accept", "application/json, application/rss+xml, application/atom+xml, application/xml;q=0.9, */*;q=0.5")
	r, err := s.Client.Do(req)
	if err != nil {
		return nil, errors.New("it did not answer")
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return nil, fmt.Errorf("it answered %d", r.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, mostByte+1))
	if err != nil || len(b) > mostByte {
		return nil, errors.New("its answer was cut off or too large")
	}
	items, err := Read(src, b, s.now())
	if err != nil {
		return nil, errors.New("its answer could not be read")
	}
	return items, nil
}

// View is what the page draws: the newest first, one line for one story, and how each source is doing.
type View struct {
	Items   []Item  `json:"items"`
	Sources []State `json:"sources"`
	Reading bool    `json:"reading"`
}

func (s *Store) View() View {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.load()
	v := View{Items: []Item{}, Reading: s.reading}
	var all []Item
	for _, src := range s.all() {
		st := State{Source: src, On: s.used(src), Read: s.last[src.ID].Read, Why: s.why[src.ID]}
		v.Sources = append(v.Sources, st)
		if st.On {
			all = append(all, s.last[src.ID].Items...)
		}
	}
	v.Items = merge(all, s.now())
	return v
}

// merge puts the newest first and folds a second telling of one story into the first. A quake that two agencies give is
// one quake; a story that several outlets give says so.
func merge(all []Item, now time.Time) []Item {
	rank := func(i Item) int { return slices.Index([]string{Official, Report, Unconfirmed}, i.Label) }
	// the surer telling is the one kept, and among equals the one with its own position
	slices.SortStableFunc(all, func(a, b Item) int {
		return cmp.Or(cmp.Compare(rank(a), rank(b)), cmp.Compare(b2i(a.Named), b2i(b.Named)), b.At.Compare(a.At))
	})
	out, keys := []Item{}, [][]string{}
	for _, it := range all {
		if now.Sub(it.At) > oldest && it.source != "who" { // an outbreak goes on for weeks after its notice
			continue
		}
		k := key(it.Title)
		at := slices.IndexFunc(out, func(o Item) bool {
			near := o.At.Sub(it.At).Abs()
			if it.Kind == Disaster && o.Kind == Disaster && it.Placed && o.Placed && !it.Named && !o.Named {
				return o.source != it.source && near < 3*time.Minute && km(o, it) < 250
			}
			return false
		})
		if at < 0 {
			for i := range out {
				if out[i].At.Sub(it.At).Abs() < 48*time.Hour && sameStory(keys[i], k) && (out[i].source != it.source || out[i].Title == it.Title) {
					at = i
					break
				}
			}
		}
		if at >= 0 {
			o := &out[at]
			if o.Source != it.Source && !slices.Contains(o.Also, it.Source) {
				o.Also = append(o.Also, it.Source)
			}
			continue
		}
		it.Also = slices.Clone(it.Also)
		out, keys = append(out, it), append(keys, k)
	}
	slices.SortStableFunc(out, func(a, b Item) int { return b.At.Compare(a.At) })
	return out[:min(len(out), mostView)]
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// Link is the address of a line that is shown, and of nothing else.
func (s *Store) Link(id string) (string, bool) {
	for _, it := range s.View().Items {
		if it.ID == id && it.Link != "" {
			return it.Link, true
		}
	}
	return "", false
}

// used says whether a source is read: not switched off and, for one that starts off, switched on by the person.
func (s *Store) used(x Source) bool {
	return !slices.Contains(s.k.Off, x.ID) && (!x.StartsOff || slices.Contains(s.k.On, x.ID))
}

// Use switches a source on or off. What a source that is off had said is dropped.
func (s *Store) Use(id string, on bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.load()
	if !slices.ContainsFunc(s.all(), func(x Source) bool { return x.ID == id }) {
		return errors.New("There is no such source")
	}
	s.k.Off = slices.DeleteFunc(s.k.Off, func(x string) bool { return x == id })
	delete(s.tried, id)
	delete(s.why, id)
	delete(s.last, id)
	s.k.On = slices.DeleteFunc(s.k.On, func(x string) bool { return x == id })
	if on {
		s.k.On = append(s.k.On, id)
	} else {
		s.k.Off = append(s.k.Off, id)
	}
	return s.save()
}

// Add takes a feed of the person's own. What it says is always marked unconfirmed.
func (s *Store) Add(address string) error {
	address = strings.TrimSpace(address)
	if !strings.Contains(address, "://") {
		address = "https://" + address
	}
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" || u.User != nil || !strings.Contains(u.Hostname(), ".") || len(address) > 500 {
		return errors.New("That is not the https address of a feed")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.load()
	if len(s.k.Own) >= mostOwn {
		return fmt.Errorf("There are %d feeds of your own already. Take one away first", mostOwn)
	}
	if slices.ContainsFunc(s.all(), func(x Source) bool { return x.URL == u.String() }) {
		return errors.New("That feed is here already")
	}
	s.k.Own = append(s.k.Own, Source{ID: id("own", u.String()), Name: strings.TrimPrefix(u.Hostname(), "www."), Label: Unconfirmed, Terms: "Your own feed", URL: u.String(), Own: true})
	return s.save()
}

// Drop takes away a feed the person added.
func (s *Store) Drop(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.load()
	n := len(s.k.Own)
	s.k.Own = slices.DeleteFunc(s.k.Own, func(x Source) bool { return x.ID == id })
	if n == len(s.k.Own) {
		return errors.New("Only a feed you added can be taken away. A built-in one can be switched off")
	}
	s.k.Off = slices.DeleteFunc(s.k.Off, func(x string) bool { return x == id })
	delete(s.last, id)
	delete(s.why, id)
	return s.save()
}
