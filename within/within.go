package within

import (
	"io"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"field/names"
)

// Hit is a file with the words in it, and the place around the first of them.
type Hit struct {
	names.File
	Line string `json:"line"`
}

// State is how far a search is.
type State struct {
	Files []Hit `json:"files"`
	Read  int   `json:"read"`           // files looked into
	Of    int   `json:"of"`             // of so many
	Done  bool  `json:"done"`           // nothing more will come
	More  bool  `json:"more,omitempty"` // it stopped because there were enough
}

// Opened is a file that is open for reading.
type Opened interface {
	io.ReaderAt
	io.Closer
}

// Source is what the search needs from the PC. Every part of it is asked from the search's own goroutines.
type Source struct {
	Own    func() ([]names.File, bool) // the person's folders first
	Drives func() ([]names.File, bool) // and then the rest; false while the names are still read
	Open   func(names.File) (Opened, int64, error)
	Calm   func() // makes the goroutine it is called in step aside for everything else
}

const (
	most    = 200
	readers = 2
	left    = 10 * time.Second // nobody asks any more
	keep    = 2 * time.Minute  // a finished search is given again for this long
)

// Search does one search at a time: a new one ends the one before.
type Search struct {
	mu  sync.Mutex
	now *job
}

type job struct {
	mu    sync.Mutex
	q     string
	state State
	asked time.Time
	ended time.Time
	stop  bool
}

// Ask begins a search for q, or says how far it is.
func (s *Search) Ask(q string, from Source) State {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.now != nil && s.now.q == q && s.now.good() {
		return s.now.look()
	}
	s.end()
	words := Words(q)
	if len(words) == 0 {
		return State{Files: []Hit{}, Done: true}
	}
	j := &job{q: q, asked: time.Now()}
	s.now = j
	go func() {
		j.run(words, from)
		time.AfterFunc(keep, func() { // what was found is not kept in memory either
			s.mu.Lock()
			defer s.mu.Unlock()
			if s.now == j {
				s.now = nil
			}
		})
	}()
	return j.look()
}

// End stops the search and forgets what it found.
func (s *Search) End() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.end()
}

func (s *Search) end() {
	if s.now != nil {
		s.now.mu.Lock()
		s.now.stop = true
		s.now.mu.Unlock()
		s.now = nil
	}
}

func (j *job) good() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return !j.stop && (j.ended.IsZero() || time.Since(j.ended) < keep)
}

func (j *job) look() State {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.asked = time.Now()
	st := j.state
	st.Files = append([]Hit{}, st.Files...)
	return st
}

// over also ends a search that nobody asks about any more.
func (j *job) over() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	if time.Since(j.asked) > left {
		j.stop = true
	}
	return j.stop || j.state.More
}

func (j *job) run(words [][]string, from Source) {
	for _, list := range []func() ([]names.File, bool){from.Own, from.Drives} {
		files, whole := list()
		for ; !whole && !j.over(); files, whole = list() {
			time.Sleep(300 * time.Millisecond)
		}
		if j.over() {
			break
		}
		j.mu.Lock()
		j.state.Of += len(files)
		j.mu.Unlock()
		j.through(files, words, from)
	}
	j.mu.Lock()
	j.state.Done, j.ended = true, time.Now()
	j.mu.Unlock()
}

func (j *job) through(files []names.File, words [][]string, from Source) {
	next, all := make(chan names.File), sync.WaitGroup{}
	for range readers {
		all.Go(func() {
			if from.Calm != nil {
				from.Calm()
			}
			for f := range next {
				line, ok := try(f, words, from.Open)
				j.mu.Lock()
				j.state.Read++
				if ok && len(j.state.Files) < most {
					j.state.Files = append(j.state.Files, Hit{f, line})
				} else if ok {
					j.state.More = true
				}
				j.mu.Unlock()
			}
		})
	}
	for _, f := range files {
		if j.over() {
			break
		}
		next <- f
	}
	close(next)
	all.Wait()
}

