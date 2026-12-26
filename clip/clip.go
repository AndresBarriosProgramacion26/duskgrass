// Package clip remembers what was copied, so that it can be pasted again. It is kept in memory only: nothing is written to
// a file, and it is all gone when Duskgrass closes.
package clip

import (
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
)

const (
	most       = 50              // texts that are kept
	longest    = 256 << 10       // a longer one is not kept
	room       = 4 << 20         // for all of them together
	shown      = 300             // letters of each that a list gives
	keep       = 24 * time.Hour  // after that it is forgotten
	keepSecret = 1 * time.Minute // for what looks like a password
)

// Item is one copied text, as a list shows it.
type Item struct {
	ID     int    `json:"id"`
	Text   string `json:"text"` // its beginning; empty for a secret
	More   bool   `json:"more,omitempty"`
	Secret bool   `json:"secret,omitempty"` // it looks like a password
	At     int64  `json:"at"`
}

type kept struct {
	id     int
	text   string
	secret bool
	at     time.Time
}

// List is what was copied, newest first. The zero value is empty and off.
type List struct {
	mu   sync.Mutex
	on   bool
	last int
	l    []kept
}

// On says whether copies are remembered.
func (c *List) On() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.on
}

// Switch turns remembering on or off. Off forgets everything.
func (c *List) Switch(on bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.on = on; !on {
		c.l = nil
	}
}

// Add remembers a copy. The same text again only moves to the top.
func (c *List) Add(text string, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.on || len(text) > longest || strings.TrimSpace(text) == "" {
		return
	}
	c.old(now)
	c.l = slices.DeleteFunc(c.l, func(k kept) bool { return k.text == text })
	c.last++
	c.l = slices.Insert(c.l, 0, kept{c.last, text, Secret(text), now})
	size := 0
	for i, k := range c.l {
		if size += len(k.text); i == most || size > room {
			c.l = slices.Clip(slices.Delete(c.l, i, len(c.l)))
			break
		}
	}
}

func (c *List) old(now time.Time) { // with mu locked
	c.l = slices.DeleteFunc(c.l, func(k kept) bool {
		age := now.Sub(k.at)
		return age > keep || k.secret && age > keepSecret
	})
}

// Tidy forgets what is too old. Call it now and then, so that a password doesn't stay until the next look.
func (c *List) Tidy(now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.old(now)
}

// Items is what a page may show.
func (c *List) Items(now time.Time) []Item {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.old(now)
	l := make([]Item, 0, len(c.l))
	for _, k := range c.l {
		i := Item{ID: k.id, Secret: k.secret, At: k.at.UnixMilli()}
		if !k.secret {
			i.Text = strings.TrimSpace(k.text)
			if r := []rune(i.Text); len(r) > shown {
				i.Text, i.More = string(r[:shown]), true
			}
		}
		l = append(l, i)
	}
	return l
}

// Text is the whole of one.
func (c *List) Text(id int) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	i := slices.IndexFunc(c.l, func(k kept) bool { return k.id == id })
	if i < 0 {
		return "", false
	}
	return c.l[i].text, true
}

// Forget drops one, or all of them with 0.
func (c *List) Forget(id int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.l = slices.DeleteFunc(c.l, func(k kept) bool { return id == 0 || k.id == id })
}

// Secret says whether a text looks like a password or a key: one unbroken run of mixed letters, digits and signs that is no
// address, path or name of a file. It is a guess. Password managers mark their copies, and those never get here.
func Secret(text string) bool {
	t := strings.TrimSpace(text)
	if len(t) < 8 || len(t) > 200 || strings.ContainsFunc(t, unicode.IsSpace) {
		return false
	}
	if strings.Contains(t, "://") || strings.HasPrefix(t, "www.") || strings.Contains(t, `:\`) || strings.HasPrefix(t, "/") || strings.HasPrefix(t, `\\`) || strings.HasPrefix(t, "./") {
		return false
	}
	if name, site, ok := strings.Cut(t, "@"); ok && name != "" && strings.Contains(site, ".") && !strings.ContainsAny(site, "!#$%^&*@") { // an e-mail address
		return false
	}
	if i := strings.LastIndexByte(t, '.'); i > 0 && len(t)-i <= 6 && !strings.ContainsAny(t, "!#$%^&*@") { // the name of a file or a site
		return false
	}
	var lower, upper, digit, sign int
	for _, r := range t {
		switch {
		case unicode.IsLower(r):
			lower = 1
		case unicode.IsUpper(r):
			upper = 1
		case unicode.IsDigit(r):
			digit = 1
		default:
			sign = 1
		}
	}
	return digit == 1 && lower+upper+digit+sign >= 3
}
