package details

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Doer is the part of an http.Client that is used.
type Doer interface {
	Do(*http.Request) (*http.Response, error)
}

// Sites is every host that may be asked, for the settings page and for the tests.
var Sites = []string{"www.wikidata.org", "musicbrainz.org", "coverartarchive.org", "openlibrary.org", "covers.openlibrary.org", "pci-ids.ucw.cz"}

// Source says whether an address is a page of one of these sites, safe to open when the person asks to see a source.
func Source(link string) bool {
	u, err := url.Parse(link)
	return err == nil && u.Scheme == "https" && u.User == nil && u.Port() == "" && known(u.Hostname())
}

// known also lets archive.org through, where the Cover Art Archive keeps its pictures.
func known(host string) bool {
	return slices.Contains(Sites, host) || host == "archive.org" || strings.HasSuffix(host, ".archive.org")
}

var ordinary = &http.Client{
	Timeout: 20 * time.Second,
	CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 5 || r.URL.Scheme != "https" || r.URL.Port() != "" || !known(r.URL.Hostname()) {
			return errors.New("sent somewhere unknown")
		}
		return nil
	},
}

var (
	errNone   = errors.New("not there")
	errPaused = errors.New("that site is resting")
)

// read asks one address. It keeps to the sites' limits: one question a second to each, and a rest after a refusal.
// A busy site that says to come back within a minute is waited for and asked once more; nothing waits on this but the
// background worker.
func (s *Service) read(ctx context.Context, address string, most int64) ([]byte, error) {
	raw, soon, err := s.once(ctx, address, most, true)
	if soon > 0 {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(soon):
		}
		raw, _, err = s.once(ctx, address, most, false)
	}
	return raw, err
}

// once is one question. soon is set when the site is worth asking again after that long; otherwise a refusal rests it.
func (s *Service) once(ctx context.Context, address string, most int64, first bool) (raw []byte, soon time.Duration, err error) {
	r, err := http.NewRequestWithContext(ctx, "GET", address, nil)
	if err != nil || r.URL.Scheme != "https" || !known(r.URL.Hostname()) {
		return nil, 0, errors.New("not an address this asks")
	}
	agent := s.Agent
	if agent == "" {
		agent = "Duskgrass"
	}
	r.Header.Set("User-Agent", agent)

	host, gap := r.URL.Hostname(), s.Gap
	if gap == 0 {
		gap = 1100 * time.Millisecond
	}
	s.mu.Lock()
	rest, wait := s.paused[host], time.Until(s.last[host].Add(gap))
	s.mu.Unlock()
	if time.Now().Before(rest) {
		return nil, 0, errPaused
	}
	select {
	case <-ctx.Done():
		return nil, 0, ctx.Err()
	case <-time.After(max(wait, 0)):
	}
	web := s.Web
	if web == nil {
		web = ordinary
	}
	a, err := web.Do(r)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.last != nil {
		s.last[host] = time.Now()
	}
	if err != nil {
		s.restFor(host, 5*time.Minute)
		return nil, 0, err
	}
	defer a.Body.Close()
	switch {
	case a.StatusCode == http.StatusNotFound:
		return nil, 0, errNone
	case a.StatusCode == 429 || a.StatusCode >= 500:
		long := 5 * time.Minute
		if n, e := strconv.Atoi(a.Header.Get("Retry-After")); e == nil && n >= 0 && n < 86400 {
			asked := time.Duration(n) * time.Second
			if first && asked <= time.Minute {
				return nil, max(asked, gap), errors.New("the site is busy")
			}
			long = max(asked, time.Minute)
		}
		s.restFor(host, long)
		return nil, 0, errors.New("the site is busy")
	case a.StatusCode != http.StatusOK:
		return nil, 0, errors.New("the site answered " + strconv.Itoa(a.StatusCode))
	}
	s.mu.Unlock() // the body is read without holding everyone up
	raw, err = io.ReadAll(io.LimitReader(a.Body, most+1))
	s.mu.Lock()
	if err != nil || int64(len(raw)) > most {
		return nil, 0, errors.New("the answer broke off or is too large")
	}
	return raw, 0, nil
}

func (s *Service) restFor(host string, long time.Duration) { // locked
	if s.paused != nil {
		s.paused[host] = time.Now().Add(long)
	}
}

func (s *Service) readJSON(ctx context.Context, address string, into any) error {
	raw, err := s.read(ctx, address, 8<<20)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, into)
}

// picture fetches a cover. Only a JPEG or PNG of a sensible size is kept, under a name made from its own content.
func (s *Service) picture(ctx context.Context, e *entry) {
	raw, err := s.read(ctx, e.PictureFrom, 4<<20)
	if errors.Is(err, errNone) {
		e.PictureFrom = "" // there is none, so it is not asked for again
	}
	if err != nil {
		return
	}
	cfg, kind, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 4000 || cfg.Height > 4000 {
		e.PictureFrom = ""
		return
	}
	sum := sha256.Sum256(raw)
	name := hex.EncodeToString(sum[:16]) + "." + map[string]string{"jpeg": "jpg", "png": "png"}[kind]
	if !s.write(ctx, filepath.Join(s.pictureDir(), name), raw) {
		return
	}
	e.Picture = name
}

// Picture is the file of a picture named in a Detail.
func (s *Service) Picture(name string) (string, bool) {
	stem, ext, _ := strings.Cut(name, ".")
	if !s.On() || len(stem) != 32 || strings.Trim(stem, "0123456789abcdef") != "" || ext != "jpg" && ext != "png" {
		return "", false
	}
	p := filepath.Join(s.pictureDir(), name)
	i, err := os.Lstat(p)
	return p, err == nil && i.Mode().IsRegular()
}
