package browse

import (
	"encoding/json"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"
)

// Visit is one address the person has been to.
type Visit struct {
	URL   string `json:"url"`
	Title string `json:"title"`
	At    int64  `json:"at"`
	Times int    `json:"times"`
}

const mostVisits = 3000

// History stays in one file on this computer. No AI is given it.
type History struct {
	file string
	list []Visit // newest first
}

func OpenHistory(file string) *History {
	h := &History{file: file}
	load(file, &h.list)
	return h
}

// plain leaves out what in an address is a key to get in with rather than a place.
func plain(address string) string {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" {
		return ""
	}
	u.User = nil
	secret := func(s string) bool {
		for _, w := range []string{"token=", "code=", "key=", "auth", "session", "password", "secret", "sig="} {
			if strings.Contains(strings.ToLower(s), w) {
				return true
			}
		}
		return false
	}
	if secret(u.RawQuery) {
		u.RawQuery = ""
	}
	if secret(u.Fragment) {
		u.Fragment, u.RawFragment = "", ""
	}
	return u.String()
}

// Add notes a visit, or the title of the latest one.
func (h *History) Add(address, title string, now time.Time) {
	if address = plain(address); address == "" {
		return
	}
	v := Visit{URL: address, Title: title, At: now.Unix(), Times: 1}
	if i := slices.IndexFunc(h.list, func(x Visit) bool { return x.URL == address }); i >= 0 {
		v.Times = h.list[i].Times
		if i > 0 {
			v.Times++
		}
		h.list = slices.Delete(h.list, i, i+1)
	}
	h.list = slices.Insert(h.list, 0, v)
	h.list = h.list[:min(len(h.list), mostVisits)]
	save(h.file, h.list)
}

// Find gives up to n visits that hold every word, the most visited first. With no words it gives the newest.
func (h *History) Find(words string, n int) []Visit {
	want := strings.Fields(strings.ToLower(words))
	var out []Visit
	for _, v := range h.list {
		in := strings.ToLower(v.URL + " " + v.Title)
		if !slices.ContainsFunc(want, func(w string) bool { return !strings.Contains(in, w) }) {
			out = append(out, v)
		}
	}
	if len(want) > 0 {
		slices.SortStableFunc(out, func(a, b Visit) int { return b.Times - a.Times })
	}
	return out[:min(len(out), n)]
}

func (h *History) Clear() {
	h.list = nil
	save(h.file, h.list)
}

func load(file string, to any) {
	if b, err := os.ReadFile(file); err == nil {
		json.Unmarshal(b, to)
	}
}

// save writes the whole file beside the old one first, so that it is never left half written.
func save(file string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if err := os.WriteFile(file+".new", b, 0o600); err != nil {
		return err
	}
	return os.Rename(file+".new", file)
}
