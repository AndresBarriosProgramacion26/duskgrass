// Package convert makes new files from chosen ones: pictures, sound, video and documents into other kinds, and PDFs
// joined, split, turned, trimmed, shrunk or stamped. It never changes or writes over a file that is already there, and
// nothing leaves this PC.
package convert

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Op is one thing to make.
type Op struct {
	Do string // one-pdf, convert, rotate, remove-pages, take-pages, split, smaller, stamp, read, searchable, resize, lock, unlock,
	// sign, signature (keep this one) or forget-signature
	To    string // for convert, the new ending without its dot
	Pages string // such as 1-3,5 or 7-end; "" is every page
	Turn  int    // degrees clockwise
	Text  string // for stamp

	// for resize, one of these; never larger than the file is
	Percent, Width, Height int
	Long, Short            int // the longer side, or the shorter one as in 1080p

	MaxKB int // for smaller, when a size was named

	Secret string // the password for lock and unlock; typed into its own box, never part of the words
	Corner string // for sign: br, bl, bc, tr or tl
}

var endings = map[string]string{
	"jpg": "jpg", "jpeg": "jpg", "png": "png", "webp": "webp", "gif": "gif", "pdf": "pdf",
	"mp3": "mp3", "wav": "wav", "flac": "flac", "m4a": "m4a", "mp4": "mp4", "webm": "webm",
	"docx": "docx", "word": "docx", "odt": "odt", "txt": "txt", "text": "txt", "xlsx": "xlsx", "excel": "xlsx", "ods": "ods", "csv": "csv",
	"srt": "srt", "vtt": "vtt", "stl": "stl", "obj": "obj", "3mf": "3mf",
}

const (
	these = `(?: (?:these (?:files|pictures|photos|images|pdfs|pages|documents|videos|screenshots|scans)|this (?:file|picture|photo|image|pdf|page|document|video|song|screenshot|scan)|the (?:files?|pictures?|photos?|images?|pdfs?|pages?|videos?|screenshots?|scans?)|(?:my |the )?(?:last |latest |newest )?screenshot|these|them|those|this|it))?`
	shot  = `(?:my |the )?(?:last |latest |newest )?screenshot`
	span  = `((?:\d+|end)(?: ?(?:-|to) ?(?:\d+|end))?(?:(?: ?, ?| and |, and )(?:\d+|end)(?: ?(?:-|to) ?(?:\d+|end))?)*)`
)

// them is these said out loud: “lock” alone is for the PC, not for a file.
var them = strings.TrimSuffix(these, "?")

