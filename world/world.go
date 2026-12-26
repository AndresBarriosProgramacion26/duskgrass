// Package world is the world at a glance: news, official alerts and disease outbreaks from free public feeds, each with
// who said it and when. It is pure Go, so it goes wherever Duskgrass goes.
//
// What a feed says is outside material. It is shown to the person as words and never read as an instruction, never given
// to an AI and never written into the record of this PC.
package world

import (
	"crypto/sha256"
	"encoding/hex"
	"math"
	"strings"
	"time"
)

// How much a line can be leaned on.
const (
	Official    = "official"    // an agency or authority says so, under its own name
	Report      = "report"      // a named news outlet reports it
	Unconfirmed = "unconfirmed" // gathered by a machine, from a feed the person added, or said of itself to be a claim
)

// What a line is about.
const (
	Conflict = "conflict"
	Disaster = "disaster"
	Health   = "health"
	Politics = "politics"
	News     = "news"
)

// Item is one line from one source.
type Item struct {
	ID     string    `json:"id"`
	Kind   string    `json:"kind"`
	Label  string    `json:"label"`
	Source string    `json:"source"` // the name shown
	Title  string    `json:"title"`
	Text   string    `json:"text,omitempty"`
	Link   string    `json:"link"`
	At     time.Time `json:"at"`
	Place  string    `json:"place,omitempty"`
	Lat    float64   `json:"lat,omitempty"`
	Lon    float64   `json:"lon,omitempty"`
	Placed bool      `json:"placed"`
	Named  bool      `json:"named,omitempty"` // placed by a country its words name, not by the source's own position
	Weight float64   `json:"weight"`          // 0..1, how large it is
	Also   []string  `json:"also,omitempty"`  // other sources telling the same
	source string    // the id of the source
}

func id(source, key string) string {
	s := sha256.Sum256([]byte(source + "\x00" + key))
	return source + "/" + hex.EncodeToString(s[:8])
}

// km is the distance between two places, near enough to tell whether two sources mean one quake.
func km(a, b Item) float64 {
	const r = 6371
	p1, p2 := a.Lat*math.Pi/180, b.Lat*math.Pi/180
	dp, dl := p2-p1, (b.Lon-a.Lon)*math.Pi/180
	h := math.Sin(dp/2)*math.Sin(dp/2) + math.Cos(p1)*math.Cos(p2)*math.Sin(dl/2)*math.Sin(dl/2)
	return 2 * r * math.Asin(math.Min(1, math.Sqrt(h)))
}

func clip(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	cut := string(r[:n])
	if i := strings.LastIndexByte(cut, ' '); i > n/2 {
		cut = cut[:i]
	}
	return cut + "…"
}
