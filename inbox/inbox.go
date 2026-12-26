// Package inbox arranges notifications so that there are fewer of them and the ones that matter come first.
//
// It only decides. Reading them from Windows, taking them off and keeping the person's choices on disk is the caller's work.
// What a notification says never decides anything: only who sent it does, so a web page can't pass itself off as Windows.
package inbox

import (
	"slices"
	"strings"
	"time"
)

// Entry is one notification.
type Entry struct {
	ID    uint32
	Key   string // the sender's identity as Windows gives it
	App   string // the sender's name
	Title string
	Text  string
	Time  int64 // milliseconds since 1970
	Opens bool
}

// Rules are the person's choices, by sender. Nothing of what a notification said is in them.
type Rules struct {
	First map[string]bool  `json:"first,omitempty"` // always at the top
	Quiet map[string]bool  `json:"quiet,omitempty"` // in the list, but not counted
	Later map[string]int64 `json:"later,omitempty"` // out of sight until then
}

// Row is what is shown as one line: everything of one sender under the same title.
type Row struct {
	IDs   []uint32 `json:"ids"`
	Title string   `json:"title"`
	Text  string   `json:"text"` // of the newest
	Time  int64    `json:"time"`
}

// Group is what one sender left.
type Group struct {
	Key      string `json:"key"`
	App      string `json:"app"`
	Security bool   `json:"security,omitempty"`
	First    bool   `json:"first,omitempty"`
	Quiet    bool   `json:"quiet,omitempty"`
	Opens    bool   `json:"opens,omitempty"`
	Rows     []Row  `json:"rows"`
}

// View is the whole arrangement.
type View struct {
	Groups   []Group `json:"groups"`
	Count    int     `json:"count"`    // rows that ask to be looked at
	Security bool    `json:"security"` // one of them is from Windows' own protection
	Away     int     `json:"away"`     // senders put off until later
}

// The senders of Windows' own protection, by the start of their identity. Other makers' virus programs are not known here.
var protectors = []string{"windows.systemtoast.securityandmaintenance", "windows.defender", "microsoft.windows.sechealthui", "microsoft.windowsdefender"}

// Security says whether the sender is Windows' own protection. Such a notification can't be quieted or put off.
func Security(key string) bool {
	k := strings.ToLower(key)
	return slices.ContainsFunc(protectors, func(p string) bool { return strings.HasPrefix(k, p) })
}

func (g Group) rank() int {
	switch {
	case g.Security:
		return 0
	case g.First:
		return 1
	case g.Quiet:
		return 3
	}
	return 2
}

// Arrange groups the list by sender, joins repeats, and puts protection first, then the person's own first ones, then the
// newest, then the quiet ones.
func Arrange(list []Entry, r Rules, now time.Time) View {
	v := View{Groups: []Group{}}
	list = slices.Clone(list)
	slices.SortStableFunc(list, func(a, b Entry) int { return int(min(1, max(-1, b.Time-a.Time))) })
	at, away := map[string]int{}, map[string]bool{}
	for _, e := range list {
		key := e.Key
		if key == "" {
			key = e.App
		}
		safe := Security(key)
		if !safe && r.Later[key] > now.UnixMilli() {
			away[key] = true
			continue
		}
		i, ok := at[key]
		if !ok {
			i, at[key] = len(v.Groups), len(v.Groups)
			v.Groups = append(v.Groups, Group{Key: key, App: e.App, Security: safe, First: !safe && r.First[key], Quiet: !safe && r.Quiet[key], Opens: e.Opens})
		}
		g := &v.Groups[i]
		// one of protection's is never folded under another: each may be a different threat
		j := -1
		if !safe && e.Title != "" {
			j = slices.IndexFunc(g.Rows, func(x Row) bool { return x.Title == e.Title })
		}
		if j < 0 {
			g.Rows = append(g.Rows, Row{IDs: []uint32{e.ID}, Title: e.Title, Text: e.Text, Time: e.Time})
		} else {
			g.Rows[j].IDs = append(g.Rows[j].IDs, e.ID)
		}
	}
	slices.SortStableFunc(v.Groups, func(a, b Group) int { return a.rank() - b.rank() })
	for _, g := range v.Groups {
		if !g.Quiet {
			v.Count += len(g.Rows)
		}
		v.Security = v.Security || g.Security
	}
	v.Away = len(away)
	return v
}

// Since counts the rows that got something new after the time given, quiet ones left out.
func (v View) Since(t int64) (n int) {
	for _, g := range v.Groups {
		for _, x := range g.Rows {
			if !g.Quiet && x.Time >= t {
				n++
			}
		}
	}
	return n
}