var said = []struct {
	words *regexp.Regexp
	op    func(m []string) Op
}{
	{rx(`(?:read|get|copy|extract|grab|pull)(?: out)?(?: all)?(?: the)? (?:text|words|writing)(?: (?:from|in|off|on|of)` + these + `)?`), is(Op{Do: "read"})},
	{rx(`(?:read|ocr)` + these + `|what does (?:this|it|` + shot + `) say`), is(Op{Do: "read"})},
	{rx(`make` + these + `(?: pdf)? searchable|(?:a )?searchable pdf`), is(Op{Do: "searchable"})},
	{rx(`(?:resize|scale|shrink|reduce|downscale|make)` + these + `(?: down)?(?: to| into)? (?:(\d{1,2}) ?(?:%|percent)|(half)(?: (?:the )?size)?|(\d{2,5}) ?(?:px |pixels )?(wide|tall|high)|(\d{2,5}) ?[x×] ?(\d{2,5})|(2160|1440|1080|720|480|360) ?p)`), resizing},
	{rx(`(?:resize|scale|downscale)` + these + `(?: down)? to (\d{2,5})(?: ?(?:px|pixels))?`), func(m []string) Op { return Op{Do: "resize", Long: number(m[1])} }},
	{rx(`halve` + these), is(Op{Do: "resize", Percent: 50})},
	{rx(`password[- ]?protect` + these + `|(?:protect|lock|encrypt)` + them + `(?: with a password)?|(?:add|set|put) a password(?: (?:to|on)` + these + `)?`), is(Op{Do: "lock"})},
	{rx(`(?:unlock|decrypt)` + them + `|(?:remove|take off|delete) (?:the |its )?password(?: (?:from|of|on)` + these + `)?`), is(Op{Do: "unlock"})},
	{rx(`(?:this is|save this as|use this as|keep this as) my signature`), is(Op{Do: "signature"})},
	{rx(`(?:forget|remove|delete) my signature`), is(Op{Do: "forget-signature"})},
	{rx(`(?:sign(?: (?:this|it|these|them|the (?:pdf|document|file)|this (?:pdf|document|file)|these (?:pdfs|documents|files)))?(?: (?:on )?(?:page (\d{1,4})|(every page|all pages|each page)))?(?: (?:on|at|in) the (bottom|top) (left|right|middle|cent(?:er|re)))?|add my signature(?: to` + these + `)?)`), signing},
	{rx(`(?:(?:compress|shrink|make|get)` + these + `(?: down)?(?: smaller(?: than)?| to)?(?: under| below)?|fit` + these + ` (?:in|into|under)) (\d{1,5}(?:\.\d{1,2})?) ?mb`), func(m []string) Op {
		mb, _ := strconv.ParseFloat(m[1], 64)
		return Op{Do: "smaller", MaxKB: max(int(mb*1024), 1)}
	}},
	{rx(`(?:turn|make|combine|merge|join|put|convert|save)` + these + `(?: all)?(?: (?:together|into|in|as|to))*(?: (?:one|a single|1))(?: big)? pdf(?: file)?`), is(Op{Do: "one-pdf"})},
	{rx(`(?:turn|make|combine|merge|join|put)` + these + `(?: all)?(?: (?:together|into|in))+ a pdf(?: file)?`), is(Op{Do: "one-pdf"})},
	{rx(`(?:combine|merge|join)` + these + `(?: all)?(?: together)?|(?:one|a single) pdf`), is(Op{Do: "one-pdf"})},
	{rx(`(?:(?:convert|turn|make|save|export)` + these + `(?: (?:to|into|in|as))?|to|as|into)(?: (?:a|an))?(?: \.)?(?: )?(jpg|jpeg|png|webp|gif|pdf|mp3|wav|flac|m4a|mp4|webm|docx|word|odt|txt|text|xlsx|excel|ods|csv|srt|vtt|stl|obj|3mf)(?:s| files?| document| sheet)?`), func(m []string) Op { return Op{Do: "convert", To: endings[m[1]]} }},
	{rx(`rotate` + these + `(?: pages? ` + span + `)?(?: (?:to the )?(left|right|180|around|upside down|clockwise|anticlockwise|counterclockwise))?`), func(m []string) Op {
		turn := map[string]int{"left": 270, "anticlockwise": 270, "counterclockwise": 270, "180": 180, "around": 180, "upside down": 180}[m[2]]
		if turn == 0 {
			turn = 90
		}
		return Op{Do: "rotate", Pages: tidy(m[1]), Turn: turn}
	}},
	{rx(`(?:remove|delete|drop|cut out) pages? ` + span + `(?: from` + these + `)?`), func(m []string) Op { return Op{Do: "remove-pages", Pages: tidy(m[1])} }},
	{rx(`(?:take out|take|extract|keep|copy out|pull out)(?: only)? pages? ` + span + `(?: (?:from|of)` + these + `)?`), func(m []string) Op { return Op{Do: "take-pages", Pages: tidy(m[1])} }},
	{rx(`split` + these + `(?: (?:into|in) (?:single |separate |its )?pages)?`), is(Op{Do: "split"})},
	{rx(`(?:make` + these + ` smaller|(?:compress|shrink)` + these + `)`), is(Op{Do: "smaller"})},
}

// signing reads where the signature goes: the bottom right of the last page unless said otherwise.
func signing(m []string) Op {
	op := Op{Do: "sign", Pages: m[1], Corner: "br"}
	if m[2] != "" {
		op.Pages = "1-end"
	}
	if m[3] != "" {
		side := map[string]string{"left": "l", "right": "r"}[m[4]]
		if side == "" {
			side = "c"
		}
		op.Corner = m[3][:1] + side
	}
	return op
}

