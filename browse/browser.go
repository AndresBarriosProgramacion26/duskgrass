package browse

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"time"
)

/* The browser screen without a window: tabs, the address bar, history and downloads. An engine gives it views to
   put pages in, so it is the same over WebView2, another Chromium, or the headless one the tests use.
   It is used from one goroutine only. */

// View is one page view of an engine. Call may be used from any goroutine.
type View interface {
	Conn
	Show()
	Hide()
	Focus()
	Close()
}

type Engine interface {
	NewView() (View, error)
}

type tab struct {
	ID      int    `json:"-"`
	URL     string `json:"url"`
	Title   string `json:"title"`
	Home    bool   `json:"home,omitempty"` // the start page is over its page, which back returns to
	loading bool
	back    bool
	forward bool
	signIn  *SignIn
	view    View // none until the tab is first looked at, so tabs that wait cost nothing
}

// Command is what the person did on the browser screen.
type Command struct {
	Do   string `json:"do"`
	ID   int    `json:"id,omitempty"`
	Text string `json:"text,omitempty"`
}

type TabState struct {
	ID    int    `json:"id"`
	Title string `json:"title"`
	URL   string `json:"url"`
}

type Download struct {
	Name  string `json:"name"`
	Size  int64  `json:"size"`
	Going bool   `json:"going,omitempty"`
}

// State is everything the screen shows.
type State struct {
	Tabs       []TabState `json:"tabs"`
	Active     int        `json:"active"`
	Back       bool       `json:"back"`
	Forward    bool       `json:"forward"`
	Panel      string     `json:"panel"` // "", suggest, history, downloads or menu; while one is up the page is out of sight
	Start      bool       `json:"start"` // the start page is what shows
	Loading    bool       `json:"loading"`
	Starred    bool       `json:"starred"`
	Favourites []Visit    `json:"favourites"`
	Blocking   bool       `json:"blocking"` // ads and trackers are being blocked
	Offered    bool       `json:"offered"`  // Windows can be told to use Duskgrass for web links
	Inside     bool       `json:"inside"`   // Duskgrass's own searches and links open here
	Visits     []Visit    `json:"visits"`
	Downloads  []Download `json:"downloads"`
	Note       string     `json:"note"`
	SignIn     *SignIn    `json:"signIn,omitempty"` // a password box on a site the person has not said they know
}

type Browser struct {
	Engine    Engine
	History   *History
	Downloads string             // the folder downloads land in
	OpenFile  func(string) error // opens one of them, by name; an empty name opens the folder
	Private   bool               // details are hidden: no history, favourites or downloads are shown
	Leave     func()             // goes back to Duskgrass itself
	Full      func()             // gives the window the whole screen, or takes it back
	Stars     *Favourites
	Blocks    *Blocking // ads and trackers; nil leaves them be
	Inside    *Inside   // where Duskgrass's own searches and links open

	// Offer puts Duskgrass among the browsers Windows can be told to use, or takes it off; Offered says which it is.
	Offer   func(on bool)
	Offered func() bool
	Forget  func() // drops every saved password

	file   string // where the open tabs are kept
	tabs   []*tab
	active int
	next   int
	panel  string
	words  string
	note   string
	kept   string // the tabs as last written down
	closed []tab  // lately closed, to bring back
}

type savedTabs struct {
	Tabs   []*tab `json:"tabs"`
	Active int    `json:"active"` // its place in the list
}

// NewBrowser brings back the tabs that were open, or one empty tab.
func NewBrowser(e Engine, history *History, tabsFile string) *Browser {
	b := &Browser{Engine: e, History: history, file: tabsFile}
	var kept savedTabs
	load(tabsFile, &kept)
	for _, t := range kept.Tabs {
		if t != nil {
			b.next++
			t.ID = b.next
			b.tabs = append(b.tabs, t)
		}
	}
	if len(b.tabs) == 0 {
		b.add("")
	} else {
		b.active = b.tabs[min(max(kept.Active, 0), len(b.tabs)-1)].ID
	}
	return b
}

// blank is a tab that shows the start page.
func (t *tab) blank() bool { return t.URL == "" || t.Home }

// Start shows the tab that was in front.
func (b *Browser) Start() { b.choose(b.active) }

func (b *Browser) find(id int) (int, *tab) {
	for i, t := range b.tabs {
		if t.ID == id {
			return i, t
		}
	}
	return -1, nil
}

func (b *Browser) front() *tab {
	_, t := b.find(b.active)
	return t
}

