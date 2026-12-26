package world

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/net/html"
)

// plain is the words of something that may be HTML. Nothing of a feed is ever put in a page as markup.
func plain(s string) string {
	if !strings.ContainsAny(s, "<&") {
		return s
	}
	var b strings.Builder
	z := html.NewTokenizer(strings.NewReader(s))
	skip := 0
	for {
		switch z.Next() {
		case html.ErrorToken:
			return b.String()
		case html.TextToken:
			if skip == 0 {
				b.Write(z.Text())
			}
		case html.StartTagToken:
			if n, _ := z.TagName(); string(n) == "script" || string(n) == "style" {
				skip++
			}
			b.WriteByte(' ')
		case html.EndTagToken:
			if n, _ := z.TagName(); skip > 0 && (string(n) == "script" || string(n) == "style") {
				skip--
			}
			b.WriteByte(' ')
		default:
			b.WriteByte(' ')
		}
	}
}

// words for what a line is about, looked for as whole words. The first kind that has one wins.
var kinds = []struct {
	kind string
	re   *regexp.Regexp
}{
	{Health, words("outbreak|epidemic|pandemic|virus|ebola|cholera|measles|dengue|mpox|influenza|avian flu|bird flu|polio|malaria|marburg|nipah|vaccine|vaccination|disease")},
	{Conflict, words("war|airstrikes?|air strikes?|missiles?|shelling|troops|soldiers?|military|offensive|ceasefire|cease-fire|militants?|insurgents?|rebels?|gunmen|bombing|bombed|drone strikes?|drone attacks?|invasion|hostages?|massacre|clashes|armed|terror(?:ist)? attack")},
	{Disaster, words("earthquake|quake|tsunami|cyclone|hurricane|typhoon|flood(?:s|ing)?|landslides?|wildfires?|bushfires?|volcano|eruption|drought|heatwave|tornado|famine|avalanche")},
	{Politics, words("election|elections|vote|parliament|president|prime minister|minister|government|sanctions?|summit|treaty|talks|diplomat(?:ic|s)?|protests?|coup|tariffs?|court|security council|united nations|nato|european union")},
}

func words(list string) *regexp.Regexp { return regexp.MustCompile(`(?i)\b(?:` + list + `)\b`) }

func about(title, text string) string {
	for _, s := range []string{title, text} {
		for _, k := range kinds {
			if k.re.MatchString(s) {
				return k.kind
			}
		}
	}
	return News
}

var hedged = words("unconfirmed|unverified|reportedly|allegedly|claims?|claimed|rumou?rs?|unofficial")

// stop words say nothing about which story a title is.
var stop = map[string]bool{}

func init() {
	for _, w := range strings.Fields("the and for with from that this after over into amid says said new news live update updates will has have had are was were its his her their they who what how why more than about against between as at by in of on to up is be it an or not but out off latest world") {
		stop[w] = true
	}
}

func key(title string) []string {
	var l []string
	for _, w := range strings.FieldsFunc(strings.ToLower(title), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if len([]rune(w)) > 2 && !stop[w] {
			if len(w) > 4 { // strikes and strike, killed and kills
				w = strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(w, "s"), "ed"), "ing")
			}
			l = append(l, w)
		}
	}
	slices.Sort(l)
	return slices.Compact(l)
}

// sameStory says whether two titles most likely tell of one event: most of the telling words of the shorter are in both.
func sameStory(a, b []string) bool {
	n := 0
	for _, w := range a {
		if _, ok := slices.BinarySearch(b, w); ok {
			n++
		}
	}
	return n >= 3 && float64(n) >= .45*float64(len(a)+len(b)-n)
}
