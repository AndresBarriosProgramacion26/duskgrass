package threat

import (
	"slices"
	"strings"
	"time"
)

// Finding is one warning sign, as it is shown.
type Finding struct {
	ID    string    `json:"id"`
	Title string    `json:"title"`
	Why   string    `json:"why"`
	Do    string    `json:"do"` // what the person can do
	PID   uint32    `json:"pid,omitempty"`
	Start int64     `json:"-"` // with PID, so that a later program with the same number is not taken for this one
	At    time.Time `json:"at"`
}

// Found is what has been seen and not yet put away. Only the newest are kept.
type Found struct {
	list []Finding
	seen map[string]bool // what was already said, so that putting one away does not bring it back
}

const most = 30

// Add says whether it is new.
func (f *Found) Add(n Finding) bool {
	if f.seen == nil {
		f.seen = map[string]bool{}
	}
	if f.seen[n.ID] {
		return false
	}
	f.seen[n.ID] = true
	f.list = append(f.list, n)
	if len(f.list) > most {
		f.list = f.list[len(f.list)-most:]
	}
	return true
}

func (f *Found) List() []Finding { return slices.Clone(f.list) }

func (f *Found) Get(id string) (Finding, bool) {
	i := slices.IndexFunc(f.list, func(n Finding) bool { return n.ID == id })
	if i < 0 {
		return Finding{}, false
	}
	return f.list[i], true
}

// Drop puts one away.
func (f *Found) Drop(id string) {
	f.list = slices.DeleteFunc(f.list, func(n Finding) bool { return n.ID == id })
}

// Download says why a file that arrived is a warning sign, by its name alone, or "".
func Download(name string) string {
	n := strings.ToLower(name)
	parts := strings.Split(n, ".")
	if strings.ContainsRune(n, '\u202e') {
		return "Its name is written to read backwards and hide what it is"
	}
	if len(parts) < 3 {
		return ""
	}
	last, before := parts[len(parts)-1], strings.TrimSpace(parts[len(parts)-2])
	runs := []string{"exe", "scr", "com", "bat", "cmd", "js", "jse", "vbs", "vbe", "wsf", "hta", "lnk", "ps1", "msi", "pif"}
	looks := []string{"pdf", "doc", "docx", "xls", "xlsx", "jpg", "jpeg", "png", "txt", "mp3", "mp4", "zip"}
	if slices.Contains(runs, last) && slices.Contains(looks, before) {
		return "It is a program named to look like a ." + before + " file"
	}
	return ""
}