func (b *Browser) add(url string) *tab {
	b.next++
	t := &tab{ID: b.next, URL: url}
	b.tabs = append(b.tabs, t)
	b.active = t.ID
	return t
}

// view gives the tab its view, and sends a new one to the tab's address.
func (b *Browser) view(t *tab) View {
	if t.view != nil {
		return t.view
	}
	v, err := b.Engine.NewView()
	if err != nil {
		b.note = "The page could not be shown: " + err.Error()
		return nil
	}
	t.view = v
	var first []devtools // what the view is told before it goes anywhere
	if b.Blocks != nil && !b.Blocks.Off {
		first = b.Blocks.commands()
	}
	if t.URL != "" {
		first = append(first, devtools{"Page.navigate", map[string]any{"url": t.URL}})
	}
	inOrder(v, first)
	return v
}

// inOrder makes the calls one after another, without waiting.
func inOrder(v View, calls []devtools) {
	if len(calls) == 0 {
		return
	}
	go func() {
		ctx, stop := context.WithTimeout(context.Background(), time.Minute)
		defer stop()
		for _, c := range calls {
			v.Call(ctx, c.method, c.params)
		}
	}()
}

// navigate does not wait: a slow site must not hold up the screen.
func navigate(v View, method string, params any) {
	go func() {
		ctx, stop := context.WithTimeout(context.Background(), time.Minute)
		defer stop()
		v.Call(ctx, method, params)
	}()
}

func (b *Browser) choose(id int) {
	_, t := b.find(id)
	if t == nil {
		return
	}
	b.active, b.panel, b.words = id, "", ""
	if t.URL != "" {
		b.view(t)
	}
	b.arrange()
}

// arrange shows the page of the tab in front and no other. An empty tab and an open panel show none.
func (b *Browser) arrange() {
	for _, t := range b.tabs {
		if t.view == nil {
			continue
		}
		if t.ID == b.active && !t.blank() && b.panel == "" {
			t.view.Show()
		} else {
			t.view.Hide()
		}
	}
}

func (b *Browser) close(id int) {
	i, t := b.find(id)
	if t == nil {
		return
	}
	if t.view != nil {
		t.view.Close()
	}
	if t.URL != "" {
		b.closed = append(b.closed, tab{URL: t.URL, Title: t.Title})
		b.closed = b.closed[max(len(b.closed)-20, 0):]
	}
	b.tabs = slices.Delete(b.tabs, i, i+1)
	if len(b.tabs) == 0 {
		b.add("")
	}
	if b.active == id {
		b.choose(b.tabs[min(i, len(b.tabs)-1)].ID)
	}
}

