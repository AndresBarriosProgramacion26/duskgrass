package me

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"path"
	"regexp"
	"slices"
	"strings"
)

/* The knowledge base as the map draws it: topics, notes and the links between them. It names notes but holds none of
   their text, and no AI is used. Pages are read through the same memory as everything else, so only changed files are
   read again. */

type Topic struct {
	ID    string `json:"id"` // the folder
	Title string `json:"title"`
	Notes int    `json:"notes"`
}

type Note struct {
	ID      string `json:"id"` // folder/name
	Title   string `json:"title"`
	Topic   string `json:"topic"`
	Checked bool   `json:"checked"`
	Updated string `json:"updated"`
}

type Graph struct {
	Rev    string   `json:"rev"` // another one whenever anything below is different
	Topics []Topic  `json:"topics"`
	Notes  []Note   `json:"notes"`
	Links  [][2]int `json:"links"` // two places in Notes, each pair once
}

// [[folder/name]], [[name|shown]] and [shown](../folder/name.md)
var linked = regexp.MustCompile(`\[\[([^\]\n|#]+)[^\]\n]*\]\]|\]\(([^)\s#]+\.md)(?:#[^)\s]*)?\)`)

// linksIn gives what a page of this folder points to, as folder/name or as a bare name, in small letters.
func linksIn(folder, text string) (l []string) {
	for _, m := range linked.FindAllStringSubmatch(text, -1) {
		to := strings.TrimSpace(m[1])
		if m[2] != "" {
			if strings.Contains(m[2], ":") { // a page on the web
				continue
			}
			to = path.Join(folder, m[2])
		}
		to = strings.ToLower(strings.TrimSuffix(to, ".md"))
		if to != "" && !slices.Contains(l, to) {
			l = append(l, to)
		}
	}
	return l
}

// Map draws the whole knowledge base.
func Map(root string) Graph {
	g := Graph{Topics: []Topic{}, Notes: []Note{}, Links: [][2]int{}}
	folders := Folders(root)
	pages := pagesIn(root, folders)
	slices.SortFunc(pages, func(a, b Page) int { return strings.Compare(a.ID, b.ID) })
	at, named := map[string]int{}, map[string]int{} // a bare name points somewhere only if one note has it
	for i, p := range pages {
		id := strings.ToLower(p.ID)
		at[id] = i
		name := path.Base(id)
		if _, twice := named[name]; twice {
			named[name] = -1
		} else {
			named[name] = i
		}
	}
	count, seen := map[string]int{}, map[[2]int]bool{}
	for i, p := range pages {
		topic, _, _ := strings.Cut(p.ID, "/")
		count[topic]++
		g.Notes = append(g.Notes, Note{p.ID, p.Title, topic, p.Status == "verified", p.Updated})
		for _, to := range p.links {
			j, ok := at[to]
			if !ok && !strings.Contains(to, "/") {
				j, ok = named[to]
			}
			pair := [2]int{min(i, j), max(i, j)}
			if ok && j >= 0 && j != i && !seen[pair] {
				seen[pair] = true
				g.Links = append(g.Links, pair)
			}
		}
	}
	for _, f := range folders {
		g.Topics = append(g.Topics, Topic{f, strings.ToUpper(f[:1]) + f[1:], count[f]})
	}
	if len(folders) > 0 {
		b, _ := json.Marshal(g)
		sum := sha256.Sum256(b)
		g.Rev = hex.EncodeToString(sum[:8])
	}
	return g
}
