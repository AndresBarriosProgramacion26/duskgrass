//go:build windows

package main

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"field/clip"
	"field/flow"
	digital "field/footprint"
	"field/part"
	"field/scrub"
	"field/yes"

	"golang.org/x/sys/windows"
)

/* The person's digital profile and the tools to shrink it (packages profile and scrub). It is kept on this PC. Nothing
   here closes an account or sends a letter: it opens the site's own page, or a letter in the person's mail program, and
   they press the last button. None of its actions has words, so no AI is offered them. */

var _ = plugIn(piece{
	Part: part.Part{ID: "you", Name: "Your digital profile", About: "Your accounts, which are at risk, and leaving the ones you don't want. It sends nothing", Slot: part.Feature,
		Touches: &part.Touches{Net: []string{"haveibeenpwned.com"}, Files: []string{"Downloads"}, Uses: []string{"clipboard"}}},
	actions: func() []action {
		return []action{
			{id: "you-import", private: true, level: asks, plan: importPlan},
			{id: "you-set", private: true, do: plain(youSet)},
			{id: "you-close", private: true, do: plain(youClose)},
			{id: "you-write", private: true, do: plain(youWrite)},
			{id: "you-mark", private: true, do: plain(youMark)},
			{id: "you-leaks", private: true, level: asks, plan: leaksPlan},
			{id: "you-photo", private: true, do: plain(cleanPhoto)},
			{id: "you-link", private: true, do: plain(cleanLink)},
		}
	},
	routes: youRoutes,
})

// youOpen opens a web page or a letter. Tests replace it.
var youOpen = open

var you struct {
	sync.Mutex // one change at a time, so that two presses don't write over each other
}

func youFile() string { return data("profile" + apart + ".json") }

// readProfile gives what is kept. Before anything is, it starts from the accounts already listed for the Network page.
func readProfile() (p digital.Profile, err error) {
	b, err := os.ReadFile(youFile())
	if errors.Is(err, os.ErrNotExist) {
		if n := network(); n != nil && apart == "" {
			for _, a := range n.Accounts {
				x := digital.Account{Name: a.Name}
				if a.URL != nil {
					x.Site = digital.Site(*a.URL)
				}
				p.Add(x)
			}
		}
		return p, nil
	}
	if err == nil {
		err = json.Unmarshal(b, &p)
	}
	if err != nil { // never written over: it is the only record of what was asked of whom
		return p, errors.New("Your profile can't be read. It is left as it is, in data\\" + filepath.Base(youFile()))
	}
	return p, nil
}

func changeProfile(f func(*digital.Profile) error) error {
	you.Lock()
	defer you.Unlock()
	p, err := readProfile()
	if err != nil {
		return err
	}
	if err := f(&p); err != nil {
		return err
	}
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	return writeFile(youFile(), b)
}

/* ---------- taking in a list of sign-ins ---------- */

// signInFiles are the files in Downloads that look like an export of sign-ins. Only their first line is read.
var signInFiles = func() (l []string) {
	dir, err := windows.KnownFolderPath(windows.FOLDERID_Downloads, 0)
	if err != nil {
		return nil
	}
	all, _ := filepath.Glob(filepath.Join(dir, "*.csv"))
	for _, name := range all {
		f, err := os.Open(name)
		if err != nil {
			continue
		}
		head, err := csv.NewReader(io.LimitReader(f, 4<<10)).Read()
		f.Close()
		h := strings.ToLower(strings.Join(head, ","))
		if err == nil && strings.Contains(h, "password") && (strings.Contains(h, "url") || strings.Contains(h, "login_uri") || strings.Contains(h, "website")) {
			l = append(l, name)
		}
	}
	return l
}

func importPlan(_ *hub, name string) (q yes.Question, run func() error, err error) {
	if !slices.Contains(signInFiles(), name) { // only a file that was just offered
		return q, nil, errors.New("That is not a list of sign-ins in Downloads")
	}
	q = yes.Question{Title: "Read the sign-ins in " + filepath.Base(name) + "?", Yes: "Read them", Done: "Read. Delete that file now: it holds your passwords as plain text", Lines: []string{
		"It takes each site and the name you sign in with", "Passwords are compared with each other to find weak and repeated ones, and are not kept", "Nothing leaves this PC"}}
	return q, func() error {
		f, err := os.Open(name)
		if err != nil {
			return errors.New("The file could not be opened")
		}
		defer f.Close()
		return changeProfile(func(p *digital.Profile) error { _, err := p.Import(f); return err })
	}, nil
}

/* ---------- leaving ---------- */

func youSet(name string) error {
	id, state, _ := strings.Cut(name, " ")
	return changeProfile(func(p *digital.Profile) error { return p.Set(id, state) })
}

// youClose opens the page where that site's account is closed, and notes that the person wants it gone.
func youClose(id string) error {
	var page string
	err := changeProfile(func(p *digital.Profile) error {
		i := slices.IndexFunc(p.Accounts, func(a digital.Account) bool { return a.ID == id })
		if i < 0 {
			return errUnknown
		}
		e, _ := digital.Lookup(p.Accounts[i].Site)
		if !strings.HasPrefix(e.Page, "https://") {
			return errors.New("No page for closing it is known. Write to them instead")
		}
		page = e.Page
		return p.Set(id, digital.Leave)
	})
	if err != nil {
		return err
	}
	return youOpen(page)
}

// youWrite opens a letter to the company in the person's mail program. It is theirs to send.
func youWrite(name string) error {
	id, kind, _ := strings.Cut(name, " ")
	var mail string
	if err := changeProfile(func(p *digital.Profile) (err error) {
		mail, err = p.Draft(id, kind, time.Now())
		return err
	}); err != nil {
		return err
	}
	return youOpen(mail)
}