// Do carries out one command.
func (b *Browser) Do(c Command) {
	b.note = ""
	t := b.front()
	switch c.Do {
	case "new":
		b.add("")
		b.choose(b.active)
	case "close":
		if c.ID == 0 {
			c.ID = b.active
		}
		b.close(c.ID)
	case "select":
		b.choose(c.ID)
	case "next", "previous":
		i, _ := b.find(b.active)
		by := map[string]int{"next": 1, "previous": len(b.tabs) - 1}[c.Do]
		b.choose(b.tabs[(i+by)%len(b.tabs)].ID)
	case "nth": // by its place, counted from 1; 9 is the last one
		if c.ID >= 1 {
			i := min(c.ID, len(b.tabs)) - 1
			if c.ID == 9 {
				i = len(b.tabs) - 1
			}
			b.choose(b.tabs[i].ID)
		}
	case "reopen":
		if n := len(b.closed); n > 0 {
			was := b.closed[n-1]
			b.closed = b.closed[:n-1]
			b.add(was.URL).Title = was.Title
			b.choose(b.active)
		}
	case "block": // ads and trackers, on or off, from the next thing each page fetches
		if b.Blocks != nil {
			b.Blocks.toggle()
			for _, x := range b.tabs {
				if x.view != nil {
					inOrder(x.view, b.Blocks.commands())
				}
			}
		}
	case "inside":
		if b.Inside != nil {
			b.Inside.toggle()
		}
	case "offer", "unoffer":
		if b.Offer != nil {
			b.panel = ""
			b.arrange()
			b.Offer(c.Do == "offer")
		}
	case "forget-passwords": // the screen asks first
		if b.Forget != nil {
			b.Forget()
			b.panel, b.note = "", "Saved passwords are forgotten"
			b.arrange()
		}
	case "home":
		t.Home, b.panel = t.URL != "", ""
		b.arrange()
	case "duskgrass":
		if b.Leave != nil {
			b.Leave()
		}
	case "full":
		b.panel = ""
		b.arrange()
		if b.Full != nil {
			b.Full()
		}
	case "star":
		if b.Stars != nil && !b.Private && !t.blank() {
			b.Stars.Toggle(t.URL, t.Title)
		}
	case "unstar":
		if b.Stars != nil {
			b.Stars.Remove(c.Text)
		}
	case "print":
		b.panel = ""
		b.arrange()
		if !t.blank() && t.view != nil {
			navigate(t.view, "Runtime.evaluate", map[string]any{"expression": "window.print()"})
		}
	case "signout": // every sign-in and everything kept from sites; the screen asks first
		for _, x := range b.tabs {
			if x.view != nil {
				navigate(x.view, "Network.clearBrowserCookies", struct{}{})
				navigate(x.view, "Network.clearBrowserCache", struct{}{})
				b.panel, b.note = "", "Signed out of every site, and the cache is emptied"
				b.arrange()
				return
			}
		}
		b.note = "Open a page first, then try again"
	case "go":
		if strings.TrimSpace(c.Text) == "" {
			return
		}
		b.panel = ""
		had := t.view != nil
		t.URL, t.Title, t.Home = Clean(Address(c.Text)), "", false
		if v := b.view(t); v != nil {
			if had {
				navigate(v, "Page.navigate", map[string]any{"url": t.URL})
			}
			b.arrange()
			v.Focus()
		}
	case "back":
		b.panel = ""
		switch {
		case t.Home:
			t.Home = false // back to the page under the start page
			b.view(t)
		case t.view != nil && !b.step(t.view, -1):
			t.Home = true // there is nothing before this page but the start page
		}
		b.arrange()
	case "forward":
		if !t.blank() && t.view != nil {
			b.panel = ""
			b.step(t.view, 1)
			b.arrange()
		}
	case "reload", "stop":
		if t.view != nil {
			navigate(t.view, map[string]string{"reload": "Page.reload", "stop": "Page.stopLoading"}[c.Do], struct{}{})
		}
	case "suggest":
		b.panel, b.words = "suggest", c.Text
		b.arrange()
	case "history", "downloads", "menu":
		if b.panel == c.Do {
			b.panel = ""
		} else {
			b.panel, b.words = c.Do, c.Text
		}
		b.arrange()
	case "shut":
		b.panel = ""
		b.arrange()
	case "forget":
		b.History.Clear()
		b.forgetSites()
	case "known":
		b.know(t, c.Text)
	case "file":
		if b.Private || b.OpenFile == nil || c.Text != "" && !slices.ContainsFunc(b.downloads(), func(d Download) bool { return d.Name == c.Text && !d.Going }) {
			return
		}
		if err := b.OpenFile(c.Text); err != nil {
			b.note = err.Error()
		}
	}
}

type entry struct {
	ID    int    `json:"id"`
	URL   string `json:"url"`
	Title string `json:"title"`
}

func history(ctx context.Context, c Conn) (now int, list []entry, err error) {
	raw, err := c.Call(ctx, "Page.getNavigationHistory", struct{}{})
	if err != nil {
		return 0, nil, err
	}
	var h struct {
		Now     int     `json:"currentIndex"`
		Entries []entry `json:"entries"`
	}
	err = json.Unmarshal(raw, &h)
	return h.Now, h.Entries, err
}

// step goes back or forward, and says whether there was anywhere to go.
func (b *Browser) step(v View, by int) bool {
	ctx, stop := context.WithTimeout(context.Background(), 3*time.Second)
	defer stop()
	now, list, err := history(ctx, v)
	// the empty page a new view starts on is not a place to go back to
	if i := now + by; err == nil && i >= 0 && i < len(list) && list[i].URL != "about:blank" {
		navigate(v, "Page.navigateToHistoryEntry", map[string]any{"entryId": list[i].ID})
		return true
	}
	return err != nil // a page that can't say is not thrown off the screen
}

