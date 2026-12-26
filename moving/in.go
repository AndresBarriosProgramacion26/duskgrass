// Package moving brings in what a person already has, and takes out what Duskgrass keeps, in ordinary files that other
// programs open. Reading is all it does with other programs' files.
package moving

import (
	"bytes"
	"encoding/json"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
)

// Link is one address the person kept somewhere.
type Link struct{ URL, Title string }

const mostRead = 20 << 20 // of one file

// link gives a link only for a web address, without a name and password in it.
func link(address, title string) (Link, bool) {
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Host == "" || len(address) > 2000 {
		return Link{}, false
	}
	u.User = nil
	title = strings.Join(strings.Fields(strings.ToValidUTF8(title, "")), " ")
	if title == "" {
		title = u.Host
	}
	if utf8.RuneCountInString(title) > 200 {
		title = string([]rune(title)[:200])
	}
	return Link{u.String(), title}, true
}

func read(file string) ([]byte, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, mostRead))
	return bytes.TrimPrefix(b, []byte("\ufeff")), err
}

// Bookmarks reads one file of bookmarks: the one Chrome, Edge, Brave, Vivaldi and Opera keep, the page every browser
// exports, or a single web shortcut (.url).
func Bookmarks(file string) ([]Link, error) {
	b, err := read(file)
	if err != nil {
		return nil, err
	}
	l := []Link{}
	add := func(address, title string) {
		if x, ok := link(address, title); ok {
			l = append(l, x)
		}
	}
	switch trimmed := bytes.TrimSpace(b); {
	case strings.EqualFold(filepath.Ext(file), ".url"):
		for _, line := range strings.Split(string(b), "\n") {
			if a, ok := strings.CutPrefix(strings.TrimSpace(line), "URL="); ok {
				add(a, strings.TrimSuffix(filepath.Base(file), filepath.Ext(file)))
				break
			}
		}
	case len(trimmed) > 0 && trimmed[0] == '{':
		type node struct {
			Type, Name, URL string
			Children        []*node
		}
		var f struct{ Roots map[string]json.RawMessage }
		if err := json.Unmarshal(trimmed, &f); err != nil {
			return nil, err
		}
		var walk func(n *node, deep int)
		walk = func(n *node, deep int) {
			if n == nil || deep > 40 {
				return
			}
			if n.Type == "url" {
				add(n.URL, n.Name)
			}
			for _, c := range n.Children {
				walk(c, deep+1)
			}
		}
		for _, name := range []string{"bookmark_bar", "other", "synced"} {
			var n node
			if json.Unmarshal(f.Roots[name], &n) == nil {
				walk(&n, 0)
			}
		}
	default:
		z := html.NewTokenizer(bytes.NewReader(b))
		address, title := "", ""
		for {
			switch z.Next() {
			case html.ErrorToken:
				return l, nil
			case html.StartTagToken:
				if t := z.Token(); t.Data == "a" {
					address, title = "", ""
					for _, a := range t.Attr {
						if a.Key == "href" {
							address = a.Val
						}
					}
				}
			case html.TextToken:
				if address != "" {
					title += string(z.Text())
				}
			case html.EndTagToken:
				if name, _ := z.TagName(); string(name) == "a" && address != "" {
					add(address, title)
					address = ""
				}
			}
		}
	}
	return l, nil
}

// Source is a place where bookmarks were found. Nothing in it has been read.
type Source struct {
	Name  string   `json:"name"`
	Files []string `json:"files"`
}

// Folders are where Windows keeps a person's things.
type Folders struct{ Local, Roaming, Desktop, Favorites string }

// Find says which browsers have bookmarks here, by the files being there. It opens none of them.
func Find(f Folders) (l []Source) {
	found := func(name string, patterns ...string) {
		var files []string
		for _, p := range patterns {
			m, _ := filepath.Glob(p)
			for _, x := range m {
				if i, err := os.Lstat(x); err == nil && i.Mode().IsRegular() {
					files = append(files, x)
				}
			}
		}
		if len(files) > 0 {
			l = append(l, Source{name, files})
		}
	}
	chromium := func(name, root string) {
		if root != "" {
			found(name, filepath.Join(root, "Default", "Bookmarks"), filepath.Join(root, "Profile *", "Bookmarks"))
		}
	}
	if f.Local != "" {
		chromium("Chrome", filepath.Join(f.Local, "Google", "Chrome", "User Data"))
		chromium("Edge", filepath.Join(f.Local, "Microsoft", "Edge", "User Data"))
		chromium("Brave", filepath.Join(f.Local, "BraveSoftware", "Brave-Browser", "User Data"))
		chromium("Vivaldi", filepath.Join(f.Local, "Vivaldi", "User Data"))
	}
	if f.Roaming != "" {
		found("Opera", filepath.Join(f.Roaming, "Opera Software", "Opera Stable", "Bookmarks"), filepath.Join(f.Roaming, "Opera Software", "Opera Stable", "Default", "Bookmarks"))
	}
	if f.Desktop != "" {
		found("Web shortcuts on the desktop", filepath.Join(f.Desktop, "*.url"))
	}
	if f.Favorites != "" {
		var files []string
		filepath.WalkDir(f.Favorites, func(p string, d fs.DirEntry, err error) error {
			if err == nil && d.Type().IsRegular() && strings.EqualFold(filepath.Ext(p), ".url") && len(files) < 2000 {
				files = append(files, p)
			}
			return nil
		})
		if len(files) > 0 {
			l = append(l, Source{"Windows favourites", files})
		}
	}
	return l
}

// Gather reads the files and gives each address once, leaving out those the person has already.
func Gather(files []string, have func(string) bool) (l []Link, unread []string) {
	var seen []string
	for _, f := range files {
		got, err := Bookmarks(f)
		if err != nil {
			unread = append(unread, filepath.Base(f))
			continue
		}
		for _, x := range got {
			if !slices.Contains(seen, x.URL) && !have(x.URL) {
				seen = append(seen, x.URL)
				l = append(l, x)
			}
		}
	}
	return l, unread
}
