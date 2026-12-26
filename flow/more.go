package flow

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

/* More ways of saying when, and saying so when a time can't be kept. Code reads the time; nothing here guesses it. */

const (
	ordWords = `(?:(?:twenty|thirty)[- ])?(?:first|second|third|fourth|fifth|sixth|seventh|eighth|ninth)|tenth|eleventh|twelfth|thirteenth|fourteenth|fifteenth|sixteenth|seventeenth|eighteenth|nineteenth|twentieth|thirtieth`
	ord      = `(?:\d{1,2}(?:st|nd|rd|th)|` + ordWords + `)`
	hourWord = `one|two|three|four|five|six|seven|eight|nine|ten|eleven|twelve`
	someDays = `(?:` + days + `)(?:(?:\s*,\s*(?:and\s+)?|\s+and\s+|\s+)(?:` + days + `))+`
)

var ordinals = map[string]int{"first": 1, "second": 2, "third": 3, "fourth": 4, "fifth": 5, "sixth": 6, "seventh": 7, "eighth": 8, "ninth": 9, "tenth": 10,
	"eleventh": 11, "twelfth": 12, "thirteenth": 13, "fourteenth": 14, "fifteenth": 15, "sixteenth": 16, "seventeenth": 17, "eighteenth": 18, "nineteenth": 19, "twentieth": 20, "thirtieth": 30}

// dayNumber reads 25th, twenty fifth and the like.
func dayNumber(v string) int {
	v = strings.ToLower(v)
	if n, err := strconv.Atoi(strings.TrimRight(v, "stndrh")); err == nil {
		return n
	}
	n := 0
	for _, w := range strings.FieldsFunc(v, func(r rune) bool { return r == ' ' || r == '-' }) {
		switch w {
		case "twenty":
			n += 20
		case "thirty":
			n += 30
		default:
			n += ordinals[w]
		}
	}
	return n
}

func nth(n int) string {
	s := "th"
	if n/10 != 1 {
		switch n % 10 {
		case 1:
			s = "st"
		case 2:
			s = "nd"
		case 3:
			s = "rd"
		}
	}
	return strconv.Itoa(n) + s
}

type swap struct {
	re   *regexp.Regexp
	with func(m []string) string
}

func rx(p string, with func(m []string) string) swap {
	return swap{regexp.MustCompile(`(?i)\b(?:` + p + `)`), with}
}