func youMark(name string) error {
	id, what, _ := strings.Cut(name, " ")
	return changeProfile(func(p *digital.Profile) error { return p.Mark(id, what, time.Now()) })
}

/* ---------- known leaks ---------- */

// leakList fetches the public list of sites that lost data. Nothing about the person is in the request.
var leakList = func() ([]byte, error) {
	c := &http.Client{Timeout: time.Minute}
	r, err := http.NewRequest("GET", digital.LeakList, nil)
	if err != nil {
		return nil, err
	}
	r.Header.Set("User-Agent", "Duskgrass")
	res, err := c.Do(r)
	if err != nil {
		return nil, errors.New("The list of known leaks could not be fetched")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, errors.New("The list of known leaks could not be fetched now")
	}
	return io.ReadAll(io.LimitReader(res.Body, 32<<20))
}

func leaksPlan(*hub, string) (q yes.Question, run func() error, err error) {
	q = yes.Question{Title: "Check your accounts against known leaks?", Yes: "Check them", Done: "Checked", Lines: []string{
		"Fetches the public list of sites that lost data, from haveibeenpwned.com", "Nothing about you or your sites is sent: the comparing is done here"}}
	return q, func() error {
		b, err := leakList()
		if err != nil {
			return err
		}
		return changeProfile(func(p *digital.Profile) error { _, err := p.Compare(b, time.Now()); return err })
	}, nil
}

/* ---------- cleaning what is handed on ---------- */

// cleanPhoto writes a copy of a picture without its place, time and camera. The picture itself is left as it was.
func cleanPhoto(path string) error {
	path = strings.Trim(strings.TrimSpace(path), `"`) // as "Copy as path" gives it
	i, err := os.Stat(path)
	if err != nil || !i.Mode().IsRegular() || !filepath.IsAbs(path) {
		return errors.New("Give the full path of a picture on this PC")
	}
	if i.Size() > 100<<20 {
		return errors.New("That picture is too big to clean")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return errors.New("The picture could not be opened")
	}
	if b, err = scrub.Photo(b); err != nil {
		return err
	}
	ext := filepath.Ext(path)
	base := strings.TrimSuffix(path, ext) + " (clean)"
	for n := 1; n < 100; n++ {
		to := base + ext
		if n > 1 {
			to = base + " " + strconv.Itoa(n) + ext
		}
		f, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return errors.New("The clean copy could not be written there")
		}
		_, err = f.Write(b)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			os.Remove(to)
		}
		return err
	}
	return errors.New("There are many clean copies of it already")
}

// cleanLink takes the tracking tags out of the link that was copied.
func cleanLink(string) error {
	text, ok := clip.Read()
	if !ok {
		return errors.New("Copy a link first")
	}
	clean, cut := scrub.Link(text)
	if !cut {
		return errors.New("The copied text has no tracking tags to take out")
	}
	return clip.Put(clean, false)
}

/* ---------- what is shown ---------- */

type youAccount struct {
	digital.Account
	Page bool   `json:"page,omitempty"` // a page where it is closed is known
	Mail bool   `json:"mail,omitempty"` // and an address to write to
	Hard string `json:"hard,omitempty"`
}

type youRequest struct {
	digital.Request
	Due  time.Time `json:"due,omitzero"`
	Late bool      `json:"late,omitempty"`
}

type youView struct {
	Accounts []youAccount `json:"accounts"`
	Requests []youRequest `json:"requests"`
	Files    []string     `json:"files"`
	Leaks    time.Time    `json:"leaks,omitzero"`
}

func shownYou() (youView, error) {
	v := youView{Accounts: []youAccount{}, Requests: []youRequest{}, Files: []string{}}
	v.Files = append(v.Files, signInFiles()...)
	p, err := readProfile()
	if err != nil {
		return v, err
	}
	v.Leaks = p.Leaks
	for _, a := range p.Accounts {
		e, _ := digital.Lookup(a.Site)
		v.Accounts = append(v.Accounts, youAccount{a, strings.HasPrefix(e.Page, "https://"), e.Mail != "" || e.Privacy != "", e.Hard})
	}
	// what wants a look comes first
	slices.SortStableFunc(v.Accounts, func(a, b youAccount) int { return risk(b.Account) - risk(a.Account) })
	now := time.Now()
	for _, r := range p.Requests {
		v.Requests = append(v.Requests, youRequest{r, r.Due(), r.Late(now)})
	}
	return v, nil
}

func risk(a digital.Account) int {
	n := 0
	switch {
	case a.State == digital.Gone:
		return -1
	case a.Breached != "":
		n += 8
	}
	if a.Shared > 0 {
		n += 4
	}
	if a.Weak {
		n += 2
	}
	if a.State == digital.Leave {
		n++
	}
	return n
}

// lateRequests puts the letters that are past due into the list of what waits.
func lateRequests() (l []flow.Item) {
	if !partOn("you") {
		return nil
	}
	p, err := readProfile()
	if err != nil {
		return nil
	}
	for _, r := range p.Requests {
		if r.Late(time.Now()) {
			l = append(l, flow.Item{Kind: "offer", Title: r.Name + " has not answered", Note: "You wrote on " + r.Sent.Format("2 January") + ". Write again, or mark it done", Area: "privacy"})
		}
	}
	return l
}

func youRoutes(_ *hub, handle func(string, http.HandlerFunc), hidden func(http.ResponseWriter) bool, give func(http.ResponseWriter, any, error)) {
	handle("GET /you", func(w http.ResponseWriter, r *http.Request) {
		if !hidden(w) {
			v, err := shownYou()
			give(w, v, err)
		}
	})
}
