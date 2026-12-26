package names

import (
	"bytes"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

/* The ways a name is found when it does not have the words as they were typed: written together or apart ("pricelist"),
   one for many ("invoices"), by another word or a short form ("cv" for a résumé), without accents, by the kind of file
   ("garden spreadsheet"), by a month however the date is written, by the folder it is in, and last by a slip of the
   fingers. Small words such as "the" and "for" are passed over. At least one word has to be found in the file's
   own name, so a folder's name alone does not list all that is in it. */

const mostWords = 16

type word struct {
	text  []byte
	ways  [][]byte // the word, and one of it when it says many
	also  [][]byte // other words and short forms for the same thing; they count only where a word of the name begins
	kinds []string // endings it stands for
	month int      // 3 for march
}

// What people call a file by its ending.
var kinds = map[string]string{
	"photo": pictures, "picture": pictures, "image": pictures, "pic": pictures, "snap": pictures,
	"video": films, "movie": films, "vid": films, "clip": films, "film": films,
	"spreadsheet": sheets, "sheet": sheets, "excel": sheets,
	"document": "docx doc odt pdf rtf", "doc": "docx doc odt pdf rtf", "word": "docx doc", "text": "txt md",
	"presentation": decks, "slide": decks, "slides": decks, "deck": decks, "powerpoint": decks,
	"song": sounds, "music": sounds, "audio": sounds, "track": sounds, "recording": "mp3 m4a wav ogg mp4",
	"installer": "exe msi", "program": "exe msi", "app": "exe msi apk",
	"archive": packed, "zipped": packed, "compressed": packed,
	"script": "ps1 py js sh bat cmd", "code": "go py js ts rs c cpp cs java", "webpage": "html htm",
	"drawing": "dwg dxf svg", "font": "ttf otf woff woff2", "ebook": "epub mobi azw3", "database": "db sqlite mdb accdb",
}

const (
	pictures = "jpg jpeg png heic webp gif bmp tif tiff"
	films    = "mp4 mkv mov avi webm"
	sheets   = "xlsx xls csv ods"
	decks    = "pptx ppt odp"
	sounds   = "mp3 flac m4a wav ogg"
	packed   = "zip 7z rar gz tar"
)

// Words that stand for one another in the names of files, short forms among them. Each line is one thing.
var alike = []string{
	"invoice bill inv", "receipt rcpt", "quotation quote estimate", "contract agreement", "resume cv curriculumvitae biodata",
	"manual handbook guide instructions", "catalogue catalog brochure", "warranty guarantee", "licence license permit",
	"certificate cert", "statement stmt", "report rpt", "minutes mins", "meeting mtg", "payslip salaryslip paystub",
	"schedule timetable rota roster", "screenshot screencapture screengrab", "photo picture pic image img snap",
	"video vid movie clip", "presentation slides deck", "application appln", "account acct", "address addr",
	"reference ref", "quantity qty", "purchaseorder po", "deliverynote dn", "birthday bday", "appointment appt",
	"government govt", "department dept", "management mgmt", "information info", "specification spec", "configuration config",
	"backup bkp", "number num", "summary overview", "letter correspondence", "policy cover", "pricelist rates tariff",
}

var small = strings.Fields("a an the my our your his her their of for from to in on at by with about and or that this these those " +
	"is are was were be i me we it one some find show open get give where please need want file files " +
	"did do have had save saved sent made wrote called named latest newest recent")

// telling leaves out the words that say nothing about a name, unless there is nothing else.
func telling(words []word) []word {
	out := slices.DeleteFunc(slices.Clone(words), func(w word) bool { return slices.Contains(small, string(w.text)) })
	if len(out) == 0 {
		return words
	}
	return out
}

var months = []string{"january", "february", "march", "april", "may", "june", "july", "august", "september", "october", "november", "december"}

// Singular gives what one of them is called, when the word looks like it says many.
func Singular(w string) []string {
	switch n := len(w); {
	case n < 4 || !strings.HasSuffix(w, "s") || strings.HasSuffix(w, "ss"):
		return nil
	case strings.HasSuffix(w, "ies"):
		return []string{w[:n-3] + "y"}
	case strings.HasSuffix(w, "xes") || strings.HasSuffix(w, "ches") || strings.HasSuffix(w, "shes"):
		return []string{w[:n-2]}
	default:
		return []string{w[:n-1]}
	}
}

const accented = "àáâãäåāăąçćĉċčďđèéêëēĕėęěĝğġģĥħìíîïĩīĭįıĵķĺļľŀłñńņňòóôõöøōŏőŕŗřśŝşšţťŧùúûüũūŭůűųŵýÿŷźżž"
const plain = "aaaaaaaaacccccddeeeeeeeeegggghhiiiiiiiiijklllllnnnnooooooooorrrsssstttuuuuuuuuuuwyyyzzz"

// Plain takes the accent off a small letter.
func Plain(r rune) rune {
	if r >= 'à' && r <= 'ž' {
		at := 0
		for _, a := range accented {
			if a == r {
				return rune(plain[at])
			}
			at++
		}
	}
	if r >= 0x300 && r <= 0x36f { // an accent written after its letter
		return -1
	}
	return r
}

func asked(q string) (out []word) {
	for _, t := range strings.Fields(strings.Map(Plain, strings.ToLower(q))) {
		w := word{text: []byte(t), ways: [][]byte{[]byte(t)}}
		one := t
		for _, s := range Singular(t) {
			w.ways, one = append(w.ways, []byte(s)), s
		}
		if k := kinds[one]; k != "" {
			w.kinds = strings.Fields(k)
		}
		for _, line := range alike {
			if l := strings.Fields(line); slices.Contains(l, one) || slices.Contains(l, t) {
				for _, other := range l {
					if other != one && other != t {
						w.also = append(w.also, []byte(other))
					}
				}
			}
		}
		if m := slices.IndexFunc(months, func(m string) bool {
			return t == m || len(t) == 3 && strings.HasPrefix(m, t) || t == "sept" && m == "september"
		}); m >= 0 {
			w.month = m + 1
			w.also = append(w.also, []byte(months[m][:3]))
			if m == 8 {
				w.also = append(w.also, []byte("sept"))
			}
		}
		out = append(out, w)
	}
	return out
}

func apart(r byte) bool { return r == ' ' || r == '_' || r == '-' || r == '.' }

func digit(c byte) bool { return c >= '0' && c <= '9' }

// begun says whether a word of the name begins with other; a short one has to be that whole word.
func begun(name, other []byte) bool {
	for from := 0; ; {
		i := bytes.Index(name[from:], other)
		if i < 0 {
			return false
		}
		a, b := from+i, from+i+len(other)
		starts := a == 0 || apart(name[a-1]) || name[a-1] == '(' || name[a-1] == '['
		ends := b == len(name) || apart(name[b]) || name[b] == ')' || name[b] == ']' || digit(name[b])
		if starts && (len(other) > 3 || ends) {
			return true
		}
		from = a + 1
	}
}

// dated says whether a date in name is in this month: 2026-03, 03.2026, 15-03-2026, 202603, 20260315 or 15032026.
func dated(name []byte, month int) bool {
	var runs [3]struct{ n, v, end int } // the last three runs of digits, each a separator apart
	for i := 0; i < len(name); {
		if !digit(name[i]) {
			i++
			continue
		}
		from, v := i, 0
		for ; i < len(name) && digit(name[i]); i++ {
			v = v*10 + int(name[i]-'0')
		}
		n := i - from
		if from == 0 || from-1 != runs[2].end || !apart(name[from-1]) {
			clear(runs[:])
		}
		runs[0], runs[1] = runs[1], runs[2]
		runs[2].n, runs[2].v, runs[2].end = n, v, i
		year := func(n, v int) bool { return n == 4 && v >= 1990 && v < 2100 }
		prev := runs[1]
		switch {
		case (n == 1 || n == 2) && v == month && year(prev.n, prev.v): // 2026-03
			return true
		case year(n, v) && (prev.n == 1 || prev.n == 2) && prev.v == month: // 03.2026 and 15-03-2026
			return true
		case n == 6 && year(4, v/100) && v%100 == month, n == 8 && year(4, v/10000) && v/100%100 == month: // 202603, 20260315
			return true
		case n == 8 && year(4, v%10000) && v/10000%100 == month: // 15032026
			return true
		}
	}
	return false
}

// inName says whether the word is in a name, as typed or written another way. A long word may also be in closed, the name
// with nothing between its words, which is only made when it is needed.
func (w *word) inName(name []byte, closed *[]byte) bool {
	for _, way := range w.ways {
		if bytes.Contains(name, way) {
			return true
		}
	}
	for _, way := range w.ways {
		if len(way) >= 5 {
			if len(*closed) == 0 {
				*closed = closeUp(*closed, name)
			}
			if bytes.Contains(*closed, way) {
				return true
			}
		}
	}
	return w.month != 0 && dated(name, w.month)
}

// otherName says whether the name calls it something else.
func (w *word) otherName(name []byte) bool {
	return slices.ContainsFunc(w.also, func(other []byte) bool { return begun(name, other) })
}

func (w *word) ending(name []byte) bool {
	dot := bytes.LastIndexByte(name, '.')
	return dot >= 0 && slices.Contains(w.kinds, string(name[dot+1:]))
}

func closeUp(into, name []byte) []byte {
	into = into[:0]
	for _, c := range name {
		if !apart(c) {
			into = append(into, c)
		}
	}
	return into
}

// The files are looked through by a few workers, but never by every processor: a game may be running.
const workers, share = 4, 50000

// wider adds the names that exact did not find. A folder stands before what is in it in the list, so going through the
// folders once, in order, gives for each the words that it or a folder above it has. Then the files are looked through.
func (l *list) wider(words []word, slips bool, found *best) {
	above := make([]uint16, len(l.all))
	var s scratch
	for i := range l.all {
		if l.all[i].folder {
			l.look(int32(i), words, slips, above, found, &s)
		}
	}
	n := min(workers, runtime.NumCPU(), len(l.all)/share+1)
	parts, each := make([]best, n), (len(l.all)+n-1)/n
	var all sync.WaitGroup
	for p := range parts {
		parts[p].n = found.n
		all.Go(func() {
			var s scratch
			for i := p * each; i < min((p+1)*each, len(l.all)); i++ {
				if !l.all[i].folder {
					l.look(int32(i), words, slips, above, &parts[p], &s)
				}
			}
		})
	}
	all.Wait()
	for _, p := range parts {
		for _, h := range p.hits {
			found.add(h)
		}
	}
}

// scratch is memory one worker uses again and again.
type scratch struct {
	closed []byte
	row    []int
}

func (l *list) look(i int32, words []word, slips bool, above []uint16, found *best, s *scratch) {
	e := &l.all[i]
	name := l.compared(i)
	if e.in < 0 {
		name = []byte(filepath.Base(string(name))) // where the search starts, its own name only
	}
	s.closed = s.closed[:0]
	var own, has uint16 // words found in the name itself, and in it by its ending too
	all, typed := uint16(1<<len(words)-1), true
	other := false
	for n := range words {
		w, bit := &words[n], uint16(1)<<n
		if w.inName(name, &s.closed) {
			own |= bit
		} else if w.otherName(name) {
			own |= bit
			other = true
		} else if w.ending(name) {
			has |= bit
		}
		typed = typed && bytes.Contains(name, w.text)
	}
	var up uint16
	if e.in >= 0 {
		up = above[e.in]
	}
	if e.folder {
		above[i] = up | own
	}
	if e.in < 0 || typed { // exact has it already
		return
	}
	has |= own
	rank := written
	if other {
		rank = otherWord
	}
	if has != all && has|up == all {
		rank = folder
	}
	if has|up != all {
		if !slips {
			return
		}
		for n := range words {
			if bit := uint16(1) << n; (has|up)&bit == 0 {
				if !words[n].slipped(name, s) {
					return
				}
				own |= bit
			}
		}
		rank = near
	}
	if own != 0 || has != 0 && up&all&^has != 0 { // or "garden spreadsheet": the kind of file, in that folder
		found.add(hit{l, i, rank})
	}
}

// slips is how many mistyped letters a word of this length is allowed. Short words and numbers get none.
func (w *word) slips() int {
	n := utf8.RuneCount(w.text)
	if n < 4 || bytes.ContainsFunc(w.text, unicode.IsDigit) {
		return 0
	}
	return 1 + n/9
}

func slippable(words []word) bool {
	return slices.ContainsFunc(words, func(w word) bool { return w.slips() > 0 })
}

// slipped says whether the asked word is in the name with a letter or two missed, added, changed or swapped. A word of
// six letters or more may stand anywhere, also inside words written together; a shorter one has to be a word of its own.
func (w *word) slipped(name []byte, s *scratch) bool {
	most := w.slips()
	if most == 0 {
		return false
	}
	q := w.text
	if len(q) >= 6 {
		s.closed = closeUp(s.closed, name)
		missing := 0 // letters of the word that the name does not have at all: quick to count, and most names end here
		for _, c := range q {
			if bytes.IndexByte(s.closed, c) < 0 {
				missing++
			}
		}
		return missing <= most && distance(q, s.closed, true, &s.row) <= most
	}
	for len(name) > 0 {
		end := 0
		for end < len(name) && !apart(name[end]) && name[end] != '(' && name[end] != ')' {
			end++
		}
		t := name[:end]
		name = name[min(end+1, len(name)):]
		// a slip in the very first letter is rare, and asking for it to fit keeps short words from finding anything
		if len(t) < len(q)-most || len(t) > len(q)+most || len(t) < 2 || t[0] != q[0] && t[1] != q[0] && t[0] != q[1] {
			continue
		}
		if distance(q, t, false, &s.row) <= most {
			return true
		}
	}
	return false
}

// distance counts the letters to change to get from a to b, two swapped letters counting as one. With anywhere, a may be
// any stretch of b.
func distance(a, b []byte, anywhere bool, row *[]int) int {
	w := len(b) + 1
	if cap(*row) < 3*w {
		*row = make([]int, 3*w+64)
	}
	r := (*row)[:3*w]
	two, one, now := r[:w], r[w:2*w], r[2*w:]
	for j := range one {
		if one[j] = j; anywhere {
			one[j] = 0
		}
	}
	for i := 1; i <= len(a); i++ {
		now[0] = i
		for j := 1; j < w; j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			now[j] = min(one[j]+1, now[j-1]+1, one[j-1]+cost)
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				now[j] = min(now[j], two[j-2]+1)
			}
		}
		two, one, now = one, now, two
	}
	if anywhere {
		return slices.Min(one)
	}
	return one[w-1]
}
