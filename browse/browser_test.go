//go:build linux || darwin

package browse

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func site(t *testing.T) string {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprintf(w, "<title>Page %s</title><p>%s", r.URL.Path, r.URL.Path)
	}))
	t.Cleanup(srv.Close)
	return "http://plants.example" + srv.URL[strings.LastIndexByte(srv.URL, ':'):]
}

// until refreshes, as the window's clock does, until the screen shows what is waited for.
func until(t *testing.T, b *Browser, what string, ok func(State) bool) State {
	t.Helper()
	for i := 0; i < 100; i++ {
		b.Refresh(time.Now())
		if s := b.State(); ok(s) {
			return s
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("never %s: %+v", what, b.State())
	return State{}
}

func current(s State) TabState {
	return s.Tabs[slices.IndexFunc(s.Tabs, func(t TabState) bool { return t.ID == s.Active })]
}

func titled(name string) func(State) bool {
	return func(s State) bool { return current(s).Title == name }
}

func TestBrowser(t *testing.T) {
	e, at, dir := start(t), site(t), t.TempDir()
	tabsFile, historyFile, downloads := filepath.Join(dir, "tabs.json"), filepath.Join(dir, "history.json"), filepath.Join(dir, "Downloads")
	os.Mkdir(downloads, 0o700)
	b := NewBrowser(e, OpenHistory(historyFile), tabsFile)
	b.Start()
	if s := b.State(); len(s.Tabs) != 1 || len(e.views) != 0 {
		t.Fatal("an empty start needs one tab and no page view", s)
	}

	b.Do(Command{Do: "go", Text: at + "/one"})
	until(t, b, "on one", titled("Page /one"))
	b.Do(Command{Do: "go", Text: at + "/two"})
	s := until(t, b, "on two", titled("Page /two"))
	if !s.Back || s.Forward {
		t.Error("back and forward:", s.Back, s.Forward)
	}
	b.Do(Command{Do: "back"})
	s = until(t, b, "back on one", titled("Page /one"))
	if !s.Back || !s.Forward {
		t.Error("back and forward on the first page:", s.Back, s.Forward)
	}
	// before the first page there is the start page, and back again returns
	b.Do(Command{Do: "back"})
	if s := b.State(); !s.Start || current(s).URL != "" || e.views[0].shown {
		t.Error("back from the first page shows the start page:", s)
	}
	b.Do(Command{Do: "back"})
	if s := b.State(); s.Start || !e.views[0].shown {
		t.Error("back from the start page returns to the page:", s)
	}
	b.Do(Command{Do: "home"})
	b.Refresh(time.Now())
	if s := b.State(); !s.Start || e.views[0].shown {
		t.Error("home:", s)
	}
	b.Do(Command{Do: "back"})
	b.Stars = OpenFavourites(filepath.Join(dir, "favourites.json"))
	b.Do(Command{Do: "star"})
	if s := b.State(); !s.Starred {
		t.Error("not kept:", s)
	}
	b.Do(Command{Do: "home"})
	if s := b.State(); len(s.Favourites) != 1 || OpenFavourites(filepath.Join(dir, "favourites.json")).List()[0].Title != "Page /one" {
		t.Error("favourites on the start page:", s.Favourites)
	}
	b.Do(Command{Do: "unstar", Text: b.Stars.List()[0].URL})
	if len(b.State().Favourites) != 0 {
		t.Error("not let go")
	}
	b.Do(Command{Do: "back"})
	b.Do(Command{Do: "forward"})
	until(t, b, "on two again", titled("Page /two"))

	first := s.Active
	b.Do(Command{Do: "new"})
	if s := b.State(); len(s.Tabs) != 2 || e.views[0].shown || len(s.Visits) != 2 || !s.Start {
		t.Error("a new tab shows recent places and no page", s)
	}
	b.Do(Command{Do: "go", Text: at + "/three?access_token=abc"})
	until(t, b, "on three", titled("Page /three"))
	if !e.views[1].shown || e.views[0].shown {
		t.Error("only the tab in front is shown")
	}

	b.Do(Command{Do: "suggest", Text: "two"})
	if s := b.State(); len(s.Visits) != 1 || !strings.HasSuffix(s.Visits[0].URL, "/two") || e.views[1].shown {
		t.Error("suggestions, with the page out of the way:", s.Visits)
	}
	b.Do(Command{Do: "shut"})
	if !e.views[1].shown {
		t.Error("the page did not come back")
	}
	if kept, _ := os.ReadFile(historyFile); strings.Contains(string(kept), "abc") {
		t.Error("a key was kept in the history:", string(kept))
	}

	two := b.State().Active
	b.Do(Command{Do: "close"})
	b.Do(Command{Do: "reopen"})
	if s := until(t, b, "reopened", titled("Page /three")); len(s.Tabs) != 2 || s.Active == two {
		t.Error("a closed tab did not come back:", s)
	}
	b.Do(Command{Do: "nth", ID: 1})
	if b.State().Active != first {
		t.Error("the first tab by its place")
	}
	b.Do(Command{Do: "nth", ID: 9})
	left := 0
	b.Leave = func() { left++ }
	b.Do(Command{Do: "duskgrass"})
	if left != 1 {
		t.Error("no way back to Duskgrass")
	}

	os.WriteFile(filepath.Join(downloads, "seeds.pdf"), []byte("12345"), 0o600)
	os.WriteFile(filepath.Join(downloads, "big.iso.crdownload"), []byte("1"), 0o600)
	var opened []string
	b.Downloads, b.OpenFile = downloads, func(n string) error { opened = append(opened, n); return nil }
	b.Do(Command{Do: "downloads"})
	if s := b.State(); len(s.Downloads) != 2 {
		t.Error("downloads:", s.Downloads)
	}
	for _, name := range []string{"seeds.pdf", "big.iso", "../tabs.json", ""} {
		b.Do(Command{Do: "file", Text: name})
	}
	if !slices.Equal(opened, []string{"seeds.pdf", ""}) {
		t.Error("opened:", opened)
	}
	b.Private = true
	if s := b.State(); len(s.Downloads) != 0 || len(s.Visits) != 0 {
		t.Error("shown while details are hidden")
	}

	// the tabs come back next time, and a page view is made only for the one looked at
	n := len(e.views)
	again := NewBrowser(e, OpenHistory(historyFile), tabsFile)
	again.Start()
	if s := again.State(); len(s.Tabs) != 2 || !strings.Contains(current(s).URL, "/three") || len(e.views) != n+1 {
		t.Fatal("tabs were not brought back:", s, len(e.views)-n)
	}
	until(t, again, "on three again", titled("Page /three"))
	again.Do(Command{Do: "close"})
	s = again.State()
	if len(s.Tabs) != 1 || !e.views[n].closed || len(e.views) != n+2 {
		t.Fatal("closing shows the neighbour:", s)
	}
	until(t, again, "on two", titled("Page /two"))
	again.Closed(e.views[n+1]) // a page that closes itself
	if s := again.State(); len(s.Tabs) != 1 || current(s).URL != "" || s.Active == first {
		t.Error("the last tab leaves an empty one:", s)
	}
}

// TestScreen draws the screen itself. PICTURE=file.png keeps a picture of it.
func TestScreen(t *testing.T) {
	v := chromium(t)
	ctx := context.Background()
	eval := func(js string) string {
		t.Helper()
		raw, err := v.Call(ctx, "Runtime.evaluate", map[string]any{"expression": js, "returnByValue": true})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), "exceptionDetails") {
			t.Fatal(string(raw))
		}
		var r struct{ Result struct{ Value any } }
		json.Unmarshal(raw, &r)
		s, _ := r.Result.Value.(string)
		return s
	}
	v.Call(ctx, "Emulation.setDeviceMetricsOverride", map[string]any{"width": 1100, "height": 560, "deviceScaleFactor": 2, "mobile": false})
	tree, _ := v.Call(ctx, "Page.getFrameTree", struct{}{})
	var f struct {
		FrameTree struct{ Frame struct{ ID string } }
	}
	json.Unmarshal(tree, &f)
	eval(`window.sent = []; window.chrome = { webview: { postMessage: m => sent.push(m) } }`)
	grass, _ := os.ReadFile("../web/grass.js")
	html, _ := json.Marshal(Screen(string(grass)))
	eval(`document.open(); document.write(` + string(html) + `); document.close()`)
	state, _ := json.Marshal(State{Active: 1, Back: true, Start: true, Favourites: []Visit{},
		Tabs:   []TabState{{1, "", ""}, {2, `<img src=x onerror="sent.push('injected')">`, "https://bad.example/"}, {3, "Grass seed for shade", "https://seeds.example/shade"}},
		Visits: []Visit{{URL: "https://seeds.example/shade", Title: "Grass seed for shade"}, {URL: "https://github.com/", Title: "GitHub"}, {URL: "https://en.wikipedia.org/wiki/Meadow", Title: "Meadow"}}, Downloads: []Download{}})
	// the grass shares the page, so it must go on drawing beside the screen's own script
	eval(`window.errors = []; addEventListener('error', e => errors.push(e.message))`)
	eval(`draw(` + string(state) + `)`)
	time.Sleep(time.Second)
	if wrong := eval(`String(errors.slice(0, 3))`); wrong != "" {
		t.Error("the page went wrong:", wrong)
	}
	eval(`document.querySelector('.row[data-url]').click(); document.querySelector('.tab span').click(); document.querySelector('#new').click();
		const a = document.querySelector('#address'); a.focus(); a.value = 'me'; a.dispatchEvent(new Event('input'));
		a.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter' }))`)
	time.Sleep(200 * time.Millisecond)
	sent := eval(`sent.join('\n')`)
	want := []string{`{"do":"ready","id":168}`, `{"do":"go","text":"https://seeds.example/shade"}`, `{"do":"select","id":1}`, `{"do":"new"}`, `{"do":"suggest","text":"me"}`, `{"do":"go","text":"me"}`}
	if sent != strings.Join(want, "\n") {
		t.Error("the screen sent:\n" + sent)
	}
	menu, _ := json.Marshal(State{Active: 1, Start: true, Panel: "menu", Blocking: true, Tabs: []TabState{{1, "", ""}}, Favourites: []Visit{}, Visits: []Visit{}, Downloads: []Download{}})
	eval(`sent.length = 0; draw(` + string(menu) + `)
		for (const words of ['Block ads and trackers', 'Make Duskgrass your browser', 'Forget saved passwords'])
			[...document.querySelectorAll('#list button')].find(b => b.textContent.startsWith(words)).click()`)
	time.Sleep(200 * time.Millisecond)
	chose := eval(`sent.join('\n')`)
	if !strings.Contains(chose, `"block"`) || !strings.Contains(chose, `"offer"`) || strings.Contains(chose, "forget-passwords") {
		t.Error("the menu sent, and passwords go only after a second yes:", chose)
	}
	// the tabs are the title bar
	eval(`sent.length = 0
		document.querySelector('#top').dispatchEvent(new MouseEvent('mousedown', { bubbles: true, detail: 1 }))
		document.querySelector('#tabs').dispatchEvent(new MouseEvent('mousedown', { bubbles: true, detail: 2 }))
		document.querySelector('#edge').dispatchEvent(new MouseEvent('mousedown', { bubbles: true }))
		for (const id of ['min', 'max', 'shut']) document.getElementById(id).click()`)
	time.Sleep(200 * time.Millisecond)
	if got := eval(`sent.map(s => JSON.parse(s).do).join(' ')`); got != "drag zoom size-top minimise zoom close-window" {
		t.Error("window commands:", got)
	}
	if to := os.Getenv("PICTURE"); to != "" {
		clean, _ := json.Marshal(State{Active: 1, Start: true, Downloads: []Download{},
			Favourites: []Visit{{URL: "https://github.com/", Title: "GitHub"}, {URL: "https://seeds.example/shade", Title: "Grass seed for shade"}},
			Tabs:       []TabState{{1, "", ""}, {2, "GitHub", "https://github.com/"}, {3, "Grass seed for shade", "https://seeds.example/shade"}},
			Visits:     []Visit{{URL: "https://seeds.example/shade", Title: "Grass seed for shade"}, {URL: "https://github.com/", Title: "GitHub"}, {URL: "https://en.wikipedia.org/wiki/Meadow", Title: "Meadow"}}})
		eval(`document.activeElement.blur(); draw(` + string(clean) + `); document.querySelector('#address').value = ''`)
		raw, err := v.Call(ctx, "Page.captureScreenshot", struct{}{})
		if err != nil {
			t.Fatal(err)
		}
		var p struct{ Data string }
		json.Unmarshal(raw, &p)
		png, _ := base64.StdEncoding.DecodeString(p.Data)
		os.WriteFile(to, png, 0o600)
	}
}
