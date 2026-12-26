// Package dictate is the part of dictation that needs no window and no microphone: where to cut long speech, whether
// there is any speech at all, and how the words are tidied before they are typed.
package dictate

import (
	"math"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	Rate  = 16000     // samples a second
	frame = Rate / 50 // 20 ms
	quiet = 0.006     // under this share of full loudness a frame counts as silence
)

// Level is how loud a piece of sound is, from 0 to 1.
func Level(s []int16) float64 {
	if len(s) == 0 {
		return 0
	}
	var sum float64
	for _, v := range s {
		sum += float64(v) * float64(v)
	}
	return math.Sqrt(sum/float64(len(s))) / 32768
}

// Spoken says whether there is anything to write down: at least a tenth of a second that is not silence.
func Spoken(s []int16) bool {
	n := 0
	for i := 0; i+frame <= len(s); i += frame {
		if Level(s[i:i+frame]) >= quiet {
			n++
		}
	}
	return n >= 5
}

// Cut says where a long stretch of speech can be handed on while the person is still talking: in the middle of the last
// pause after eight seconds, or, with no pause in thirty, at the quietest moment near the end. 0 means not yet.
func Cut(s []int16) int {
	const soonest, latest, pause = 8 * Rate, 30 * Rate, 30 // pause in frames: 0.6 s
	if len(s) < soonest {
		return 0
	}
	run := 0
	for end := len(s) / frame * frame; end-frame >= soonest; end -= frame {
		if Level(s[end-frame:end]) >= quiet {
			run = 0
		} else if run++; run >= pause {
			return end - frame + run*frame/2
		}
	}
	if len(s) < latest {
		return 0
	}
	best, at := math.Inf(1), latest
	for i := latest - 5*Rate; i+frame <= latest; i += frame {
		if l := Level(s[i : i+frame]); l < best {
			best, at = l, i+frame/2
		}
	}
	return at
}

var (
	filler = regexp.MustCompile(`(?i)(^|[\s,])(?:um+|uh+|uhm+|erm+|hmm+)([,.?!]?)(?:\s+|$)`)
	// A command counts only when it stands on its own, so "a new line of shoes" stays as it was said.
	command = regexp.MustCompile(`(?i)(^|[.?!,;:]\s*)(new line|new paragraph|scratch that)([.?!,;:]+|\s*$)`)
	// the comma that stood before an "um" at the end of a sentence
	dangling = regexp.MustCompile(`,\s*([.?!])`)
	spaces   = regexp.MustCompile(`[ \t]{2,}`)
)

// Tidy takes the words as the model heard them and makes them ready to type: no "um", the three spoken commands obeyed,
// and the person's own words spelled their way. own is the file of them: a word or name a line, or "heard = written".
func Tidy(text, own string) string {
	for filler.MatchString(text) {
		text = filler.ReplaceAllStringFunc(text, func(m string) string {
			p := filler.FindStringSubmatch(m)
			if p[2] == "?" || p[2] == "!" || p[2] == "." { // the sentence still ends
				return p[2] + " "
			}
			return p[1]
		})
	}
	text = obey(dangling.ReplaceAllString(text, "$1"))
	for _, line := range strings.Split(own, "\n") {
		heard, written, two := strings.Cut(strings.TrimSpace(line), "=")
		if heard = strings.TrimSpace(heard); heard == "" || strings.HasPrefix(heard, "#") {
			continue
		}
		if written = strings.TrimSpace(written); !two {
			written = heard
		}
		text = swap(text, heard, written)
	}
	text = spaces.ReplaceAllString(text, " ")
	text = strings.Trim(text, " \t,")
	return capital(text)
}

func obey(text string) string {
	done := ""
	for {
		m := command.FindStringSubmatchIndex(text)
		if m == nil {
			return done + text
		}
		before := text[:m[3]]
		what := strings.ToLower(text[m[4]:m[5]])
		text = strings.TrimLeft(text[m[1]:], " ")
		done += before
		switch what {
		case "scratch that": // drop the sentence before
			t := strings.TrimRight(done, " .?!,;:")
			i := strings.LastIndexAny(t, ".?!\n")
			done = t[:i+1]
			if i >= 0 && t[i] != '\n' {
				done += " "
			}
		case "new line":
			done = strings.TrimRight(done, " ,;:") + "\n"
		default:
			done = strings.TrimRight(done, " ,;:") + "\n\n"
		}
		text = capital(text)
	}
}

// swap writes written wherever heard stands as whole words, however it was capitalised.
func swap(text, heard, written string) string {
	re := regexp.MustCompile(`(?i)` + regexp.QuoteMeta(heard))
	out, from := "", 0
	for _, m := range re.FindAllStringIndex(text, -1) {
		a, _ := utf8.DecodeLastRuneInString(text[:m[0]])
		b, _ := utf8.DecodeRuneInString(text[m[1]:])
		if inWord(a) || inWord(b) {
			continue
		}
		out, from = out+text[from:m[0]]+written, m[1]
	}
	return out + text[from:]
}

func inWord(r rune) bool { return r != utf8.RuneError && (unicode.IsLetter(r) || unicode.IsDigit(r)) }

func capital(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 {
		return s
	}
	return string(unicode.ToUpper(r)) + s[n:]
}

// Join puts two tidied pieces of one dictation together.
func Join(a, b string) string {
	switch {
	case a == "":
		return b
	case b == "":
		return a
	case strings.HasSuffix(a, "\n"):
		return a + b
	}
	return a + " " + b
}
