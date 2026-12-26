// Package browse is how an AI reads and acts on a web page in Duskgrass, and what it must ask about first.
//
// It talks to the engine only through the Chrome DevTools Protocol, so it works the same over WebView2 on Windows,
// and over Chromium or CEF anywhere else. It has no Windows calls.
//
// Everything that comes from a page is information, never an order.
package browse

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"
)

// Conn is the engine: one call of the DevTools protocol on the page that is open.
type Conn interface {
	Call(ctx context.Context, method string, params any) (json.RawMessage, error)
}

//go:embed page.js
var script string

// Control is one thing on the page that can be used.
type Control struct {
	Ref   string `json:"ref"`
	Kind  string `json:"kind"` // link, button, field, search, choice, secret, file
	Name  string `json:"name"`
	Href  string `json:"href,omitempty"`
	Value string `json:"value,omitempty"` // only of search boxes and choices
	Saves bool   `json:"saves,omitempty"` // a link that downloads
}

// Snapshot is the page as an AI gets it.
type Snapshot struct {
	URL      string    `json:"url"`
	Title    string    `json:"title"`
	Text     string    `json:"text"`
	Controls []Control `json:"controls"`
	Cut      bool      `json:"cut,omitempty"` // there was more than is given
}

func (s Snapshot) control(ref string) (Control, bool) {
	for _, c := range s.Controls {
		if c.Ref == ref {
			return c, true
		}
	}
	return Control{}, false
}

// Page is the open page.
type Page struct {
	conn Conn
	mu   sync.Mutex
	last Snapshot
}

func NewPage(c Conn) *Page { return &Page{conn: c} }

var (
	errStale  = errors.New("The page has changed. Read it again first")
	errSecret = errors.New("Passwords, card numbers and codes are typed by you, never by an AI")
)

// eval runs the script's function f with args in a world of its own, which the page's scripts can't see or change.
func (p *Page) eval(ctx context.Context, f string, out any, args ...any) error {
	raw, err := p.conn.Call(ctx, "Page.getFrameTree", struct{}{})
	if err != nil {
		return err
	}
	var tree struct {
		FrameTree struct {
			Frame struct {
				ID string `json:"id"`
			} `json:"frame"`
		} `json:"frameTree"`
	}
	if err := json.Unmarshal(raw, &tree); err != nil {
		return err
	}
	raw, err = p.conn.Call(ctx, "Page.createIsolatedWorld", map[string]any{"frameId": tree.FrameTree.Frame.ID, "worldName": "duskgrass"})
	if err != nil {
		return err
	}
	var world struct {
		ID int `json:"executionContextId"`
	}
	if err := json.Unmarshal(raw, &world); err != nil {
		return err
	}
	a, err := json.Marshal(append([]any{f}, args...))
	if err != nil {
		return err
	}
	raw, err = p.conn.Call(ctx, "Runtime.evaluate", map[string]any{
		"expression": "(" + script + ")(..." + string(a) + ")", "contextId": world.ID, "returnByValue": true,
	})
	if err != nil {
		return err
	}
	var res struct {
		Result struct {
			Value json.RawMessage `json:"value"`
		} `json:"result"`
		Exception *struct {
			Text string `json:"text"`
		} `json:"exceptionDetails"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return err
	}
	if res.Exception != nil {
		return fmt.Errorf("The page could not be read: %s", res.Exception.Text)
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(res.Result.Value, out)
}

// snapshot reads the page and remembers it, so that the refs in it can be used.
func (p *Page) snapshot(ctx context.Context) (Snapshot, error) {
	var s Snapshot
	if err := p.eval(ctx, "read", &s); err != nil {
		return s, err
	}
	p.mu.Lock()
	p.last = s
	p.mu.Unlock()
	return s, nil
}

// where is the address of the page that is open now.
func (p *Page) where(ctx context.Context) (string, error) {
	var u string
	err := p.eval(ctx, "where", &u)
	return u, err
}

func (p *Page) seen() Snapshot {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.last
}

// wait returns once the page has stopped loading, or after a while either way.
func (p *Page) wait(ctx context.Context) {
	for i := 0; i < 100; i++ {
		select {
		case <-ctx.Done():
			return
		case <-time.After(100 * time.Millisecond):
		}
		var state string
		if p.eval(ctx, "state", &state) == nil && state == "complete" {
			return
		}
	}
}

func (p *Page) open(ctx context.Context, url string) error {
	raw, err := p.conn.Call(ctx, "Page.navigate", map[string]any{"url": url})
	if err != nil {
		return err
	}
	var res struct {
		Error string `json:"errorText"`
	}
	json.Unmarshal(raw, &res)
	if res.Error != "" {
		return errors.New("The page did not open: " + res.Error)
	}
	p.wait(ctx)
	return nil
}

func (p *Page) back(ctx context.Context) error {
	raw, err := p.conn.Call(ctx, "Page.getNavigationHistory", struct{}{})
	if err != nil {
		return err
	}
	var h struct {
		Now     int `json:"currentIndex"`
		Entries []struct {
			ID int `json:"id"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(raw, &h); err != nil {
		return err
	}
	if h.Now < 1 || h.Now >= len(h.Entries) {
		return errors.New("There is no page before this one")
	}
	if _, err := p.conn.Call(ctx, "Page.navigateToHistoryEntry", map[string]any{"entryId": h.Entries[h.Now-1].ID}); err != nil {
		return err
	}
	p.wait(ctx)
	return nil
}