var swaps = []swap{
	rx(`(?:on\s+)?(?:the\s+)?(`+ord+`)\s+(?:of\s+)?(`+mons+`)\s+(?:of\s+)?(?:every|each) year\b`, func(m []string) string { return "every year on " + nth(dayNumber(m[1])) + " " + m[2] }),
	rx(`(at\s+|by\s+)?(half past|quarter past|quarter to)\s+(`+hourWord+`|\d{1,2})\b`, func(m []string) string {
		h, _ := strconv.Atoi(clockNumber(m[3], ""))
		minutes := map[string]string{"half past": "30", "quarter past": "15", "quarter to": "45"}[strings.ToLower(m[2])]
		if minutes == "45" {
			h = (h+10)%12 + 1
		}
		return "at " + strconv.Itoa(h) + ":" + minutes
	}),
	rx(`midday\b`, func([]string) string { return "noon" }),
	rx(`(`+long+`) from now\b`, func(m []string) string { return "in " + m[1] }),
	rx(`after (`+long+`) (to|that)\b`, func(m []string) string { return "in " + m[1] + " " + m[2] }),
	rx(`first thing (on\s+)?(tomorrow|`+days+`)\b`, func(m []string) string { return m[1] + m[2] + " morning" }),
	rx(`(?:at\s+)?(?:the\s+)?(?:start|beginning) of (?:every|each) month\b`, func([]string) string { return "every month on the 1st" }),
	rx(`(?:on\s+|at\s+)?(?:the\s+)?(`+ord+`)(?:\s+day)? of (?:every|each) month\b`, func(m []string) string { return "every month on the " + nth(dayNumber(m[1])) }),
	rx(`every (`+ord+`) of the month\b`, func(m []string) string { return "every month on the " + nth(dayNumber(m[1])) }),
	rx(`every month on the (`+ord+`)\b`, func(m []string) string { return "every month on the " + nth(dayNumber(m[1])) }),
	rx(`every (?:year on )?(?:the\s+)?(`+mons+`)\s+(`+ord+`|\d{1,2})\b`, func(m []string) string { return "every year on " + nth(dayNumber(m[2])) + " " + m[1] }),
	rx(`every (?:year on )?(?:the\s+)?(`+ord+`|\d{1,2})\s+(?:of\s+)?(`+mons+`)\b`, func(m []string) string { return "every year on " + nth(dayNumber(m[1])) + " " + m[2] }),
	rx(`(`+mons+`)\s+(`+ord+`)\b`, func(m []string) string { return nth(dayNumber(m[2])) + " " + m[1] }),
	rx(`(`+ordWords+`)\s+(?:of\s+)?(`+mons+`)\b`, func(m []string) string { return nth(dayNumber(m[1])) + " " + m[2] }),
	rx(`on the (`+ordWords+`)([.!?]*$|\s+(?:at|to)\b)`, func(m []string) string { return "on the " + nth(dayNumber(m[1])) + m[2] }),
	rx(`(`+hourWord+`|\d{1,2}) hundred\s*(am|pm)\b`, func(m []string) string { return clockNumber(m[1], "") + " " + m[2] }),
	rx(`(?:at\s+)?(`+hourWord+`|\d{1,2})(?:\s+(fifteen|thirty|forty[- ]five))?\s+in the (morning|afternoon|evening)\b`, func(m []string) string {
		half := "pm"
		if strings.EqualFold(m[3], "morning") {
			half = "am"
		}
		return "at " + clockNumber(m[1], m[2]) + " " + half
	}),
	rx(`(`+hourWord+`)(?:\s+(fifteen|thirty|forty[- ]five))?\s*(am|pm|a\.m\.|p\.m\.|o'clock)`, func(m []string) string {
		if strings.EqualFold(m[3], "o'clock") {
			return clockNumber(m[1], m[2]) + " o'clock"
		}
		return clockNumber(m[1], m[2]) + " " + m[3]
	}),
	rx(`(at|by)\s+(`+hourWord+`)(?:\s+(fifteen|thirty|forty[- ]five))?([.!?]*$|\s+to\b)`, func(m []string) string { return m[1] + " " + clockNumber(m[2], m[3]) + m[4] }),
	{regexp.MustCompile(`(?i)^(weekly|monthly)(\s+to\b)`), func(m []string) string {
		return "every " + map[string]string{"weekly": "week", "monthly": "month"}[strings.ToLower(m[1])] + m[2]
	}},
	rx(`on every\b`, func([]string) string { return "every" }),
	rx(`on (`+days+`)s\b`, func(m []string) string { return "every " + m[1] }),
	rx(`every (`+days+`)s\b`, func(m []string) string { return "every " + m[1] }),
	rx(`(weekly|monthly|yearly|annually)(\s+(?:at|on|by)\b|[.!?]*$)`, func(m []string) string {
		return "every " + map[string]string{"weekly": "week", "monthly": "month", "yearly": "year", "annually": "year"}[strings.ToLower(m[1])] + m[2]
	}),
}

func clockNumber(hour, minutes string) string {
	h := strings.ToLower(hour)
	if i := slices.Index(strings.Split(hourWord, "|"), h); i >= 0 {
		h = strconv.Itoa(i + 1)
	}
	if m := map[string]string{"fifteen": "15", "thirty": "30", "forty five": "45", "forty-five": "45"}[strings.ToLower(minutes)]; m != "" {
		h += ":" + m
	}
	return h
}

// monthOf gives 1 to 12 for a month's name or the start of it.
func monthOf(w string) int {
	w = strings.ToLower(w)
	if len(w) < 3 {
		return 0
	}
	if i := strings.Index("janfebmaraprmayjunjulaugsepoctnovdec", w[:3]); i >= 0 && i%3 == 0 {
		return i/3 + 1
	}
	return 0
}

// onDay is the day of a month, or its last one when the month is shorter.
func onDay(year int, month time.Month, day, h, m int, loc *time.Location) time.Time {
	last := time.Date(year, month+1, 0, 12, 0, 0, 0, loc).Day()
	return time.Date(year, month, min(day, last), h, m, 0, 0, loc)
}