func try(f names.File, words [][]string, open func(names.File) (Opened, int64, error)) (string, bool) {
	r, size, err := open(f)
	if err != nil {
		return "", false
	}
	defer r.Close()
	s, err := Text(f.Name, r, size)
	if err != nil {
		return "", false
	}
	return Match(s, words, strings.EqualFold(ending(f.Name), ".pdf"))
}

func ending(name string) string { return name[max(0, strings.LastIndexByte(name, '.')):] }

// Words takes a question apart: every word must be in the file, and what stands in quotes stays together. A word is a
// list, because 48,250 may be written 48250 in a sheet.
func Words(q string) (out [][]string) {
	for i, part := range strings.Split(strings.ToLower(strings.NewReplacer("“", `"`, "”", `"`).Replace(q)), `"`) {
		l := strings.Fields(part)
		if i%2 == 1 && len(l) > 0 {
			l = []string{strings.Join(l, " ")}
		}
		for _, w := range l {
			w = strings.Map(names.Plain, w)
			ways := append([]string{w}, names.Singular(w)...)
			if n := strings.ReplaceAll(w, ",", ""); n != w && n != "" && strings.Trim(n, "0123456789.") == "" {
				ways = append(ways, n)
			}
			out = append(out, ways)
		}
	}
	return out
}

// Match looks for all the words in s and gives the line around the first. Letters are compared small, and any run of
// spaces and line ends counts as one space; with loose, spaces do not count at all.
func Match(s string, words [][]string, loose bool) (string, bool) {
	small, at := squeeze(s, loose)
	first := -1
	for i, ways := range words {
		found := -1
		for _, w := range ways {
			if loose {
				w, _ = squeeze(w, true)
			}
			if found = strings.Index(small, w); found >= 0 {
				break
			}
		}
		if found < 0 {
			return "", false
		}
		if i == 0 {
			first = int(at[found])
		}
	}
	return around(s, first), first >= 0
}

// squeeze gives the letters to compare, and for each of its bytes the place in s where it came from.
func squeeze(s string, loose bool) (string, []uint32) {
	out, at := make([]byte, 0, len(s)), make([]uint32, 0, len(s))
	space := true
	for i, r := range s {
		if unicode.IsSpace(r) || r == 0 {
			if !space && !loose {
				out, at = append(out, ' '), append(at, uint32(i))
			}
			space = true
			continue
		}
		space = false
		n := len(out)
		switch r { // letters that a printed page draws as one
		case 'ﬁ':
			out = append(out, "fi"...)
		case 'ﬂ':
			out = append(out, "fl"...)
		case 'ﬀ':
			out = append(out, "ff"...)
		case '’':
			out = append(out, '\'')
		default:
			if r < utf8.RuneSelf {
				if 'A' <= r && r <= 'Z' {
					r += 'a' - 'A'
				}
				out = append(out, byte(r))
			} else {
				if r = names.Plain(unicode.ToLower(r)); r >= 0 {
					out = utf8.AppendRune(out, r)
				}
			}
		}
		for ; n < len(out); n++ {
			at = append(at, uint32(i))
		}
	}
	return string(out), at
}

// around gives the words near a place, on one line.
func around(s string, at int) string {
	if at < 0 {
		return ""
	}
	a, b := max(0, at-60), min(len(s), at+160)
	for a > 0 && !utf8.RuneStart(s[a]) {
		a--
	}
	for b < len(s) && !utf8.RuneStart(s[b]) {
		b++
	}
	before, after := s[a:at], s[at:b]
	if a > 0 { // begin and end with a whole word where there is one
		if i := strings.IndexFunc(before, unicode.IsSpace); i >= 0 {
			before = before[i:]
		}
	}
	if b < len(s) {
		if i := strings.LastIndexFunc(after, unicode.IsSpace); i > 0 {
			after = after[:i]
		}
	}
	return strings.Join(strings.Fields(strings.ToValidUTF8(strings.ReplaceAll(before+after, "\x00", " "), "")), " ")
}
