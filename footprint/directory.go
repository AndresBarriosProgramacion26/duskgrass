package footprint

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"strings"
	"sync"
)

//go:embed directory.json.gz
var packed []byte

// Entry is what is known about leaving one site. The lists it comes from are in LICENSES.md.
type Entry struct {
	Name    string `json:"n"`
	Page    string `json:"u"` // where the account is closed
	Hard    string `json:"h"` // easy, medium, hard, limited or impossible
	Mail    string `json:"m"` // where to write to close it
	Privacy string `json:"p"` // where to write about one's data
}

var directory = sync.OnceValue(func() map[string]Entry {
	m := map[string]Entry{}
	if z, err := gzip.NewReader(bytes.NewReader(packed)); err == nil {
		json.NewDecoder(z).Decode(&m)
	}
	return m
})

// Lookup finds a site, or the one it is part of: mail.example.com is looked for as itself and then as example.com.
func Lookup(site string) (Entry, bool) {
	for strings.Contains(site, ".") {
		if e, ok := directory()[site]; ok {
			return e, true
		}
		_, site, _ = strings.Cut(site, ".")
	}
	return Entry{}, false
}