// Refresh asks the page in front where it is now.
func (b *Browser) Refresh(now time.Time) {
	t := b.front()
	if t == nil || t.view == nil {
		return
	}
	ctx, stop := context.WithTimeout(context.Background(), 3*time.Second)
	defer stop()
	var state string
	t.loading = NewPage(t.view).eval(ctx, "state", &state) == nil && state != "complete"
	i, list, err := history(ctx, t.view)
	if err != nil || i < 0 || i >= len(list) || list[i].URL == "about:blank" {
		return
	}
	at := list[i]
	b.watchSignIn(ctx, t, at.URL)
	t.back = i > 0 && list[i-1].URL != "about:blank"
	t.forward = i < len(list)-1
	if at.URL == t.URL && at.Title == t.Title {
		return
	}
	t.URL, t.Title = at.URL, at.Title
	if !strings.HasPrefix(at.URL, "chrome-error:") {
		b.History.Add(at.URL, at.Title, now)
	}
}

// Adopt takes in a view a page opened itself, as a tab in front.
func (b *Browser) Adopt(v View, url string) {
	if url == "" {
		url = "about:blank" // a window the page fills itself is still a page to show
	}
	t := b.add(url)
	t.view, b.panel = v, ""
	if b.Blocks != nil && !b.Blocks.Off {
		inOrder(v, b.Blocks.commands())
	}
	b.arrange()
}

// Closed drops the tab whose page asked to be closed.
func (b *Browser) Closed(v View) {
	for _, t := range b.tabs {
		if t.view == v {
			b.close(t.ID)
			return
		}
	}
}

// Title is the name of what is in front, for the window.
func (b *Browser) Title() string {
	if t := b.front(); t != nil && !t.blank() && t.Title != "" {
		return t.Title
	}
	return ""
}

// At is the address in front, or none on the start page.
func (b *Browser) At() string {
	if t := b.front(); t != nil && !t.blank() {
		return t.URL
	}
	return ""
}

// Page is the page in front, for the AI's abilities; none on an empty tab.
func (b *Browser) Page() *Page {
	if t := b.front(); t != nil && !t.blank() && t.view != nil {
		return NewPage(t.view)
	}
	return nil
}

func (b *Browser) downloads() []Download {
	files, _ := os.ReadDir(b.Downloads)
	type one struct {
		Download
		at time.Time
	}
	var l []one
	for _, f := range files {
		i, err := f.Info()
		if err != nil || !i.Mode().IsRegular() || strings.HasPrefix(f.Name(), ".") || f.Name() == "desktop.ini" {
			continue
		}
		d := Download{Name: f.Name(), Size: i.Size()}
		if n, ok := strings.CutSuffix(d.Name, ".crdownload"); ok {
			d.Name, d.Going = n, true
		}
		l = append(l, one{d, i.ModTime()})
	}
	slices.SortFunc(l, func(a, b one) int { return b.at.Compare(a.at) })
	out := []Download{}
	for _, o := range l[:min(len(l), 40)] {
		out = append(out, o.Download)
	}
	return out
}

// State is what to draw. It also keeps the open tabs for next time.
func (b *Browser) State() State {
	s := State{Active: b.active, Panel: b.panel, Note: b.note, Visits: []Visit{}, Favourites: []Visit{}, Downloads: []Download{}}
	at := 0
	t := b.front()
	for i, x := range b.tabs {
		title, url := x.Title, x.URL
		if x.blank() {
			title, url = "", ""
		}
		s.Tabs = append(s.Tabs, TabState{ID: x.ID, Title: title, URL: url})
		if x == t {
			at = i
		}
	}
	s.Start = t.blank()
	s.Back = t.URL != ""
	s.Forward = !t.blank() && t.forward
	s.Loading = !t.blank() && t.loading
	s.Blocking = b.Blocks != nil && !b.Blocks.Off
	s.Inside = b.Inside != nil && !b.Inside.Off
	if b.panel == "menu" && b.Offered != nil {
		s.Offered = b.Offered()
	}
	if !t.blank() {
		s.SignIn = t.signIn
	}
	if now, _ := json.Marshal(savedTabs{Tabs: b.tabs, Active: at}); string(now) != b.kept && save(b.file, json.RawMessage(now)) == nil {
		b.kept = string(now)
	}
	if b.Private {
		return s
	}
	if b.Stars != nil {
		s.Starred = !t.blank() && b.Stars.Has(t.URL)
		if s.Start {
			s.Favourites = b.Stars.List()
		}
	}
	switch {
	case b.panel == "suggest":
		s.Visits = b.History.Find(b.words, 7)
	case b.panel == "history":
		s.Visits = b.History.Find(b.words, 100)
	case b.panel == "downloads":
		s.Downloads = b.downloads()
	case b.panel == "" && s.Start:
		s.Visits = b.History.Find("", 5)
	}
	return s
}