// everyWords says a repeat after the word "every".
func everyWords(e string) string {
	kind, rest, _ := strings.Cut(e, " ")
	switch kind {
	case "days":
		switch n, err := strconv.Atoi(rest); {
		case err != nil:
		case n == 14:
			return "2 weeks"
		case n%7 == 0:
			return strconv.Itoa(n/7) + " weeks"
		default:
			return rest + " days"
		}
	case "month":
		if n, err := strconv.Atoi(rest); err == nil {
			return "month on the " + nth(n)
		}
	case "year":
		var mon, day int
		if _, err := fmt.Sscanf(rest, "%d-%d", &mon, &day); err == nil {
			return "year on " + strconv.Itoa(day) + " " + time.Month(mon).String()
		}
	}
	list := strings.Split(e, ",")
	for i, d := range list {
		if weekday(d) >= 0 {
			list[i] = strings.ToUpper(d[:1]) + d[1:]
		}
	}
	if n := len(list); n > 1 {
		return strings.Join(list[:n-1], ", ") + " and " + list[n-1]
	}
	return list[0]
}

var weekdayIn = regexp.MustCompile(days)

var (
	countBack = regexp.MustCompile(`(?i)\b(?:` + count + `|few|couple of)\s+(?:minutes?|mins?|hours?|days?|weeks?)\s+(?:before|early|earlier|ahead|in advance|prior|beforehand)\b|\b(?:night|day|evening|morning|week) before\b`)
	oddRepeat = regexp.MustCompile(`(?i)\bevery\s+(?:other|\d+|two|three|four|five|six|few|couple|alternate|hour|minute|fortnight|second (?:day|week))\b|\bevery\s+(?:\w+\s+)?(?:hours|minutes)\b|\bhourly\b|\bfortnightly\b|\b(?:twice|thrice|once|\d+ times|three times) (?:a|an|every|per|in) (?:day|week|month|year|morning|evening)\b|\bonce in (?:the )?\w+ and\b`)
	stopsAt   = regexp.MustCompile(`(?i)[\s,]+(?:for (?:the )?next\b|for (?:` + count + `) (?:days?|weeks?|months?)\b|until\b|till\b)[^,]*$`) // the end of a repeat
	somewhen  = regexp.MustCompile(`(?i)^when\b|\bwhen (?:i|it|we|my|the)\b`)
	twoTimes  = regexp.MustCompile(`(?i)\b\d{1,2}(?::\d\d)?\s*(?:am|pm)?\s+or\s+(?:at\s+)?\d{1,2}(?::\d\d)?\s*(?:am|pm)\b`)
	dayWord   = regexp.MustCompile(`(?i)\b(?:tomorrow(?:'s|s)?|tonight|weekend|(?:` + days + `)(?:'s|s)?|(?:next|this) (?:week|month)|(?:` + mons + `) (?:\d{1,2}|sixteen|fifteen|twenty)|\d{1,2}(?:st|nd|rd|th) (?:` + mons + `)|(?:on )the (?:` + ord + `))\b|\b(?:at )?\d{1,2}(?::\d\d)?\s*(?:am|pm)\b`)
)

// unkept says what of the time could not be kept. drop is true when setting any time would be a guess.
func unkept(text, whole string, s said) (note string, drop bool) {
	const none = ", so no time is set. Say when, like “tomorrow at 9”"
	switch {
	case countBack.MatchString(whole):
		return "I can't count back from another time" + none, true
	case twoTimes.MatchString(whole):
		return "You gave two times" + none, true
	case oddRepeat.MatchString(whole):
		return "I can't repeat like that yet. I can do every day, weekday, week, month, year, named days, or every few days or weeks" + none, true
	case s.in != 0 || !s.day.IsZero() || s.every != "":
		return "", false
	}
	word := dayWord.FindString(text)
	switch {
	case word != "" && s.clock:
		day := strings.ToLower(word)
		if d := weekdayIn.FindString(day); d != "" {
			day = "on " + d
		} else {
			day = strings.TrimSuffix(strings.TrimSuffix(day, "'s"), "s")
		}
		return "You also said “" + word + "”. If that is when, say “" + day + "” at the start or the end", false
	case word != "" && !s.clock:
		return "I couldn't tell if “" + word + "” is when to remind you" + none, false
	case !s.clock && somewhen.MatchString(text):
		return "I can't tell when that is" + none, false
	}
	return "", false
}
