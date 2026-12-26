// Package me holds what belongs to the person and not to Duskgrass: their areas of life, where their notes are,
// and what they last had open. It lives in data\me, which is never published. Nothing here runs or changes anything.
package me

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

type Link struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

// Area is one part of the person's life, such as a shop or a course.
type Area struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Words    []string `json:"words"`    // what else the person calls it
	Notes    []string `json:"notes"`    // folders of the knowledge base this area may read
	DayAreas []string `json:"dayAreas"` // its names in the day's file
	Folders  []string `json:"folders"`  // where its files are
	Links    []Link   `json:"links"`
	Mode     string   `json:"mode"`
}
type Profile struct {
	Knowledge string   `json:"knowledge"` // the notes folder in the person's Drive; may hold a *
	Areas     []Area   `json:"areas"`
	Fixed     []string `json:"fixed"` // folders whose pages are never changed once written
}

// Load reads areas.json. A missing file is an empty profile, a damaged one is an error.
func Load(dir string) (Profile, error) {
	var p Profile
	b, err := os.ReadFile(filepath.Join(dir, "areas.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	if err = json.Unmarshal(b, &p); err != nil {
		return Profile{}, errors.New("areas.json can't be read: " + err.Error())
	}
	p.Areas = slices.DeleteFunc(p.Areas, func(a Area) bool { return a.ID == "" || a.Name == "" })
	return p, nil
}

func (p Profile) Area(id string) *Area {
	for i := range p.Areas {
		if p.Areas[i].ID == id {
			return &p.Areas[i]
		}
	}
	return nil
}

// Root is the notes folder below the given drive folder, or empty.
func (p Profile) Root(drive string) string {
	if drive == "" || p.Knowledge == "" || strings.Contains(p.Knowledge, "..") {
		return ""
	}
	m, _ := filepath.Glob(filepath.Join(drive, p.Knowledge))
	if len(m) == 0 {
		return ""
	}
	return m[0]
}

/* ---------- notes ---------- */

// Page is one note. ID is folder/name without .md.
type Page struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Summary string   `json:"summary"`
	Status  string   `json:"status"`
	AsOf    string   `json:"asOf"`
	Updated string   `json:"updated"`
	Text    string   `json:"-"`
	links   []string // what its text points to, found when it is read
	changed time.Time
	size    int64
}

// Folders that are never read, whatever a profile says: unchecked copies, records of the tools, and people.
var never = []string{"imported", "log", "lint", "people", "private", "archive", "inbox"}

var plainName = regexp.MustCompile(`^[\pL\pN][\pL\pN ._-]*$`)

func allowed(folder string) bool {
	return plainName.MatchString(folder) && !slices.Contains(never, strings.ToLower(folder))
}

const largestPage = 256 << 10

func read(root, folder, name string) (*Page, error) {
	path := filepath.Join(root, folder, name+".md")
	i, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !i.Mode().IsRegular() || i.Size() > largestPage { // no link may lead out of the folder
		return nil, errors.New("not a page")
	}
	readPages.Lock()
	had, ok := readPages.l[path]
	readPages.Unlock()
	if ok && had.changed.Equal(i.ModTime()) && had.size == i.Size() {
		return &had, nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	p := &Page{size: i.Size(), ID: folder + "/" + name, Title: name, changed: i.ModTime()}
	p.parse(string(b))
	p.links = linksIn(folder, p.Text)
	readPages.Lock()
	readPages.l[path] = *p
	readPages.Unlock()
	return p, nil
}

// readPages keeps what was read, because a page in the cloud may take a second to arrive. It is only in memory.
var readPages = struct {
	sync.Mutex
	l map[string]Page
}{l: map[string]Page{}}

// parse takes the block between the first two --- lines apart. A page without one, or with a broken one, is still a page.
func (p *Page) parse(t string) {
	t = strings.TrimPrefix(strings.ReplaceAll(t, "\r\n", "\n"), "\ufeff")
	p.Text = strings.TrimSpace(t)
	if !strings.HasPrefix(t, "---\n") {
		return
	}
	head, body, ok := strings.Cut(t[4:], "\n---")
	if !ok {
		return
	}
	p.Text = strings.TrimSpace(strings.TrimLeft(body, "-"))
	for _, l := range strings.Split(head, "\n") {
		k, v, ok := strings.Cut(l, ":")
		if !ok || strings.HasPrefix(l, " ") {
			continue
		}
		v = strings.Trim(strings.TrimSpace(v), `"'`)
		if v == "" {
			continue
		}
		switch k {
		case "title":
			p.Title = v
		case "summary":
			p.Summary = v
		case "status":
			p.Status = v
		case "as_of":
			p.AsOf = v
		case "updated":
			p.Updated = v
		}
	}
}

// Pages are the notes an area may read, newest first.
func Pages(root string, a *Area) []Page {
	if a == nil {
		return nil
	}
	var folders []string
	for _, f := range a.Notes {
		if allowed(f) {
			folders = append(folders, f)
		}
	}
	return pagesIn(root, folders)
}

func pagesIn(root string, folders []string) (l []Page) {
	if root == "" {
		return nil
	}
	var ids [][2]string
	for _, folder := range folders {
		files, _ := os.ReadDir(filepath.Join(root, folder))
		for _, f := range files {
			name, md := strings.CutSuffix(f.Name(), ".md")
			if !md || name == "_hub" {
				continue
			}
			ids = append(ids, [2]string{folder, name})
		}
	}
	got, next := make([]*Page, len(ids)), make(chan int, len(ids))
	for i := range ids {
		next <- i
	}
	close(next)
	var all sync.WaitGroup
	for range min(8, len(ids)) {
		all.Go(func() {
			for i := range next {
				got[i], _ = read(root, ids[i][0], ids[i][1])
			}
		})
	}
	all.Wait()
	for _, p := range got {
		if p != nil {
			l = append(l, *p)
		}
	}
	slices.SortStableFunc(l, func(x, y Page) int { return strings.Compare(y.Updated, x.Updated) })
	return l
}

// Open gives one page, if this area may read it.
func Open(root string, a *Area, id string) *Page {
	folder, name, ok := strings.Cut(id, "/")
	if !ok || root == "" || a == nil || !slices.Contains(a.Notes, folder) || !allowed(folder) || !plainName.MatchString(name) {
		return nil
	}
	p, err := read(root, folder, name)
	if err != nil {
		return nil
	}
	return p
}

// Changed keeps the pages written since then. The page says only the day, so the file's own time decides within it.
func Changed(l []Page, since time.Time) (out []Page) {
	day := since.Format(time.DateOnly)
	for _, p := range l {
		if p.Updated > day || p.Updated == day && p.changed.After(since) {
			out = append(out, p)
		}
	}
	return out
}
