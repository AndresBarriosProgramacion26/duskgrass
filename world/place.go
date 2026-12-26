package world

import (
	"regexp"
	"slices"
	"strings"
)

/* Where a line of news is about, from the country or well-known place its words name. It is a good guess and is shown
   as one: a source that gives a position of its own is always believed over it. */

// other names, and places too small or too well known to be found by a country's name.
var alias = map[string]string{
	"usa": "United States of America", "u.s.": "United States of America", "us": "United States of America", "united states": "United States of America", "american": "United States of America", "washington": "United States of America", "white house": "United States of America",
	"uk": "United Kingdom", "britain": "United Kingdom", "british": "United Kingdom", "london": "United Kingdom",
	"russian": "Russia", "moscow": "Russia", "kremlin": "Russia", "ukrainian": "Ukraine", "kyiv": "Ukraine", "kharkiv": "Ukraine",
	"chinese": "China", "beijing": "China", "israeli": "Israel", "jerusalem": "Israel", "tel aviv": "Israel",
	"gaza": "Palestine", "palestinian": "Palestine", "west bank": "Palestine", "rafah": "Palestine",
	"iranian": "Iran", "tehran": "Iran", "iraqi": "Iraq", "baghdad": "Iraq", "syrian": "Syria", "damascus": "Syria",
	"lebanese": "Lebanon", "beirut": "Lebanon", "yemeni": "Yemen", "houthi": "Yemen", "houthis": "Yemen",
	"sudanese": "Sudan", "khartoum": "Sudan", "darfur": "Sudan", "south sudan": "S. Sudan",
	"afghan": "Afghanistan", "kabul": "Afghanistan", "pakistani": "Pakistan", "islamabad": "Pakistan",
	"indian": "India", "delhi": "India", "mumbai": "India", "sri lankan": "Sri Lanka", "colombo": "Sri Lanka",
	"french": "France", "paris": "France", "german": "Germany", "berlin": "Germany", "italian": "Italy", "spanish": "Spain",
	"japanese": "Japan", "tokyo": "Japan", "south korean": "South Korea", "seoul": "South Korea", "north korean": "North Korea", "pyongyang": "North Korea",
	"turkish": "Turkey", "türkiye": "Turkey", "turkiye": "Turkey", "ankara": "Turkey", "egyptian": "Egypt", "cairo": "Egypt", "saudi": "Saudi Arabia",
	"mexican": "Mexico", "brazilian": "Brazil", "canadian": "Canada", "australian": "Australia", "nigerian": "Nigeria", "somali": "Somalia",
	"venezuelan": "Venezuela", "colombian": "Colombia", "cuban": "Cuba", "haitian": "Haiti", "taiwanese": "Taiwan", "myanmar's": "Myanmar",
	"democratic republic of the congo": "Dem. Rep. Congo", "democratic republic of congo": "Dem. Rep. Congo", "dr congo": "Dem. Rep. Congo", "drc": "Dem. Rep. Congo",
	"central african republic": "Central African Rep.", "bosnia": "Bosnia and Herz.", "dominican republic": "Dominican Rep.", "czech republic": "Czechia", "ivory coast": "Côte d'Ivoire", "north macedonia": "Macedonia", "east timor": "Timor-Leste", "equatorial guinea": "Eq. Guinea", "solomon islands": "Solomon Is.", "western sahara": "W. Sahara", "eswatini": "eSwatini", "viet nam": "Vietnam",
	"singapore": "Singapore", "bahrain": "Bahrain", "maldives": "Maldives", "mauritius": "Mauritius", "hong kong": "Hong Kong", "malta": "Malta", "samoa": "Samoa", "tonga": "Tonga",
}

// countries the outline data is too coarse to hold.
var small = map[string][2]float64{"Singapore": {1.4, 103.8}, "Bahrain": {26.1, 50.6}, "Maldives": {3.2, 73.2}, "Mauritius": {-20.3, 57.6}, "Hong Kong": {22.3, 114.2}, "Malta": {35.9, 14.4}, "Samoa": {-13.8, -172.1}, "Tonga": {-21.2, -175.2}}

var named = map[string]string{} // as written, in small letters, to the country
var namedRE *regexp.Regexp

func init() {
	for n := range countries {
		named[strings.ToLower(n)] = n
	}
	for k, v := range alias {
		named[k] = v
	}
	l := make([]string, 0, len(named))
	for n := range named {
		l = append(l, regexp.QuoteMeta(n))
	}
	// the longer name first, so that South Sudan is not read as Sudan
	slices.SortFunc(l, func(a, b string) int {
		if len(a) != len(b) {
			return len(b) - len(a)
		}
		return strings.Compare(a, b)
	})
	namedRE = regexp.MustCompile(`(?i)(?:^|[^\pL\pN])(` + strings.Join(l, "|") + `)(?:$|[^\pL\pN])`)
}

// where finds the first place the title names, or else the text.
func where(title, text string) (name string, at [2]float64, ok bool) {
	for _, s := range []string{title, text} {
		for from := 0; from < len(s); {
			m := namedRE.FindStringSubmatchIndex(s[from:])
			if m == nil {
				break
			}
			found := s[from+m[2] : from+m[3]]
			from += m[3]
			if strings.EqualFold(found, "us") && found != "US" { // "tell us" is nowhere
				continue
			}
			c := named[strings.ToLower(found)]
			if at, ok = countries[c]; !ok {
				at, ok = small[c]
			}
			if ok {
				return c, at, true
			}
		}
	}
	return "", at, false
}
