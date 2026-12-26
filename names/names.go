// Package names looks for files by name. It keeps names in memory for a while, never on disk, and reads nothing inside a file.
// The person's own folders are read first. Whole drives are read only when they are asked for, and are shown as they come in.
package names

import (
	"bytes"
	"cmp"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

type File struct {
	Name   string `json:"name"`
	Dir    string `json:"dir"`
	Folder bool   `json:"folder,omitempty"`
	Time   int64  `json:"time"`
	Near   bool   `json:"near,omitempty"` // found only by allowing for a mistyped letter
}

const (
	most     = 150000           // names in the person's own folders
	mostWide = 1500000          // and on one drive
	fresh    = time.Minute      // then the names are read again, beside the search
	idle     = 15 * time.Minute // without a search, they are forgotten
	first    = 1200 * time.Millisecond
	left     = time.Minute // a drive nobody waits for any more is not read to its end
)

// list holds names closely packed, because a drive can have a million of them: all names after one another in one piece of
// memory, and for each its place there and the folder it is in. A list that is still growing can be searched: what a copy
// of it holds is never changed again.
type list struct {
	text, low []byte // low is text in small letters, letter for letter in the same place
	all       []entry
}

type entry struct {
	at     uint32 // where its name begins; it ends where the next begins
	in     int32  // the folder it is in, -1 for a place to start from
	when   uint32 // seconds
	folder bool
	odd    bool // its name has letters beyond the plain ones, so accents may have to be taken off
}

func (l *list) add(name string, in int32, when int64, folder bool) int32 {
	small := strings.ToLower(name)
	if len(small) != len(name) {
		small = name // a few letters change their length; such a name is found as it is written
	}
	odd := strings.IndexFunc(small, func(r rune) bool { return r >= utf8.RuneSelf }) >= 0
	l.all = append(l.all, entry{uint32(len(l.text)), in, uint32(min(max(when, 0), 1<<32-1)), folder, odd})
	l.text, l.low = append(l.text, name...), append(l.low, small...)
	return int32(len(l.all) - 1)
}

func (l *list) span(i int32) (int, int) {
	end := len(l.text)
	if int(i)+1 < len(l.all) {
		end = int(l.all[i+1].at)
	}
	return int(l.all[i].at), end
}

// compared is the name as it is compared: small letters without accents.
func (l *list) compared(i int32) []byte {
	a, b := l.span(i)
	if l.all[i].odd {
		return bytes.Map(Plain, l.low[a:b])
	}
	return l.low[a:b]
}

func (l *list) path(i int32) string {
	a, b := l.span(i)
	if l.all[i].in < 0 {
		return string(l.text[a:b])
	}
	return filepath.Join(l.path(l.all[i].in), string(l.text[a:b]))
}

func (l *list) file(i int32) File {
	a, b := l.span(i)
	return File{Name: string(l.text[a:b]), Dir: l.path(l.all[i].in), Folder: l.all[i].folder, Time: int64(l.all[i].when) * 1000}
}

// Finder is safe to use from several goroutines.
type Finder struct {
	mu      sync.Mutex
	list    *list
	at      time.Time
	used    time.Time
	reading bool
	ready   chan struct{}

	wide        []*list // one for each drive, as far as it is read
	wideAt      time.Time
	wideUsed    time.Time
	wideReading int

	lately  []string // new since the program looked, newest last
	watched map[string]bool
}

func skip(name string) bool {
	switch strings.ToLower(name) {
	case "node_modules", "__pycache__", "appdata", "$recycle.bin", "system volume information", "venv", "site-packages":
		return true
	}
	return strings.HasPrefix(name, ".")
}

// skipWide is for whole drives: Windows and the insides of programs and games are not the person's files.
func skipWide(name string, top bool) bool {
	if skip(name) {
		return true
	}
	switch strings.ToLower(name) {
	case "windows", "program files", "program files (x86)", "programdata", "recovery", "$winreagent", "$sysreset", "perflogs", "msocache":
		return top
	case "steamapps", "wpsystem", "windowsapps":
		return true
	}
	return strings.HasPrefix(name, "$")
}

func key(p string) string {
	return strings.ToLower(strings.TrimSuffix(filepath.Clean(p), string(filepath.Separator)))
}

func inside(p, root string) bool {
	return p == root || strings.HasPrefix(p, root+string(filepath.Separator))
}

// outer keeps the roots that are not inside another one.
func outer(roots []string) (out []string) {
	roots = slices.Clone(roots)
	slices.SortStableFunc(roots, func(a, b string) int { return len(filepath.Clean(a)) - len(filepath.Clean(b)) })
	for _, r := range roots {
		if !slices.ContainsFunc(out, func(d string) bool { return inside(key(r), key(d)) }) {
			out = append(out, filepath.Clean(r))
		}
	}
	return out
}

// read adds everything below root. not says what to leave out, step is told now and then how far it is and can end it.
func (l *list) read(root string, limit int, not func(path, name string, top bool) bool, step func() bool) bool {
	type dir struct {
		path string
		i    int32
	}
	todo := []dir{{root, l.add(root, -1, 0, true)}}
	for last := 0; len(todo) > 0; {
		d := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		f, err := os.Open(d.path)
		if err != nil {
			continue
		}
		items, _ := f.ReadDir(-1)
		f.Close()
		for _, x := range items {
			if len(l.all) >= limit || len(l.text) > 1<<31 {
				return true
			}
			folder := x.IsDir()
			if !folder && !x.Type().IsRegular() {
				continue // links are not followed
			}
			p := filepath.Join(d.path, x.Name())
			if not(p, x.Name(), d.i == 0) {
				continue
			}
			when := int64(0)
			if i, err := x.Info(); err == nil {
				when = i.ModTime().Unix()
			}
			if i := l.add(x.Name(), d.i, when, folder); folder {
				todo = append(todo, dir{p, i})
			}
		}
		if len(l.all)-last > 20000 {
			last = len(l.all)
			if step != nil && !step() {
				return false
			}
		}
	}
	return true
}

func read(roots []string) *list {
	l := &list{}
	for _, r := range outer(roots) {
		l.read(r, most, func(_, name string, _ bool) bool { return skip(name) }, nil)
	}
	return l
}

// Search gives the best names for q. The first search waits a moment for the names; whole says whether all of them were there.
func (f *Finder) Search(roots []string, q string, n int) (out []File, whole bool) {
	l := f.near(roots)
	if l == nil {
		return []File{}, false
	}
	return once(match([]*list{f.recent(), l}, q, n)), true
}

func (f *Finder) near(roots []string) *list {
	f.watching(roots)
	f.mu.Lock()
	f.used = time.Now()
	if !f.reading && time.Since(f.at) > fresh {
		f.reading, f.ready = true, make(chan struct{})
		go func() {
			l := read(roots)
			f.mu.Lock()
			f.list, f.at, f.reading = l, time.Now(), false
			close(f.ready)
			f.mu.Unlock()
			time.AfterFunc(idle, f.forget)
		}()
	}
	wait := f.ready
	empty := f.list == nil
	f.mu.Unlock()
	if empty && wait != nil {
		select {
		case <-wait:
		case <-time.After(first):
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.list
}

// Everywhere is Search over whole drives as well. It answers with what it has so far; whole says whether that was all.
func (f *Finder) Everywhere(roots, drives []string, q string, n int) (out []File, whole bool) {
	l := f.near(roots)
	lists, whole := f.far(roots, drives)
	return once(match(append([]*list{f.recent()}, append(lists, l)...), q, n)), whole && l != nil
}

// Own gives every file in the person's own folders that is wanted, the newest first.
func (f *Finder) Own(roots []string, want func(name string) bool) (out []File, whole bool) {
	l := f.near(roots)
	if l == nil {
		return nil, false
	}
	return wanted([]*list{l}, want), true
}

// Drives gives those on whole drives, once all of them are read. What Own gives is not among them.
func (f *Finder) Drives(roots, drives []string, want func(name string) bool) (out []File, whole bool) {
	f.near(roots)
	lists, whole := f.far(roots, drives)
	if !whole {
		return nil, false
	}
	return wanted(lists, want), true
}

func wanted(lists []*list, want func(name string) bool) (out []File) {
	for _, l := range lists {
		if l == nil {
			continue
		}
		for i := range l.all {
			if a, b := l.span(int32(i)); l.all[i].in >= 0 && !l.all[i].folder && want(string(l.text[a:b])) {
				out = append(out, l.file(int32(i)))
			}
		}
	}
	slices.SortStableFunc(out, func(a, b File) int { return cmp.Compare(b.Time, a.Time) })
	return out
}

// far gives the names on whole drives as far as they are read, and begins to read them when they are not there.
func (f *Finder) far(roots, drives []string) (lists []*list, whole bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.wideUsed = time.Now()
	if f.wideReading == 0 && time.Since(f.wideAt) > idle {
		own := []string{}
		for _, r := range outer(roots) {
			own = append(own, key(r))
		}
		drives = outer(drives)
		was := f.wide
		f.wideAt, f.wideReading, f.wide = time.Now(), len(drives), make([]*list, len(drives))
		copy(f.wide, was)
		for i, d := range drives {
			go f.readDrive(i, d, own)
		}
	}
	return slices.Clone(f.wide), f.wideReading == 0
}

func (f *Finder) readDrive(at int, root string, own []string) {
	l := &list{}
	show := func() bool {
		c := *l
		f.mu.Lock()
		defer f.mu.Unlock()
		f.wide[at] = &c
		return time.Since(f.wideUsed) < left
	}
	done := l.read(root, mostWide, func(p, name string, top bool) bool {
		return skipWide(name, top) || slices.Contains(own, key(p)) // the person's own folders are in the other list
	}, show)
	show()
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.wideReading--; !done {
		f.wideAt = time.Time{} // the next search begins again
	}
	if f.wideReading == 0 {
		time.AfterFunc(idle, f.forgetWide)
	}
}

func (f *Finder) forget() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if left := idle - time.Since(f.used); left > 0 {
		time.AfterFunc(left, f.forget)
		return
	}
	f.list, f.at = nil, time.Time{}
}

func (f *Finder) forgetWide() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.wideReading > 0 {
		return // it is being read again, and that ends with its own forgetting
	}
	if left := idle - time.Since(f.wideUsed); left > 0 {
		time.AfterFunc(left, f.forgetWide)
		return
	}
	f.wide, f.wideAt = nil, time.Time{}
}

// match gives the best n names for q. Every word has to be somewhere in the name. When that does not fill the list it
// looks more widely (see loose.go), and when nothing at all is found it allows for a slip of the fingers.
func match(lists []*list, q string, n int) []File {
	out := []File{}
	words := asked(q)
	if len(words) == 0 {
		return out
	}
	found := best{n: n}
	all := func() {
		for _, l := range lists {
			if l != nil {
				l.exact(words, &found)
			}
		}
	}
	all()
	// said the way one speaks, "the invoice for acme": the small words go when no name has them all
	if less := telling(words); len(found.hits) == 0 && len(less) < len(words) {
		words = less
		all()
	}
	if len(found.hits) < n && len(words) <= mostWords {
		for _, slips := range []bool{false, true} {
			if slips && (len(found.hits) > 0 || !slippable(words)) {
				break
			}
			for _, l := range lists {
				if l != nil {
					l.wider(words, slips, &found)
				}
			}
		}
	}
	for _, h := range found.sorted() {
		f := h.l.file(h.i)
		f.Near = h.rank == near
		out = append(out, f)
	}
	return out
}

// The ranks of a name, the best first.
const (
	itself     = iota // the name without its ending is what was asked
	begins            // it begins with the first word
	wordBegins        // a word of it does
	within            // the words are somewhere in it
	written           // they are in it when written another way, or the ending is of the kind asked for
	otherWord         // one of them is there as another word for it
	folder            // one of them is the name of a folder it is in
	near              // one of them is a slip away
)

type hit struct {
	l    *list
	i    int32
	rank int
}

func better(a, b hit) int {
	if a.rank != b.rank {
		return a.rank - b.rank
	}
	if x, y := a.l.all[a.i].when, b.l.all[b.i].when; x != y {
		if x > y {
			return -1
		}
		return 1
	}
	a1, a2 := a.l.span(a.i)
	b1, b2 := b.l.span(b.i)
	return bytes.Compare(a.l.low[a1:a2], b.l.low[b1:b2])
}

type best struct {
	n    int
	hits []hit
}

func (b *best) add(h hit) {
	b.hits = append(b.hits, h)
	if len(b.hits) > 20*b.n+1000 { // one letter finds nearly everything: keep the best and go on
		slices.SortFunc(b.hits, better)
		b.hits = b.hits[:b.n]
	}
}

func (b *best) sorted() []hit {
	slices.SortFunc(b.hits, better)
	return b.hits[:min(b.n, len(b.hits))]
}

// exact finds the names that have every word as it was typed.
func (l *list) exact(words []word, found *best) {
	whole := words[0].text
	for _, w := range words[1:] {
		whole = append(append(slices.Clip(whole), ' '), w.text...)
	}
next:
	for i := range l.all {
		if l.all[i].in < 0 {
			continue
		}
		name := l.compared(int32(i))
		for _, w := range words {
			if !bytes.Contains(name, w.text) {
				continue next
			}
		}
		rank, at := within, bytes.Index(name, words[0].text)
		if dot := bytes.LastIndexByte(name, '.'); bytes.Equal(name, whole) || dot > 0 && bytes.Equal(name[:dot], whole) {
			rank = itself
		} else if at == 0 {
			rank = begins
		} else if r, _ := utf8.DecodeLastRune(name[:at]); strings.ContainsRune(" -_.([", r) {
			rank = wordBegins
		}
		found.add(hit{l, int32(i), rank})
	}
}
