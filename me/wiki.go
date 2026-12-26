package me

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

/* The whole knowledge base, for its own page. An area card still reads only the folders its profile names.
   A folder belongs to it when it has a hub page. */

// apartFromWiki are folders the page never reads: unchecked copies, records of the tools and what is not filed yet.
var apartFromWiki = []string{"imported", "log", "lint", "private", "archive", "inbox"}

// Folders of the knowledge base that the page reads.
func Folders(root string) (l []string) {
	if root == "" {
		return nil
	}
	entries, _ := os.ReadDir(root)
	for _, e := range entries {
		if e.IsDir() && inWiki(e.Name()) {
			if _, err := os.Stat(filepath.Join(root, e.Name(), "_hub.md")); err == nil {
				l = append(l, e.Name())
			}
		}
	}
	return l
}

func inWiki(folder string) bool {
	return plainName.MatchString(folder) && !slices.Contains(apartFromWiki, strings.ToLower(folder))
}

// Wiki are all pages of those folders, newest first.
func Wiki(root string) []Page { return pagesIn(root, Folders(root)) }

// OpenWiki gives one page of them.
func OpenWiki(root, id string) *Page {
	folder, name, ok := strings.Cut(id, "/")
	if !ok || !slices.Contains(Folders(root), folder) || !plainName.MatchString(name) || name == "_hub" {
		return nil
	}
	p, err := read(root, folder, name)
	if err != nil {
		return nil
	}
	return p
}

// Finding is one heading of the latest check with what it lists.
type Finding struct {
	Title string   `json:"title"`
	Lines []string `json:"lines"`
}

// Upkeep is what waits to be tidied.
type Upkeep struct {
	Imported int       `json:"imported"` // old pages that were never checked
	Inbox    int       `json:"inbox"`    // lines waiting to be filed
	Findings []Finding `json:"findings"` // from the latest automatic check
}

func small64(path string) string {
	i, err := os.Lstat(path)
	if err != nil || !i.Mode().IsRegular() || i.Size() > largestPage {
		return ""
	}
	b, _ := os.ReadFile(path)
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}

// ToTidy only reads names, the check's report and the inbox.
func ToTidy(root string) Upkeep {
	u := Upkeep{Findings: []Finding{}}
	if root == "" {
		return u
	}
	filepath.WalkDir(filepath.Join(root, "imported"), func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if d.Name() == "retired" {
				return filepath.SkipDir
			}
		} else if strings.HasSuffix(d.Name(), ".md") && d.Name() != "_hub.md" {
			u.Imported++
		}
		return nil
	})
	for _, l := range strings.Split(small64(filepath.Join(root, "inbox.md")), "\n") {
		if t := strings.TrimSpace(l); strings.HasPrefix(t, "- ") || strings.HasPrefix(t, "* ") {
			u.Inbox++
		}
	}
	title := ""
	for _, l := range strings.Split(small64(filepath.Join(root, "lint", "latest.md")), "\n") {
		if h, ok := strings.CutPrefix(l, "## "); ok {
			title, _, _ = strings.Cut(h, " (")
			continue
		}
		item, ok := strings.CutPrefix(strings.TrimSpace(l), "- ")
		if !ok || title == "" || item == "none" {
			continue
		}
		if n := len(u.Findings); n == 0 || u.Findings[n-1].Title != title {
			u.Findings = append(u.Findings, Finding{Title: title, Lines: []string{}})
		}
		f := &u.Findings[len(u.Findings)-1]
		if len(f.Lines) < 20 {
			f.Lines = append(f.Lines, item)
		}
	}
	return u
}