func number(s string) int { n, _ := strconv.Atoi(s); return n }

func resizing(m []string) Op {
	op := Op{Do: "resize", Percent: number(m[1]), Short: number(m[7])}
	switch {
	case m[2] != "":
		op.Percent = 50
	case m[4] == "wide":
		op.Width = number(m[3])
	case m[4] != "":
		op.Height = number(m[3])
	case m[5] != "":
		op.Width, op.Height = number(m[5]), number(m[6])
	}
	return op
}

var stamp = regexp.MustCompile(`(?i)^(?:please )?(?:stamp|watermark|add (?:the )?(?:text|words?|watermark|stamp))[: ]+["“']?(.+?)["”']?(?: (?:on|to|across) (?:it|this|these|them|the pdf|this pdf|every page))?[.!]?$`)

func rx(s string) *regexp.Regexp { return regexp.MustCompile(`^(?:` + s + `)$`) }
func is(o Op) func([]string) Op  { return func([]string) Op { return o } }

func tidy(pages string) string {
	return strings.NewReplacer(" and ", ",", ", and ", ",", " to ", "-", " ", "").Replace(pages)
}

var ErrWords = errors.New("I can make one PDF, convert, read the text, resize, make smaller, rotate, split, take out or remove pages, add text, sign, lock with a password or unlock")

// NamesScreenshot says whether the person's own newest screenshot is meant, whatever else is chosen.
func NamesScreenshot(words string) bool { return ownShot.MatchString(words) }

var ownShot = regexp.MustCompile(`(?i)\b(?:my|last|latest|newest) screenshot\b`)

// Newest is the picture in dir that was written last, or "" when it holds none.
func Newest(dir string) (path string) {
	list, _ := os.ReadDir(dir)
	var when time.Time
	for _, e := range list {
		if i, err := e.Info(); err == nil && i.Mode().IsRegular() && Kind(e.Name()) == "picture" && i.ModTime().After(when) {
			path, when = filepath.Join(dir, e.Name()), i.ModTime()
		}
	}
	return path
}

// Parse reads a request in plain words. Only the whole of a request counts, so that other talk is never taken for one.
func Parse(words string) (Op, error) {
	words = strings.TrimSpace(words)
	if len(words) > 300 {
		return Op{}, ErrWords
	}
	if m := stamp.FindStringSubmatch(words); m != nil {
		return Op{Do: "stamp", Text: strings.TrimSpace(m[1])}, nil
	}
	w := strings.Join(strings.Fields(strings.ToLower(strings.TrimRight(words, ".!?"))), " ")
	w = strings.TrimPrefix(strings.TrimPrefix(w, "please "), "can you ")
	w = strings.TrimSuffix(w, " please")
	if w == "sign" {
		return Op{}, ErrWords
	}
	for _, s := range said {
		if m := s.words.FindStringSubmatch(w); m != nil {
			return s.op(m), nil
		}
	}
	return Op{}, ErrWords
}

// Pages lists the page numbers of a span such as 1-3,5 or 7-end, in the order given. count is how many the file has.
func Pages(span string, count int) ([]int, error) {
	has := strconv.Itoa(count) + " pages"
	if count == 1 {
		has = "only one page"
	}
	bad := errors.New("It has " + has + ". Say them like 2 or 1-3, 5")
	num := func(s string) (int, error) {
		if s == "end" {
			return count, nil
		}
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > count {
			return 0, bad
		}
		return n, nil
	}
	var out []int
	for _, p := range strings.Split(span, ",") {
		a, b, two := strings.Cut(strings.TrimSpace(p), "-")
		from, err := num(a)
		if err != nil {
			return nil, err
		}
		to := from
		if two {
			if to, err = num(b); err != nil {
				return nil, err
			}
		}
		step := 1
		if to < from {
			step = -1
		}
		for n := from; ; n += step {
			if !slices.Contains(out, n) {
				out = append(out, n)
			}
			if n == to {
				break
			}
		}
	}
	return out, nil
}
